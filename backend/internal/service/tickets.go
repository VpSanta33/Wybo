package service

import (
	"errors"
	"fmt"
	"github.com/wybo/backend/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	TicketStatusOpen     = "open"
	TicketStatusWaiting  = "waiting"
	TicketStatusResolved = "resolved"
	TicketStatusClosed   = "closed"
)

func validTicketStatus(status string) bool {
	switch status {
	case TicketStatusOpen, TicketStatusWaiting, TicketStatusResolved, TicketStatusClosed:
		return true
	default:
		return false
	}
}

var ticketImageURLRe = regexp.MustCompile(`^/uploads/(?:ticket|payment-logo)-[A-Za-z0-9_-]+\.(?:png|jpg|gif)$`)

func validTicketImageURL(u string) bool {
	return ticketImageURLRe.MatchString(strings.TrimSpace(u))
}

func sanitizeTicketImages(images []string) ([]string, error) {
	if len(images) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(images))
	clean := make([]string, 0, len(images))
	for _, raw := range images {
		u := strings.TrimSpace(raw)
		if u == "" {
			continue
		}
		if !validTicketImageURL(u) {
			return nil, errors.New("工单截图地址无效，请通过站内上传截图")
		}
		if _, dup := seen[u]; dup {
			continue
		}
		seen[u] = struct{}{}
		clean = append(clean, u)
		if len(clean) > 4 {
			return nil, errors.New("单条留言最多上传 4 张截图")
		}
	}
	return clean, nil
}

func (s *Service) VerifyCustomer(no, contact string) (*model.Order, error) {
	o, err := s.GetOrder(no)
	if err != nil || contact == "" || o.Contact != contact {
		return nil, errors.New("订单或查询凭证不正确")
	}
	return o, nil
}
func validMessage(text string) bool { return len(strings.TrimSpace(text)) >= 2 && len(text) <= 4000 }
func validMessageWithImages(text string, images []string) bool {
	if len(text) > 4000 {
		return false
	}
	if len(images) > 0 {
		return true
	}
	return len(strings.TrimSpace(text)) >= 2
}

func (s *Service) CreateTicket(no, contact, subject, content string) (*model.Ticket, error) {
	return s.CreateTicketWithImages(no, contact, subject, content, nil)
}

func (s *Service) CreateTicketWithImages(no, contact, subject, content string, images []string) (*model.Ticket, error) {
	o, err := s.VerifyCustomer(no, contact)
	if err != nil {
		return nil, err
	}
	cleanImages, err := sanitizeTicketImages(images)
	if err != nil {
		return nil, err
	}
	if len(strings.TrimSpace(subject)) < 2 || len(subject) > 120 || !validMessageWithImages(content, cleanImages) {
		return nil, errors.New("主题为 2–120 字节，内容为 2–4000 字节（上传截图时可简短说明）")
	}
	var count int64
	s.db.Model(&model.Ticket{}).Where("order_id = ? AND status NOT IN ?", o.ID, []string{TicketStatusResolved, TicketStatusClosed}).Count(&count)
	if count >= 5 {
		return nil, errors.New("此订单尚有未解决工单，请在原工单中回复")
	}
	t := &model.Ticket{Number: "T" + randomID()[:18], OrderID: o.ID, OrderNo: o.OrderNo, Subject: strings.TrimSpace(subject), Status: "open"}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(t).Error; err != nil {
			return err
		}
		return addTicketMessage(tx, t, model.TicketMessage{Author: "customer", Content: strings.TrimSpace(content), Images: cleanImages}, "顾客提交了新的售后工单")
	})
	return t, err
}

func addTicketMessage(tx *gorm.DB, ticket *model.Ticket, message model.TicketMessage, event string) error {
	message.TicketID = ticket.ID
	if err := tx.Create(&message).Error; err != nil {
		return err
	}
	if message.Author != "customer" || message.Internal {
		return nil
	}
	body := fmt.Sprintf("%s\n订单：%s\n工单：%s", event, ticket.OrderNo, ticket.Number)
	_, err := queueBarkEvent(tx, barkTicket, ticket.OrderID, fmt.Sprint(message.ID), body)
	return err
}

