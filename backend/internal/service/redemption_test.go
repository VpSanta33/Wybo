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
)

func setupDirectRedeemOrder(t *testing.T, svc *Service, productName, hint, code string, paidAgo time.Duration) (*model.Order, model.Card) {
	t.Helper()
	cat, err := svc.CreateCategory("AI Direct", 0)
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	cost := int64(8000)
	prod := &model.Product{
		CategoryID:        cat.ID,
		Name:              productName,
		PriceCents:        12000,
		CostCents:         &cost,
		DeliveryMode:      model.DeliveryAuto,
		DirectRedeem:      true,
		RedeemProductHint: hint,
		Enabled:           true,
	}
	if err := svc.CreateProduct(prod); err != nil {
		t.Fatalf("create product: %v", err)
	}
	if _, err := svc.ImportCards(ImportCardsReq{
		ProductID:     prod.ID,
		Lines:         []CardLine{{Code: code}, {Code: code + "-BACKUP"}},
		UnitCostCents: &cost,
	}); err != nil {
		t.Fatalf("import cards: %v", err)
	}
	order, err := svc.CreateOrder(CreateOrderReq{
		ProductID: prod.ID,
		Quantity:  1,
		Contact:   "buyer@example.com",
		Email:     "buyer@example.com",
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	if err := svc.MarkPaid(order.OrderNo, "pay-"+code, model.GatewayStripe, order.TotalCents); err != nil {
		t.Fatalf("mark paid: %v", err)
	}
	if paidAgo > 0 {
		past := time.Now().Add(-paidAgo)
		if err := svc.db.Model(&model.Order{}).Where("id = ?", order.ID).Update("paid_at", past).Error; err != nil {
			t.Fatalf("backdate paid_at: %v", err)
		}
	}
	order, err = svc.GetOrder(order.OrderNo)
	if err != nil {
		t.Fatalf("reload order: %v", err)
	}
	cards, err := svc.OrderCards(order.ID)
	if err != nil || len(cards) != 1 {
		t.Fatalf("order cards: len=%d err=%v", len(cards), err)
	}
	return order, cards[0]
}

func TestDirectRedeemGPTFullLifecycleAndDeviceBinding(t *testing.T) {
	var (
		mu             sync.Mutex
		seenDevices    = map[string]int{}
		redeemPayloads []map[string]interface{}
		resultCalls    int
	)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if dev := r.Header.Get("X-Redemption-Device"); dev != "" {
			seenDevices[dev]++
		}
		mu.Unlock()

		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/cdk/preview":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"redemption_token": "rtok_gpt_123",
					"expires_in":       900,
					"plan":             "gpt_plus_1m",
					"plan_flow":        "plus_direct",
					"product":          "gpt",
				},
			})
		case "/api/v1/cdk/preflight":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"preflight_token":                "pftok_grace_1",
					"eligible":                       false,
					"account_email":                  "alice@openai.test",
					"current_plan":                   "plus",
					"subscription_recovery_required": true,
					"recovery_message":               "宽限期订阅待解除",
				},
			})
		case "/api/v1/cdk/recover-subscription":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"status":  "cleared",
					"message": "原订阅已解除",
					"preflight": map[string]interface{}{
						"preflight_token":                "pftok_ready_2",
						"eligible":                       true,
						"account_email":                  "alice@openai.test",
						"subscription_recovery_required": false,
					},
				},
			})
		case "/api/v1/cdk/redeem":
			var req map[string]interface{}
			_ = json.Unmarshal(body, &req)
			mu.Lock()
			redeemPayloads = append(redeemPayloads, req)
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"id":                   456,
					"status":               "awaiting_card",
					"stage":                "cdk_accepted",
					"async_card_selection": true,
				},
			})
		case "/api/v1/cdk/result":
			mu.Lock()
			resultCalls++
			call := resultCalls
			mu.Unlock()
			if call == 1 {
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"code": 0,
					"data": map[string]interface{}{
						"order": map[string]interface{}{
							"id":               456,
							"status":           "pending",
							"stage":            "native_captcha",
							"captcha_kind":     "stripe_3ds",
							"captcha_state":    "required",
							"account_email":    "alice@openai.test",
							"card_last_four":   "4242",
							"captcha_expires_at": time.Now().Add(3 * time.Minute).UnixMilli(),
						},
						"events": []map[string]string{
							{"stage": "cdk_accepted", "status": "awaiting_card", "message": "卡密已受理"},
						},
					},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"order": map[string]interface{}{
						"id":             456,
						"status":         "completed",
						"stage":          "completed",
						"cdk_status":     "used",
						"account_email":  "alice@openai.test",
						"renewal_status": "cancelled",
					},
				},
			})
		case "/api/v1/cdk/native-captcha/params":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"paymentIntentId": "pi_123",
					"publishableKey":  "pk_live_test",
					"clientSecret":    "pi_secret_ephemeral_999",
					"last4":           "4242",
					"expiresAt":       time.Now().Add(180 * time.Second).UnixMilli(),
				},
			})
		case "/api/v1/cdk/native-captcha/complete":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"status":       "running",
					"stage":        "dispatching",
					"granted":      true,
					"user_message": "验证通过，正在继续充值",
				},
			})
		case "/api/v1/lookup/cdk":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"cdk_code":      r.URL.Query().Get("code"),
				"status":        "processing",
				"used":          false,
				"can_resubmit":  false,
				"account_email": "alice@openai.test",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	svc, _, _ := operationsFixture(t)
	svc.cdkHTTP = upstream.Client()
	if err := svc.UpdateSettings(map[string]string{
		"cdk_redeem_mode":     "self_hosted",
		"cdk_redeem_base_url": upstream.URL,
	}); err != nil {
		t.Fatalf("update settings: %v", err)
	}

	order, card := setupDirectRedeemOrder(t, svc, "ChatGPT Plus 1M", "gpt", "CDK-GPT-1001", 0)
	ctx := context.Background()

	// Step 1: Preview
	prev, err := svc.RedeemStartPreview(ctx, order.OrderNo, order.Contact, card.ID)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if prev.Redemption.ProductType != "gpt" || !prev.Redemption.RequiresPreflightToken {
		t.Fatalf("unexpected preview product type: %+v", prev.Redemption)
	}

	// Step 2: Preflight (triggers grace-period recovery)
	rawSecretSession := `{"sessionToken":"SECRET-SESSION-TOKEN-XYZ","user":{"email":"alice@openai.test"}}`
	pf, err := svc.RedeemPreflight(ctx, order.OrderNo, order.Contact, card.ID, rawSecretSession)
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if !pf.SubscriptionRecoveryRequired || pf.PreflightToken != "pftok_grace_1" {
		t.Fatalf("expected recovery required, got %+v", pf)
	}
	if pf.AccountEmailMasked == "alice@openai.test" || !strings.Contains(pf.AccountEmailMasked, "*") {
		t.Fatalf("expected masked email, got %q", pf.AccountEmailMasked)
	}

	// Step 2b: Recover subscription
	recov, err := svc.RedeemRecoverSubscription(ctx, order.OrderNo, order.Contact, card.ID, pf.PreflightToken)
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	if recov.Status != "cleared" || recov.Preflight == nil || recov.Preflight.PreflightToken != "pftok_ready_2" {
		t.Fatalf("unexpected recover result: %+v", recov)
	}

	// Step 3: Submit redeem (GPT must send preflight_token and NEVER credential)
	submitted, err := svc.RedeemSubmit(ctx, order.OrderNo, order.Contact, card.ID, recov.Preflight.PreflightToken, rawSecretSession)
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if !submitted.InProgress || submitted.Status != "awaiting_card" {
		t.Fatalf("unexpected submitted state: %+v", submitted)
	}
	if len(redeemPayloads) != 1 {
		t.Fatalf("expected 1 redeem call, got %d", len(redeemPayloads))
	}
	if redeemPayloads[0]["preflight_token"] != "pftok_ready_2" {
		t.Fatalf("expected preflight_token pftok_ready_2, got %+v", redeemPayloads[0])
	}
	if _, leaked := redeemPayloads[0]["credential"]; leaked {
		t.Fatalf("GPT /redeem must NOT re-send credential")
	}

	// Step 4: Status poll hits native_captcha -> fetch params -> complete -> final completed
	st1, err := svc.RedeemSyncStatus(ctx, order.OrderNo, order.Contact, card.ID)
	if err != nil {
		t.Fatalf("sync 1: %v", err)
	}
	if !st1.NeedsCaptcha {
		t.Fatalf("expected needs_captcha=true, got %+v", st1)
	}

	capParams, err := svc.RedeemCaptchaParams(ctx, order.OrderNo, order.Contact, card.ID)
	if err != nil {
		t.Fatalf("captcha params: %v", err)
	}
	if capParams.ClientSecret != "pi_secret_ephemeral_999" || capParams.PublishableKey != "pk_live_test" {
		t.Fatalf("unexpected captcha params: %+v", capParams)
	}

	capDone, err := svc.RedeemCaptchaComplete(ctx, order.OrderNo, order.Contact, card.ID)
	if err != nil {
		t.Fatalf("captcha complete: %v", err)
	}
	if !capDone.Granted {
		t.Fatalf("expected granted=true, got %+v", capDone)
	}

	st2, err := svc.RedeemSyncStatus(ctx, order.OrderNo, order.Contact, card.ID)
	if err != nil {
		t.Fatalf("sync 2: %v", err)
	}
	if !st2.Succeeded || st2.RenewalStatus != "cancelled" {
		t.Fatalf("expected succeeded + cancelled renewal, got %+v", st2)
	}

	// Verify exact same X-Redemption-Device used across all stateful calls
	if len(seenDevices) != 1 {
		t.Fatalf("expected exactly 1 stable device ID across lifecycle, got %v", seenDevices)
	}

	// Verify zero persistence of raw credentials or Stripe clientSecret in DB
	var rec model.CardRedemption
	if err := svc.db.Where("card_id = ?", card.ID).First(&rec).Error; err != nil {
		t.Fatalf("load rec: %v", err)
	}
	rawRow, _ := json.Marshal(rec)
	if strings.Contains(string(rawRow), "SECRET-SESSION-TOKEN-XYZ") || strings.Contains(string(rawRow), "pi_secret_ephemeral_999") {
		t.Fatalf("sensitive credential or clientSecret leaked into DB row: %s", string(rawRow))
	}
}

