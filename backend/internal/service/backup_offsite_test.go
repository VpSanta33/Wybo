package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync"
	"testing"
)

func TestOpenSSLCompatibleBackupEncryptionRoundTrip(t *testing.T) {
	original := []byte("PostgreSQL/SQLite backup sample payload with sensitive cards CDK-1234-5678")
	passphrase := "Strong!Passphrase#2026_Wybo"

	gz, err := gzipCompress(original)
	if err != nil {
		t.Fatalf("gzip compress: %v", err)
	}
	enc, err := encryptBackupOpenSSL(gz, passphrase)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if !bytes.HasPrefix(enc, []byte("Salted__")) {
		t.Fatalf("expected OpenSSL Salted__ header")
	}
	if bytes.Contains(enc, []byte("CDK-1234-5678")) {
		t.Fatalf("ciphertext leaked plaintext")
	}

	// Wrong passphrase must fail
	if _, err := decryptBackupOpenSSL(enc, "wrong-passphrase-123"); err == nil {
		t.Fatalf("expected error on wrong passphrase")
	}

	// Pure-Go decrypt round-trip
	decGz, err := decryptBackupOpenSSL(enc, passphrase)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	decOrig, err := gzipDecompress(decGz)
	if err != nil || !bytes.Equal(decOrig, original) {
		t.Fatalf("round-trip mismatch: got=%q err=%v", decOrig, err)
	}

	// Cross-verify against system OpenSSL CLI if present
	if opensslPath, err := exec.LookPath("openssl"); err == nil {
		cmd := exec.Command(opensslPath, "enc", "-d", "-aes-256-cbc", "-pbkdf2", "-iter", "200000", "-pass", "env:TEST_BACKUP_PASS")
		cmd.Env = append(cmd.Env, "TEST_BACKUP_PASS="+passphrase)
		cmd.Stdin = bytes.NewReader(enc)
		out, err := cmd.Output()
		if err == nil {
			cliPlain, gunzipErr := gzipDecompress(out)
			if gunzipErr != nil || !bytes.Equal(cliPlain, original) {
				t.Fatalf("openssl CLI decrypt mismatch: got=%q err=%v", cliPlain, gunzipErr)
			}
		}
	}
}

func TestParsePostgresDSN(t *testing.T) {
	p1, err := parsePostgresDSN("host=127.0.0.1 port=5432 user=wybo password='my secret' dbname=wybo sslmode=disable TimeZone=Asia/Shanghai")
	if err != nil {
		t.Fatalf("parse kv dsn: %v", err)
	}
	if p1.Host != "127.0.0.1" || p1.Port != "5432" || p1.User != "wybo" || p1.Password != "my secret" || p1.DBName != "wybo" || p1.SSLMode != "disable" {
		t.Fatalf("unexpected kv params: %+v", p1)
	}

	p2, err := parsePostgresDSN("postgres://wybo:p%40ssword@127.0.0.1:5433/wybo_prod?sslmode=require")
	if err != nil {
		t.Fatalf("parse url dsn: %v", err)
	}
	if p2.Host != "127.0.0.1" || p2.Port != "5433" || p2.User != "wybo" || p2.Password != "p@ssword" || p2.DBName != "wybo_prod" || p2.SSLMode != "require" {
		t.Fatalf("unexpected url params: %+v", p2)
	}
}

