package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wybo/backend/internal/model"
	"github.com/wybo/backend/internal/pay"
)

func TestBatchUpdateProductsAndOrderCardCodeSearch(t *testing.T) {
	svc, _, _ := operationsFixture(t)
	cat, err := svc.CreateCategory("AI Plans", 0)
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	cost := int64(5000)
	p1 := &model.Product{CategoryID: cat.ID, Name: "GPT Plus 月付", PriceCents: 10000, CostCents: &cost, DeliveryMode: model.DeliveryAuto, DirectRedeem: true, Enabled: true}
	p2 := &model.Product{CategoryID: cat.ID, Name: "Claude Pro 月付", PriceCents: 15000, CostCents: &cost, DeliveryMode: model.DeliveryAuto, DirectRedeem: true, Enabled: true}
	if err := svc.CreateProduct(p1); err != nil {
		t.Fatalf("create p1: %v", err)
	}
	if err := svc.CreateProduct(p2); err != nil {
		t.Fatalf("create p2: %v", err)
	}

	// Batch disable, set_region, adjust_price, set_sort
	n, err := svc.BatchUpdateProducts(BatchUpdateProductsReq{IDs: []uint{p1.ID, p2.ID}, Action: "disable"})
	if err != nil || n != 2 {
		t.Fatalf("batch disable: n=%d err=%v", n, err)
	}
	n, err = svc.BatchUpdateProducts(BatchUpdateProductsReq{IDs: []uint{p1.ID, p2.ID}, Action: "set_region", Region: "美区"})
	if err != nil || n != 2 {
		t.Fatalf("batch region: n=%d err=%v", n, err)
	}
	n, err = svc.BatchUpdateProducts(BatchUpdateProductsReq{IDs: []uint{p1.ID, p2.ID}, Action: "adjust_price", DeltaCents: 500})
	if err != nil || n != 2 {
		t.Fatalf("batch adjust_price: n=%d err=%v", n, err)
	}
	// Reject price adjustment that drives any product negative
	if _, err := svc.BatchUpdateProducts(BatchUpdateProductsReq{IDs: []uint{p1.ID, p2.ID}, Action: "adjust_price", DeltaCents: -20000}); err == nil {
		t.Fatalf("expected error when batch adjust_price would go negative")
	}
	sortVal := -10
	n, err = svc.BatchUpdateProducts(BatchUpdateProductsReq{IDs: []uint{p1.ID}, Action: "set_sort", Sort: &sortVal})
	if err != nil || n != 1 {
		t.Fatalf("batch set_sort: n=%d err=%v", n, err)
	}
	reloaded1, _ := svc.GetProduct(p1.ID)
	reloaded2, _ := svc.GetProduct(p2.ID)
	if reloaded1.Enabled || reloaded1.Region != "美区" || reloaded1.PriceCents != 10500 || reloaded1.Sort != -10 {
		t.Fatalf("unexpected p1 after batch: %+v", reloaded1)
	}
	if reloaded2.PriceCents != 15500 {
		t.Fatalf("unexpected p2 price: %d", reloaded2.PriceCents)
	}

	// Re-enable p1, create an order with card code, and search orders by card code & masked redemption email
	_, _ = svc.BatchUpdateProducts(BatchUpdateProductsReq{IDs: []uint{p1.ID}, Action: "enable"})
	if _, err := svc.ImportCards(ImportCardsReq{
		ProductID:     p1.ID,
		Lines:         []CardLine{{Code: "CDK-UNIQUE-REVERSE-8899"}},
		UnitCostCents: &cost,
	}); err != nil {
		t.Fatalf("import card: %v", err)
	}
	order, err := svc.CreateOrder(CreateOrderReq{ProductID: p1.ID, Quantity: 1, Contact: "alice@example.com", Email: "alice@example.com"})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	if err := svc.MarkPaid(order.OrderNo, "pay-rev-1", model.GatewayStripe, order.TotalCents); err != nil {
		t.Fatalf("mark paid: %v", err)
	}
	cards, _ := svc.OrderCards(order.ID)
	_ = svc.db.Create(&model.CardRedemption{
		OrderID:            order.ID,
		CardID:             cards[0].ID,
		ProductType:        "gpt",
		Status:             "completed",
		AccountEmailMasked: "target***@gmail.com",
	}).Error

	list, total, err := svc.ListOrdersFiltered("", "REVERSE-8899", 1, 20)
	if err != nil || total != 1 || len(list) != 1 || list[0].OrderNo != order.OrderNo {
		t.Fatalf("reverse lookup by card code failed: total=%d len=%d err=%v", total, len(list), err)
	}
	list2, total2, err := svc.ListOrdersFiltered("", "target***@gmail.com", 1, 20)
	if err != nil || total2 != 1 || len(list2) != 1 || list2[0].OrderNo != order.OrderNo {
		t.Fatalf("lookup by masked redemption email failed: total=%d len=%d err=%v", total2, len(list2), err)
	}
}

