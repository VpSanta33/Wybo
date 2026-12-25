package router

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/wybo/backend/internal/config"
	"github.com/wybo/backend/internal/model"
	"github.com/wybo/backend/internal/service"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestEpayCheckoutReturnAndVerifiedDelivery(t *testing.T) {
	testLegacyCheckoutReturnAndVerifiedDelivery(t, model.GatewayEpay)
}

func TestNiuniuCheckoutReturnAndVerifiedDelivery(t *testing.T) {
	testLegacyCheckoutReturnAndVerifiedDelivery(t, model.GatewayNiuniu)
}

func TestNiuniuMultiTypeCheckoutPayAPIAndWeChatCallback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, e := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "niuniu_multi.db")+"?_pragma=synchronous(OFF)&_pragma=journal_mode(MEMORY)&_pragma=temp_store(MEMORY)"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal(e)
	}
	sql, _ := db.DB()
	sql.SetMaxOpenConns(1)
	defer sql.Close()
	_ = db.Exec("PRAGMA synchronous = OFF; PRAGMA journal_mode = MEMORY; PRAGMA temp_store = MEMORY;").Error
	if e = model.AutoMigrate(db); e != nil {
		t.Fatal(e)
	}
	cfg := &config.Config{}
	cfg.JWT.Secret = "test-only-niuniu-multi-secret"
	cfg.Upload.Dir = t.TempDir()
	cfg.Server.Mode = "release"
	cfg.Server.PublicHost = "shop.example.test"
	cfg.Pay.NotifyBase = "https://shop.example.test/api/v1/pay/notify"
	cfg.Pay.ReturnURL = "https://shop.example.test/orders"
	s := service.New(db, cfg, zap.NewNop())
	p := model.Product{Name: "月卡套餐", PriceCents: 11500, DeliveryMode: "auto", Enabled: true}
	if e = db.Create(&p).Error; e != nil {
		t.Fatal(e)
	}
	if _, e = s.ImportCards(service.ImportCardsReq{ProductID: p.ID, Lines: []service.CardLine{{Code: "wx-card-001"}}}); e != nil {
		t.Fatal(e)
	}
	if e = db.Create(&model.Gateway{Code: model.GatewayNiuniu, Name: "牛牛支付", Enabled: true, Config: `{"api_url":"https://niuniu.example.test","pid":"1001","key":"test-only-merchant-key","type":"alipay,wxpay"}`}).Error; e != nil {
		t.Fatal(e)
	}
	r := New(db, cfg, zap.NewNop())
	call := func(method, target, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "https://shop.example.test"+target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	w := call("GET", "/api/v1/gateways", "")
	var gwResp struct {
		Code int `json:"code"`
		Data []struct {
			Code        string `json:"code"`
			PaymentType string `json:"payment_type"`
			Label       string `json:"label"`
		} `json:"data"`
	}
	if e = json.Unmarshal(w.Body.Bytes(), &gwResp); e != nil || gwResp.Code != 0 || len(gwResp.Data) != 2 {
		t.Fatalf("unexpected public gateways: %s (%v)", w.Body.String(), e)
	}
	if gwResp.Data[0].PaymentType != "alipay" || gwResp.Data[0].Label != "支付宝" || gwResp.Data[1].PaymentType != "wxpay" || gwResp.Data[1].Label != "微信支付" {
		t.Fatalf("unexpected gateway rows: %+v", gwResp.Data)
	}

	o, e := s.CreateOrder(service.CreateOrderReq{ProductID: p.ID, Contact: "wx-buyer@example.test"})
	if e != nil {
		t.Fatal(e)
	}
	// Disabled type rejected with business code 400.
	w = call("POST", "/api/v1/orders/"+o.OrderNo+"/pay", `{"gateway":"niuniupay","payment_type":"qqpay","contact":"wx-buyer@example.test"}`)
	var errResp struct{ Code int }
	if e = json.Unmarshal(w.Body.Bytes(), &errResp); e != nil || errResp.Code != 400 {
		t.Fatalf("expected 400 for unenabled type, got %s", w.Body.String())
	}

	// Choosing wxpay generates signed form with type=wxpay.
	w = call("POST", "/api/v1/orders/"+o.OrderNo+"/pay", `{"gateway":"niuniupay","payment_type":"wxpay","contact":"wx-buyer@example.test"}`)
	var payResp struct {
		Code int `json:"code"`
		Data struct {
			Type        string            `json:"type"`
			PaymentType string            `json:"payment_type"`
			Form        map[string]string `json:"form"`
		} `json:"data"`
	}
	if e = json.Unmarshal(w.Body.Bytes(), &payResp); e != nil || payResp.Code != 0 || payResp.Data.Type != "form" || payResp.Data.PaymentType != "wxpay" || payResp.Data.Form["type"] != "wxpay" {
		t.Fatalf("unexpected wxpay checkout response: %s (%v)", w.Body.String(), e)
	}

	// Signed wxpay callback completes order and delivers card once.
	params := url.Values{"pid": {"1001"}, "out_trade_no": {o.OrderNo}, "trade_no": {"NNWX-" + o.OrderNo}, "money": {"115.00"}, "trade_status": {"TRADE_SUCCESS"}, "type": {"wxpay"}, "sign_type": {"MD5"}}
	keys := []string{}
	for k := range params {
		if k != "sign" && k != "sign_type" && params.Get(k) != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	parts := []string{}
	for _, k := range keys {
		parts = append(parts, k+"="+params.Get(k))
	}
	sum := md5.Sum([]byte(strings.Join(parts, "&") + "test-only-merchant-key"))
	params.Set("sign", hex.EncodeToString(sum[:]))
	w = call("GET", "/api/v1/pay/notify/niuniupay?"+params.Encode(), "")
	if w.Body.String() != "success" {
		t.Fatalf("wxpay callback failed: %s", w.Body.String())
	}
	fresh, e := s.GetOrder(o.OrderNo)
	if e != nil || fresh.Status != model.OrderCompleted || fresh.PayMethod != model.GatewayNiuniu {
		t.Fatalf("wxpay order not completed: %+v (%v)", fresh, e)
	}
}

func testLegacyCheckoutReturnAndVerifiedDelivery(t *testing.T, gateway string) {
	gin.SetMode(gin.TestMode)
	db, e := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "epay.db")+"?_pragma=synchronous(OFF)&_pragma=journal_mode(MEMORY)&_pragma=temp_store(MEMORY)"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal(e)
	}
	sql, _ := db.DB()
	sql.SetMaxOpenConns(1)
	defer sql.Close()
	_ = db.Exec("PRAGMA synchronous = OFF; PRAGMA journal_mode = MEMORY; PRAGMA temp_store = MEMORY;").Error
	if e = model.AutoMigrate(db); e != nil {
		t.Fatal(e)
	}
	cfg := &config.Config{}
	cfg.JWT.Secret = "test-only-epay-signing-secret"
	cfg.Upload.Dir = t.TempDir()
	cfg.Server.Mode = "release"
	cfg.Server.PublicHost = "shop.example.test"
	cfg.Server.StationRoot = "example.test"
	cfg.Pay.NotifyBase = "https://shop.example.test/api/v1/pay/notify"
	cfg.Pay.ReturnURL = "https://shop.example.test/orders?source=return"
	s := service.New(db, cfg, zap.NewNop())
	var paidBarkCalls, stockoutBarkCalls, webhookCalls atomic.Int64
	notifications := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/push":
			var payload struct{ Title string }
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				t.Error(err)
			}
			switch {
			case strings.HasSuffix(payload.Title, "新成交订单"):
				paidBarkCalls.Add(1)
			case strings.HasSuffix(payload.Title, "商品已售罄"):
				stockoutBarkCalls.Add(1)
			default:
				t.Error("unexpected Bark event", payload.Title)
			}
			fmt.Fprint(w, `{"code":200}`)
		case "/webhook":
			webhookCalls.Add(1)
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Error("unexpected notification destination")
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer notifications.Close()
	if e = s.UpdateSettings(map[string]string{
		"order_push_enabled": "true", "order_bark_enabled": "true",
		"order_bark_server": notifications.URL, "order_bark_key": "test-only-device-key",
		"order_webhook_url": notifications.URL + "/webhook",
	}); e != nil {
		t.Fatal(e)
	}
	p := model.Product{Name: "ChatGPT Plus 月卡", PriceCents: 11500, DeliveryMode: "auto", Enabled: true}
	if e = db.Create(&p).Error; e != nil {
		t.Fatal(e)
	}
	if _, e = s.ImportCards(service.ImportCardsReq{ProductID: p.ID, Lines: []service.CardLine{{Code: "test-card-main"}, {Code: "test-card-station"}}}); e != nil {
		t.Fatal(e)
	}
	if e = db.Create(&model.Gateway{Code: gateway, Name: "易支付", Enabled: true, Config: `{"api_url":"https://zpayz.example.test/submit.php","pid":"1001","key":"test-only-merchant-key","cid":"1234"}`}).Error; e != nil {
		t.Fatal(e)
	}
	st := model.Station{Slug: "alice", SiteName: "月兔分站", Email: "alice@example.test", Status: "active"}
	if _, e = s.CreateStation(&st, 0, 0); e != nil {
		t.Fatal(e)
	}
	if e = s.SaveStationProduct(st.ID, model.StationProduct{ProductID: p.ID, WholesaleCents: 11000, RetailCents: 11500, Authorized: true, Listed: true}, true); e != nil {
		t.Fatal(e)
	}
	r := New(db, cfg, zap.NewNop())
	call := func(host, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "https://"+host+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if strings.HasPrefix(path, "/api/v1/pay/notify/") && method == "POST" {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (iPhone) Mobile")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	for _, host := range []string{"shop.example.test", "alice.example.test"} {
		scope, e := s.ResolveStorefront(host)
		if e != nil {
			t.Fatal(e)
		}
		o, e := scope.CreateOrder(service.CreateOrderReq{ProductID: p.ID, Contact: "buyer@example.test"})
		if e != nil {
			t.Fatal(e)
		}
		w := call(host, "POST", "/api/v1/orders/"+o.OrderNo+"/pay", fmt.Sprintf(`{"gateway":%q,"contact":"buyer@example.test"}`, gateway))
		var result struct {
			Code int `json:"code"`
			Data struct {
				Type, PayURL string
				Form         map[string]string `json:"form"`
			} `json:"data"`
		}
		if e = json.Unmarshal(w.Body.Bytes(), &result); e != nil || result.Code != 0 || result.Data.Type != "form" {
			t.Fatal(w.Body.String(), e)
		}
		form := result.Data.Form
		if form["name"] != p.Name+" ×1" || form["money"] != "115.00" || form["return_url"] != "https://shop.example.test/api/v1/pay/return" || form["notify_url"] != "https://shop.example.test/api/v1/pay/notify/"+gateway || (gateway == model.GatewayEpay && form["cid"] != "1234") || form["key"] != "" {
			t.Fatal("ZPAY checkout parameters are incorrect")
		}
		// Browser returns are navigation only, even with a forged success marker.
		w = call("shop.example.test", "GET", "/api/v1/pay/return?out_trade_no="+o.OrderNo+"&trade_status=TRADE_SUCCESS", "")
		destination, e := url.Parse(w.Header().Get("Location"))
		if e != nil || w.Code != 302 || destination.Host != host || destination.Path != "/orders" || destination.Query().Get("order_no") != o.OrderNo {
			t.Fatal("return did not recover originating shop", w.Header())
		}
		fresh, e := s.GetOrder(o.OrderNo)
		if e != nil || fresh.Status != model.OrderPending {
			t.Fatal("browser return changed payment state")
		}
		params := url.Values{"pid": {"1001"}, "out_trade_no": {o.OrderNo}, "trade_no": {"ZPAY-" + o.OrderNo}, "money": {"115.00"}, "trade_status": {"TRADE_SUCCESS"}, "type": {"alipay"}, "sign_type": {"MD5"}}
		sign := func() {
			keys := []string{}
			for k := range params {
				if k != "sign" && k != "sign_type" && params.Get(k) != "" {
					keys = append(keys, k)
				}
			}
			sort.Strings(keys)
			parts := []string{}
			for _, k := range keys {
				parts = append(parts, k+"="+params.Get(k))
			}
			sum := md5.Sum([]byte(strings.Join(parts, "&") + "test-only-merchant-key"))
			params.Set("sign", hex.EncodeToString(sum[:]))
		}
		params.Set("money", "0.01")
		sign()
		w = call("shop.example.test", "GET", "/api/v1/pay/notify/"+gateway+"?"+params.Encode(), "")
		if w.Body.String() != "fail" {
			t.Fatal("incorrect payment amount accepted")
		}
		params.Set("money", "115.00")
		sign()
		for i := 0; i < 4; i++ {
			if i%2 == 0 {
				w = call("shop.example.test", "GET", "/api/v1/pay/notify/"+gateway+"?"+params.Encode(), "")
			} else {
				w = call("shop.example.test", "POST", "/api/v1/pay/notify/"+gateway, params.Encode())
			}
			if w.Body.String() != "success" {
				t.Fatal("verified callback rejected", w.Body.String())
			}
		}
		var payments, cards int64
		db.Model(&model.Payment{}).Where("order_id = ?", o.ID).Count(&payments)
		db.Model(&model.Card{}).Where("order_id = ? AND status = ?", o.ID, model.CardSold).Count(&cards)
		if payments != 1 || cards != 1 {
			t.Fatal(fmt.Sprintf("duplicate receipt/delivery: %d/%d", payments, cards))
		}
		var jobs []model.Notification
		if e = db.Where("order_id = ?", o.ID).Find(&jobs).Error; e != nil || len(jobs) != 2 {
			t.Fatal("verified payment did not queue Bark and Webhook", jobs, e)
		}
		s.ProcessNotifications(context.Background())
		var sent int64
		db.Model(&model.Notification{}).Where("order_id = ? AND status = ?", o.ID, "sent").Count(&sent)
		if sent != 2 {
			t.Fatal("payment notification jobs were not delivered", sent)
		}
	}
	if paidBarkCalls.Load() != 2 || stockoutBarkCalls.Load() != 1 || webhookCalls.Load() != 2 {
		t.Fatal("missing or duplicate notifications", paidBarkCalls.Load(), stockoutBarkCalls.Load(), webhookCalls.Load())
	}
}
