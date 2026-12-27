package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/wybo/backend/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"io"
	"net/http"
	"strings"
	"time"
)

var notificationHTTP = &http.Client{Timeout: 15 * time.Second}

func enqueueNotification(tx *gorm.DB, job model.Notification) error {
	job.Status = "pending"
	job.NextAttemptAt = time.Now()
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&job).Error
}

// NotifyByEmail queues durable, unique notification jobs. The worker retries failures.
func (s *Service) NotifyByEmail(orderNo string) error {
	order, err := s.GetOrder(orderNo)
	if err != nil {
		return err
	}
	if order.Status == model.OrderCompleted || order.Status == model.OrderRefunded {
		// Old minimal fixtures may not contain interconnection tables.
		if s.db.Migrator().HasTable(&model.PeerInbound{}) {
			if err := queuePeerEvent(s.db, order.ID); err != nil {
				return err
			}
		}
	}
	channels := []string{}
	if s.setting("resend_enabled", "false") == "true" && order.Status == model.OrderCompleted && order.Email != "" {
		channels = append(channels, "delivery_email")
	}
	if s.setting("order_push_enabled", "false") == "true" && (order.Status == model.OrderPaid || order.Status == model.OrderCompleted) {
		if s.setting("order_notify_email", "") != "" && s.setting("resend_enabled", "false") == "true" {
			channels = append(channels, "merchant_email")
		}
		if s.setting("order_webhook_url", "") != "" {
			channels = append(channels, "merchant_webhook")
		}
		if s.setting("order_bark_enabled", "false") == "true" && s.setting("order_bark_key", "") != "" {
			channels = append(channels, "merchant_bark")
		}
	}
	for _, ch := range channels {
		if err := enqueueNotification(s.db, model.Notification{OrderID: order.ID, Channel: ch}); err != nil {
			return err
		}
	}
	return nil
}

var errNotificationDisabled = errors.New("通知已停用")

func (s *Service) sendResend(ctx context.Context, to, subject, text, idempotency string) error {
	return s.sendResendEmail(ctx, to, subject, text, "", idempotency)
}

