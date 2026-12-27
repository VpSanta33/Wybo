package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/wybo/backend/internal/model"
	"gorm.io/gorm"
)

const (
	defaultTelegramAPIBase = "https://api.telegram.org"
	maxBroadcastRecipients = 500
)

var telegramHTTP = &http.Client{Timeout: 15 * time.Second}

func randomUnsubToken() string {
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func normalizeSubscriberEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" || len(email) > 128 {
		return "", errors.New("请填写有效的邮箱地址")
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || strings.ToLower(addr.Address) != email || !strings.Contains(email, ".") {
		return "", errors.New("邮箱格式不正确，请核对后重试")
	}
	return email, nil
}

// SubscribeProductAlert creates or reactivates a customer email subscription for new arrivals or product restock.
func (s *Service) SubscribeProductAlert(rawEmail, kind string, productID uint) (*model.ProductSubscriber, error) {
	email, err := normalizeSubscriberEmail(rawEmail)
	if err != nil {
		return nil, err
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind != "restock" {
		kind = "all"
		productID = 0
	} else {
		if productID == 0 {
			return nil, errors.New("请选择需要到货提醒的商品")
		}
		var p model.Product
		if err := s.db.Where("id = ? AND enabled = ?", productID, true).First(&p).Error; err != nil {
			return nil, errors.New("目标商品不存在或已下架")
		}
	}

	var existing model.ProductSubscriber
	err = s.db.Where("email = ? AND kind = ? AND product_id = ?", email, kind, productID).First(&existing).Error
	if err == nil {
		if !existing.Active {
			if err := s.db.Model(&existing).Updates(map[string]interface{}{"active": true}).Error; err != nil {
				return nil, err
			}
			existing.Active = true
		}
		return &existing, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	sub := model.ProductSubscriber{
		Email:      email,
		Kind:       kind,
		ProductID:  productID,
		UnsubToken: randomUnsubToken(),
		Active:     true,
	}
	if err := s.db.Create(&sub).Error; err != nil {
		return nil, err
	}
	return &sub, nil
}

// UnsubscribeProductAlert disables all subscriptions matching the subscriber's email via their unsub token.
func (s *Service) UnsubscribeProductAlert(token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" || len(token) > 64 {
		return "", errors.New("退订链接无效或已过期")
	}
	var sub model.ProductSubscriber
	if err := s.db.Where("unsub_token = ?", token).First(&sub).Error; err != nil {
		return "", errors.New("未找到对应的订阅记录，可能已退订")
	}
	if err := s.db.Model(&model.ProductSubscriber{}).Where("email = ?", sub.Email).Update("active", false).Error; err != nil {
		return "", err
	}
	return sub.Email, nil
}

func (s *Service) telegramClient() (*http.Client, string) {
	client := s.tgHTTP
	if client == nil {
		client = telegramHTTP
	}
	base := strings.TrimRight(strings.TrimSpace(s.tgAPIBase), "/")
	if base == "" {
		base = defaultTelegramAPIBase
	}
	return client, base
}

func (s *Service) sendTelegramChannelMessage(ctx context.Context, htmlText, buttonText, buttonURL string) error {
	if s.setting("tg_channel_enabled", "false") != "true" {
		return errors.New("请先在「站点设置 → 邮件与推送」启用 Telegram 频道播报")
	}
	token := strings.TrimSpace(s.setting("tg_channel_bot_token", ""))
	chatID := strings.TrimSpace(s.setting("tg_channel_chat_id", ""))
	if token == "" || chatID == "" {
		return errors.New("Telegram Bot Token 或频道 ID 未配置")
	}

	payload := map[string]interface{}{
		"chat_id":                  chatID,
		"text":                     htmlText,
		"parse_mode":               "HTML",
		"disable_web_page_preview": false,
	}
	if strings.TrimSpace(buttonText) != "" && validHTTPURL(buttonURL) {
		payload["reply_markup"] = map[string]interface{}{
			"inline_keyboard": [][]map[string]string{
				{{"text": buttonText, "url": buttonURL}},
			},
		}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	client, base := s.telegramClient()
	endpoint := fmt.Sprintf("%s/bot%s/sendMessage", base, url.PathEscape(token))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("无法连接 Telegram API，请检查服务器网络是否可访问 api.telegram.org")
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
		return fmt.Errorf("Telegram 推送失败：%s", desc)
	}
	return nil
}

// sendTelegramPrivateAlert sends an internal merchant alert ONLY to the dedicated private
// tg_alert_chat_id (never to the public customer channel tg_channel_chat_id).
func (s *Service) sendTelegramPrivateAlert(ctx context.Context, title, body string) error {
	token := strings.TrimSpace(s.setting("tg_channel_bot_token", ""))
	chatID := strings.TrimSpace(s.setting("tg_alert_chat_id", ""))
	if token == "" || chatID == "" {
		return errNotificationDisabled
	}
	htmlText := fmt.Sprintf("🚨 <b>%s</b>\n\n%s", html.EscapeString(title), html.EscapeString(body))
	payload := map[string]interface{}{
		"chat_id":                  chatID,
		"text":                     htmlText,
		"parse_mode":               "HTML",
		"disable_web_page_preview": true,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	client, base := s.telegramClient()
	endpoint := fmt.Sprintf("%s/bot%s/sendMessage", base, url.PathEscape(token))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("无法连接 Telegram API")
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	var tgResp struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	_ = json.Unmarshal(respBody, &tgResp)
	if resp.StatusCode >= 300 || !tgResp.OK {
		desc := strings.TrimSpace(tgResp.Description)
		if desc == "" {
			desc = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return fmt.Errorf("Telegram 私密告警发送失败：%s", desc)
	}
	return nil
}

// TestTelegramChannel sends a test announcement to verify the configured Bot Token and Channel ID.
func (s *Service) TestTelegramChannel(ctx context.Context) error {
	shop := s.shopName()
	origin := s.StorefrontOrigin()
	msg := fmt.Sprintf("✨ <b>%s · 频道播报测试</b>\n\nTelegram 上新与补货频道已连通！后续上架新品或补货时，可在此第一时间通知订阅客户。", html.EscapeString(shop))
	btnText := ""
	btnURL := ""
	if validHTTPURL(origin) {
		btnText = "🛍 打开 " + shop
		btnURL = origin
	}
	return s.sendTelegramChannelMessage(ctx, msg, btnText, btnURL)
}

// BroadcastReq carries admin broadcast parameters for Telegram or email campaigns.
type BroadcastReq struct {
	Kind        string `json:"kind"`         // new_arrival | restock
	Title       string `json:"title"`
	Summary     string `json:"summary"`
	ProductIDs  []uint `json:"product_ids"`
	TargetScope string `json:"target_scope"` // subscribers | restock | subscribers_and_buyers
}

func (s *Service) loadBroadcastProducts(ids []uint) ([]model.Product, error) {
	if len(ids) == 0 {
		return nil, errors.New("请至少选择 1 款商品")
	}
	if len(ids) > 12 {
		return nil, errors.New("单次推送最多选择 12 款商品")
	}
	var rows []model.Product
	if err := s.db.Where("id IN ? AND enabled = ?", ids, true).Find(&rows).Error; err != nil {
		return nil, err
	}
	byID := make(map[uint]model.Product, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}
	ordered := make([]model.Product, 0, len(ids))
	seen := map[uint]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		if p, ok := byID[id]; ok {
			seen[id] = true
			ordered = append(ordered, p)
		}
	}
	if len(ordered) == 0 {
		return nil, errors.New("所选商品均不存在或已下架")
	}
	return ordered, nil
}

func buildTelegramProductsMessage(shopName, origin, kind, title, summary string, products []model.Product) (htmlText, buttonText, buttonURL string) {
	tag := "✨ 新品上架"
	if kind == "restock" {
		tag = "🔥 现货补货"
	}
	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" {
		cleanTitle = shopName + " " + tag
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<b>%s · %s</b>\n", html.EscapeString(tag), html.EscapeString(cleanTitle))
	if strings.TrimSpace(summary) != "" {
		fmt.Fprintf(&b, "\n%s\n", html.EscapeString(strings.TrimSpace(summary)))
	}
	b.WriteString("\n")
	for _, p := range products {
		priceText := "待定价"
		if p.PriceCents > 0 {
			priceText = fmt.Sprintf("¥%.2f", float64(p.PriceCents)/100)
		}
		mode := "自动发卡"
		if p.DirectRedeem {
			mode = "站内直充"
		} else if p.DeliveryMode == model.DeliveryManual {
			mode = "手工发货"
		}
		stockText := "现货"
		if p.DeliveryMode != model.DeliveryManual {
			if p.Stock > 0 {
				stockText = fmt.Sprintf("库存 %d 份", p.Stock)
			} else {
				stockText = "补货中"
			}
		}
		fmt.Fprintf(&b, "• <b>%s</b>\n  💰 <code>%s</code>  |  %s · %s\n",
			html.EscapeString(p.Name),
			html.EscapeString(priceText),
			html.EscapeString(mode),
			html.EscapeString(stockText),
		)
		if validHTTPURL(origin) {
			fmt.Fprintf(&b, "  🔗 %s/p/%d\n", strings.TrimRight(origin, "/"), p.ID)
		}
	}
	if validHTTPURL(origin) {
		if len(products) == 1 {
			buttonText = "🛍 立即选购 · " + products[0].Name
			buttonURL = fmt.Sprintf("%s/p/%d", strings.TrimRight(origin, "/"), products[0].ID)
		} else {
			buttonText = "🛍 前往 " + shopName + " 选购"
			buttonURL = origin
		}
	}
	return b.String(), buttonText, buttonURL
}

// BroadcastTelegram sends a formatted new-arrival/restock announcement to the configured Telegram channel.
func (s *Service) BroadcastTelegram(ctx context.Context, adminID uint, req BroadcastReq) (*model.MarketingBroadcast, error) {
	products, err := s.loadBroadcastProducts(req.ProductIDs)
	if err != nil {
		return nil, err
	}
	kind := "new_arrival"
	if strings.EqualFold(strings.TrimSpace(req.Kind), "restock") {
		kind = "restock"
	}
	shop := s.shopName()
	origin := s.StorefrontOrigin()
	title := strings.TrimSpace(req.Title)
	if title == "" {
		if kind == "restock" {
			title = products[0].Name + " 现已补货"
		} else {
			title = products[0].Name + " 新品上架"
		}
	}

	msgHTML, btnText, btnURL := buildTelegramProductsMessage(shop, origin, kind, title, req.Summary, products)
	sendErr := s.sendTelegramChannelMessage(ctx, msgHTML, btnText, btnURL)

	idsJSON, _ := json.Marshal(req.ProductIDs)
	rec := model.MarketingBroadcast{
		Channel:     "telegram",
		Kind:        kind,
		Title:       title,
		Summary:     strings.TrimSpace(req.Summary),
		ProductIDs:  string(idsJSON),
		TargetScope: "channel",
		TotalCount:  1,
		SentCount:   1,
		Status:      "completed",
		CreatedBy:   adminID,
	}
	if sendErr != nil {
		rec.SentCount = 0
		rec.FailedCount = 1
		rec.Status = "failed"
		rec.LastError = sendErr.Error()
	}
	_ = s.db.Create(&rec).Error
	if sendErr != nil {
		return &rec, sendErr
	}
	return &rec, nil
}

// AutoBroadcastNewProduct triggers a best-effort Telegram broadcast when a new priced product is created.
func (s *Service) AutoBroadcastNewProduct(p *model.Product) {
	if p == nil || !p.Enabled || p.PriceCents <= 0 {
		return
	}
	if s.setting("tg_channel_enabled", "false") != "true" || s.setting("tg_auto_broadcast_new", "false") != "true" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	_, _ = s.BroadcastTelegram(ctx, 0, BroadcastReq{
		Kind:       "new_arrival",
		Title:      p.Name + " 上新啦",
		ProductIDs: []uint{p.ID},
	})
}

type emailRecipient struct {
	Email      string
	UnsubToken string
}

func (s *Service) resolveEmailRecipients(scope string, productIDs []uint) ([]emailRecipient, error) {
	// Always respect emails that explicitly opted out (active = false).
	var unsubRows []model.ProductSubscriber
	_ = s.db.Where("active = ?", false).Find(&unsubRows).Error
	blocked := make(map[string]bool, len(unsubRows))
	for _, u := range unsubRows {
		blocked[strings.ToLower(strings.TrimSpace(u.Email))] = true
	}

	seen := map[string]bool{}
	out := make([]emailRecipient, 0, 64)
	add := func(email, token string) {
		email = strings.ToLower(strings.TrimSpace(email))
		if email == "" || blocked[email] || seen[email] {
			return
		}
		if _, err := normalizeSubscriberEmail(email); err != nil {
			return
		}
		seen[email] = true
		out = append(out, emailRecipient{Email: email, UnsubToken: token})
	}

	switch scope {
	case "restock":
		var subs []model.ProductSubscriber
		if err := s.db.Where("active = ? AND kind = ? AND product_id IN ?", true, "restock", productIDs).Find(&subs).Error; err != nil {
			return nil, err
		}
		for _, sub := range subs {
			add(sub.Email, sub.UnsubToken)
		}
	case "subscribers_and_buyers":
		var subs []model.ProductSubscriber
		if err := s.db.Where("active = ?", true).Find(&subs).Error; err != nil {
			return nil, err
		}
		for _, sub := range subs {
			add(sub.Email, sub.UnsubToken)
		}
		var emails []string
		if err := s.db.Model(&model.Order{}).
			Where("status = ? AND email <> '' AND station_id IS NULL", model.OrderCompleted).
			Distinct("email").
			Limit(maxBroadcastRecipients).
			Pluck("email", &emails).Error; err != nil {
			return nil, err
		}
		for _, em := range emails {
			norm, err := normalizeSubscriberEmail(em)
			if err != nil || blocked[norm] || seen[norm] {
				continue
			}
			// Ensure an unsub token record exists for compliance on 1-click unsubscribe.
			sub, _ := s.SubscribeProductAlert(norm, "all", 0)
			tok := ""
			if sub != nil {
				tok = sub.UnsubToken
			}
			add(norm, tok)
		}
	default: // "subscribers"
		var subs []model.ProductSubscriber
		if err := s.db.Where("active = ? AND kind = ?", true, "all").Find(&subs).Error; err != nil {
			return nil, err
		}
		for _, sub := range subs {
			add(sub.Email, sub.UnsubToken)
		}
	}

	if len(out) > maxBroadcastRecipients {
		out = out[:maxBroadcastRecipients]
	}
	return out, nil
}

// BroadcastEmail sends a Popo-branded new-arrival / restock email batch via Resend.
func (s *Service) BroadcastEmail(ctx context.Context, adminID uint, req BroadcastReq) (*model.MarketingBroadcast, error) {
	if s.setting("resend_enabled", "false") != "true" {
		return nil, errors.New("请先在「站点设置 → 邮件与推送」启用并配置 Resend 邮件")
	}
	products, err := s.loadBroadcastProducts(req.ProductIDs)
	if err != nil {
		return nil, err
	}
	scope := strings.TrimSpace(req.TargetScope)
	if scope != "restock" && scope != "subscribers_and_buyers" {
		scope = "subscribers"
	}
	recipients, err := s.resolveEmailRecipients(scope, req.ProductIDs)
	if err != nil {
		return nil, err
	}
	if len(recipients) == 0 {
		return nil, errors.New("当前目标人群暂无可发送的有效邮箱")
	}

	kind := "new_arrival"
	if strings.EqualFold(strings.TrimSpace(req.Kind), "restock") {
		kind = "restock"
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		if kind == "restock" {
			title = products[0].Name + " 补货到账提醒"
		} else {
			title = products[0].Name + " 新品上架通知"
		}
	}

	idsJSON, _ := json.Marshal(req.ProductIDs)
	rec := model.MarketingBroadcast{
		Channel:     "email",
		Kind:        kind,
		Title:       title,
		Summary:     strings.TrimSpace(req.Summary),
		ProductIDs:  string(idsJSON),
		TargetScope: scope,
		TotalCount:  len(recipients),
		Status:      "sending",
		CreatedBy:   adminID,
	}
	if err := s.db.Create(&rec).Error; err != nil {
		return nil, err
	}

	shop := s.shopName()
	origin := s.StorefrontOrigin()
	tgURL := strings.TrimSpace(s.setting("tg_channel_url", ""))
	var lastErr string
	now := time.Now()

	for i, r := range recipients {
		unsubURL := ""
		if validHTTPURL(origin) && r.UnsubToken != "" {
			unsubURL = fmt.Sprintf("%s/api/v1/subscriptions/unsubscribe?token=%s", strings.TrimRight(origin, "/"), url.QueryEscape(r.UnsubToken))
		}
		subject, textBody, htmlBody := buildNewArrivalEmail(shop, origin, tgURL, title, req.Summary, unsubURL, products)
		h := sha256.Sum256([]byte(r.Email))
		idem := fmt.Sprintf("wybo-bc-%d-%s", rec.ID, hex.EncodeToString(h[:8]))
		if err := s.sendResendEmail(ctx, r.Email, subject, textBody, htmlBody, idem); err != nil {
			rec.FailedCount++
			lastErr = err.Error()
		} else {
			rec.SentCount++
		}
		if i+1 < len(recipients) && len(recipients) > 3 {
			select {
			case <-ctx.Done():
				lastErr = "发送已超时中断"
			case <-time.After(120 * time.Millisecond):
			}
			if ctx.Err() != nil {
				break
			}
		}
	}

	if rec.SentCount > 0 {
		rec.Status = "completed"
	} else {
		rec.Status = "failed"
	}
	rec.LastError = lastErr
	_ = s.db.Model(&rec).Updates(map[string]interface{}{
		"sent_count":   rec.SentCount,
		"failed_count": rec.FailedCount,
		"status":       rec.Status,
		"last_error":   rec.LastError,
	}).Error

	if scope == "restock" && rec.SentCount > 0 {
		_ = s.db.Model(&model.ProductSubscriber{}).
			Where("active = ? AND kind = ? AND product_id IN ?", true, "restock", req.ProductIDs).
			Update("notified_at", now).Error
	}

	return &rec, nil
}

// BroadcastOverview aggregates subscriber counts, buyer email reach, channel readiness, and recent history.
func (s *Service) BroadcastOverview() (map[string]interface{}, error) {
	var allSubs, restockSubs, buyerEmails int64
	_ = s.db.Model(&model.ProductSubscriber{}).Where("active = ? AND kind = ?", true, "all").Count(&allSubs).Error
	_ = s.db.Model(&model.ProductSubscriber{}).Where("active = ? AND kind = ?", true, "restock").Count(&restockSubs).Error
	_ = s.db.Model(&model.Order{}).
		Where("status = ? AND email <> '' AND station_id IS NULL", model.OrderCompleted).
		Distinct("email").Count(&buyerEmails).Error

	var broadcasts []model.MarketingBroadcast
	_ = s.db.Order("id desc").Limit(25).Find(&broadcasts).Error

	type subRow struct {
		ID          uint       `json:"id"`
		Email       string     `json:"email"`
		Kind        string     `json:"kind"`
		ProductID   uint       `json:"product_id"`
		ProductName string     `json:"product_name"`
		Active      bool       `json:"active"`
		NotifiedAt  *time.Time `json:"notified_at,omitempty"`
		CreatedAt   time.Time  `json:"created_at"`
	}
	var rawSubs []model.ProductSubscriber
	_ = s.db.Order("id desc").Limit(60).Find(&rawSubs).Error
	prodNames := map[uint]string{}
	if len(rawSubs) > 0 {
		var prods []model.Product
		_ = s.db.Unscoped().Select("id, name").Find(&prods).Error
		for _, p := range prods {
			prodNames[p.ID] = p.Name
		}
	}
	subs := make([]subRow, 0, len(rawSubs))
	for _, r := range rawSubs {
		subs = append(subs, subRow{
			ID:          r.ID,
			Email:       r.Email,
			Kind:        r.Kind,
			ProductID:   r.ProductID,
			ProductName: prodNames[r.ProductID],
			Active:      r.Active,
			NotifiedAt:  r.NotifiedAt,
			CreatedAt:   r.CreatedAt,
		})
	}

	return map[string]interface{}{
		"all_subscribers":     allSubs,
		"restock_subscribers": restockSubs,
		"buyer_emails":        buyerEmails,
		"resend_enabled":      s.setting("resend_enabled", "false") == "true",
		"tg_channel_enabled":  s.setting("tg_channel_enabled", "false") == "true",
		"tg_channel_url":      s.setting("tg_channel_url", ""),
		"broadcasts":          broadcasts,
		"subscribers":         subs,
	}, nil
}

// DeleteSubscriber removes a subscriber row from admin.
func (s *Service) DeleteSubscriber(id uint) error {
	if id == 0 {
		return errors.New("订阅记录无效")
	}
	return s.db.Delete(&model.ProductSubscriber{}, id).Error
}