func (s *Service) CustomerTickets(no, contact string) ([]map[string]interface{}, error) {
	o, err := s.VerifyCustomer(no, contact)
	if err != nil {
		return nil, err
	}
	var tickets []model.Ticket
	if err = s.db.Where("order_id = ?", o.ID).Order("id DESC").Find(&tickets).Error; err != nil {
		return nil, err
	}
	out := []map[string]interface{}{}
	for _, t := range tickets {
		var messages []model.TicketMessage
		s.db.Where("ticket_id = ? AND internal = ?", t.ID, false).Order("id ASC").Find(&messages)
		out = append(out, map[string]interface{}{"ticket": t, "messages": messages})
	}
	return out, nil
}
func (s *Service) ReplyTicket(number, content, status string, internal bool, admin bool, no, contact string) error {
	return s.ReplyTicketWithImages(number, content, status, internal, admin, no, contact, nil)
}

func (s *Service) ReplyTicketWithImages(number, content, status string, internal bool, admin bool, no, contact string, images []string) error {
	cleanImages, err := sanitizeTicketImages(images)
	if err != nil {
		return err
	}
	if !validMessageWithImages(content, cleanImages) {
		return errors.New("回复为 2–4000 字节（或附带至少一张截图）")
	}
	if !admin {
		if _, err := s.VerifyCustomer(no, contact); err != nil {
			return err
		}
		internal = false
		status = "open"
	}
	if !validTicketStatus(status) {
		return errors.New("工单状态无效")
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		var t model.Ticket
		q := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("number = ?", number)
		if !admin {
			q = q.Where("order_no = ?", no)
		}
		if q.First(&t).Error != nil {
			return errors.New("工单不存在")
		}
		if !admin && t.Status == TicketStatusClosed {
			return errors.New("该工单已关闭，如有新问题请重新提交工单")
		}
		author := "customer"
		if admin {
			author = "merchant"
		}
		if err := addTicketMessage(tx, &t, model.TicketMessage{Author: author, Content: strings.TrimSpace(content), Images: cleanImages, Internal: internal}, "顾客回复了售后工单"); err != nil {
			return err
		}
		return tx.Model(&t).Update("status", status).Error
	})
}

// UpdateTicketStatus allows an admin or station owner to manually close, resolve, or reopen a ticket without posting a reply.
func (s *Service) UpdateTicketStatus(number, status, reason string) error {
	status = strings.TrimSpace(status)
	if !validTicketStatus(status) {
		return errors.New("工单状态无效")
	}
	reason = strings.TrimSpace(reason)
	if len(reason) > 300 {
		return errors.New("备注说明不能超过 300 字节")
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		var t model.Ticket
		if tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("number = ?", number).First(&t).Error != nil {
			return errors.New("工单不存在")
		}
		if t.Status == status {
			return nil
		}
		var notice string
		switch {
		case status == TicketStatusClosed:
			notice = "商家已手动关闭工单"
		case t.Status == TicketStatusClosed:
			notice = "商家已重新开启工单"
		case status == TicketStatusResolved:
			notice = "商家已将工单标记为已解决"
		case status == TicketStatusWaiting:
			notice = "商家已将工单状态调整为等待回复"
		default:
			notice = "商家已将工单状态调整为处理中"
		}
		if reason != "" {
			notice += "：" + reason
		}
		if err := addTicketMessage(tx, &t, model.TicketMessage{Author: "system", Content: notice, Internal: false}, ""); err != nil {
			return err
		}
		return tx.Model(&t).Update("status", status).Error
	})
}

// CustomerCloseTicket allows the verified order owner to manually close their own ticket.
func (s *Service) CustomerCloseTicket(no, contact, number string) error {
	if _, err := s.VerifyCustomer(no, contact); err != nil {
		return err
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		var t model.Ticket
		if tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("number = ? AND order_no = ?", number, no).First(&t).Error != nil {
			return errors.New("工单不存在")
		}
		if t.Status == TicketStatusClosed {
			return nil
		}
		if err := addTicketMessage(tx, &t, model.TicketMessage{Author: "system", Content: "顾客已主动关闭工单", Internal: false}, ""); err != nil {
			return err
		}
		return tx.Model(&t).Update("status", TicketStatusClosed).Error
	})
}

