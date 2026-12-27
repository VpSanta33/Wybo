package service

import (
	"strconv"
	"strings"
	"time"

	"github.com/wybo/backend/internal/model"
	"gorm.io/gorm"
)

// effectiveBillingCycleDays returns the subscription billing cycle in days for renewal reminders.
// Returns 0 when renewal reminders should not be sent for this product.
func effectiveBillingCycleDays(p model.Product) int {
	if p.BillingCycleDays < 0 {
		return 0
	}
	if p.BillingCycleDays > 0 {
		return p.BillingCycleDays
	}
	lower := strings.ToLower(strings.TrimSpace(p.Name))
	if lower == "" {
		return 0
	}
	for _, exclude := range []string{"额度", "点数", "永久", "买断", "终身", "次卡", "体验", "credit", "topup", "点"} {
		if strings.Contains(lower, exclude) {
			return 0
		}
	}
	switch {
	case strings.Contains(lower, "年付") || strings.Contains(lower, "1年") || strings.Contains(lower, "一年") || strings.Contains(lower, "annual") || strings.Contains(lower, "yearly"):
		return 365
	case strings.Contains(lower, "半年") || strings.Contains(lower, "6个月") || strings.Contains(lower, "六个月"):
		return 180
	case strings.Contains(lower, "季付") || strings.Contains(lower, "季度") || strings.Contains(lower, "3个月") || strings.Contains(lower, "三个月"):
		return 90
	case strings.Contains(lower, "月付") || strings.Contains(lower, "1个月") || strings.Contains(lower, "一个月") || strings.Contains(lower, "包月") || strings.Contains(lower, "monthly") || strings.Contains(lower, "1m"):
		return 30
	default:
		return 0
	}
}

func (s *Service) orderRenewalTarget(o model.Order) (productID uint, productName string, cycleDays int, expiresAt time.Time, ok bool) {
	if o.PaidAt == nil {
		return 0, "", 0, time.Time{}, false
	}
	items, err := s.OrderItems(o.ID)
	if err != nil || len(items) == 0 {
		return 0, "", 0, time.Time{}, false
	}
	ids := make([]uint, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ProductID)
	}
	var products []model.Product
	if err := s.db.Unscoped().Where("id IN ?", ids).Find(&products).Error; err != nil {
		return 0, "", 0, time.Time{}, false
	}
	byID := make(map[uint]model.Product, len(products))
	for _, p := range products {
		byID[p.ID] = p
	}
	bestCycle := 0
	for _, it := range items {
		p, exists := byID[it.ProductID]
		if !exists {
			continue
		}
		days := effectiveBillingCycleDays(p)
		if days < 14 {
			continue
		}
		if days > bestCycle {
			bestCycle = days
			productID = p.ID
			productName = firstNonEmpty(p.Name, it.ProductName)
		}
	}
	if bestCycle < 14 {
		return 0, "", 0, time.Time{}, false
	}
	return productID, productName, bestCycle, o.PaidAt.Add(time.Duration(bestCycle) * 24 * time.Hour), true
}

// QueueAbandonedOrderReminders gently nudges customers who created an order with an email
// and left it unpaid past the configured delay (default 10 minutes), while still before expiry.
func (s *Service) QueueAbandonedOrderReminders() int {
	if s.setting("resend_enabled", "false") != "true" || s.setting("abandoned_reminder_enabled", "false") != "true" {
		return 0
	}
	delayMin, err := strconv.Atoi(strings.TrimSpace(s.setting("abandoned_reminder_delay_minutes", "10")))
	if err != nil || delayMin < 3 {
		delayMin = 10
	}
	if delayMin > 60 {
		delayMin = 60
	}
	now := time.Now()
	cutoff := now.Add(-time.Duration(delayMin) * time.Minute)
	earliest := now.Add(-24 * time.Hour)
	minExpiry := now.Add(2 * time.Minute)

	var candidates []model.Order
	if err := s.db.Where(
		"status = ? AND email <> '' AND abandoned_reminder_sent_at IS NULL AND created_at <= ? AND created_at >= ? AND expired_at > ?",
		model.OrderPending, cutoff, earliest, minExpiry,
	).Order("id ASC").Limit(50).Find(&candidates).Error; err != nil {
		return 0
	}

	queued := 0
	for _, o := range candidates {
		err := s.db.Transaction(func(tx *gorm.DB) error {
			res := tx.Model(&model.Order{}).
				Where("id = ? AND status = ? AND abandoned_reminder_sent_at IS NULL", o.ID, model.OrderPending).
				Update("abandoned_reminder_sent_at", now)
			if res.Error != nil || res.RowsAffected != 1 {
				return res.Error
			}
			if err := enqueueNotification(tx, model.Notification{
				OrderID:  o.ID,
				Channel:  "abandoned_reminder",
				EventKey: "abandoned_reminder",
			}); err != nil {
				return err
			}
			queued++
			return nil
		})
		_ = err
	}
	return queued
}

