package service

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"golang.org/x/crypto/pbkdf2"
)

const (
	backupPBKDF2Iterations = 200000
	backupTelegramMaxBytes = 48 * 1024 * 1024 // 48 MiB (Telegram Bot API 50MB limit)
)

var (
	backupHTTPDefault = &http.Client{Timeout: 60 * time.Second}
	s3BucketPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	s3RegionPattern   = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)
)

func (s *Service) offsiteBackupClient() *http.Client {
	if s.backupHTTP != nil {
		return s.backupHTTP
	}
	return backupHTTPDefault
}

// ============ PostgreSQL pg_dump helper ============

type pgConnParams struct {
	Host     string
	Port     string
	User     string
	Password string
	DBName   string
	SSLMode  string
}

func parsePostgresDSN(dsn string) (pgConnParams, error) {
	dsn = strings.TrimSpace(dsn)
	if dsn == "" {
		return pgConnParams{}, errors.New("PostgreSQL DSN 为空")
	}
	var p pgConnParams
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		if err != nil {
			return pgConnParams{}, errors.New("PostgreSQL DSN URL 无效")
		}
		p.Host = u.Hostname()
		p.Port = u.Port()
		if u.User != nil {
			p.User = u.User.Username()
			p.Password, _ = u.User.Password()
		}
		p.DBName = strings.TrimPrefix(u.Path, "/")
		p.SSLMode = u.Query().Get("sslmode")
	} else {
		// Standard libpq keyword=value parser (supports single-quoted values).
		i := 0
		n := len(dsn)
		for i < n {
			for i < n && (dsn[i] == ' ' || dsn[i] == '\t' || dsn[i] == '\n' || dsn[i] == '\r') {
				i++
			}
			if i >= n {
				break
			}
			kStart := i
			for i < n && dsn[i] != '=' && dsn[i] != ' ' {
				i++
			}
			key := strings.ToLower(strings.TrimSpace(dsn[kStart:i]))
			if i >= n || dsn[i] != '=' {
				continue
			}
			i++ // skip '='
			var valBuf strings.Builder
			if i < n && dsn[i] == '\'' {
				i++
				for i < n {
					if dsn[i] == '\\' && i+1 < n {
						valBuf.WriteByte(dsn[i+1])
						i += 2
						continue
					}
					if dsn[i] == '\'' {
						i++
						break
					}
					valBuf.WriteByte(dsn[i])
					i++
				}
			} else {
				vStart := i
				for i < n && dsn[i] != ' ' && dsn[i] != '\t' && dsn[i] != '\n' && dsn[i] != '\r' {
					i++
				}
				valBuf.WriteString(dsn[vStart:i])
			}
			val := valBuf.String()
			switch key {
			case "host":
				p.Host = val
			case "port":
				p.Port = val
			case "user":
				p.User = val
			case "password":
				p.Password = val
			case "dbname":
				p.DBName = val
			case "sslmode":
				p.SSLMode = val
			}
		}
	}
	if p.DBName == "" {
		return pgConnParams{}, errors.New("PostgreSQL DSN 缺少 dbname")
	}
	if p.Host == "" {
		p.Host = "127.0.0.1"
	}
	if p.Port == "" {
		p.Port = "5432"
	}
	return p, nil
}

func (s *Service) createPostgresBackup(ctx context.Context, destPath string) error {
	pgDumpPath, err := exec.LookPath("pg_dump")
	if err != nil {
		return errors.New("服务器未找到 pg_dump 命令，请确认已安装 postgresql-client")
	}
	p, err := parsePostgresDSN(s.cfg.DB.DSN)
	if err != nil {
		return err
	}
	args := []string{
		"--format=custom",
		"--no-owner",
		"--no-acl",
		"--host", p.Host,
		"--port", p.Port,
		"--dbname", p.DBName,
		"--file", destPath,
	}
	if p.User != "" {
		args = append(args, "--username", p.User)
	}
	cmd := exec.CommandContext(ctx, pgDumpPath, args...)
	env := append(os.Environ(), "PGCONNECT_TIMEOUT=15")
	if p.Password != "" {
		env = append(env, "PGPASSWORD="+p.Password)
	}
	if p.SSLMode != "" {
		env = append(env, "PGSSLMODE="+p.SSLMode)
	}
	cmd.Env = env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 200 {
			msg = msg[:200]
		}
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("PostgreSQL 导出失败：%s", msg)
	}
	return nil
}