// TicketAutoCloseConfig returns the configured auto-close timeout in hours (0 = disabled) and status scope.
func (s *Service) TicketAutoCloseConfig() (int, string) {
	hours, err := strconv.Atoi(strings.TrimSpace(s.setting("ticket_auto_close_hours", "72")))
	if err != nil || hours < 0 {
		hours = 72
	}
	if hours > 720 {
		hours = 720
	}
	scope := strings.TrimSpace(s.setting("ticket_auto_close_scope", "waiting"))
	switch scope {
	case "waiting", "waiting_resolved", "all_active":
	default:
		scope = "waiting"
	}
	return hours, scope
}

// CloseExpiredTickets automatically closes stale tickets according to ticket_auto_close_hours and ticket_auto_close_scope.
func (s *Service) CloseExpiredTickets() (int64, error) {
	hours, scope := s.TicketAutoCloseConfig()
	if hours <= 0 {
		return 0, nil
	}
	var statuses []string
	switch scope {
	case "all_active":
		statuses = []string{TicketStatusOpen, TicketStatusWaiting, TicketStatusResolved}
	case "waiting_resolved":
		statuses = []string{TicketStatusWaiting, TicketStatusResolved}
	default:
		statuses = []string{TicketStatusWaiting}
	}
	cutoff := time.Now().Add(-time.Duration(hours) * time.Hour)
	var candidates []model.Ticket
	if err := s.db.Where("status IN ? AND updated_at < ?", statuses, cutoff).Order("updated_at ASC").Limit(200).Find(&candidates).Error; err != nil {
		return 0, err
	}
	if len(candidates) == 0 {
		return 0, nil
	}
	notice := fmt.Sprintf("工单超过 %d 小时未有新回复，系统已自动关闭", hours)
	var closed int64
	for _, cand := range candidates {
		err := s.db.Transaction(func(tx *gorm.DB) error {
			var t model.Ticket
			if tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("id = ? AND status IN ? AND updated_at < ?", cand.ID, statuses, cutoff).
				First(&t).Error != nil {
				return nil
			}
			if err := addTicketMessage(tx, &t, model.TicketMessage{Author: "system", Content: notice, Internal: false}, ""); err != nil {
				return err
			}
			if err := tx.Model(&t).Update("status", TicketStatusClosed).Error; err != nil {
				return err
			}
			closed++
			return nil
		})
		if err != nil {
			return closed, err
		}
	}
	return closed, nil
}
func (s *Service) AdminTickets(number string) (interface{}, error) {
	if number == "" {
		var rows []model.Ticket
		err := s.db.Order("updated_at DESC").Limit(200).Find(&rows).Error
		return rows, err
	}
	var t model.Ticket
	if s.db.Where("number = ?", number).First(&t).Error != nil {
		return nil, errors.New("工单不存在")
	}
	var messages []model.TicketMessage
	err := s.db.Where("ticket_id = ?", t.ID).Order("id ASC").Find(&messages).Error
	return map[string]interface{}{"ticket": t, "messages": messages}, err
}

// TicketActivity uses message IDs so customer follow-ups are detected even when
// a ticket remains open. The first request establishes a baseline without alerts.
type TicketActivity struct {
	Cursor uint  `json:"cursor"`
	Count  int64 `json:"count"`
}

func (s *Service) TicketActivity(after *uint) (*TicketActivity, error) {
	result := &TicketActivity{}
	q := s.db.Model(&model.TicketMessage{}).Where("author = ? AND internal = ?", "customer", false)
	if err := q.Select("COALESCE(MAX(id), 0)").Scan(&result.Cursor).Error; err != nil {
		return nil, err
	}
	if after != nil && *after < result.Cursor {
		if err := s.db.Model(&model.TicketMessage{}).
			Where("author = ? AND internal = ? AND id > ? AND id <= ?", "customer", false, *after, result.Cursor).
			Count(&result.Count).Error; err != nil {
			return nil, err
		}
	}
	return result, nil
}
