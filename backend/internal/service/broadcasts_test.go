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

	"github.com/wybo/backend/internal/model"
)

func TestSubscriptionsTelegramAndEmailBroadcasts(t *testing.T) {
	var (
		mu       sync.Mutex
		tgReqs   []map[string]interface{}
		mailReqs []map[string]interface{}
	)

	tgServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload map[string]interface{}
		_ = json.Unmarshal(body, &payload)
		mu.Lock()
		tgReqs = append(tgReqs, payload)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "result": map[string]int{"message_id": 101}})
	}))
	defer tgServer.Close()

	origNotifHTTP := notificationHTTP
	defer func() { notificationHTTP = origNotifHTTP }()
	notificationHTTP = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			body, _ := io.ReadAll(req.Body)
			var payload map[string]interface{}
			_ = json.Unmarshal(body, &payload)
			mu.Lock()
			mailReqs = append(mailReqs, payload)
			mu.Unlock()
			return &http.Response{
				StatusCode: 200,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"id":"em_123"}`)),
			}, nil
		}),
	}

	svc, _, _ := operationsFixture(t)
	svc.tgHTTP = tgServer.Client()
	svc.tgAPIBase = tgServer.URL

	if err := svc.UpdateSettings(map[string]string{
		"site_name":            "泡泡铺",
		"site_url":             "https://popopu.cc",
		"resend_enabled":       "true",
		"resend_api_key":       "re_test_broadcast",
		"resend_from":          "news@popopu.cc",
		"tg_channel_enabled":   "true",
		"tg_channel_bot_token": "123456:TEST_BOT_TOKEN",
		"tg_channel_chat_id":   "@popopu_news",
		"tg_channel_url":       "https://t.me/popopu_news",
	}); err != nil {
		t.Fatalf("update settings: %v", err)
	}

	// Verify bot token is encrypted & masked
	settingsMap, err := svc.GetSettings()
	if err != nil || settingsMap["tg_channel_bot_token"] != maskedSecret {
		t.Fatalf("expected masked tg bot token, got %q err=%v", settingsMap["tg_channel_bot_token"], err)
	}
	if svc.SiteInfo()["tg_channel_url"] != "https://t.me/popopu_news" {
		t.Fatalf("expected public tg_channel_url in SiteInfo, got %+v", svc.SiteInfo())
	}

	cat, err := svc.CreateCategory("AI 新品", 0)
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	p1 := &model.Product{CategoryID: cat.ID, Name: "Gemini AI Pro · 2TB", PriceCents: 9800, DeliveryMode: model.DeliveryAuto, DirectRedeem: true, IsNew: true, Featured: true, Stock: 15, Enabled: true}
	if err := svc.CreateProduct(p1); err != nil {
		t.Fatalf("create product: %v", err)
	}

	// Subscriptions & unsubscribe compliance
	subAll, err := svc.SubscribeProductAlert("Alice@Example.com", "all", 0)
	if err != nil || subAll.Email != "alice@example.com" || !subAll.Active {
		t.Fatalf("subscribe all failed: %+v err=%v", subAll, err)
	}
	subRestock, err := svc.SubscribeProductAlert("bob@example.com", "restock", p1.ID)
	if err != nil || subRestock.ProductID != p1.ID {
		t.Fatalf("subscribe restock failed: %+v err=%v", subRestock, err)
	}
	subOptOut, err := svc.SubscribeProductAlert("optout@example.com", "all", 0)
	if err != nil {
		t.Fatalf("subscribe optout: %v", err)
	}
	if email, err := svc.UnsubscribeProductAlert(subOptOut.UnsubToken); err != nil || email != "optout@example.com" {
		t.Fatalf("unsubscribe failed: %q err=%v", email, err)
	}

	// Seed completed buyer order (including opted-out buyer who must NOT receive broadcasts)
	for _, em := range []string{"buyer@example.com", "optout@example.com"} {
		if err := svc.db.Create(&model.Order{
			OrderNo:    "ORD-" + em,
			Status:     model.OrderCompleted,
			TotalCents: 9800,
			Contact:    em,
			Email:      em,
		}).Error; err != nil {
			t.Fatalf("seed order: %v", err)
		}
	}

	ctx := context.Background()

	// 1. Test Telegram channel + broadcast
	if err := svc.TestTelegramChannel(ctx); err != nil {
		t.Fatalf("test tg channel: %v", err)
	}
	tgRec, err := svc.BroadcastTelegram(ctx, 1, BroadcastReq{
		Kind:       "new_arrival",
		Title:      "Gemini AI Pro 重磅上新",
		Summary:    "附浏览器插件一键取 Cookie 直充",
		ProductIDs: []uint{p1.ID},
	})
	if err != nil || tgRec.Status != "completed" || tgRec.SentCount != 1 {
		t.Fatalf("tg broadcast failed: %+v err=%v", tgRec, err)
	}
	if len(tgReqs) != 2 {
		t.Fatalf("expected 2 tg API calls, got %d", len(tgReqs))
	}
	text, _ := tgReqs[1]["text"].(string)
	if !strings.Contains(text, "Gemini AI Pro") || !strings.Contains(text, "https://popopu.cc/p/") {
		t.Fatalf("unexpected tg message body: %s", text)
	}

	// 2. Test Email broadcast to subscribers + buyers (must include alice, bob, buyer; must EXCLUDE optout!)
	emRec, err := svc.BroadcastEmail(ctx, 1, BroadcastReq{
		Kind:        "new_arrival",
		Title:       "泡泡铺上新速报",
		Summary:     "全新 Gemini 直充上架",
		ProductIDs:  []uint{p1.ID},
		TargetScope: "subscribers_and_buyers",
	})
	if err != nil || emRec.SentCount != 3 || emRec.FailedCount != 0 {
		t.Fatalf("email broadcast failed: %+v err=%v", emRec, err)
	}
	sentTo := map[string]bool{}
	for _, req := range mailReqs {
		toList, _ := req["to"].([]interface{})
		if len(toList) == 1 {
			addr, _ := toList[0].(string)
			sentTo[addr] = true
		}
		htmlBody, _ := req["html"].(string)
		if !strings.Contains(htmlBody, "/api/v1/subscriptions/unsubscribe?token=") || !strings.Contains(htmlBody, "Gemini AI Pro") {
			t.Fatalf("email HTML missing unsubscribe link or product name")
		}
	}
	if !sentTo["alice@example.com"] || !sentTo["bob@example.com"] || !sentTo["buyer@example.com"] || sentTo["optout@example.com"] {
		t.Fatalf("unexpected recipient set: %+v", sentTo)
	}

	// 3. Overview counts & history
	ov, err := svc.BroadcastOverview()
	if err != nil {
		t.Fatalf("overview: %v", err)
	}
	if ov["tg_channel_enabled"] != true || ov["resend_enabled"] != true {
		t.Fatalf("unexpected overview channel flags: %+v", ov)
	}
}