// ============ Gzip + OpenSSL-compatible AES-256-CBC + PBKDF2-SHA256 ============

func gzipCompress(raw []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		_ = zw.Close()
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func gzipDecompress(raw []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(zr)
}

// encryptBackupOpenSSL produces the exact OpenSSL Salted__ AES-256-CBC PBKDF2-SHA256 format,
// decryptable directly with:
//
//	openssl enc -d -aes-256-cbc -pbkdf2 -iter 200000 -in <file>.gz.enc | gunzip > restored.dump
func encryptBackupOpenSSL(plaintext []byte, passphrase string) ([]byte, error) {
	if strings.TrimSpace(passphrase) == "" {
		return nil, errors.New("备份加密口令不能为空")
	}
	salt := make([]byte, 8)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, err
	}
	dk := pbkdf2.Key([]byte(passphrase), salt, backupPBKDF2Iterations, 48, sha256.New)
	key, iv := dk[:32], dk[32:48]

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	padLen := aes.BlockSize - (len(plaintext) % aes.BlockSize)
	padded := make([]byte, len(plaintext)+padLen)
	copy(padded, plaintext)
	for i := len(plaintext); i < len(padded); i++ {
		padded[i] = byte(padLen)
	}
	ciphertext := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ciphertext, padded)

	out := make([]byte, 0, 16+len(ciphertext))
	out = append(out, []byte("Salted__")...)
	out = append(out, salt...)
	out = append(out, ciphertext...)
	return out, nil
}

func decryptBackupOpenSSL(data []byte, passphrase string) ([]byte, error) {
	if len(data) < 16+aes.BlockSize || string(data[:8]) != "Salted__" {
		return nil, errors.New("加密文件头格式无效")
	}
	salt := data[8:16]
	ciphertext := data[16:]
	if len(ciphertext)%aes.BlockSize != 0 {
		return nil, errors.New("密文长度无效")
	}
	dk := pbkdf2.Key([]byte(passphrase), salt, backupPBKDF2Iterations, 48, sha256.New)
	key, iv := dk[:32], dk[32:48]
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	plain := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plain, ciphertext)
	padLen := int(plain[len(plain)-1])
	if padLen == 0 || padLen > aes.BlockSize || padLen > len(plain) {
		return nil, errors.New("解密校验失败（口令错误或数据损坏）")
	}
	for i := len(plain) - padLen; i < len(plain); i++ {
		if int(plain[i]) != padLen {
			return nil, errors.New("解密校验失败（口令错误或数据损坏）")
		}
	}
	return plain[:len(plain)-padLen], nil
}

// ============ Pure-Go AWS Signature V4 (Cloudflare R2 / S3) ============

type BackupS3Config struct {
	Endpoint  string `json:"backup_s3_endpoint"`
	Region    string `json:"backup_s3_region"`
	Bucket    string `json:"backup_s3_bucket"`
	Prefix    string `json:"backup_s3_prefix"`
	AccessID  string `json:"backup_s3_access_id"`
	SecretKey string `json:"backup_s3_secret_key"`
}

type BackupTelegramConfig struct {
	BotToken string `json:"backup_tg_bot_token"`
	ChatID   string `json:"backup_tg_chat_id"`
}

func normalizeS3Prefix(prefix string) string {
	prefix = strings.TrimSpace(prefix)
	prefix = strings.Trim(prefix, "/")
	if prefix == "" {
		return ""
	}
	parts := strings.Split(prefix, "/")
	clean := make([]string, 0, len(parts))
	for _, seg := range parts {
		seg = strings.TrimSpace(seg)
		if seg == "" || seg == "." || seg == ".." {
			continue
		}
		clean = append(clean, seg)
	}
	return strings.Join(clean, "/")
}