func TestDirectRedeemClaudeAndGeminiDirectCredentialFlows(t *testing.T) {
	var (
		mu       sync.Mutex
		redeems  []map[string]interface{}
		prefHits int
	)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/cdk/preview":
			var req map[string]string
			_ = json.Unmarshal(body, &req)
			prod := "claude"
			if strings.Contains(req["code"], "GEMINI") {
				prod = "gemini"
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"redemption_token": "rtok_" + prod,
					"expires_in":       900,
					"product":          prod,
					"plan":             prod + "_pro",
				},
			})
		case "/api/v1/cdk/preflight":
			mu.Lock()
			prefHits++
			mu.Unlock()
			// Claude preflight returns no preflight_token
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"eligible":      true,
					"account_email": "bob@claude.test",
				},
			})
		case "/api/v1/cdk/redeem":
			var req map[string]interface{}
			_ = json.Unmarshal(body, &req)
			mu.Lock()
			redeems = append(redeems, req)
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{"id": 901, "status": "queued", "stage": "cdk_accepted"},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	svc, _, _ := operationsFixture(t)
	svc.cdkHTTP = upstream.Client()
	_ = svc.UpdateSettings(map[string]string{"cdk_redeem_mode": "self_hosted", "cdk_redeem_base_url": upstream.URL})

	ctx := context.Background()

	// Claude: preflight runs without token, /redeem sends credential
	orderC, cardC := setupDirectRedeemOrder(t, svc, "Claude Pro", "claude", "CDK-CLAUDE-1", 0)
	if _, err := svc.RedeemStartPreview(ctx, orderC.OrderNo, orderC.Contact, cardC.ID); err != nil {
		t.Fatalf("claude preview: %v", err)
	}
	pfC, err := svc.RedeemPreflight(ctx, orderC.OrderNo, orderC.Contact, cardC.ID, "sk-ant-sid01-demo")
	if err != nil || pfC.RequiresPreflightToken || !pfC.Eligible {
		t.Fatalf("unexpected claude preflight: %+v err=%v", pfC, err)
	}
	if _, err := svc.RedeemSubmit(ctx, orderC.OrderNo, orderC.Contact, cardC.ID, "", "sk-ant-sid01-demo"); err != nil {
		t.Fatalf("claude submit: %v", err)
	}

	// Gemini: skips preflight entirely, /redeem sends credential
	orderG, cardG := setupDirectRedeemOrder(t, svc, "Gemini Pro", "gemini", "CDK-GEMINI-1", 0)
	prevG, err := svc.RedeemStartPreview(ctx, orderG.OrderNo, orderG.Contact, cardG.ID)
	if err != nil || prevG.Redemption.SupportsPreflight {
		t.Fatalf("gemini should skip preflight: %+v err=%v", prevG, err)
	}
	pfG, err := svc.RedeemPreflight(ctx, orderG.OrderNo, orderG.Contact, cardG.ID, "google-cookie")
	if err != nil || !pfG.PreflightSkipped {
		t.Fatalf("expected gemini preflight skipped, got %+v err=%v", pfG, err)
	}
	if prefHits != 1 {
		t.Fatalf("expected preflight HTTP hit only once (for claude), got %d", prefHits)
	}
	if _, err := svc.RedeemSubmit(ctx, orderG.OrderNo, orderG.Contact, cardG.ID, "", "google-cookie"); err != nil {
		t.Fatalf("gemini submit: %v", err)
	}
	if len(redeems) != 2 {
		t.Fatalf("expected 2 redeem payloads, got %d", len(redeems))
	}
	for i, p := range redeems {
		if _, hasTok := p["preflight_token"]; hasTok {
			t.Fatalf("payload %d must not include preflight_token: %+v", i, p)
		}
		if _, hasCred := p["credential"]; !hasCred {
			t.Fatalf("payload %d must include credential: %+v", i, p)
		}
	}
}

