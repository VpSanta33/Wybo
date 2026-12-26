package pay

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestCyberpayConfigAndFeeBps(t *testing.T) {
	cfg := map[string]string{
		"api_url": "https://node.zoomcdn.net/doc/index.html",
		"pid":     "1008",
		"key":     "test-cyber-secret",
		"type":    "alipay, wxpay",
	}
	if err := ValidateCyberpayConfig(cfg); err != nil {
		t.Fatalf("unexpected validate error: %v", err)
	}
	if cfg["api_url"] != "https://node.zoomcdn.net" {
		t.Fatalf("expected normalized base URL, got %q", cfg["api_url"])
	}
	if cfg["type"] != "alipay,wxpay" {
		t.Fatalf("expected normalized type list, got %q", cfg["type"])
	}
	if got := CyberpayCashierFeeBps("alipay"); got != 500 {
		t.Fatalf("expected 500 bps for alipay, got %d", got)
	}
	if got := CyberpayCashierFeeBps("wxpay"); got != 500 {
		t.Fatalf("expected 500 bps for wxpay, got %d", got)
	}
	if got := CyberpayCashierFeeBps("qqpay"); got != 0 {
		t.Fatalf("expected 0 bps for qqpay, got %d", got)
	}
}

func TestCyberpaySubmitMapiNotifyQueryAndRefund(t *testing.T) {
	const merchantPID = "1008"
	const merchantKey = "cyber-test-key-123"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/mapi.php":
			body, _ := io.ReadAll(r.Body)
			vals, _ := url.ParseQuery(string(body))
			p := map[string]string{}
			for k := range vals {
				p[k] = vals.Get(k)
			}
			if p["sign"] != md5Signature(p, merchantKey, "sign") {
				t.Errorf("invalid mapi sign: %v", p)
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code":     1,
				"trade_no": "CYBER-20261226001",
				"qrcode":   "weixin://wxpay/bizpayurl?pr=cyber123",
			})
		case "/api.php":
			switch r.URL.Query().Get("act") {
			case "order":
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"code":         1,
					"pid":          1008,
					"trade_no":     "CYBER-20261226001",
					"out_trade_no": "ORD-CYBER-1",
					"money":        "100.00",
					"status":       1,
				})
			case "refund":
				body, _ := io.ReadAll(r.Body)
				vals, _ := url.ParseQuery(string(body))
				if vals.Get("pid") != merchantPID || vals.Get("key") != merchantKey || vals.Get("money") != "100.00" {
					t.Errorf("unexpected refund form: %v", vals)
				}
				_ = json.NewEncoder(w).Encode(map[string]interface{}{"code": 0, "msg": "退款成功"})
			default:
				http.NotFound(w, r)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	baseCfg := map[string]string{
		"api_url": server.URL,
		"pid":     merchantPID,
		"key":     merchantKey,
		"type":    "alipay,wxpay",
	}
	gw := NewCyberpay(baseCfg)

	// 1. Submit POST form (alipay)
	req := &CreateReq{
		OrderNo:     "ORD-CYBER-1",
		AmountCents: 10000,
		Subject:     "ChatGPT Plus ×1",
		ClientIP:    "203.0.113.10",
		Extra: map[string]string{
			"notify_url":   "https://popopu.cc/api/v1/pay/notify/cyberpay",
			"return_url":   "https://popopu.cc/api/v1/pay/return",
			"payment_type": "alipay",
			"device":       "pc",
		},
	}
	resp, err := gw.CreateOrder(context.Background(), req)
	if err != nil {
		t.Fatalf("submit create order: %v", err)
	}
	if resp.Type != "form" || resp.PaymentType != "alipay" || resp.PayURL != server.URL+"/submit.php" {
		t.Fatalf("unexpected submit resp: %+v", resp)
	}
	if resp.Form["sign"] != md5Signature(resp.Form, merchantKey, "sign") {
		t.Fatalf("submit form MD5 signature mismatch: %+v", resp.Form)
	}

	// Reject disabled payment type
	reqBad := *req
	reqBad.Extra = map[string]string{
		"notify_url":   req.Extra["notify_url"],
		"return_url":   req.Extra["return_url"],
		"payment_type": "qqpay",
	}
	if _, err := gw.CreateOrder(context.Background(), &reqBad); err != ErrPaymentTypeNotEnabled {
		t.Fatalf("expected ErrPaymentTypeNotEnabled, got %v", err)
	}

	// 2. MAPI QR order (wxpay)
	mapiCfg := map[string]string{}
	for k, v := range baseCfg {
		mapiCfg[k] = v
	}
	mapiCfg["mode"] = "mapi"
	reqWx := *req
	reqWx.Extra = map[string]string{
		"notify_url":   req.Extra["notify_url"],
		"return_url":   req.Extra["return_url"],
		"payment_type": "wxpay",
		"device":       "mobile",
	}
	qrResp, err := NewCyberpay(mapiCfg).CreateOrder(context.Background(), &reqWx)
	if err != nil || qrResp.Type != "qr" || qrResp.ProviderID != "CYBER-20261226001" || qrResp.PaymentType != "wxpay" {
		t.Fatalf("unexpected mapi resp: %+v err=%v", qrResp, err)
	}

	// 3. Notify MD5 verification (matches SDK notify_url.php)
	notifyParams := map[string]string{
		"pid":          merchantPID,
		"trade_no":     "CYBER-20261226001",
		"out_trade_no": "ORD-CYBER-1",
		"type":         "wxpay",
		"name":         "ChatGPT Plus ×1",
		"money":        "100.00",
		"trade_status": "TRADE_SUCCESS",
	}
	notifyParams["sign_type"] = "MD5"
	notifyParams["sign"] = md5Signature(notifyParams, merchantKey, "sign")
	q := url.Values{}
	for k, v := range notifyParams {
		q.Set(k, v)
	}
	notifyReq := httptest.NewRequest(http.MethodGet, "/api/v1/pay/notify/cyberpay?"+q.Encode(), nil)
	parsed, err := gw.ParseNotify(notifyReq)
	if err != nil || parsed.Status != "success" || parsed.AmountCents != 10000 || parsed.PayOrderNo != "CYBER-20261226001" {
		t.Fatalf("unexpected notify parse: %+v err=%v", parsed, err)
	}
	// Tampered amount must fail signature check
	q.Set("money", "1.00")
	if _, err := gw.ParseNotify(httptest.NewRequest(http.MethodGet, "/api/v1/pay/notify/cyberpay?"+q.Encode(), nil)); err == nil || !strings.Contains(err.Error(), "赛博支付") {
		t.Fatalf("expected tampered notify rejection, got %v", err)
	}

	// 4. QueryOrder
	queried, err := gw.QueryOrder(context.Background(), "merchant:ORD-CYBER-1")
	if err != nil || queried.Status != "success" || queried.AmountCents != 10000 {
		t.Fatalf("unexpected query result: %+v err=%v", queried, err)
	}

	// 5. Refund
	status, err := gw.Refund(context.Background(), "ORD-CYBER-1", "CYBER-20261226001", 10000)
	if err != nil || status != "succeeded" {
		t.Fatalf("unexpected refund result: status=%q err=%v", status, err)
	}
}