func awsEncodePathSegment(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func buildS3ObjectTarget(endpoint, bucket, objectKey string) (rawURL, canonicalURI string, err error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(endpoint), "/"))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", "", errors.New("R2 / S3 Endpoint 须为有效的 HTTP(S) 地址")
	}
	baseSegments := []string{}
	for _, seg := range strings.Split(strings.Trim(u.Path, "/"), "/") {
		if seg != "" {
			baseSegments = append(baseSegments, seg)
		}
	}
	allSegments := append(baseSegments, bucket)
	for _, seg := range strings.Split(strings.Trim(objectKey, "/"), "/") {
		if seg != "" {
			allSegments = append(allSegments, seg)
		}
	}
	encoded := make([]string, len(allSegments))
	for i, seg := range allSegments {
		encoded[i] = awsEncodePathSegment(seg)
	}
	canonicalURI = "/" + strings.Join(encoded, "/")
	rawURL = fmt.Sprintf("%s://%s%s", u.Scheme, u.Host, canonicalURI)
	return rawURL, canonicalURI, nil
}

func hmacSHA256Bytes(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

func signAWSV4(req *http.Request, canonicalURI, payloadHash, accessID, secretKey, region string, now time.Time) {
	amzDate := now.UTC().Format("20060102T150405Z")
	dateStamp := now.UTC().Format("20060102")
	host := req.Host
	if host == "" {
		host = req.URL.Host
	}
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadHash)

	headers := map[string]string{
		"host":                 strings.ToLower(host),
		"x-amz-content-sha256": payloadHash,
		"x-amz-date":           amzDate,
	}
	keys := make([]string, 0, len(headers))
	for k := range headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var canonHeaders strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&canonHeaders, "%s:%s\n", k, headers[k])
	}
	signedHeaders := strings.Join(keys, ";")

	canonicalReq := strings.Join([]string{
		req.Method,
		canonicalURI,
		"", // empty query string
		canonHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	crSum := sha256.Sum256([]byte(canonicalReq))
	credentialScope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		credentialScope,
		hex.EncodeToString(crSum[:]),
	}, "\n")

	kDate := hmacSHA256Bytes([]byte("AWS4"+secretKey), dateStamp)
	kRegion := hmacSHA256Bytes(kDate, region)
	kService := hmacSHA256Bytes(kRegion, "s3")
	kSigning := hmacSHA256Bytes(kService, "aws4_request")
	sig := hex.EncodeToString(hmacSHA256Bytes(kSigning, stringToSign))

	auth := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		accessID, credentialScope, signedHeaders, sig)
	req.Header.Set("Authorization", auth)
}

func (s *Service) validateBackupS3Config(cfg BackupS3Config) (BackupS3Config, error) {
	cfg.Endpoint = strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	cfg.Region = strings.ToLower(strings.TrimSpace(cfg.Region))
	if cfg.Region == "" {
		cfg.Region = "auto"
	}
	cfg.Bucket = strings.TrimSpace(cfg.Bucket)
	cfg.Prefix = normalizeS3Prefix(cfg.Prefix)
	cfg.AccessID = strings.TrimSpace(cfg.AccessID)
	cfg.SecretKey = strings.TrimSpace(cfg.SecretKey)

	if !validHTTPURL(cfg.Endpoint) {
		return cfg, errors.New("请填写有效的 Cloudflare R2 / S3 Endpoint（以 https:// 开头）")
	}
	if !s3RegionPattern.MatchString(cfg.Region) {
		return cfg, errors.New("Region 格式无效（Cloudflare R2 请填 auto，AWS 请填如 us-east-1）")
	}
	if !s3BucketPattern.MatchString(cfg.Bucket) {
		return cfg, errors.New("Bucket 名称无效（须为 3–63 位小写字母、数字、点或短横线）")
	}
	if cfg.AccessID == "" || strings.ContainsAny(cfg.AccessID, " \t\r\n") {
		return cfg, errors.New("请填写有效的 Access Key ID")
	}
	if cfg.SecretKey == "" || cfg.SecretKey == maskedSecret || strings.ContainsAny(cfg.SecretKey, " \t\r\n") {
		return cfg, errors.New("请填写有效的 Secret Access Key")
	}
	return cfg, nil
}

