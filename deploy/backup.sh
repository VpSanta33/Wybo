#!/usr/bin/env bash
# Installed as /usr/local/sbin/wybo-backup. PostgreSQL uses the local OS peer account.
# Optional off-site encrypted backup config: /etc/wybo/backup.env (must be root:root, mode 600).
set +x
set -Eeuo pipefail
umask 077
[[ $EUID == 0 ]] || { printf '请使用 sudo wybo-backup\n' >&2; exit 1; }
[[ -f /etc/wybo/deployment.json ]] || { printf '缺少 Wybo 部署配置\n' >&2; exit 1; }
install -d -m 700 /var/backups/wybo
exec 9>/var/backups/wybo/.backup.lock
flock -n 9 || { printf '另一个备份任务正在运行\n' >&2; exit 1; }

# Load optional off-site & encryption settings only if owned by root and mode 600.
BACKUP_ENV=/etc/wybo/backup.env
if [[ -e "$BACKUP_ENV" ]]; then
  if [[ -L "$BACKUP_ENV" || ! -f "$BACKUP_ENV" ]]; then
    printf '忽略不安全的 %s（禁止软链接）\n' "$BACKUP_ENV" >&2
  else
    env_mode=$(stat -c '%a' "$BACKUP_ENV" 2>/dev/null || stat -f '%Lp' "$BACKUP_ENV" 2>/dev/null || echo 777)
    env_uid=$(stat -c '%u' "$BACKUP_ENV" 2>/dev/null || stat -f '%u' "$BACKUP_ENV" 2>/dev/null || echo 1)
    if [[ "$env_uid" == 0 && "$env_mode" == 600 ]]; then
      set -a
      # shellcheck disable=SC1090
      source "$BACKUP_ENV"
      set +a
    else
      printf '忽略 %s：权限必须为 root 且 0600（当前 uid=%s mode=%s）\n' "$BACKUP_ENV" "$env_uid" "$env_mode" >&2
    fi
  fi
fi

BACKUP_TMP=$(mktemp -d /var/backups/wybo/.partial.XXXXXXXX)
trap 'rm -rf -- "$BACKUP_TMP"' EXIT
runuser -u postgres -- pg_dump --no-password --host=/var/run/postgresql --port=5432 --username=postgres --format=custom --no-owner --no-acl --dbname wybo > "$BACKUP_TMP/database.dump"
runuser -u postgres -- pg_restore --list < "$BACKUP_TMP/database.dump" > "$BACKUP_TMP/database-toc.txt"
tar --exclude='wybo/.render.*' --exclude='wybo/backup.env' -czf "$BACKUP_TMP/config.tar.gz" -C /etc wybo
tar -czf "$BACKUP_TMP/uploads.tar.gz" -C /var/lib/wybo uploads
readlink -f /opt/wybo/current > "$BACKUP_TMP/release.txt"
(cd "$BACKUP_TMP" && sha256sum database.dump config.tar.gz uploads.tar.gz > SHA256SUMS)
printf 'Wybo native backup v1\n' > "$BACKUP_TMP/COMPLETE"
chmod -R go-rwx "$BACKUP_TMP"
STAMP=$(date -u +%Y%m%dT%H%M%SZ)
BACKUP_DIR="/var/backups/wybo/${STAMP}-${BACKUP_TMP##*.}"
mv "$BACKUP_TMP" "$BACKUP_DIR"
trap - EXIT
printf '备份完成：%s\n' "$BACKUP_DIR"

# Optional AES-256-CBC + PBKDF2 single-file encrypted archive for off-site sync
ENC_BUNDLE=""
cleanup_offsite_tmp() {
  [[ -n "${OFFSITE_TMP:-}" ]] && rm -rf -- "$OFFSITE_TMP"
}
OFFSITE_TMP=$(mktemp -d /var/backups/wybo/.offsite.XXXXXXXX)
trap cleanup_offsite_tmp EXIT

if [[ -n "${BACKUP_PASSPHRASE:-}" ]]; then
  ENC_NAME="wybo-backup-${STAMP}.tar.gz.enc"
  ENC_BUNDLE="$OFFSITE_TMP/$ENC_NAME"
  export BACKUP_PASSPHRASE
  tar -czf - -C "$(dirname "$BACKUP_DIR")" "$(basename "$BACKUP_DIR")" \
    | openssl enc -aes-256-cbc -pbkdf2 -iter 200000 -salt -pass env:BACKUP_PASSPHRASE -out "$ENC_BUNDLE"
  chmod 600 "$ENC_BUNDLE"
  # Self-check that the encrypted bundle decrypts into a valid gzip tar stream.
  openssl enc -d -aes-256-cbc -pbkdf2 -iter 200000 -pass env:BACKUP_PASSPHRASE -in "$ENC_BUNDLE" \
    | tar -tzf - >/dev/null
  sha256sum "$ENC_BUNDLE" | awk '{print $1}' > "$BACKUP_DIR/ENCRYPTED_SHA256"
  printf '已生成 AES-256 加密归档并完成自检：%s\n' "$ENC_NAME"