func TestMerchantFundingAlertDeduplicationAndChannelIsolation(t *testing.T) {
	var (
		mu          sync.Mutex
		tgChatIDs   []string
		tgBodies    []string
		barkBodies  []string
		emailBodies []string
	)

	tgServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var payload map[string]interface{}
		_ = json.Unmarshal(raw, &payload)
		mu.Lock()
		tgChatIDs = append(tgChatIDs, payload["chat_id"].(string))
		tgBodies = append(tgBodies, payload["text"].(string))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer tgServer.Close()

	barkServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		barkBodies = append(barkBodies, string(raw))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"message":"success"}`))
	}))
	defer barkServer.Close()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/cdk/preview":
			_, _ = w.Write([]byte(`{"redemption_token":"rt-fund-1","product":"gemini","plan":"ai_plus","cdk_status":"unused"}`))
		case "/api/v1/cdk/redeem":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error_code":"INSUFFICIENT_BALANCE","message":"平台可用余额不足，请先充值余额"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()

	svc, _, _ := operationsFixture(t)
	svc.tgAPIBase = tgServer.URL
	svc.tgHTTP = tgServer.Client()
	svc.cdkHTTP = upstream.Client()
	origHTTP := notificationHTTP
	notificationHTTP = &http.Client{
		Timeout: 5 * time.Second,
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Host == "api.resend.com" {
				raw, _ := io.ReadAll(req.Body)
				mu.Lock()
				emailBodies = append(emailBodies, string(raw))
				mu.Unlock()
				return &http.Response{
					StatusCode: 200,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"id":"em_1"}`)),
				}, nil
			}
			return http.DefaultTransport.RoundTrip(req)
		}),
	}
	defer func() { notificationHTTP = origHTTP }()

	if err := svc.UpdateSettings(map[string]string{
		"cdk_redeem_mode":      "self_hosted",
		"cdk_redeem_base_url":  upstream.URL,
		"order_push_enabled":   "true",
		"order_bark_enabled":   "true",
		"order_bark_server":    barkServer.URL,
		"order_bark_key":       "test-bark-key-123",
		"resend_enabled":       "true",
		"resend_api_key":       "re_test_123",
		"resend_from":          "Popo <orders@example.com>",
		"order_notify_email":   "owner@example.com",
		"tg_channel_enabled":   "true",
		"tg_channel_bot_token": "123456:TEST_TOKEN",
		"tg_channel_chat_id":   "@public_customer_channel",
		"tg_alert_chat_id":     "-100999888777",
	}); err != nil {
		t.Fatalf("update settings: %v", err)
	}

	order, card := setupDirectRedeemOrder(t, svc, "Google AI Plus 月付", "gemini", "CDK-FUND-SECRET-999", 0)
	ctx := context.Background()
	if _, err := svc.RedeemStartPreview(ctx, order.OrderNo, order.Contact, card.ID); err != nil {
		t.Fatalf("preview: %v", err)
	}
	// Trigger twice to verify deduplication on same card + attemptNo
	_, err := svc.RedeemSubmit(ctx, order.OrderNo, order.Contact, card.ID, "", "SENSITIVE_GOOGLE_COOKIE_XYZ")
	if err == nil {
		t.Fatalf("expected error on insufficient balance")
	}
	if strings.Contains(err.Error(), "余额") {
		t.Fatalf("customer-facing error leaked internal balance phrase: %q", err.Error())
	}
	_, _ = svc.RedeemSubmit(ctx, order.OrderNo, order.Contact, card.ID, "", "SENSITIVE_GOOGLE_COOKIE_XYZ")

	// Clear order delivery notifications so we check only the funding alerts
	svc.db.Where("channel IN ?", []string{"delivery_email", "merchant_email", "merchant_bark"}).Delete(&model.Notification{})
	svc.ProcessNotifications(ctx)

	mu.Lock()
	defer mu.Unlock()
	if len(barkBodies) != 1 {
		t.Fatalf("expected exactly 1 deduplicated Bark alert, got %d", len(barkBodies))
	}
	if len(emailBodies) != 1 {
		t.Fatalf("expected exactly 1 deduplicated merchant email alert, got %d", len(emailBodies))
	}
	if len(tgChatIDs) != 1 || tgChatIDs[0] != "-100999888777" {
		t.Fatalf("expected private TG alert ONLY to -100999888777, got %v", tgChatIDs)
	}
	for _, body := range append(append(barkBodies, emailBodies...), tgBodies...) {
		if strings.Contains(body, "SENSITIVE_GOOGLE_COOKIE_XYZ") || strings.Contains(body, "CDK-FUND-SECRET-999") {
			t.Fatalf("alert body leaked customer credential or card code: %s", body)
		}
		if !strings.Contains(body, order.OrderNo) || !strings.Contains(body, "INSUFFICIENT_BALANCE") {
			t.Fatalf("alert body missing order_no or error_code: %s", body)
		}
	}
}