// QueueRenewalReminders sends a single pre-expiry renewal email (default 3 days before expiry)
// for completed subscription orders that have not already been renewed by the same customer.
func (s *Service) QueueRenewalReminders() int {
	if s.setting("resend_enabled", "false") != "true" || s.setting("renewal_reminder_enabled", "false") != "true" {
		return 0
	}
	leadDays, err := strconv.Atoi(strings.TrimSpace(s.setting("renewal_reminder_lead_days", "3")))
	if err != nil || leadDays < 1 {
		leadDays = 3
	}
	if leadDays > 15 {
		leadDays = 15
	}
	now := time.Now()
	earliestPaid := now.Add(-400 * 24 * time.Hour)
	latestPaid := now.Add(-7 * 24 * time.Hour)

	var candidates []model.Order
	if err := s.db.Where(
		"status = ? AND email <> '' AND refunded_cents = 0 AND paid_at IS NOT NULL AND renewal_reminder_sent_at IS NULL AND paid_at >= ? AND paid_at <= ?",
		model.OrderCompleted, earliestPaid, latestPaid,
	).Order("id ASC").Limit(50).Find(&candidates).Error; err != nil {
		return 0
	}

	queued := 0
	for _, o := range candidates {
		prodID, _, _, expiresAt, ok := s.orderRenewalTarget(o)
		if !ok {
			// Non-subscription order: mark checked so future sweeps skip it cleanly.
			_ = s.db.Model(&model.Order{}).Where("id = ? AND renewal_reminder_sent_at IS NULL", o.ID).Update("renewal_reminder_sent_at", now).Error
			continue
		}
		triggerAt := expiresAt.Add(-time.Duration(leadDays) * 24 * time.Hour)
		if now.Before(triggerAt) {
			continue
		}
		// Never spam very old historical orders expired > 7 days ago on first activation.
		if now.After(expiresAt.Add(7 * 24 * time.Hour)) {
			_ = s.db.Model(&model.Order{}).Where("id = ? AND renewal_reminder_sent_at IS NULL", o.ID).Update("renewal_reminder_sent_at", now).Error
			continue
		}
		// Skip if the same email already bought the same product again later.
		var newerCount int64
		_ = s.db.Table("orders").
			Joins("JOIN order_items ON order_items.order_id = orders.id").
			Where("orders.id <> ? AND orders.email = ? AND orders.status = ? AND orders.refunded_cents = 0 AND orders.paid_at > ? AND order_items.product_id = ?",
				o.ID, o.Email, model.OrderCompleted, o.PaidAt.Add(7*24*time.Hour), prodID).
			Count(&newerCount).Error
		if newerCount > 0 {
			_ = s.db.Model(&model.Order{}).Where("id = ? AND renewal_reminder_sent_at IS NULL", o.ID).Update("renewal_reminder_sent_at", now).Error
			continue
		}

		err := s.db.Transaction(func(tx *gorm.DB) error {
			res := tx.Model(&model.Order{}).
				Where("id = ? AND status = ? AND renewal_reminder_sent_at IS NULL", o.ID, model.OrderCompleted).
				Update("renewal_reminder_sent_at", now)
			if res.Error != nil || res.RowsAffected != 1 {
				return res.Error
			}
			if err := enqueueNotification(tx, model.Notification{
				OrderID:  o.ID,
				Channel:  "renewal_reminder",
				EventKey: "renewal_reminder",
			}); err != nil {
				return err
			}
			queued++
			return nil
		})
		_ = err
	}
	return queued
}