func (s *Service) sendResendEmail(ctx context.Context, to, subject, text, htmlBody, idempotency string) error {
	key, from := s.setting("resend_api_key", ""), s.setting("resend_from", "")
	if key == "" || from == "" {
		return errors.New("Resend 配置不完整")
	}
	payload := map[string]interface{}{"from": from, "to": []string{to}, "subject": subject, "text": text}
	if strings.TrimSpace(htmlBody) != "" {
		payload["html"] = htmlBody
	}
	data, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", idempotency)
	resp, err := notificationHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("Resend 返回 HTTP %d", resp.StatusCode)
	}
	return nil
}
func (s *Service) sendNotification(ctx context.Context, job model.Notification) error {
	if title, ok := barkEventTitles[job.Channel]; ok {
		if s.setting("order_push_enabled", "false") != "true" || s.setting("order_bark_enabled", "false") != "true" {
			return errNotificationDisabled
		}
		return s.sendBark(ctx, s.shopName()+" · "+title, job.Body)
	}
	if job.Channel == emailRedeemAlert {
		to := strings.TrimSpace(s.setting("order_notify_email", ""))
		if s.setting("order_push_enabled", "false") != "true" || s.setting("resend_enabled", "false") != "true" || to == "" {
			return errNotificationDisabled
		}
		idem := fmt.Sprintf("wybo-alert-%d-%s", job.OrderID, job.EventKey)
		return s.sendResend(ctx, to, "直充通道异常告警 · "+s.shopName(), job.Body, idem)
	}
	if job.Channel == tgRedeemAlert {
		return s.sendTelegramPrivateAlert(ctx, s.shopName()+" · 直充通道异常告警", job.Body)
	}
	var o model.Order
	if err := s.db.First(&o, job.OrderID).Error; err != nil {
		return err
	}
	isCustomerEmail := job.Channel == "delivery_email" ||
		job.Channel == "redeem_reminder" ||
		job.Channel == "abandoned_reminder" ||
		job.Channel == "renewal_reminder"
	if (isCustomerEmail || job.Channel == "merchant_email") && s.setting("resend_enabled", "false") != "true" {
		return errNotificationDisabled
	}
	if !isCustomerEmail && (s.setting("order_push_enabled", "false") != "true" || (o.Status != model.OrderPaid && o.Status != model.OrderCompleted)) {
		return errNotificationDisabled
	}
	key := fmt.Sprintf("wybo-%d-%s", o.ID, job.Channel)
	if job.Channel == "delivery_email" {
		if o.Status != model.OrderCompleted {
			return errors.New("订单尚未完成发货")
		}
		cards, err := s.OrderCards(o.ID)
		if err != nil {
			return err
		}
		guides, err := s.OrderRedemptions(o.ID)
		if err != nil {
			return err
		}
		shop := s.orderShopName(o)
		subject, textBody, htmlBody := buildDeliveryEmail(shop, s.orderPublicBaseURL(o), o, cards, guides)
		return s.sendResendEmail(ctx, o.Email, subject, textBody, htmlBody, key)
	}
	if job.Channel == "redeem_reminder" {
		if s.setting("cdk_reminder_enabled", "true") != "true" || o.Status != model.OrderCompleted || o.RefundedCents > 0 || strings.TrimSpace(o.Email) == "" {
			return errNotificationDisabled
		}
		views, err := s.OrderCardRedemptions(o.ID, false)
		if err != nil {
			return err
		}
		unredeemed := 0
		seenNames := map[string]bool{}
		productNames := []string{}
		for _, v := range views {
			if !v.DirectRedeem || v.Succeeded || v.InProgress {
				continue
			}
			unredeemed++
			if v.ProductName != "" && !seenNames[v.ProductName] {
				seenNames[v.ProductName] = true
				productNames = append(productNames, v.ProductName)
			}
		}
		if unredeemed == 0 {
			return errNotificationDisabled
		}
		shop := s.orderShopName(o)
		support := firstNonEmpty(s.setting("customer_service", ""), s.setting("support_telegram", ""), s.setting("support_qq", ""))
		subject, textBody, htmlBody := buildUnredeemedReminderEmail(shop, s.orderPublicBaseURL(o), o, productNames, unredeemed, support)
		return s.sendResendEmail(ctx, o.Email, subject, textBody, htmlBody, key)
	}
	if job.Channel == "abandoned_reminder" {
		if s.setting("abandoned_reminder_enabled", "false") != "true" || o.Status != model.OrderPending || strings.TrimSpace(o.Email) == "" || time.Now().After(o.ExpiredAt) {
			return errNotificationDisabled
		}
		items, err := s.OrderItems(o.ID)
		if err != nil {
			return err
		}
		names := make([]string, 0, len(items))
		for _, it := range items {
			if strings.TrimSpace(it.ProductName) != "" {
				names = append(names, it.ProductName)
			}
		}
		remainingMin := int(time.Until(o.ExpiredAt).Minutes())
		shop := s.orderShopName(o)
		support := firstNonEmpty(s.setting("customer_service", ""), s.setting("support_telegram", ""), s.setting("support_qq", ""))
		subject, textBody, htmlBody := buildAbandonedOrderEmail(shop, s.orderPublicBaseURL(o), o, names, remainingMin, support)
		return s.sendResendEmail(ctx, o.Email, subject, textBody, htmlBody, key)
	}
	if job.Channel == "renewal_reminder" {
		if s.setting("renewal_reminder_enabled", "false") != "true" || o.Status != model.OrderCompleted || o.RefundedCents > 0 || strings.TrimSpace(o.Email) == "" {
			return errNotificationDisabled
		}
		prodID, prodName, _, expiresAt, ok := s.orderRenewalTarget(o)
		if !ok {
			return errNotificationDisabled
		}
		shop := s.orderShopName(o)
		support := firstNonEmpty(s.setting("customer_service", ""), s.setting("support_telegram", ""), s.setting("support_qq", ""))
		couponCode := strings.TrimSpace(s.setting("renewal_coupon_code", ""))
		expiresDate := expiresAt.In(businessLocation()).Format("2006-01-02")
		subject, textBody, htmlBody := buildRenewalReminderEmail(shop, s.orderPublicBaseURL(o), o, prodID, prodName, expiresDate, couponCode, support)
		return s.sendResendEmail(ctx, o.Email, subject, textBody, htmlBody, key)
	}
	if job.Channel == "merchant_bark" {
		return s.sendBarkOrder(ctx, o)
	}
	text := fmt.Sprintf("订单 %s 已成交\n实收：¥%.2f\n渠道：%s\n状态：%s", o.OrderNo, float64(o.TotalCents)/100, o.PayMethod, o.Status)
	if o.CostCents != nil {
		text += fmt.Sprintf("\n成本：¥%.2f\n销售利润：¥%.2f", float64(*o.CostCents)/100, float64(o.TotalCents-*o.CostCents)/100)
	}
	if job.Channel == "merchant_email" {
		return s.sendResend(ctx, s.setting("order_notify_email", ""), "新成交订单 · "+s.shopName(), text, key)
	}
	if job.Channel != "merchant_webhook" {
		return errors.New("未知推送类型")
	}
	data, _ := json.Marshal(map[string]interface{}{"event": "order.paid", "event_id": key, "order_no": o.OrderNo, "total_cents": o.TotalCents, "cost_cents": o.CostCents, "pay_method": o.PayMethod, "status": o.Status, "paid_at": o.PaidAt})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.setting("order_webhook_url", ""), bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	mac := hmac.New(sha256.New, []byte(s.setting("order_webhook_secret", "")))
	mac.Write(data)
	req.Header.Set("X-Wybo-Signature", hex.EncodeToString(mac.Sum(nil)))
	resp, err := notificationHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("Webhook 返回 HTTP %d", resp.StatusCode)
	}
	return nil
}
func (s *Service) ProcessNotifications(ctx context.Context) {
	s.processStationInvitations(ctx)
	var jobs []model.Notification
	now := time.Now()
	s.db.Where("status = ? AND next_attempt_at <= ?", "pending", now).Order("id ASC").Limit(20).Find(&jobs)
	for _, job := range jobs {
		res := s.db.Model(&job).Where("status = ?", "pending").Updates(map[string]interface{}{"status": "sending", "attempts": job.Attempts + 1})
		if res.Error != nil || res.RowsAffected != 1 {
			continue
		}
		err := s.sendNotification(ctx, job)
		updates := map[string]interface{}{"status": "sent", "last_error": ""}
		if errors.Is(err, errNotificationDisabled) {
			updates = map[string]interface{}{"status": "cancelled", "last_error": "通知已停用"}
		} else if err != nil {
			status := "pending"
			if job.Attempts+1 >= 5 {
				status = "failed"
			}
			updates = map[string]interface{}{"status": status, "last_error": err.Error(), "next_attempt_at": now.Add(time.Duration(1<<uint(job.Attempts+1)) * 30 * time.Second)}
		}
		s.db.Model(&job).Updates(updates)
	}
}
func (s *Service) StartNotifications(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.db.Model(&model.Notification{}).Where("status = ? AND updated_at < ?", "sending", time.Now().Add(-5*time.Minute)).Update("status", "pending")
				s.ProcessNotifications(ctx)
			}
		}
	}()
}
func (s *Service) Notifications() ([]model.Notification, error) {
	var rows []model.Notification
	err := s.db.Order("id DESC").Limit(100).Find(&rows).Error
	return rows, err
}
func (s *Service) RetryNotification(id uint) error {
	res := s.db.Model(&model.Notification{}).Where("id = ? AND status = ?", id, "failed").Updates(map[string]interface{}{"status": "pending", "attempts": 0, "next_attempt_at": time.Now(), "last_error": ""})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return errors.New("只能重试失败的推送")
	}
	return nil
}