func TestGatewayFeeBpsWithoutFixedCentsRecorded(t *testing.T) {
	svc, _, _ := operationsFixture(t)
	_ = svc.db.Create(&model.Gateway{Name: "赛博支付", Code: model.GatewayCyberpay, Enabled: false, Config: "{}"}).Error
	gwCfg := map[string]string{
		"api_url":         "https://node.zoomcdn.net",
		"pid":             "1008",
		"key":             "cyber-secret-key",
		"type":            "alipay,wxpay",
		"fee_bps":         "500",
		"fee_fixed_cents": "",
	}
	gwRaw, _ := json.Marshal(gwCfg)
	if err := svc.UpdateGateway(model.GatewayCyberpay, true, string(gwRaw)); err != nil {
		t.Fatalf("update cyberpay gateway: %v", err)
	}
	cat, _ := svc.CreateCategory("Tools", 0)
	cost := int64(5000)
	prod := &model.Product{CategoryID: cat.ID, Name: "Test Sub", PriceCents: 10000, CostCents: &cost, DeliveryMode: model.DeliveryManual, Enabled: true}
	_ = svc.CreateProduct(prod)
	order, err := svc.CreateOrder(CreateOrderReq{ProductID: prod.ID, Quantity: 1, Contact: "fee@example.com", Email: "fee@example.com"})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	_, err = svc.CreateCheckout(context.Background(), model.GatewayCyberpay, &pay.CreateReq{
		OrderNo:     order.OrderNo,
		AmountCents: order.TotalCents,
		Subject:     prod.Name,
		Extra: map[string]string{
			"notify_url": "https://popopu.cc/api/v1/pay/notify/cyberpay",
			"return_url": "https://popopu.cc/orders",
			"type":       "alipay",
		},
	})
	if err != nil {
		t.Fatalf("create payment: %v", err)
	}
	var attempt model.CheckoutAttempt
	if err := svc.db.Where("order_id = ? AND gateway = ?", order.ID, model.GatewayCyberpay).First(&attempt).Error; err != nil {
		t.Fatalf("load attempt: %v", err)
	}
	if attempt.FeeBps == nil || *attempt.FeeBps != 500 || attempt.FeeFixed == nil || *attempt.FeeFixed != 0 {
		t.Fatalf("expected FeeBps=500 FeeFixed=0 even when fee_fixed_cents blank, got bps=%v fixed=%v", attempt.FeeBps, attempt.FeeFixed)
	}
	if err := svc.MarkPaid(order.OrderNo, "cyber-pay-1", model.GatewayCyberpay, order.TotalCents); err != nil {
		t.Fatalf("mark paid: %v", err)
	}
	paid, _ := svc.GetOrder(order.OrderNo)
	if paid.FeeCents == nil || *paid.FeeCents != 500 {
		t.Fatalf("expected recorded FeeCents=500, got %v", paid.FeeCents)
	}
}