func TestAfterSalesRefundAndReplaceGuard(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/lookup/cdk" {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"cdk_code":      r.URL.Query().Get("code"),
				"status":        "used",
				"used":          true,
				"can_resubmit":  false,
				"account_email": "used@customer.test",
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer upstream.Close()

	svc, _, _ := operationsFixture(t)
	svc.cdkHTTP = upstream.Client()
	_ = svc.UpdateSettings(map[string]string{"cdk_redeem_mode": "self_hosted", "cdk_redeem_base_url": upstream.URL})

	order, card := setupDirectRedeemOrder(t, svc, "ChatGPT Plus Guard", "gpt", "CDK-USED-99", 0)
	ctx := context.Background()

	// Without force, both ReplaceCard and DeliveredRefund must be blocked by live lookup guard
	if _, err := svc.ReplaceCardWithOptions(ctx, order.OrderNo, card.ID, "客户反馈异常", false); err == nil || !strings.Contains(err.Error(), "拦截操作") {
		t.Fatalf("expected ReplaceCard to be blocked by redeem guard, got err=%v", err)
	}
	if _, err := svc.DeliveredRefundWithOptions(ctx, order.OrderNo, "客户申请退款", "ref-123456", true, false); err == nil || !strings.Contains(err.Error(), "拦截操作") {
		t.Fatalf("expected DeliveredRefund to be blocked by redeem guard, got err=%v", err)
	}

	// With explicit force=true, ReplaceCard succeeds
	if _, err := svc.ReplaceCardWithOptions(ctx, order.OrderNo, card.ID, "人工核实后强制换卡", true); err != nil {
		t.Fatalf("expected forced ReplaceCard to succeed, got %v", err)
	}
	// And forced DeliveredRefund succeeds
	if _, err := svc.DeliveredRefundWithOptions(ctx, order.OrderNo, "人工核实后强制退款", "ref-force-999", true, true); err != nil {
		t.Fatalf("expected forced DeliveredRefund to succeed, got %v", err)
	}
}