func TestOffsiteBackupSettingsGuardAndTestConnections(t *testing.T) {
	var (
		mu          sync.Mutex
		s3Methods   []string
		s3Paths     []string
		s3Auths     []string
		tgPayloads  []map[string]interface{}
	)

	s3Server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		s3Methods = append(s3Methods, r.Method)
		s3Paths = append(s3Paths, r.URL.Path)
		s3Auths = append(s3Auths, r.Header.Get("Authorization"))
		mu.Unlock()
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=R2ACCESS123/") ||
			r.Header.Get("x-amz-content-sha256") == "" ||
			r.Header.Get("x-amz-date") == "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer s3Server.Close()

	tgServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var payload map[string]interface{}
		_ = json.Unmarshal(raw, &payload)
		mu.Lock()
		tgPayloads = append(tgPayloads, payload)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer tgServer.Close()

	svc, _, _ := operationsFixture(t)
	svc.backupHTTP = s3Server.Client()
	svc.tgAPIBase = tgServer.URL
	svc.tgHTTP = tgServer.Client()

	// Set public customer channel first
	if err := svc.UpdateSettings(map[string]string{
		"tg_channel_chat_id": "@public_shop_news",
	}); err != nil {
		t.Fatalf("set public tg channel: %v", err)
	}

	// 1. Refuse enabling S3 without passphrase
	if err := svc.UpdateSettings(map[string]string{
		"backup_s3_enabled":    "true",
		"backup_s3_endpoint":   s3Server.URL,
		"backup_s3_region":     "auto",
		"backup_s3_bucket":     "wybo-backups",
		"backup_s3_access_id":  "R2ACCESS123",
		"backup_s3_secret_key": "R2SECRET456",
	}); err == nil || !strings.Contains(err.Error(), "加密口令") {
		t.Fatalf("expected error requiring backup passphrase, got: %v", err)
	}

	// 2. Refuse setting backup_tg_chat_id equal to public customer channel
	if err := svc.UpdateSettings(map[string]string{
		"backup_passphrase":   "SuperStrongPass#2026",
		"backup_tg_enabled":   "true",
		"backup_tg_bot_token": "123456:BACKUP_BOT_TOKEN",
		"backup_tg_chat_id":   "@public_shop_news",
	}); err == nil || !strings.Contains(err.Error(), "公开客户通知频道") {
		t.Fatalf("expected safety block when backup_tg_chat_id matches public channel, got: %v", err)
	}

	// 3. Save valid settings & confirm secrets are masked
	if err := svc.UpdateSettings(map[string]string{
		"backup_passphrase":    "SuperStrongPass#2026",
		"backup_s3_enabled":    "true",
		"backup_s3_endpoint":   s3Server.URL,
		"backup_s3_region":     "auto",
		"backup_s3_bucket":     "wybo-backups",
		"backup_s3_prefix":     "/prod/shop/",
		"backup_s3_access_id":  "R2ACCESS123",
		"backup_s3_secret_key": "R2SECRET456",
		"backup_tg_enabled":    "true",
		"backup_tg_bot_token":  "123456:BACKUP_BOT_TOKEN",
		"backup_tg_chat_id":    "-100999888777",
	}); err != nil {
		t.Fatalf("save valid offsite backup settings: %v", err)
	}

	got, err := svc.GetSettings()
	if err != nil {
		t.Fatalf("get settings: %v", err)
	}
	for _, secretKey := range []string{"backup_passphrase", "backup_s3_secret_key", "backup_tg_bot_token"} {
		if got[secretKey] != maskedSecret {
			t.Fatalf("expected %s to be masked, got %q", secretKey, got[secretKey])
		}
	}
	if got["backup_s3_prefix"] != "prod/shop" {
		t.Fatalf("expected normalized prefix 'prod/shop', got %q", got["backup_s3_prefix"])
	}

	// 4. Test R2/S3 connection (PUT + DELETE probe)
	msg, err := svc.TestBackupS3(context.Background(), nil)
	if err != nil || !strings.Contains(msg, "连接测试通过") {
		t.Fatalf("TestBackupS3 failed: msg=%q err=%v", msg, err)
	}
	mu.Lock()
	if len(s3Methods) != 2 || s3Methods[0] != http.MethodPut || s3Methods[1] != http.MethodDelete {
		t.Fatalf("expected PUT then DELETE probe, got %v", s3Methods)
	}
	if !strings.HasPrefix(s3Paths[0], "/wybo-backups/prod/shop/.wybo-connectivity-test-") {
		t.Fatalf("unexpected probe path: %s", s3Paths[0])
	}
	mu.Unlock()

	// 5. Test Telegram connection
	tgMsg, err := svc.TestBackupTelegram(context.Background(), nil)
	if err != nil || !strings.Contains(tgMsg, "连接测试通过") {
		t.Fatalf("TestBackupTelegram failed: msg=%q err=%v", tgMsg, err)
	}
	mu.Lock()
	if len(tgPayloads) != 1 || tgPayloads[0]["chat_id"] != "-100999888777" {
		t.Fatalf("unexpected tg test payloads: %+v", tgPayloads)
	}
	mu.Unlock()
}