fi

OFFSITE_ERRORS=0

# 1. Cloudflare R2 / S3-compatible bucket upload (aws CLI)
if [[ -n "${BACKUP_S3_BUCKET:-}" ]]; then
  if [[ -z "$ENC_BUNDLE" ]]; then
    printf '警告：未设置 BACKUP_PASSPHRASE，已跳过 S3/R2 异地上传（禁止明文外发数据库与密钥）\n' >&2
    OFFSITE_ERRORS=$((OFFSITE_ERRORS + 1))
  elif ! command -v aws >/dev/null 2>&1; then
    printf '警告：未安装 aws CLI，已跳过 S3/R2 异地上传\n' >&2
    OFFSITE_ERRORS=$((OFFSITE_ERRORS + 1))
  else
    S3_DEST="${BACKUP_S3_BUCKET%/}/$(basename "$ENC_BUNDLE")"
    AWS_ARGS=()
    if [[ -n "${BACKUP_S3_ENDPOINT:-}" ]]; then
      AWS_ARGS+=(--endpoint-url "$BACKUP_S3_ENDPOINT")
    fi
    export AWS_DEFAULT_REGION="${AWS_DEFAULT_REGION:-auto}"
    if aws s3 cp "${AWS_ARGS[@]}" --only-show-errors "$ENC_BUNDLE" "$S3_DEST"; then
      printf '异地备份已上传至 S3/R2：%s\n' "$S3_DEST"
    else
      printf '警告：S3/R2 异地上传失败（本地备份不受影响）\n' >&2
      OFFSITE_ERRORS=$((OFFSITE_ERRORS + 1))
    fi
  fi
fi

# 2. Private Telegram channel / chat encrypted archive delivery (<= 48 MiB)
if [[ -n "${BACKUP_TG_BOT_TOKEN:-}" && -n "${BACKUP_TG_CHAT_ID:-}" ]]; then
  if [[ -z "$ENC_BUNDLE" ]]; then
    printf '警告：未设置 BACKUP_PASSPHRASE，已跳过 Telegram 异地备份（禁止明文发送）\n' >&2
    OFFSITE_ERRORS=$((OFFSITE_ERRORS + 1))
  else
    ENC_BYTES=$(wc -c < "$ENC_BUNDLE" | tr -d '[:space:]')
    MAX_TG_BYTES=$((48 * 1024 * 1024))
    if (( ENC_BYTES > MAX_TG_BYTES )); then
      printf '警告：加密归档超过 48 MiB（%s bytes），超过 Telegram Bot 限制，请改用 R2/S3\n' "$ENC_BYTES" >&2
      OFFSITE_ERRORS=$((OFFSITE_ERRORS + 1))
    else
      CURL_CFG="$OFFSITE_TMP/tg.curl"
      install -m 600 /dev/null "$CURL_CFG"
      # Put bot token inside 0600 curl config so it never leaks into process argv (ps aux).
      printf 'url = "https://api.telegram.org/bot%s/sendDocument"\n' "$BACKUP_TG_BOT_TOKEN" > "$CURL_CFG"
      CAPTION="Wybo 加密容灾备份 ${STAMP} ($(awk -v b="$ENC_BYTES" 'BEGIN{printf "%.2f MB", b/1048576}'))"
      if curl --silent --show-error --fail --max-time 120 --config "$CURL_CFG" \
        -F "chat_id=${BACKUP_TG_CHAT_ID}" \
        -F "caption=${CAPTION}" \
        -F "document=@${ENC_BUNDLE}" >/dev/null; then
        printf '异地加密备份已推送至私密 Telegram 频道/对话\n'
      else
        printf '警告：Telegram 异地备份推送失败（本地备份不受影响）\n' >&2
        OFFSITE_ERRORS=$((OFFSITE_ERRORS + 1))
      fi
    fi
  fi
fi

# Local retention cleanup (default 14 days, always keep at least the latest 3 complete backups)
RETENTION_DAYS="${BACKUP_RETENTION_DAYS:-14}"
if [[ "$RETENTION_DAYS" =~ ^[0-9]+$ ]] && (( RETENTION_DAYS > 0 )); then
  mapfile -t ALL_BACKUPS < <(find /var/backups/wybo -mindepth 1 -maxdepth 1 -type d -name '20*Z-*' | sort -r)
  if (( ${#ALL_BACKUPS[@]} > 3 )); then
    for old_dir in "${ALL_BACKUPS[@]:3}"; do
      if find "$old_dir" -maxdepth 0 -mtime +"$RETENTION_DAYS" | grep -q .; then
        rm -rf -- "$old_dir"
      fi
    done
  fi
fi

if [[ "${BACKUP_STRICT_OFFSITE:-0}" == "1" && "$OFFSITE_ERRORS" -gt 0 ]]; then
  exit 2
fi