func TestAdminListRedemptionsSummaryAndBuckets(t *testing.T) {
	svc, _, _ := operationsFixture(t)
	oUnredeemed, _ := setupDirectRedeemOrder(t, svc, "Unredeemed Plan", "gpt", "CDK-MON-1", 30*time.Minute)
	oProgress, cProgress := setupDirectRedeemOrder(t, svc, "Progress Plan", "gpt", "CDK-MON-2", 5*time.Minute)
	oCaptcha, cCaptcha := setupDirectRedeemOrder(t, svc, "Captcha Plan", "gpt", "CDK-MON-3", 5*time.Minute)
	oFailed, cFailed := setupDirectRedeemOrder(t, svc, "Failed Plan", "gemini", "CDK-MON-4", 5*time.Minute)
	oDone, cDone := setupDirectRedeemOrder(t, svc, "Done Plan", "claude", "CDK-MON-5", 5*time.Minute)

	_ = svc.db.Create(&model.CardRedemption{OrderID: oProgress.ID, CardID: cProgress.ID, ProductType: "gpt", Status: "running", Stage: "dispatching", CDKStatus: "processing", AttemptNo: 1}).Error
	_ = svc.db.Create(&model.CardRedemption{OrderID: oCaptcha.ID, CardID: cCaptcha.ID, ProductType: "gpt", Status: "requires_action", Stage: "native_captcha", CaptchaKind: "stripe_3ds", CDKStatus: "processing", AttemptNo: 1}).Error
	_ = svc.db.Create(&model.CardRedemption{OrderID: oFailed.ID, CardID: cFailed.ID, ProductType: "gemini", Status: "failed", LastErrorCode: "BAD_COOKIE", LastMessage: "凭据已失效", CDKStatus: "unused", AttemptNo: 2}).Error
	_ = svc.db.Create(&model.CardRedemption{OrderID: oDone.ID, CardID: cDone.ID, ProductType: "claude", Status: "completed", CDKStatus: "used", AccountEmailMasked: "ok***@example.com", AttemptNo: 1}).Error

	res, err := svc.AdminListRedemptions("all", "", 1, 20)
	if err != nil {
		t.Fatalf("AdminListRedemptions: %v", err)
	}
	if res.Summary.Total != 5 || res.Summary.Unredeemed != 1 || res.Summary.InProgress != 1 ||
		res.Summary.NeedsCaptcha != 1 || res.Summary.Failed != 1 || res.Summary.Succeeded != 1 || res.Summary.Attention != 3 {
		t.Fatalf("unexpected summary: %+v", res.Summary)
	}

	attn, err := svc.AdminListRedemptions("attention", "", 1, 20)
	if err != nil || attn.Total != 3 {
		t.Fatalf("expected 3 attention rows (stale unredeemed + captcha + failed), got total=%d err=%v", attn.Total, err)
	}
	rawJSON, _ := json.Marshal(res)
	if strings.Contains(string(rawJSON), "CDK-MON-") {
		t.Fatalf("AdminListRedemptions leaked raw card code in JSON response")
	}

	byOrder, err := svc.AdminListRedemptions("all", oUnredeemed.OrderNo, 1, 20)
	if err != nil || len(byOrder.List) != 1 || !byOrder.List[0].StaleUnredeemed {
		t.Fatalf("expected stale unredeemed order %s, got %+v err=%v", oUnredeemed.OrderNo, byOrder.List, err)
	}
}