func (s *Service) s3DoObject(ctx context.Context, method string, cfg BackupS3Config, objectKey string, body []byte, contentType string) error {
	rawURL, canonicalURI, err := buildS3ObjectTarget(cfg.Endpoint, cfg.Bucket, objectKey)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(body)
	payloadHash := hex.EncodeToString(sum[:])

	var reader io.Reader
	if len(body) > 0 {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, reader)
	if err != nil {
		return errors.New("无法创建 S3/R2 请求")
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if len(body) > 0 {
		req.ContentLength = int64(len(body))
	}
	signAWSV4(req, canonicalURI, payloadHash, cfg.AccessID, cfg.SecretKey, cfg.Region, time.Now())

	resp, err := s.offsiteBackupClient().Do(req)
	if err != nil {
		return errors.New("无法连接 R2 / S3 Endpoint，请检查地址与服务器网络")
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	switch resp.StatusCode {
	case http.StatusForbidden:
		return errors.New("R2 / S3 认证失败（HTTP 403），请核对 Access Key ID、Secret Access Key 及读写权限")
	case http.StatusNotFound:
		return fmt.Errorf("R2 / S3 Bucket「%s」不存在或 Endpoint 路径不正确（HTTP 404）", cfg.Bucket)
	default:
		snippet := strings.TrimSpace(string(respBody))
		if len(snippet) > 120 {
			snippet = snippet[:120]
		}
		return fmt.Errorf("R2 / S3 返回 HTTP %d（%s）", resp.StatusCode, firstNonEmpty(snippet, resp.Status))
	}
}

func (s *Service) resolveBackupS3Config(override *BackupS3Config) (BackupS3Config, error) {
	cfg := BackupS3Config{
		Endpoint:  s.setting("backup_s3_endpoint", ""),
		Region:    s.setting("backup_s3_region", "auto"),
		Bucket:    s.setting("backup_s3_bucket", ""),
		Prefix:    s.setting("backup_s3_prefix", ""),
		AccessID:  s.setting("backup_s3_access_id", ""),
		SecretKey: s.setting("backup_s3_secret_key", ""),
	}
	if override != nil {
		if strings.TrimSpace(override.Endpoint) != "" {
			cfg.Endpoint = override.Endpoint
		}
		if strings.TrimSpace(override.Region) != "" {
			cfg.Region = override.Region
		}
		if strings.TrimSpace(override.Bucket) != "" {
			cfg.Bucket = override.Bucket
		}
		if override.Prefix != "" {
			cfg.Prefix = override.Prefix
		}
		if strings.TrimSpace(override.AccessID) != "" {
			cfg.AccessID = override.AccessID
		}
		if strings.TrimSpace(override.SecretKey) != "" && strings.TrimSpace(override.SecretKey) != maskedSecret {
			cfg.SecretKey = override.SecretKey
		}
	}
	return s.validateBackupS3Config(cfg)
}

// TestBackupS3 verifies real write + delete permissions against the configured Cloudflare R2 / S3 bucket.
func (s *Service) TestBackupS3(ctx context.Context, override *BackupS3Config) (string, error) {
	cfg, err := s.resolveBackupS3Config(override)
	if err != nil {
		return "", err
	}
	probeName := ".wybo-connectivity-test-" + randomID()[:10] + ".txt"
	objectKey := probeName
	if cfg.Prefix != "" {
		objectKey = path.Join(cfg.Prefix, probeName)
	}
	probeBody := []byte("wybo offsite backup connectivity probe " + time.Now().UTC().Format(time.RFC3339))
	if err := s.s3DoObject(ctx, http.MethodPut, cfg, objectKey, probeBody, "text/plain; charset=utf-8"); err != nil {
		return "", err
	}
	// Best-effort cleanup of the tiny probe file; write already succeeded.
	if delErr := s.s3DoObject(ctx, http.MethodDelete, cfg, objectKey, nil, ""); delErr != nil {
		return fmt.Sprintf("R2 / S3 写入测试通过（Bucket：%s，但清理测试文件失败，建议授予 DeleteObject 权限）", cfg.Bucket), nil
	}
	return fmt.Sprintf("Cloudflare R2 / S3 连接测试通过：已完成签名写入与清理校验（Bucket：%s）", cfg.Bucket), nil
}

// ============ Pure-Go Private Telegram Encrypted Backup Delivery ============

func (s *Service) resolveBackupTelegramConfig(override *BackupTelegramConfig) (BackupTelegramConfig, error) {
	cfg := BackupTelegramConfig{
		BotToken: s.setting("backup_tg_bot_token", ""),
		ChatID:   s.setting("backup_tg_chat_id", ""),
	}
	if override != nil {
		if strings.TrimSpace(override.BotToken) != "" && strings.TrimSpace(override.BotToken) != maskedSecret {
			cfg.BotToken = override.BotToken
		}
		if strings.TrimSpace(override.ChatID) != "" {
			cfg.ChatID = override.ChatID
		}
	}
	cfg.BotToken = strings.TrimSpace(cfg.BotToken)
	cfg.ChatID = strings.TrimSpace(cfg.ChatID)
	if cfg.BotToken == "" || cfg.BotToken == maskedSecret {
		// Allow falling back to the already-configured bot token if not separately entered.
		cfg.BotToken = strings.TrimSpace(s.setting("tg_channel_bot_token", ""))
	}
	if cfg.BotToken == "" {
		return cfg, errors.New("请填写 Telegram Bot Token（或先配置上新频道 Bot Token）")
	}
	if cfg.ChatID == "" || strings.ContainsAny(cfg.ChatID, " \t\r\n") {
		return cfg, errors.New("请填写私密备份频道或个人私聊 Chat ID（如 -100 开头的私有频道 ID）")
	}
	publicChat := strings.TrimSpace(s.setting("tg_channel_chat_id", ""))
	if publicChat != "" && strings.EqualFold(cfg.ChatID, publicChat) {
		return cfg, errors.New("安全拦截：备份 Chat ID 不能与公开客户通知频道相同，请改用仅自己可见的私有频道或私聊 ID")
	}
	return cfg, nil
}

// TestBackupTelegram sends a harmless connectivity check to the configured private Telegram backup chat.
func (s *Service) TestBackupTelegram(ctx context.Context, override *BackupTelegramConfig) (string, error) {
	cfg, err := s.resolveBackupTelegramConfig(override)
	if err != nil {
		return "", err
	}
	shop := s.shopName()
	text := fmt.Sprintf("🛡️ <b>%s · 异地加密备份连通测试</b>\n\n私密存档频道已连通！后续触发手动或定时备份时，系统将自动使用 AES-256-PBKDF2 加密数据库并推送至此（未设加密口令时绝不外发）。", html.EscapeString(shop))
	payload, _ := json.Marshal(map[string]interface{}{
		"chat_id":                  cfg.ChatID,
		"text":                     text,
		"parse_mode":               "HTML",
		"disable_web_page_preview": true,
	})
	client, base := s.telegramClient()
	endpoint := fmt.Sprintf("%s/bot%s/sendMessage", base, url.PathEscape(cfg.BotToken))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", errors.New("无法创建 Telegram 请求")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", errors.New("无法连接 Telegram API，请检查服务器能否访问 api.telegram.org")
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	var tgResp struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	_ = json.Unmarshal(body, &tgResp)
	if resp.StatusCode >= 300 || !tgResp.OK {
		desc := strings.TrimSpace(tgResp.Description)
		if desc == "" {
			desc = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return "", fmt.Errorf("Telegram 备份频道测试失败：%s", desc)
	}
	return fmt.Sprintf("私密 Telegram 备份频道连接测试通过（已发送测试消息至 %s）", cfg.ChatID), nil
}

func (s *Service) uploadBackupToTelegram(ctx context.Context, cfg BackupTelegramConfig, filename string, data []byte, caption string) error {
	if len(data) > backupTelegramMaxBytes {
		return fmt.Errorf("加密归档大小 %.2f MB 超过 Telegram 48MB 上限，请改用 R2/S3", float64(len(data))/1048576)
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("chat_id", cfg.ChatID)
	_ = mw.WriteField("caption", caption)
	part, err := mw.CreateFormFile("document", filename)
	if err != nil {
		return err
	}
	if _, err := part.Write(data); err != nil {
		return err
	}
	if err := mw.Close(); err != nil {
		return err
	}
	client, base := s.telegramClient()
	endpoint := fmt.Sprintf("%s/bot%s/sendDocument", base, url.PathEscape(cfg.BotToken))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
	if err != nil {
		return errors.New("无法创建 Telegram 上传请求")
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("连接 Telegram API 失败或超时")
	}
	defer resp.Body.Close()
	respRaw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	var tgResp struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	_ = json.Unmarshal(respRaw, &tgResp)
	if resp.StatusCode >= 300 || !tgResp.OK {
		desc := strings.TrimSpace(tgResp.Description)
		if desc == "" {
			desc = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return fmt.Errorf("Telegram 上传失败：%s", desc)
	}
	return nil
}

// ============ Unified Off-Site Encrypted Sync Hook ============

func (s *Service) syncBackupOffsite(ctx context.Context, baseFilename string, raw []byte) (status, detail string) {
	s3Enabled := s.setting("backup_s3_enabled", "false") == "true"
	tgEnabled := s.setting("backup_tg_enabled", "false") == "true"
	if !s3Enabled && !tgEnabled {
		return "", ""
	}
	passphrase := strings.TrimSpace(s.setting("backup_passphrase", ""))
	if passphrase == "" {
		return "failed", "未设置加密口令，已跳过异地上传（禁止明文外发）"
	}

	gz, err := gzipCompress(raw)
	if err != nil {
		return "failed", "备份压缩失败：" + err.Error()
	}
	encBytes, err := encryptBackupOpenSSL(gz, passphrase)
	if err != nil {
		return "failed", "AES-256 加密失败：" + err.Error()
	}
	// Self-verify round-trip decryption before transmitting off-site.
	decrypted, err := decryptBackupOpenSSL(encBytes, passphrase)
	if err != nil || !bytes.Equal(decrypted, gz) {
		return "failed", "加密归档完整性自检失败，已取消异地上传"
	}

	encFilename := baseFilename + ".gz.enc"
	var okNotes []string
	var errNotes []string

	if s3Enabled {
		cfg, err := s.resolveBackupS3Config(nil)
		if err != nil {
			errNotes = append(errNotes, "R2/S3: "+err.Error())
		} else {
			key := encFilename
			if cfg.Prefix != "" {
				key = path.Join(cfg.Prefix, encFilename)
			}
			if err := s.s3DoObject(ctx, http.MethodPut, cfg, key, encBytes, "application/octet-stream"); err != nil {
				errNotes = append(errNotes, "R2/S3: "+err.Error())
			} else {
				okNotes = append(okNotes, "R2/S3 已上传")
			}
		}
	}

	if tgEnabled {
		cfg, err := s.resolveBackupTelegramConfig(nil)
		if err != nil {
			errNotes = append(errNotes, "Telegram: "+err.Error())
		} else {
			caption := fmt.Sprintf("🛡️ %s 加密数据库备份 · %s (%.2f MB · AES-256-PBKDF2)",
				s.shopName(), encFilename, float64(len(encBytes))/1048576)
			if err := s.uploadBackupToTelegram(ctx, cfg, encFilename, encBytes, caption); err != nil {
				errNotes = append(errNotes, "Telegram: "+err.Error())
			} else {
				okNotes = append(okNotes, "Telegram 已推送")
			}
		}
	}

	parts := append(okNotes, errNotes...)
	detail = strings.Join(parts, "；")
	if runes := []rune(detail); len(runes) > 240 {
		detail = string(runes[:240]) + "…"
	}
	switch {
	case len(errNotes) == 0 && len(okNotes) > 0:
		return "synced", detail
	case len(okNotes) > 0 && len(errNotes) > 0:
		return "partial", detail
	default:
		return "failed", detail
	}
}