func TestUnredeemedReminderAndBrandedHTMLEmails(t *testing.T) {
	svc, _, _ := operationsFixture(t)

	var (
		mu       sync.Mutex
		sentReqs []map[string]interface{}
	)
	oldClient := notificationHTTP
	notificationHTTP = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			raw, _ := io.ReadAll(req.Body)
			var payload map[string]interface{}
			_ = json.Unmarshal(raw, &payload)
			mu.Lock()
			sentReqs = append(sentReqs, payload)
			mu.Unlock()
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"id":"em_test_1"}`)),
				Header:     make(http.Header),
			}, nil
		}),
	}
	defer func() { notificationHTTP = oldClient }()

	if err := svc.UpdateSettings(map[string]string{
		"site_url":                   "https://shop.popopu.cc",
		"site_name":                  `Popo <Shop>`,
		"resend_enabled":             "true",
		"resend_api_key":             "re_test_key",
		"resend_from":                "orders@popopu.cc",
		"cdk_reminder_enabled":       "true",
		"cdk_reminder_delay_minutes": "15",
	}); err != nil {
		t.Fatalf("settings: %v", err)
	}

	order, _ := setupDirectRedeemOrder(t, svc, "ChatGPT Plus 提醒测试", "gpt", "CDK-REMIND-1", 25*time.Minute)

	// Sweep queues exactly one unredeemed reminder and deduplicates repeat sweeps
	if n := svc.QueueUnredeemedReminders(); n != 1 {
		t.Fatalf("expected 1 queued reminder, got %d", n)
	}
	if n := svc.QueueUnredeemedReminders(); n != 0 {
		t.Fatalf("expected 0 queued reminders on second sweep, got %d", n)
	}

	// Process both delivery_email (from MarkPaid) and redeem_reminder
	svc.ProcessNotifications(context.Background())

	mu.Lock()
	defer mu.Unlock()
	if len(sentReqs) != 2 {
		t.Fatalf("expected 2 emails (delivery + reminder), got %d", len(sentReqs))
	}
	expectedLink := "https://shop.popopu.cc/orders?order_no=" + order.OrderNo
	for idx, p := range sentReqs {
		htmlStr, _ := p["html"].(string)
		textStr, _ := p["text"].(string)
		if htmlStr == "" || textStr == "" {
			t.Fatalf("email %d missing html or text", idx)
		}
		if !strings.Contains(htmlStr, expectedLink) {
			t.Fatalf("email %d HTML missing order link %s", idx, expectedLink)
		}
		if strings.Contains(htmlStr, "Popo <Shop>") {
			t.Fatalf("email %d HTML did not escape site_name!", idx)
		}
		if !strings.Contains(htmlStr, "Popo &lt;Shop&gt;") {
			t.Fatalf("email %d HTML missing escaped site_name", idx)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDirectRedeemRetryAndIdempotencySafety(t *testing.T) {
	var (
		mu          sync.Mutex
		redeemReqs  []map[string]interface{}
		redeemCount int
	)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/cdk/preview":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"redemption_token": "rtok_retry_1",
					"expires_in":       900,
					"product":          "gemini",
					"plan":             "gemini_pro",
				},
			})
		case "/api/v1/cdk/redeem":
			var req map[string]interface{}
			_ = json.Unmarshal(body, &req)
			mu.Lock()
			redeemCount++
			call := redeemCount
			redeemReqs = append(redeemReqs, req)
			mu.Unlock()
			if call == 1 {
				// First submit gets accepted, then fails later with unused CDK
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"code": 0,
					"data": map[string]interface{}{"id": 701, "status": "declined", "stage": "failed", "cdk_status": "unused"},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{"id": 702, "status": "awaiting_card", "stage": "cdk_accepted"},
			})
		case "/api/v1/cdk/result":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"order": map[string]interface{}{
						"id":           701,
						"status":       "declined",
						"cdk_status":   "unused",
						"can_resubmit": true,
					},
				},
			})
		case "/api/v1/lookup/cdk":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"cdk_code":     r.URL.Query().Get("code"),
				"status":       "unused",
				"used":         false,
				"can_resubmit": true,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	svc, _, _ := operationsFixture(t)
	svc.cdkHTTP = upstream.Client()
	_ = svc.UpdateSettings(map[string]string{"cdk_redeem_mode": "self_hosted", "cdk_redeem_base_url": upstream.URL})

	order, card := setupDirectRedeemOrder(t, svc, "Gemini Retry Test", "gemini", "CDK-RETRY-1", 0)
	ctx := context.Background()

	if _, err := svc.RedeemStartPreview(ctx, order.OrderNo, order.Contact, card.ID); err != nil {
		t.Fatalf("preview: %v", err)
	}
	v1, err := svc.RedeemSubmit(ctx, order.OrderNo, order.Contact, card.ID, "", "cookie-1")
	if err != nil {
		t.Fatalf("submit 1: %v", err)
	}
	if v1.Status != "declined" {
		t.Fatalf("expected declined, got %+v", v1)
	}
	// Sync confirms cdk_status == "unused" & can_resubmit == true
	vSync, err := svc.RedeemSyncStatus(ctx, order.OrderNo, order.Contact, card.ID)
	if err != nil || !vSync.CanResubmit {
		t.Fatalf("expected can_resubmit=true after sync, got %+v err=%v", vSync, err)
	}
	// Retry allocates AttemptNo=2 with a new ClientRequestID
	v2, err := svc.RedeemSubmit(ctx, order.OrderNo, order.Contact, card.ID, "", "cookie-2")
	if err != nil {
		t.Fatalf("submit 2: %v", err)
	}
	if v2.AttemptNo != 2 || !v2.InProgress {
		t.Fatalf("expected attempt 2 in progress, got %+v", v2)
	}
	if len(redeemReqs) != 2 || redeemReqs[0]["client_request_id"] == redeemReqs[1]["client_request_id"] {
		t.Fatalf("expected distinct client_request_id across new attempt: %+v", redeemReqs)
	}
}

func TestDirectRedeemRichPreflightAndBillingEnrichment(t *testing.T) {
	expires := time.Now().Add(29*24*time.Hour + 2*time.Hour).UTC().Truncate(time.Second)
	paidAt := time.Now().Add(-24 * time.Hour).UTC().Truncate(time.Second)
	billingHits := 0

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/cdk/preview":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"redemption_token": "rtok_rich_1",
					"expires_in":       900,
					"plan":             "plus",
					"product":          "gpt",
				},
			})
		case "/api/v1/cdk/preflight":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"warnings": []map[string]interface{}{
					{
						"code":    "GPT_SESSION_INCOMPLETE",
						"missing": []string{"statsigContext"},
						"message": "missing statsigContext",
					},
				},
				"data": map[string]interface{}{
					"email":                "yngozze3588928@outlook.com",
					"currentPlan":          "plus",
					"preflight_token":      "pftok_rich_1",
					"preflight_expires_at": time.Now().Add(10 * time.Minute).UTC().Format(time.RFC3339),
					"payment_country":      "PH",
					"payment_currency":     "PHP",
					"blocking_reason":      "帐号已有 Plus 或更高套餐，当前周期至 2027-01-23 03:59:28 并会自动续费，取消并到期前不能重复购买。",
					"payment_method": map[string]interface{}{
						"brand":     "visa",
						"last4":     "6183",
						"exp_month": 11,
						"exp_year":  2031,
					},
					"promotions": map[string]interface{}{
						"plus_half": map[string]interface{}{
							"kind":     "half_price",
							"eligible": false,
						},
					},
					"quotes": map[string]interface{}{
						"plus": map[string]interface{}{
							"country":           "PH",
							"currency":          "PHP",
							"plan":              "plus",
							"amountMinor":       98214,
							"amountMajor":       982.14,
							"minorUnitExponent": 2,
						},
					},
				},
			})
		case "/api/v1/public/billing/check":
			billingHits++
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"summary": map[string]interface{}{
					"plan_type":                "plus",
					"has_active_subscription":  true,
					"will_renew":               true,
					"expires_at":               expires.Format(time.RFC3339),
					"purchase_origin_platform": "chatgpt_web",
					"billing_currency":         "PHP",
					"billing_period":           "monthly",
					"is_delinquent":            false,
				},
				"invoices": []map[string]interface{}{
					{
						"id":                 "in_123",
						"status":             "paid",
						"paid":               true,
						"currency":           "php",
						"amount_paid":        98214,
						"created":            paidAt.Unix(),
						"hosted_invoice_url": "https://invoice.stripe.com/i/acct_1/test_123",
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	svc, _, _ := operationsFixture(t)
	svc.cdkHTTP = upstream.Client()
	_ = svc.UpdateSettings(map[string]string{
		"cdk_redeem_mode":     "self_hosted",
		"cdk_redeem_base_url": upstream.URL,
	})

	order, card := setupDirectRedeemOrder(t, svc, "ChatGPT Plus 会员", "gpt", "CDK-RICH-1", 0)
	ctx := context.Background()

	if _, err := svc.RedeemStartPreview(ctx, order.OrderNo, order.Contact, card.ID); err != nil {
		t.Fatalf("preview: %v", err)
	}
	pf, err := svc.RedeemPreflight(ctx, order.OrderNo, order.Contact, card.ID, `{"sessionToken":"tok","user":{"email":"yngozze3588928@outlook.com"}}`)
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if billingHits != 1 {
		t.Fatalf("expected billing check enrichment call = 1, got %d", billingHits)
	}
	if pf.Eligible {
		t.Fatalf("expected eligible=false when blocking_reason is set")
	}
	if pf.CurrentPlan != "plus" || pf.AccountEmail != "yngozze3588928@outlook.com" {
		t.Fatalf("unexpected plan/email: %+v", pf)
	}
	if pf.PlanExpiresAt == nil || !pf.PlanExpiresAt.Equal(expires) {
		t.Fatalf("expected expires %v, got %v", expires, pf.PlanExpiresAt)
	}
	if pf.WillRenew == nil || !*pf.WillRenew {
		t.Fatalf("expected will_renew=true, got %v", pf.WillRenew)
	}
	if pf.SubscriptionSource != "chatgpt_web" {
		t.Fatalf("expected subscription_source=chatgpt_web, got %q", pf.SubscriptionSource)
	}
	if pf.PaymentMethod != "VISA **** 6183 · 卡片到期 11/2031" {
		t.Fatalf("unexpected payment_method: %q", pf.PaymentMethod)
	}
	if pf.PlusHalfEligible == nil || *pf.PlusHalfEligible != false || pf.PlusHalfNote != "该账号无半价资格" {
		t.Fatalf("unexpected plus half info: eligible=%v note=%q", pf.PlusHalfEligible, pf.PlusHalfNote)
	}
	if pf.LastPaymentAmount != "PHP 982.14" || pf.LastPaymentAt == nil || !pf.LastPaymentAt.Equal(paidAt) {
		t.Fatalf("unexpected last payment: amount=%q at=%v", pf.LastPaymentAmount, pf.LastPaymentAt)
	}
	if pf.InvoiceURL != "https://invoice.stripe.com/i/acct_1/test_123" {
		t.Fatalf("unexpected invoice_url: %q", pf.InvoiceURL)
	}
	if len(pf.Warnings) != 1 || !strings.Contains(pf.Warnings[0], "statsigContext") {
		t.Fatalf("expected structured GPT_SESSION_INCOMPLETE warning, got %v", pf.Warnings)
	}
	// Ensure DB only persists masked email, never full email
	var rec model.CardRedemption
	if err := svc.db.Where("card_id = ?", card.ID).First(&rec).Error; err != nil {
		t.Fatalf("load rec: %v", err)
	}
	if rec.AccountEmailMasked == "yngozze3588928@outlook.com" || !strings.Contains(rec.AccountEmailMasked, "*") {
		t.Fatalf("expected masked email in DB, got %q", rec.AccountEmailMasked)
	}
}

func TestSelfHostedCDKPopopuProtocolCookieFlatAndErrors(t *testing.T) {
	var (
		mu              sync.Mutex
		preflightCallNo int
		gotResultMethod string
		gotLookupMethod string
		gotIncludeDet   bool
	)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/cdk/preview":
			var req map[string]string
			_ = json.Unmarshal(body, &req)
			if req["code"] == "CDK-INVALID-400" {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"error": map[string]interface{}{
						"code":        "not_found",
						"message":     "The CDK request could not be completed.",
						"reason_code": "cdk_invalid_request",
					},
				})
				return
			}
			// Real cdk.popopu.cc sets HttpOnly session cookie and returns flat JSON without code/data wrapper.
			http.SetCookie(w, &http.Cookie{Name: "cdk_session", Value: "sess_popopu_xyz", Path: "/", HttpOnly: true})
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"redemption_token": "rtok_flat_1",
				"expires_at":       time.Now().Add(15 * time.Minute).UTC().Format(time.RFC3339),
				"product":          "gpt",
				"plan":             "plus",
				"plan_flow":        "gpt_plus_direct",
			})
		case "/api/v1/cdk/preflight":
			if !strings.Contains(r.Header.Get("Cookie"), "cdk_session=sess_popopu_xyz") {
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"error": map[string]interface{}{"code": "cdk_session_required", "message": "CDK session cookie required"},
				})
				return
			}
			var req struct {
				Credential struct {
					IncludeDetails bool `json:"include_details"`
				} `json:"credential"`
			}
			_ = json.Unmarshal(body, &req)
			mu.Lock()
			gotIncludeDet = req.Credential.IncludeDetails
			preflightCallNo++
			call := preflightCallNo
			mu.Unlock()
			if call == 1 {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"error": map[string]interface{}{
						"code":          "preflight_account_blocked",
						"blocking_code": "GPT_PLAN_ALREADY_ACTIVE",
						"message":       "Account already has active plan",
						"account_summary": map[string]interface{}{
							"masked_account": "al***@example.com",
							"plan":           "plus",
							"status":         "active",
						},
					},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"preflight_token":      "pftok_flat_2",
				"preflight_expires_at": time.Now().Add(10 * time.Minute).UTC().Format(time.RFC3339),
				"masked_account":       "bo***@example.com",
				"eligibility": map[string]interface{}{
					"allowed":       true,
					"current_plan":  "free",
					"current_state": "inactive",
				},
			})
		case "/api/v1/cdk/redeem":
			if !strings.Contains(r.Header.Get("Cookie"), "cdk_session=sess_popopu_xyz") {
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"error": map[string]interface{}{"code": "cdk_session_required", "message": "CDK session cookie required"},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"order": map[string]interface{}{
					"order_id": 888,
					"status":   "awaiting_card",
					"stage":    "cdk_accepted",
				},
			})
		case "/api/v1/cdk/result":
			mu.Lock()
			gotResultMethod = r.Method
			mu.Unlock()
			if r.Method != http.MethodPost || !strings.Contains(r.Header.Get("Cookie"), "cdk_session=sess_popopu_xyz") {
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"error": map[string]interface{}{"code": "cdk_session_required", "message": "CDK session cookie required"},
				})
				return
			}
			var req map[string]string
			_ = json.Unmarshal(body, &req)
			if req["token"] != "rtok_flat_1" {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"error": map[string]interface{}{"code": "redemption_token_mismatch", "message": "token mismatch"},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"order": map[string]interface{}{
					"order_id":       888,
					"status":         "completed",
					"stage":          "completed",
					"cdk_status":     "used",
					"renewal_status": "cancelled",
				},
			})
		case "/api/v1/lookup/cdk":
			mu.Lock()
			gotLookupMethod = r.Method
			mu.Unlock()
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"error": map[string]interface{}{
					"code":    "cdk_lookup_not_found",
					"message": "no local observation for this CDK",
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	svc, _, _ := operationsFixture(t)
	svc.cdkHTTP = upstream.Client()
	_ = svc.UpdateSettings(map[string]string{
		"cdk_redeem_mode":     "self_hosted",
		"cdk_redeem_base_url": upstream.URL,
	})
	ctx := context.Background()

	// 1. Nested error object on invalid CDK must return clear CDK not found message, not generic fallback.
	badOrder, badCard := setupDirectRedeemOrder(t, svc, "ChatGPT Plus Bad", "gpt", "CDK-INVALID-400", 0)
	if _, err := svc.RedeemStartPreview(ctx, badOrder.OrderNo, badOrder.Contact, badCard.ID); err == nil || !strings.Contains(err.Error(), "未被代充服务识别") {
		t.Fatalf("expected clear CDK not found error, got %v", err)
	}

	// 2. Full cookie-bound flat JSON lifecycle.
	order, card := setupDirectRedeemOrder(t, svc, "ChatGPT Plus Flat", "gpt", "CDK-FLAT-100", 0)
	prev, err := svc.RedeemStartPreview(ctx, order.OrderNo, order.Contact, card.ID)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if prev.Redemption.PlanKey != "plus" || prev.Redemption.ProductType != "gpt" {
		t.Fatalf("unexpected flat preview: %+v", prev.Redemption)
	}

	// Ensure cookie is persisted encrypted, never plaintext.
	var rec model.CardRedemption
	if err := svc.db.Where("card_id = ?", card.ID).First(&rec).Error; err != nil {
		t.Fatalf("load rec: %v", err)
	}
	if !strings.HasPrefix(rec.UpstreamCookie, "enc:v1:") || strings.Contains(rec.UpstreamCookie, "sess_popopu_xyz") {
		t.Fatalf("expected encrypted upstream cookie, got %q", rec.UpstreamCookie)
	}

	// First preflight returns structured preflight_account_blocked error -> converted into ineligible preflight view.
	pf1, err := svc.RedeemPreflight(ctx, order.OrderNo, order.Contact, card.ID, `{"sessionToken":"tok1"}`)
	if err != nil {
		t.Fatalf("blocked preflight should return structured view, got err: %v", err)
	}
	if pf1.Eligible || pf1.CurrentPlan != "plus" || pf1.AccountEmailMasked != "al***@example.com" || !strings.Contains(pf1.BlockingReason, "有效会员订阅") {
		t.Fatalf("unexpected blocked preflight view: %+v", pf1)
	}
	if !gotIncludeDet {
		t.Fatalf("expected include_details=true on GPT self_hosted preflight")
	}

	// Second preflight succeeds with flat JSON + eligibility.allowed=true.
	pf2, err := svc.RedeemPreflight(ctx, order.OrderNo, order.Contact, card.ID, `{"sessionToken":"tok2"}`)
	if err != nil || !pf2.Eligible || pf2.PreflightToken != "pftok_flat_2" || pf2.AccountEmailMasked != "bo***@example.com" {
		t.Fatalf("unexpected flat preflight 2: %+v err=%v", pf2, err)
	}

	// Redeem with nested {"order":{...}} response and session cookie.
	sub, err := svc.RedeemSubmit(ctx, order.OrderNo, order.Contact, card.ID, pf2.PreflightToken, "")
	if err != nil || !sub.InProgress || sub.Status != "awaiting_card" {
		t.Fatalf("unexpected flat submit: %+v err=%v", sub, err)
	}

	// Sync uses POST /api/v1/cdk/result with session cookie and POST /api/v1/lookup/cdk (404 cdk_lookup_not_found ignored gracefully).
	st, err := svc.RedeemSyncStatus(ctx, order.OrderNo, order.Contact, card.ID)
	if err != nil || !st.Succeeded || st.RenewalStatus != "cancelled" {
		t.Fatalf("unexpected flat sync: %+v err=%v", st, err)
	}
	if gotResultMethod != http.MethodPost || gotLookupMethod != http.MethodPost {
		t.Fatalf("expected POST for result & lookup on self_hosted, got result=%s lookup=%s", gotResultMethod, gotLookupMethod)
	}
}

func TestSelfHostedCDKTolerantStringIDsAndFlexibleFields(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/api/v1/cdk/preview":
			var req map[string]string
			_ = json.Unmarshal(body, &req)
			if req["code"] == "CDK-HTML-200" {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = w.Write([]byte("<!doctype html><html><body>Not an API endpoint</body></html>"))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			http.SetCookie(w, &http.Cookie{Name: "cdk_session", Value: "sess_flex_1", Path: "/", HttpOnly: true})
			// Upstream encodes 64-bit integer IDs/numbers as strings and uses non-string shapes for optional fields.
			_, _ = w.Write([]byte(`{
				"redemption_token": "rtok_flex_1",
				"expires_in": "900",
				"funding_cap_minor": "2000",
				"order_id": "9876543210123456",
				"plan": "plus",
				"plan_flow": "gpt_plus_direct",
				"product": "gpt",
				"status": 0,
				"notice": {"zh": "提示对象"}
			}`))
		case "/api/v1/cdk/preflight":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"preflight_token": "pftok_flex_1",
				"eligible": "true",
				"account_email": "flex@example.com",
				"current_plan": "free",
				"payment_method": "VISA **** 6183",
				"last_payment_amount_minor": "98214",
				"last_payment_currency": "PHP",
				"promotions": [],
				"quotes": []
			}`))
		case "/api/v1/cdk/redeem":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"order": {
					"order_id": "8888888888888888",
					"status": "awaiting_card",
					"stage": "cdk_accepted"
				}
			}`))
		case "/api/v1/cdk/result":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"order": {
					"id": "8888888888888888",
					"status": "completed",
					"stage": "completed",
					"cdk_status": "used"
				},
				"events": [
					{"stage": "cdk_accepted", "status": "awaiting_card", "message": "已受理", "created_at": 1735200000}
				]
			}`))
		case "/api/v1/lookup/cdk":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":"cdk_lookup_not_found","message":"not found"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	svc, _, _ := operationsFixture(t)
	svc.cdkHTTP = upstream.Client()
	_ = svc.UpdateSettings(map[string]string{
		"cdk_redeem_mode":     "self_hosted",
		"cdk_redeem_base_url": upstream.URL,
	})
	ctx := context.Background()

	// 1. Non-JSON HTML HTTP 200 response produces a clear configuration error instead of opaque parse failure.
	htmlOrder, htmlCard := setupDirectRedeemOrder(t, svc, "ChatGPT Plus HTML", "gpt", "CDK-HTML-200", 0)
	if _, err := svc.RedeemStartPreview(ctx, htmlOrder.OrderNo, htmlOrder.Contact, htmlCard.ID); err == nil || !strings.Contains(err.Error(), "非 JSON 响应") {
		t.Fatalf("expected non-JSON response error, got %v", err)
	}

	// 2. String-encoded int64 IDs/numbers, integer status, object notice, array promotions/quotes, string payment_method.
	order, card := setupDirectRedeemOrder(t, svc, "ChatGPT Plus Flex", "gpt", "CDK-FLEX-1", 0)
	prev, err := svc.RedeemStartPreview(ctx, order.OrderNo, order.Contact, card.ID)
	if err != nil {
		t.Fatalf("tolerant preview failed: %v", err)
	}
	if prev.FundingCapMinor != 2000 {
		t.Fatalf("expected FundingCapMinor=2000, got %d", prev.FundingCapMinor)
	}
	var rec model.CardRedemption
	if err := svc.db.Where("card_id = ?", card.ID).First(&rec).Error; err != nil {
		t.Fatalf("load rec: %v", err)
	}
	if rec.RemoteOrderID != 9876543210123456 {
		t.Fatalf("expected RemoteOrderID=9876543210123456, got %d", rec.RemoteOrderID)
	}

	pf, err := svc.RedeemPreflight(ctx, order.OrderNo, order.Contact, card.ID, `{"sessionToken":"tok_flex"}`)
	if err != nil {
		t.Fatalf("tolerant preflight failed: %v", err)
	}
	if !pf.Eligible || pf.PaymentMethod != "VISA **** 6183" || pf.LastPaymentAmount != "PHP 982.14" {
		t.Fatalf("unexpected tolerant preflight result: %+v", pf)
	}

	sub, err := svc.RedeemSubmit(ctx, order.OrderNo, order.Contact, card.ID, pf.PreflightToken, "")
	if err != nil {
		t.Fatalf("tolerant submit failed: %v", err)
	}
	if !sub.InProgress || sub.Status != "awaiting_card" {
		t.Fatalf("unexpected tolerant submit result: %+v", sub)
	}

	st, err := svc.RedeemSyncStatus(ctx, order.OrderNo, order.Contact, card.ID)
	if err != nil {
		t.Fatalf("tolerant sync failed: %v", err)
	}
	if !st.Succeeded || len(st.Events) != 1 || st.Events[0].CreatedAt != "1735200000" {
		t.Fatalf("unexpected tolerant sync result: %+v", st)
	}
	if err := svc.db.Where("card_id = ?", card.ID).First(&rec).Error; err != nil {
		t.Fatalf("reload rec: %v", err)
	}
	if rec.RemoteOrderID != 8888888888888888 {
		t.Fatalf("expected updated RemoteOrderID=8888888888888888, got %d", rec.RemoteOrderID)
	}
}