func TestStandaloneRedeemLifecycleAndZeroCredentialPersistence(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/cdk/preview":
			_, _ = w.Write([]byte(`{"redemption_token":"rt-standalone-1","product":"gpt","plan_key":"plus","cdk_status":"unused"}`))
		case "/api/v1/cdk/preflight":
			_, _ = w.Write([]byte(`{"preflight_token":"pf-standalone-1","eligible":true,"account_email":"user@example.com","current_plan":"free"}`))
		case "/api/v1/cdk/redeem":
			_, _ = w.Write([]byte(`{"order_id":9001,"status":"queued","stage":"cdk_accepted"}`))
		case "/api/v1/cdk/result":
			_, _ = w.Write([]byte(`{"order":{"order_id":9001,"status":"completed","stage":"done","cdk_status":"used","account_email":"user@example.com"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()

	svc, _, _ := operationsFixture(t)
	if err := svc.UpdateSettings(map[string]string{
		"cdk_redeem_mode":     "self_hosted",
		"cdk_redeem_base_url": upstream.URL,
	}); err != nil {
		t.Fatalf("update settings: %v", err)
	}
	svc.cdkHTTP = upstream.Client()

	ctx := context.Background()
	rawSecret := `{"sessionToken":"SUPER_SECRET_STANDALONE_SESSION_999","user":{"email":"user@example.com"}}`

	prev, err := svc.StandaloneRedeemPreview(ctx, "EXT-CDK-STANDALONE-001", "")
	if err != nil || prev.SessionToken == "" || prev.Redemption.ProductType != "gpt" {
		t.Fatalf("standalone preview failed: res=%+v err=%v", prev, err)
	}
	if _, err := svc.StandaloneRedeemPreflight(ctx, "tampered-token", rawSecret); err == nil {
		t.Fatalf("expected tampered session_token to be rejected")
	}

	pf, err := svc.StandaloneRedeemPreflight(ctx, prev.SessionToken, rawSecret)
	if err != nil || !pf.Eligible || pf.PreflightToken != "pf-standalone-1" {
		t.Fatalf("standalone preflight failed: pf=%+v err=%v", pf, err)
	}
	if strings.Contains(pf.SessionToken, "SUPER_SECRET_STANDALONE_SESSION_999") {
		t.Fatalf("session_token leaked raw credential")
	}

	sub, err := svc.StandaloneRedeemSubmit(ctx, pf.SessionToken, pf.PreflightToken, "")
	if err != nil || !sub.Redemption.InProgress {
		t.Fatalf("standalone submit failed: sub=%+v err=%v", sub, err)
	}

	stat, err := svc.StandaloneRedeemStatus(ctx, sub.SessionToken)
	if err != nil || !stat.Redemption.Succeeded || stat.Redemption.AccountEmailMasked != "us***@example.com" {
		t.Fatalf("standalone status failed: stat=%+v err=%v", stat, err)
	}
	// Confirm zero rows were created in card_redemptions for external standalone CDK
	var recCount int64
	svc.db.Model(&model.CardRedemption{}).Count(&recCount)
	if recCount != 0 {
		t.Fatalf("expected 0 card_redemptions rows for standalone redeem, got %d", recCount)
	}
}

func TestAbandonedOrderAndRenewalReminderEmails(t *testing.T) {
	var (
		mu         sync.Mutex
		sentEmails []map[string]interface{}
	)
	origHTTP := notificationHTTP
	notificationHTTP = &http.Client{
		Timeout: 5 * time.Second,
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			raw, _ := io.ReadAll(req.Body)
			var payload map[string]interface{}
			_ = json.Unmarshal(raw, &payload)
			mu.Lock()
			sentEmails = append(sentEmails, payload)
			mu.Unlock()
			return &http.Response{
				StatusCode: 200,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"id":"em_retention"}`)),
			}, nil
		}),
	}
	defer func() { notificationHTTP = origHTTP }()

	svc, _, _ := operationsFixture(t)
	cat, _ := svc.CreateCategory("AI Subs", 0)
	cost := int64(5000)
	pMonthly := &model.Product{CategoryID: cat.ID, Name: "ChatGPT Plus 月付", PriceCents: 12000, CostCents: &cost, DeliveryMode: model.DeliveryManual, Enabled: true}
	pCredits := &model.Product{CategoryID: cat.ID, Name: "Codex 500点额度", PriceCents: 8000, CostCents: &cost, DeliveryMode: model.DeliveryManual, Enabled: true}
	_ = svc.CreateProduct(pMonthly)
	_ = svc.CreateProduct(pCredits)

	// 1. Abandoned order created 15 min ago, expires in 15 min
	oAbandoned, err := svc.CreateOrder(CreateOrderReq{ProductID: pMonthly.ID, Quantity: 1, Contact: "unpaid@example.com", Email: "unpaid@example.com"})
	if err != nil {
		t.Fatalf("create abandoned order: %v", err)
	}
	svc.db.Model(&model.Order{}).Where("id = ?", oAbandoned.ID).Updates(map[string]interface{}{
		"created_at": time.Now().Add(-15 * time.Minute),
		"expired_at": time.Now().Add(15 * time.Minute),
	})

	// 2. Monthly order paid 28 days ago (2 days before 30-day expiry -> should trigger 3-day lead renewal!)
	oRenewDue, _ := svc.CreateOrder(CreateOrderReq{ProductID: pMonthly.ID, Quantity: 1, Contact: "renew@example.com", Email: "renew@example.com"})
	_ = svc.MarkPaid(oRenewDue.OrderNo, "pay-renew-1", model.GatewayStripe, oRenewDue.TotalCents)
	_ = svc.db.Model(&model.Order{}).Where("id = ?", oRenewDue.ID).Updates(map[string]interface{}{
		"status":  model.OrderCompleted,
		"paid_at": time.Now().Add(-28 * 24 * time.Hour),
	}).Error

	// 3. Monthly order paid 28 days ago by customer who ALREADY repurchased 1 day ago -> should NOT email!
	oAlreadyRenewed, _ := svc.CreateOrder(CreateOrderReq{ProductID: pMonthly.ID, Quantity: 1, Contact: "loyal@example.com", Email: "loyal@example.com"})
	_ = svc.MarkPaid(oAlreadyRenewed.OrderNo, "pay-loyal-1", model.GatewayStripe, oAlreadyRenewed.TotalCents)
	_ = svc.db.Model(&model.Order{}).Where("id = ?", oAlreadyRenewed.ID).Updates(map[string]interface{}{
		"status":  model.OrderCompleted,
		"paid_at": time.Now().Add(-28 * 24 * time.Hour),
	}).Error
	oNewer, _ := svc.CreateOrder(CreateOrderReq{ProductID: pMonthly.ID, Quantity: 1, Contact: "loyal@example.com", Email: "loyal@example.com"})
	_ = svc.MarkPaid(oNewer.OrderNo, "pay-loyal-2", model.GatewayStripe, oNewer.TotalCents)
	_ = svc.db.Model(&model.Order{}).Where("id = ?", oNewer.ID).Updates(map[string]interface{}{
		"status":  model.OrderCompleted,
		"paid_at": time.Now().Add(-24 * time.Hour),
	}).Error

	// 4. Non-subscription credit pack paid 28 days ago -> should NOT trigger renewal email!
	oCredits, _ := svc.CreateOrder(CreateOrderReq{ProductID: pCredits.ID, Quantity: 1, Contact: "credits@example.com", Email: "credits@example.com"})
	_ = svc.MarkPaid(oCredits.OrderNo, "pay-credits-1", model.GatewayStripe, oCredits.TotalCents)
	_ = svc.db.Model(&model.Order{}).Where("id = ?", oCredits.ID).Updates(map[string]interface{}{
		"status":  model.OrderCompleted,
		"paid_at": time.Now().Add(-28 * 24 * time.Hour),
	}).Error

	// Disabled by default: both sweeps return 0
	if n := svc.QueueAbandonedOrderReminders(); n != 0 {
		t.Fatalf("expected 0 abandoned reminders when disabled, got %d", n)
	}
	if n := svc.QueueRenewalReminders(); n != 0 {
		t.Fatalf("expected 0 renewal reminders when disabled, got %d", n)
	}

	if err := svc.UpdateSettings(map[string]string{
		"site_url":                         "https://popopu.cc",
		"resend_enabled":                   "true",
		"resend_api_key":                   "re_test_key",
		"resend_from":                      "Popo <orders@popopu.cc>",
		"abandoned_reminder_enabled":       "true",
		"abandoned_reminder_delay_minutes": "10",
		"renewal_reminder_enabled":         "true",
		"renewal_reminder_lead_days":       "3",
		"renewal_coupon_code":              "RENEW95",
	}); err != nil {
		t.Fatalf("update retention settings: %v", err)
	}

	if n := svc.QueueAbandonedOrderReminders(); n != 1 {
		t.Fatalf("expected 1 abandoned reminder, got %d", n)
	}
	if n := svc.QueueAbandonedOrderReminders(); n != 0 {
		t.Fatalf("expected 0 abandoned reminders on second sweep (deduplicated), got %d", n)
	}
	if n := svc.QueueRenewalReminders(); n != 1 {
		t.Fatalf("expected 1 renewal reminder (only renew@example.com), got %d", n)
	}
	if n := svc.QueueRenewalReminders(); n != 0 {
		t.Fatalf("expected 0 renewal reminders on second sweep (deduplicated), got %d", n)
	}

	svc.ProcessNotifications(context.Background())

	mu.Lock()
	defer mu.Unlock()
	if len(sentEmails) != 2 {
		t.Fatalf("expected 2 emails sent (1 abandoned + 1 renewal), got %d", len(sentEmails))
	}
	foundAbandoned, foundRenewal := false, false
	for _, em := range sentEmails {
		htmlBody, _ := em["html"].(string)
		subj, _ := em["subject"].(string)
		if strings.Contains(subj, "待支付订单") && strings.Contains(htmlBody, oAbandoned.OrderNo) {
			foundAbandoned = true
		}
		if strings.Contains(subj, "即将到期") && strings.Contains(htmlBody, "RENEW95") && strings.Contains(htmlBody, "/p/") {
			foundRenewal = true
		}
	}
	if !foundAbandoned || !foundRenewal {
		t.Fatalf("missing expected emails: abandoned=%v renewal=%v sent=%+v", foundAbandoned, foundRenewal, sentEmails)
	}
}

