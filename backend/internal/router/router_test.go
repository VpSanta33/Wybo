package router

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/wybo/backend/internal/config"
	"github.com/wybo/backend/internal/model"
	"github.com/wybo/backend/internal/service"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func openRouterTestDB(t *testing.T, name string) *gorm.DB {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), name) + "?_pragma=synchronous(OFF)&_pragma=journal_mode(MEMORY)&_pragma=temp_store(MEMORY)"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	_ = db.Exec("PRAGMA synchronous = OFF; PRAGMA journal_mode = MEMORY; PRAGMA temp_store = MEMORY;").Error
	return db
}

func TestAdminEntryAndPublicPrivacy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := openRouterTestDB(t, "api.db")
	if err := model.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{}
	cfg.JWT.Secret = "test-only-secret"
	cfg.JWT.ExpireHours = 1
	cfg.Upload.Dir = t.TempDir()
	svc := service.New(db, cfg, zap.NewNop())
	if err := svc.EnsureDefaultAdmin("testadmin", "long-test-password"); err != nil {
		t.Fatal(err)
	}
	cost := int64(10500)
	p := model.Product{Name: "Plus", CategoryID: 1, PriceCents: 11500, CostCents: &cost, Enabled: true, RedeemURL: "https://redeem.example.test/activate", RedeemGuide: "order-specific-redemption-instructions"}
	db.Create(&p)
	svc.UpdateSettings(map[string]string{"resend_api_key": "re_private_api_test"})
	db.Create(&model.Setting{Key: "admin_path", Value: "/secret-console"})
	order := model.Order{OrderNo: "ORDER1", Contact: "private-contact", Status: model.OrderCompleted, TotalCents: 11500, CostCents: &cost}
	db.Create(&order)
	db.Create(&model.OrderItem{OrderID: order.ID, ProductID: p.ID, ProductName: p.Name, Quantity: 1, UnitPriceCents: 11500, UnitCostCents: &cost})
	db.Create(&model.Card{ProductID: p.ID, Code: "private-card-value", Status: model.CardSold, OrderID: &order.ID})
	r := New(db, cfg, zap.NewNop())
	call := func(method, path, body, entry, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		if entry != "" {
			req.Header.Set("X-Admin-Path", entry)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	for _, path := range []string{"/api/v1/site", "/api/v1/products", "/api/v1/products/1"} {
		w := call("GET", path, "", "", "")
		if strings.Contains(w.Body.String(), "cost_cents") || strings.Contains(w.Body.String(), "re_private_api_test") || strings.Contains(w.Body.String(), "secret-console") {
			t.Fatal("private data leaked:", path)
		}
	}
	for _, path := range []string{"/api/v1/orders/ORDER1", "/api/v1/orders/ORDER1?contact=wrong"} {
		w := call("GET", path, "", "", "")
		if strings.Contains(w.Body.String(), "private-card-value") || strings.Contains(w.Body.String(), "order-specific-redemption-instructions") {
			t.Fatal("card leaked without contact")
		}
	}
	w := call("GET", "/api/v1/orders/ORDER1?contact=private-contact", "", "", "")
	if !strings.Contains(w.Body.String(), "private-card-value") || strings.Contains(w.Body.String(), "cost_cents") {
		t.Fatal("owner lookup incorrect")
	}
	if !strings.Contains(w.Body.String(), "https://redeem.example.test/activate") || !strings.Contains(w.Body.String(), "order-specific-redemption-instructions") {
		t.Fatal("completed order missing redemption destination")
	}
	db.Model(&order).Update("status", model.OrderPending)
	w = call("GET", "/api/v1/orders/ORDER1?contact=private-contact", "", "", "")
	if strings.Contains(w.Body.String(), `"redemptions"`) || strings.Contains(w.Body.String(), "private-card-value") {
		t.Fatal("unpaid order disclosed delivery material")
	}
	db.Model(&order).Update("status", model.OrderCompleted)
	if call("POST", "/api/v1/admin/entry", `{"path":"/admin"}`, "", "").Code != 404 {
		t.Fatal("old entry accepted")
	}
	if call("POST", "/api/v1/admin/entry", `{"path":"/secret-console"}`, "", "").Code != 200 {
		t.Fatal("new entry rejected")
	}
	if call("POST", "/api/v1/admin/login", `{"username":"testadmin","password":"long-test-password"}`, "/admin", "").Code != 404 {
		t.Fatal("old path login accepted")
	}
	login := call("POST", "/api/v1/admin/login", `{"username":"testadmin","password":"long-test-password"}`, "/secret-console", "")
	var body struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &body); err != nil || body.Data.Token == "" {
		t.Fatal("login failed")
	}
	token := body.Data.Token
	cleanupPath := "/api/v1/admin/orders/cleanup"
	if call("GET", cleanupPath, "", "/secret-console", "").Code != 401 {
		t.Fatal("order cleanup preview missing authentication")
	}
	w = call("GET", cleanupPath, "", "/secret-console", token)
	if !strings.Contains(w.Body.String(), `"count":0`) {
		t.Fatal("order cleanup preview did not protect paid orders", w.Body.String())
	}
	if call("POST", cleanupPath, `{}`, "/secret-console", token).Code != 428 {
		t.Fatal("order cleanup bypassed step-up verification")
	}
	cleanupProof, err := svc.ConfirmAction(1, "long-test-password", "", cleanupPath)
	if err != nil {
		t.Fatal(err)
	}
	cleanupCall := func(payload string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", cleanupPath, strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-Admin-Path", "/secret-console")
		req.Header.Set("X-Admin-Confirm", cleanupProof)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	for _, payload := range []string{`{}`, `{"confirm":true}`, `{"confirm":true,"before":"invalid"}`} {
		if !strings.Contains(cleanupCall(payload).Body.String(), `"code":400`) {
			t.Fatal("unconfirmed or invalid cleanup accepted", payload)
		}
	}
	w = cleanupCall(`{"confirm":true,"before":"2020-01-01T00:00:00Z"}`)
	if !strings.Contains(w.Body.String(), `"cleaned":0`) {
		t.Fatal("confirmed cleanup failed", w.Body.String())
	}
	activityPath := "/api/v1/admin/tickets/activity"
	if call("GET", activityPath, "", "/secret-console", "").Code != 401 {
		t.Fatal("ticket activity missing authentication")
	}
	w = call("GET", activityPath, "", "/secret-console", token)
	if !strings.Contains(w.Body.String(), `"cursor":0`) || !strings.Contains(w.Body.String(), `"count":0`) {
		t.Fatal("ticket activity route did not return a baseline", w.Body.String())
	}
	for _, cursor := range []string{"-1", "invalid", "4294967296"} {
		if !strings.Contains(call("GET", activityPath+"?after="+cursor, "", "/secret-console", token).Body.String(), `"code":400`) {
			t.Fatal("invalid ticket activity cursor accepted", cursor)
		}
	}
	batchDeletePath := "/api/v1/admin/cards/batch-delete"
	if call("POST", batchDeletePath, `{"ids":[1]}`, "/secret-console", "").Code != 401 {
		t.Fatal("batch card deletion missing authentication")
	}
	for _, payload := range []string{`{}`, `{"ids":[]}`, `{"ids":[0]}`, `{"ids":[-1]}`, `{"ids":["invalid"]}`, `{"ids":[1]}`} {
		if !strings.Contains(call("POST", batchDeletePath, payload, "/secret-console", token).Body.String(), `"code":400`) {
			t.Fatal("invalid or sold card deletion accepted", payload)
		}
	}
	available := model.Card{ProductID: p.ID, Code: "delete-only-test-card", Status: model.CardAvailable}
	if err := db.Create(&available).Error; err != nil {
		t.Fatal(err)
	}
	w = call("POST", batchDeletePath, fmt.Sprintf(`{"ids":[%d]}`, available.ID), "/secret-console", token)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"deleted":1`) {
		t.Fatal("batch card deletion failed", w.Body.String())
	}
	w = call("GET", "/api/v1/admin/dashboard", "", "/secret-console", token)
	if !strings.Contains(w.Body.String(), `"code":0`) {
		t.Fatal("authenticated dashboard rejected")
	}
	if call("POST", "/api/v1/admin/settings/image", "", "/secret-console", "").Code != 401 {
		t.Fatal("site image upload missing authentication")
	}
	// Direct API calls must pass Turnstile before reserving any stock or creating an order.
	if err := svc.UpdateSettings(map[string]string{"turnstile_enabled": "true", "turnstile_site_key": "public-test-key", "turnstile_secret_key": "private-cf-test-secret", "site_url": "https://shop.example.test"}); err != nil {
		t.Fatal(err)
	}
	var before int64
	db.Model(&model.Order{}).Count(&before)
	w = call("POST", "/api/v1/orders", fmt.Sprintf(`{"product_id":%d,"contact":"buyer@example.test"}`, p.ID), "", "")
	var after int64
	db.Model(&model.Order{}).Count(&after)
	if !strings.Contains(w.Body.String(), `"code":403`) || before != after {
		t.Fatal("unverified API order accepted")
	}
	w = call("GET", "/api/v1/site", "", "", "")
	if strings.Contains(w.Body.String(), "private-cf-test-secret") || !strings.Contains(w.Body.String(), "public-test-key") {
		t.Fatal("Turnstile public configuration privacy")
	}
	if err := svc.UpdateSettings(map[string]string{"turnstile_enabled": "false"}); err != nil {
		t.Fatal(err)
	}
	if call("POST", "/api/v1/admin/gateways/epay/logo", "", "/secret-console", "").Code != 401 {
		t.Fatal("logo upload missing authentication")
	}
	if !strings.Contains(call("POST", "/api/v1/admin/gateways/epay/logo", "", "/secret-console", token).Body.String(), `"code":400`) {
		t.Fatal("owner logo upload should reach file validation")
	}

	for _, endpoint := range []string{"/reports?month=2026-11", "/payment-operations", "/batches", "/stock-alerts", "/settlements", "/tickets", "/audit-logs", "/backups"} {
		w = call("GET", "/api/v1/admin"+endpoint, "", "/secret-console", token)
		if !strings.Contains(w.Body.String(), `"code":0`) {
			t.Fatal(endpoint, w.Body.String())
		}
		if call("GET", "/api/v1/admin"+endpoint, "", "/secret-console", "").Code != 401 {
			t.Fatal("unprotected operations", endpoint)
		}
	}
	call("PUT", "/api/v1/admin/agents/999/password", `{"password":"private-password-that-must-never-be-logged"}`, "/secret-console", token)
	w = call("GET", "/api/v1/admin/audit-logs", "", "/secret-console", token)
	if strings.Contains(w.Body.String(), "private-password") || !strings.Contains(w.Body.String(), `"result":428`) {
		t.Fatal("audit redaction or result failed", w.Body.String())
	}
	if svc.ValidateAdminPath("/agent") == nil {
		t.Fatal("agent portal conflicts with custom admin path")
	}

	// Read APIs redact card material even for the owner; reveal is an explicit scoped action.
	w = call("GET", "/api/v1/admin/cards", "", "/secret-console", token)
	if strings.Contains(w.Body.String(), "private-card-value") {
		t.Fatal("card list disclosed secret")
	}
	var card model.Card
	db.First(&card)
	revealPath := fmt.Sprintf("/api/v1/admin/cards/%d/reveal", card.ID)
	if call("POST", revealPath, `{}`, "/secret-console", token).Code != 428 {
		t.Fatal("reveal missing confirmation")
	}
	proof, e := svc.ConfirmAction(1, "long-test-password", "", revealPath)
	if e != nil {
		t.Fatal(e)
	}
	req := httptest.NewRequest("POST", revealPath, strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Admin-Path", "/secret-console")
	req.Header.Set("X-Admin-Confirm", proof)
	rw := httptest.NewRecorder()
	r.ServeHTTP(rw, req)
	if !strings.Contains(rw.Body.String(), "private-card-value") {
		t.Fatal("confirmed reveal failed", rw.Body.String())
	}
	for _, role := range []string{"support", "finance", "inventory", "operator"} {
		if e := svc.SaveStaff(1, 0, "role-"+role, role, "isolated-role-password", false); e != nil {
			t.Fatal(e)
		}
		auth := call("POST", "/api/v1/admin/login", `{"username":"role-`+role+`","password":"isolated-role-password"}`, "/secret-console", "")
		var session struct {
			Data struct {
				Token string `json:"token"`
			} `json:"data"`
		}
		json.Unmarshal(auth.Body.Bytes(), &session)
		if session.Data.Token == "" {
			t.Fatal("role login", auth.Body.String())
		}
		rt := session.Data.Token
		cleanupPreview := call("GET", cleanupPath, "", "/secret-console", rt)
		if service.Can(role, "orders.cleanup") {
			if !strings.Contains(cleanupPreview.Body.String(), `"count":0`) {
				t.Fatal("order cleanup preview denied to operator", role)
			}
			if call("POST", cleanupPath, `{}`, "/secret-console", rt).Code != 428 {
				t.Fatal("operator cleanup bypassed step-up verification")
			}
		} else if cleanupPreview.Code != 403 || call("POST", cleanupPath, `{}`, "/secret-console", rt).Code != 403 {
			t.Fatal("order cleanup bypassed permissions", role)
		}
		activity := call("GET", activityPath, "", "/secret-console", rt)
		if !service.Can(role, "tickets") && activity.Code != 403 {
			t.Fatal("ticket activity bypassed ticket permission", role)
		}
		if service.Can(role, "tickets") && !strings.Contains(activity.Body.String(), `"count":0`) {
			t.Fatal("ticket activity denied to support staff", role, activity.Body.String())
		}
		if !service.Can(role, "inventory") && call("POST", batchDeletePath, `{"ids":[1]}`, "/secret-console", rt).Code != 403 {
			t.Fatal("batch card deletion bypassed inventory permission", role)
		}
		if call("GET", "/api/v1/admin/settings", "", "/secret-console", rt).Code != 403 || call("GET", "/api/v1/admin/staff", "", "/secret-console", rt).Code != 403 {
			t.Fatal("role read secrets", role)
		}
		detail := call("GET", "/api/v1/admin/orders/ORDER1", "", "/secret-console", rt).Body.String()
		if strings.Contains(detail, "private-card-value") {
			t.Fatal("card leakage", role)
		}
		if role != "finance" && (strings.Contains(detail, "cost_cents") || strings.Contains(detail, "fee_cents")) {
			t.Fatal("financial leakage", role, detail)
		}
		if role != "support" && strings.Contains(detail, "private-contact") {
			t.Fatal("contact leakage", role)
		}
		if role != "inventory" && call("POST", revealPath, `{}`, "/secret-console", rt).Code != 403 {
			t.Fatal("unauthorized reveal", role)
		}
		if call("PUT", "/api/v1/admin/gateways/epay", `{}`, "/secret-console", rt).Code != 403 {
			t.Fatal("gateway permission", role)
		}
		if call("POST", "/api/v1/admin/gateways/epay/logo", "", "/secret-console", rt).Code != 403 {
			t.Fatal("logo upload bypassed payment write permission", role)
		}
		if call("POST", "/api/v1/admin/settings/image", "", "/secret-console", rt).Code != 403 {
			t.Fatal("site image upload bypassed settings permission", role)
		}
		if !service.Can(role, "inventory") && call("POST", "/api/v1/admin/orders/ORDER1/fulfill", `{}`, "/secret-console", rt).Code != 403 {
			t.Fatal("manual fulfillment bypassed inventory permission", role)
		}
		if !service.Can(role, "catalog.write") && (call("POST", "/api/v1/admin/upload", "", "/secret-console", rt).Code != 403 || call("DELETE", "/api/v1/admin/products/1", "", "/secret-console", rt).Code != 403) {
			t.Fatal("catalog mutation bypassed catalog permission", role)
		}
	}
	db.Model(&model.Admin{}).Where("username = ?", "testadmin").Update("session_version", 1)
	w = call("GET", "/api/v1/admin/dashboard", "", "/secret-console", token)
	if w.Code != 401 {
		t.Fatal("revoked session accepted")
	}
}
