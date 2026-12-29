package handler

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/wybo/backend/internal/config"
	"github.com/wybo/backend/internal/model"
	"github.com/wybo/backend/internal/service"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func testTOTPCode(t *testing.T, secret string, now time.Time) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(secret))
	if err != nil {
		t.Fatalf("decode totp secret: %v", err)
	}
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(now.Unix()/30))
	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 15
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1000000)
}

func TestLoginOnDemand2FA(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "login_2fa.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := model.AutoMigrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	cfg := &config.Config{
		JWT:    config.JWTConfig{Secret: "login-2fa-test-secret-key-123456", ExpireHours: 2},
		Server: config.ServerConfig{PublicHost: "shop.example.test", StationRoot: "example.test"},
	}
	svc := service.New(db, cfg, zap.NewNop())
	h := New(svc, cfg, zap.NewNop())

	if err := svc.EnsureDefaultAdmin("admin", "super-secret-pass-123"); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}
	var admin model.Admin
	if err := db.Where("username = ?", "admin").First(&admin).Error; err != nil {
		t.Fatalf("find admin: %v", err)
	}

	r := gin.New()
	r.Use(h.StorefrontScope)
	r.POST("/api/v1/admin/login", h.AdminLogin)
	r.POST("/api/v1/station/login", h.StationLogin)

	postJSON := func(host, path string, payload map[string]string) (int, map[string]interface{}) {
		t.Helper()
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
		req.Host = host
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var out struct {
			Code int                    `json:"code"`
			Data map[string]interface{} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("unmarshal %s: %v (body=%s)", path, err, rec.Body.String())
		}
		return out.Code, out.Data
	}

	// 1. Admin without 2FA logs in directly on first click without triggering 2FA
	code, data := postJSON("shop.example.test", "/api/v1/admin/login", map[string]string{
		"username": "admin",
		"password": "super-secret-pass-123",
	})
	if code != 0 || data["token"] == "" || data["token"] == nil {
		t.Fatalf("expected direct admin login without 2FA, got code=%d data=%v", code, data)
	}
	if req2fa, _ := data["requires_2fa"].(bool); req2fa {
		t.Fatalf("expected requires_2fa=false when 2FA is disabled")
	}

	// Enable 2FA for admin
	setup, err := svc.SetupTOTP(admin.ID, "super-secret-pass-123", "")
	if err != nil {
		t.Fatalf("setup admin totp: %v", err)
	}
	adminSecret := setup["secret"]
	if err := svc.EnableTOTP(admin.ID, testTOTPCode(t, adminSecret, time.Now())); err != nil {
		t.Fatalf("enable admin totp: %v", err)
	}

	// 2. Admin with 2FA + wrong password must NOT reveal requires_2fa
	code, data = postJSON("shop.example.test", "/api/v1/admin/login", map[string]string{
		"username": "admin",
		"password": "wrong-password",
	})
	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong admin password, got %d data=%v", code, data)
	}
	if req2fa, _ := data["requires_2fa"].(bool); req2fa {
		t.Fatalf("must not disclose requires_2fa before verifying password")
	}

	// 3. Admin with 2FA + right password + empty code -> triggers on-demand 2FA without issuing token
	code, data = postJSON("shop.example.test", "/api/v1/admin/login", map[string]string{
		"username": "admin",
		"password": "super-secret-pass-123",
		"code":     "",
	})
	if code != 0 || data["requires_2fa"] != true {
		t.Fatalf("expected requires_2fa=true on step 1, got code=%d data=%v", code, data)
	}
	if _, hasToken := data["token"]; hasToken {
		t.Fatalf("must not issue token before TOTP verification: %v", data)
	}

	// 4. Admin with 2FA + right password + invalid 6-digit code -> rejected
	code, _ = postJSON("shop.example.test", "/api/v1/admin/login", map[string]string{
		"username": "admin",
		"password": "super-secret-pass-123",
		"code":     "000000",
	})
	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on invalid admin totp, got %d", code)
	}

	// 5. Admin with 2FA + right password + valid 6-digit code -> issues token
	code, data = postJSON("shop.example.test", "/api/v1/admin/login", map[string]string{
		"username": "admin",
		"password": "super-secret-pass-123",
		"code":     testTOTPCode(t, adminSecret, time.Now()),
	})
	if code != 0 || data["token"] == "" || data["token"] == nil {
		t.Fatalf("expected admin token with valid totp, got code=%d data=%v", code, data)
	}

	// --- Station Login On-Demand 2FA ---
	if err := svc.UpdateSettings(map[string]string{"site_url": "https://shop.example.test"}); err != nil {
		t.Fatalf("update settings: %v", err)
	}
	st := model.Station{Slug: "alice", SiteName: "Alice Shop", SiteBrand: "Alice", Email: "alice@example.test", Status: "active"}
	created, err := svc.CreateStation(&st, 0, 0)
	if err != nil {
		t.Fatalf("create station: %v", err)
	}
	u, err := url.Parse(created["activation_url"].(string))
	if err != nil {
		t.Fatalf("parse activation url: %v", err)
	}
	frag, err := url.ParseQuery(u.Fragment)
	if err != nil {
		t.Fatalf("parse activation fragment: %v", err)
	}
	scoped, err := svc.ResolveStorefront("alice.example.test")
	if err != nil {
		t.Fatalf("resolve station storefront: %v", err)
	}
	if err := scoped.ActivateStation(frag.Get("token"), "station-secret-pass-123"); err != nil {
		t.Fatalf("activate station: %v", err)
	}

	// 6. Station without 2FA logs in directly on first click
	code, data = postJSON("alice.example.test", "/api/v1/station/login", map[string]string{
		"password": "station-secret-pass-123",
	})
	if code != 0 || data["token"] == "" || data["token"] == nil {
		t.Fatalf("expected direct station login without 2FA, got code=%d data=%v", code, data)
	}

	// Enable 2FA for station
	stSetup, err := scoped.StationSetupTOTP("station-secret-pass-123", "")
	if err != nil {
		t.Fatalf("setup station totp: %v", err)
	}
	stSecret := stSetup["secret"]
	if err := scoped.StationEnableTOTP(testTOTPCode(t, stSecret, time.Now())); err != nil {
		t.Fatalf("enable station totp: %v", err)
	}

	// 7. Station with 2FA + wrong password must NOT reveal requires_2fa
	code, data = postJSON("alice.example.test", "/api/v1/station/login", map[string]string{
		"password": "wrong-station-password",
	})
	if code == 0 {
		t.Fatalf("expected error on wrong station password, got code=0 data=%v", data)
	}
	if req2fa, _ := data["requires_2fa"].(bool); req2fa {
		t.Fatalf("must not disclose station requires_2fa before verifying password")
	}

	// 8. Station with 2FA + right password + empty code -> triggers on-demand 2FA
	code, data = postJSON("alice.example.test", "/api/v1/station/login", map[string]string{
		"password": "station-secret-pass-123",
		"code":     "",
	})
	if code != 0 || data["requires_2fa"] != true {
		t.Fatalf("expected station requires_2fa=true on step 1, got code=%d data=%v", code, data)
	}
	if _, hasToken := data["token"]; hasToken {
		t.Fatalf("must not issue station token before TOTP verification: %v", data)
	}

	// 9. Station with 2FA + right password + valid 6-digit code -> issues token
	code, data = postJSON("alice.example.test", "/api/v1/station/login", map[string]string{
		"password": "station-secret-pass-123",
		"code":     testTOTPCode(t, stSecret, time.Now()),
	})
	if code != 0 || data["token"] == "" || data["token"] == nil {
		t.Fatalf("expected station token with valid totp, got code=%d data=%v", code, data)
	}
}