func TestCreateBackupAutoEncryptsAndUploadsToR2AndTelegram(t *testing.T) {
	var (
		mu             sync.Mutex
		s3UploadedBody []byte
		s3UploadedPath string
		tgUploadedBody []byte
		tgUploadedName string
		tgUploadedChat string
	)

	s3Server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		s3UploadedBody = body
		s3UploadedPath = r.URL.Path
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer s3Server.Close()

	tgServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mr := multipart.NewReader(r.Body, params["boundary"])
		for {
			p, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			data, _ := io.ReadAll(p)
			mu.Lock()
			switch p.FormName() {
			case "chat_id":
				tgUploadedChat = string(data)
			case "document":
				tgUploadedBody = data
				tgUploadedName = p.FileName()
			}
			mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer tgServer.Close()

	svc, _, _ := operationsFixture(t)
	svc.backupHTTP = s3Server.Client()
	svc.tgAPIBase = tgServer.URL
	svc.tgHTTP = tgServer.Client()

	passphrase := "BackupEncrypt!2026Secret"
	if err := svc.UpdateSettings(map[string]string{
		"backup_passphrase":    passphrase,
		"backup_s3_enabled":    "true",
		"backup_s3_endpoint":   s3Server.URL,
		"backup_s3_region":     "auto",
		"backup_s3_bucket":     "popo-dr",
		"backup_s3_prefix":     "daily",
		"backup_s3_access_id":  "ACCESS_KEY",
		"backup_s3_secret_key": "SECRET_KEY",
		"backup_tg_enabled":    "true",
		"backup_tg_bot_token":  "999:TG_BACKUP_BOT",
		"backup_tg_chat_id":    "-100777666555",
	}); err != nil {
		t.Fatalf("update settings: %v", err)
	}

	b, err := svc.CreateBackup("manual")
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}
	if b.OffsiteStatus != "synced" {
		t.Fatalf("expected offsite_status=synced, got %q detail=%q", b.OffsiteStatus, b.OffsiteDetail)
	}
	if !strings.Contains(b.OffsiteDetail, "R2/S3 已上传") || !strings.Contains(b.OffsiteDetail, "Telegram 已推送") {
		t.Fatalf("unexpected offsite_detail: %q", b.OffsiteDetail)
	}

	mu.Lock()
	defer mu.Unlock()
	if !strings.HasPrefix(s3UploadedPath, "/popo-dr/daily/wybo-") || !strings.HasSuffix(s3UploadedPath, ".db.gz.enc") {
		t.Fatalf("unexpected S3 path: %s", s3UploadedPath)
	}
	if tgUploadedChat != "-100777666555" || !strings.HasSuffix(tgUploadedName, ".db.gz.enc") {
		t.Fatalf("unexpected TG upload: chat=%q name=%q", tgUploadedChat, tgUploadedName)
	}
	// Verify neither upload contains plaintext SQLite header, and both decrypt back to valid SQLite DB!
	for name, blob := range map[string][]byte{"S3": s3UploadedBody, "Telegram": tgUploadedBody} {
		if !bytes.HasPrefix(blob, []byte("Salted__")) || bytes.Contains(blob, []byte("SQLite format 3")) {
			t.Fatalf("%s backup payload is not properly encrypted", name)
		}
		gz, err := decryptBackupOpenSSL(blob, passphrase)
		if err != nil {
			t.Fatalf("%s decrypt failed: %v", name, err)
		}
		plain, err := gzipDecompress(gz)
		if err != nil || !bytes.HasPrefix(plain, []byte("SQLite format 3")) {
			t.Fatalf("%s gunzipped payload is not valid SQLite DB: err=%v", name, err)
		}
	}
}