func TestDirectRedeemEmptyMessagesAndPublicEventsDoNotShowFalseError(t *testing.T) {
	var (
		mu          sync.Mutex
		resultCalls int
	)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/cdk/preview":
			http.SetCookie(w, &http.Cookie{Name: "cdk_session", Value: "sess_go_1", Path: "/", HttpOnly: true})
			_, _ = w.Write([]byte(`{
				"redemption_token": "rtok_go_1",
				"expires_in": 900,
				"product": "gpt",
				"plan": "go",
				"plan_flow": "direct",
				"error": false
			}`))
		case "/api/v1/cdk/preflight":
			_, _ = w.Write([]byte(`{
				"preflight_token": "pftok_go_1",
				"eligible": true,
				"account_email": "yu12345@gmail.com",
				"current_plan": "free",
				"error": {}
			}`))
		case "/api/v1/cdk/redeem":
			// Real cdk.popopu.cc returns no "message" field on success.
			_, _ = w.Write([]byte(`{
				"order": {
					"order_id": 1703825,
					"status": "awaiting_card",
					"stage": "cdk_accepted"
				}
			}`))
		case "/api/v1/cdk/result":
			mu.Lock()
			resultCalls++
			call := resultCalls
			mu.Unlock()
			if call == 1 {
				// Real cdk.popopu.cc events use public_message / public_code instead of message / stage.
				_, _ = w.Write([]byte(`{
					"order": {
						"order_id": 1703825,
						"status": "running",
						"stage": "dispatching",
						"account_email": "yu12345@gmail.com"
					},
					"events": [
						{"public_code": "cdk_accepted", "public_message": "卡密已核验并入队", "created_at": "2026-12-26T05:52:30Z"},
						{"public_code": "", "public_message": "", "created_at": "2026-12-26T05:52:31Z"},
						{"public_code": "dispatching", "public_message": "正在开通 ChatGPT Go", "created_at": "2026-12-26T05:52:35Z"}
					]
				}`))
				return
			}
			_, _ = w.Write([]byte(`{
				"order": {
					"order_id": 1703825,
					"status": "completed",
					"stage": "done",
					"cdk_status": "unknown",
					"account_email": "yu12345@gmail.com"
				},
				"events": [
					{"public_code": "done", "public_message": "会员已成功开通", "created_at": "2026-12-26T05:53:05Z"}
				]
			}`))
		case "/api/v1/lookup/cdk":
			_, _ = w.Write([]byte(`{
				"cdk_code": "CDK-GO-1703825",
				"status": "unknown",
				"used": false,
				"can_resubmit": false
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	svc, _, _ := operationsFixture(t)
	svc.cdkHTTP = upstream.Client()
	_ = svc.UpdateSettings(map[string]string{
		"cdk_redeem_mode":     "self_hosted",
		"cdk_redeem_base_url": upstream.URL,
	})
	ctx := context.Background()

	order, card := setupDirectRedeemOrder(t, svc, "ChatGPT Go 一个月(菲区)", "gpt", "CDK-GO-1703825", 0)
	if _, err := svc.RedeemStartPreview(ctx, order.OrderNo, order.Contact, card.ID); err != nil {
		t.Fatalf("preview with error:false failed: %v", err)
	}
	pf, err := svc.RedeemPreflight(ctx, order.OrderNo, order.Contact, card.ID, `{"sessionToken":"tok_go"}`)
	if err != nil {
		t.Fatalf("preflight with error:{} failed: %v", err)
	}

	// Submit with empty upstream message must show clean queued copy, NEVER error fallback.
	sub, err := svc.RedeemSubmit(ctx, order.OrderNo, order.Contact, card.ID, pf.PreflightToken, "")
	if err != nil {
		t.Fatalf("submit failed: %v", err)
	}
	if strings.Contains(sub.LastMessage, "未通过") || sub.LastMessage != "已受理充值任务，正在排队处理" {
		t.Fatalf("unexpected submit last_message: %q", sub.LastMessage)
	}

	// In-progress poll must parse public_message/public_code and drop empty events without generating false errors.
	st1, err := svc.RedeemSyncStatus(ctx, order.OrderNo, order.Contact, card.ID)
	if err != nil {
		t.Fatalf("sync 1 failed: %v", err)
	}
	if len(st1.Events) != 2 {
		t.Fatalf("expected 2 non-empty events, got %d: %+v", len(st1.Events), st1.Events)
	}
	if st1.Events[0].Stage != "cdk_accepted" || st1.Events[0].Message != "卡密已核验并入队" {
		t.Fatalf("unexpected event 0: %+v", st1.Events[0])
	}
	if st1.LastMessage != "正在开通 ChatGPT Go" || strings.Contains(st1.LastMessage, "未通过") {
		t.Fatalf("unexpected in-progress last_message: %q", st1.LastMessage)
	}

	// Completed poll must preserve succeeded state, normalize unknown cdk_status to used, and show clean success message.
	st2, err := svc.RedeemSyncStatus(ctx, order.OrderNo, order.Contact, card.ID)
	if err != nil {
		t.Fatalf("sync 2 failed: %v", err)
	}
	if !st2.Succeeded || st2.CDKStatus != "used" || st2.CanResubmit {
		t.Fatalf("unexpected completed state: %+v", st2)
	}
	if st2.LastMessage != "会员已成功开通" || strings.Contains(st2.LastMessage, "未通过") {
		t.Fatalf("unexpected completed last_message: %q", st2.LastMessage)
	}
}

func TestDirectRedeemRetryAfterFailureAndMaskFundingMessage(t *testing.T) {
	var (
		mu          sync.Mutex
		previewHits int
		redeemReqs  []map[string]interface{}
	)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/cdk/preview":
			mu.Lock()
			previewHits++
			hit := previewHits
			mu.Unlock()
			http.SetCookie(w, &http.Cookie{Name: "cdk_session", Value: "sess_retry_" + string(rune('0'+hit)), Path: "/", HttpOnly: true})
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"redemption_token": "rtok_retry_attempt_" + string(rune('0'+hit)),
				"expires_in":       900,
				"product":          "gpt",
				"plan":             "plus",
				"plan_flow":        "direct",
			})
		case "/api/v1/cdk/preflight":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"preflight_token": "pftok_retry_ok",
				"eligible":        true,
				"account_email":   "retry@example.com",
				"current_plan":    "free",
			})
		case "/api/v1/cdk/redeem":
			var req map[string]interface{}
			_ = json.Unmarshal(body, &req)
			mu.Lock()
			redeemReqs = append(redeemReqs, req)
			n := len(redeemReqs)
			mu.Unlock()
			if n == 1 {
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"order": map[string]interface{}{
						"order_id": 2001,
						"status":   "awaiting_card",
						"stage":    "cdk_accepted",
					},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"order": map[string]interface{}{
					"order_id": 2002,
					"status":   "completed",
					"stage":    "done",
					"cdk_status": "used",
				},
			})
		case "/api/v1/cdk/result":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"order": map[string]interface{}{
					"order_id":        2001,
					"status":          "failed",
					"stage":           "funding_pending",
					"cdk_status":      "unknown",
					"failure_message": "平台可用余额或CDK资金授权不足，无法为该卡注资",
				},
				"events": []map[string]string{
					{"public_code": "funding_failed", "public_message": "平台可用余额或CDK资金授权不足", "created_at": "2026-12-27T10:00:00Z"},
				},
			})
		case "/api/v1/lookup/cdk":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"cdk_code":     "CDK-RETRY-FUNDING-1",
				"status":       "unknown",
				"used":         false,
				"can_resubmit": false,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	svc, _, _ := operationsFixture(t)
	svc.cdkHTTP = upstream.Client()
	_ = svc.UpdateSettings(map[string]string{
		"cdk_redeem_mode":     "self_hosted",
		"cdk_redeem_base_url": upstream.URL,
	})
	ctx := context.Background()

	order, card := setupDirectRedeemOrder(t, svc, "ChatGPT Plus", "gpt", "CDK-RETRY-FUNDING-1", 0)

	// Attempt 1: preview -> preflight -> submit -> sync fails with internal funding error
	if _, err := svc.RedeemStartPreview(ctx, order.OrderNo, order.Contact, card.ID); err != nil {
		t.Fatalf("attempt 1 preview: %v", err)
	}
	pf1, err := svc.RedeemPreflight(ctx, order.OrderNo, order.Contact, card.ID, `{"sessionToken":"tok1"}`)
	if err != nil {
		t.Fatalf("attempt 1 preflight: %v", err)
	}
	if _, err := svc.RedeemSubmit(ctx, order.OrderNo, order.Contact, card.ID, pf1.PreflightToken, ""); err != nil {
		t.Fatalf("attempt 1 submit: %v", err)
	}
	failedView, err := svc.RedeemSyncStatus(ctx, order.OrderNo, order.Contact, card.ID)
	if err != nil {
		t.Fatalf("attempt 1 sync: %v", err)
	}
	if failedView.Status != "failed" || !failedView.CanResubmit {
		t.Fatalf("expected failed card to remain retryable (can_resubmit=true), got %+v", failedView)
	}
	if strings.Contains(failedView.LastMessage, "余额") || strings.Contains(failedView.LastMessage, "资金授权") {
		t.Fatalf("internal merchant funding message leaked in last_message: %q", failedView.LastMessage)
	}
	if failedView.LastMessage != customerChannelBusyMessage {
		t.Fatalf("expected customer-safe busy message, got %q", failedView.LastMessage)
	}
	for _, ev := range failedView.Events {
		if strings.Contains(string(ev.Message), "余额") || strings.Contains(string(ev.Message), "资金授权") {
			t.Fatalf("internal merchant funding message leaked in event: %+v", ev)
		}
	}

	// Attempt 2: re-preview resets failed status -> unredeemed, increments attempt_no -> 2, and succeeds on submit
	retryPrev, err := svc.RedeemStartPreview(ctx, order.OrderNo, order.Contact, card.ID)
	if err != nil {
		t.Fatalf("attempt 2 re-preview: %v", err)
	}
	if retryPrev.Redemption.Status != "unredeemed" || retryPrev.Redemption.AttemptNo != 2 || retryPrev.AlreadyActive {
		t.Fatalf("re-preview must reset failed state for retry, got %+v", retryPrev)
	}
	// Repeating preview before submitting must not double-increment attempt_no
	retryPrev2, err := svc.RedeemStartPreview(ctx, order.OrderNo, order.Contact, card.ID)
	if err != nil || retryPrev2.Redemption.AttemptNo != 2 {
		t.Fatalf("second preview before submit should keep attempt_no=2, got %+v err=%v", retryPrev2, err)
	}

	pf2, err := svc.RedeemPreflight(ctx, order.OrderNo, order.Contact, card.ID, `{"sessionToken":"tok2"}`)
	if err != nil {
		t.Fatalf("attempt 2 preflight: %v", err)
	}
	doneView, err := svc.RedeemSubmit(ctx, order.OrderNo, order.Contact, card.ID, pf2.PreflightToken, "")
	if err != nil {
		t.Fatalf("attempt 2 submit: %v", err)
	}
	if !doneView.Succeeded || doneView.AttemptNo != 2 {
		t.Fatalf("expected attempt 2 to succeed, got %+v", doneView)
	}
	if len(redeemReqs) != 2 || redeemReqs[0]["client_request_id"] == redeemReqs[1]["client_request_id"] {
		t.Fatalf("expected distinct client_request_id on retry attempt: %+v", redeemReqs)
	}

	// Also verify legacy DB rows containing raw funding messages are scrubbed on customer read
	if err := svc.db.Model(&model.CardRedemption{}).Where("card_id = ?", card.ID).Updates(map[string]interface{}{
		"last_message": "平台可用余额或CDK资金授权不足",
		"events_json":  `[{"stage":"funding","status":"failed","message":"平台可用余额或CDK资金授权不足","created_at":"2026-12-27T10:00:00Z"}]`,
	}).Error; err != nil {
		t.Fatalf("seed legacy message: %v", err)
	}
	views, err := svc.OrderCardRedemptions(order.ID, false)
	if err != nil || len(views) != 1 {
		t.Fatalf("load customer views: %v", err)
	}
	if strings.Contains(views[0].LastMessage, "余额") || strings.Contains(views[0].LastMessage, "资金授权") {
		t.Fatalf("legacy funding message leaked to customer: %q", views[0].LastMessage)
	}
	if len(views[0].Events) == 1 && (strings.Contains(string(views[0].Events[0].Message), "余额") || strings.Contains(string(views[0].Events[0].Message), "资金授权")) {
		t.Fatalf("legacy funding event leaked to customer: %+v", views[0].Events[0])
	}
}