func TestPublicBootstrapCacheAndInvalidation(t *testing.T) {
	svc, _, _ := operationsFixture(t)
	cat, err := svc.CreateCategory("Fast AI", 0)
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	cost := int64(3000)
	p := &model.Product{CategoryID: cat.ID, Name: "GPT Plus 月付", PriceCents: 10000, CostCents: &cost, DeliveryMode: model.DeliveryManual, Enabled: true}
	if err := svc.CreateProduct(p); err != nil {
		t.Fatalf("create product: %v", err)
	}

	findPrice := func(snap *PublicBootstrapData, id uint) int64 {
		for _, item := range snap.Products {
			if item.ID == id {
				return item.PriceCents
			}
		}
		return -1
	}

	snap1, err := svc.PublicBootstrap("")
	if err != nil || findPrice(snap1, p.ID) != 10000 {
		t.Fatalf("bootstrap 1 unexpected: price=%d err=%v", findPrice(snap1, p.ID), err)
	}
	// Second immediate call returns the exact cached pointer from RAM
	snap2, err := svc.PublicBootstrap("")
	if err != nil || snap2 != snap1 {
		t.Fatalf("expected cached bootstrap pointer hit, got diff=%v err=%v", snap2 != snap1, err)
	}
	// Admin mutation invalidates the cache immediately
	if err := svc.UpdateProduct(p.ID, map[string]interface{}{"price_cents": 12500}); err != nil {
		t.Fatalf("update product: %v", err)
	}
	snap3, err := svc.PublicBootstrap("")
	if err != nil || findPrice(snap3, p.ID) != 12500 {
		t.Fatalf("expected invalidated bootstrap to reflect new price 12500, got %d err=%v", findPrice(snap3, p.ID), err)
	}
}
