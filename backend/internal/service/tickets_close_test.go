package service

import (
	"strings"
	"testing"
	"time"

	"github.com/wybo/backend/internal/model"
)

func TestTicketManualCloseReopenAndCustomerClose(t *testing.T) {
	s, db, p := operationsFixture(t)
	order, err := s.CreateOrder(CreateOrderReq{ProductID: p.ID, Quantity: 1, Contact: "buyer@example.test"})
	must(t, err)

	ticket, err := s.CreateTicket(order.OrderNo, order.Contact, "无法兑换", "点击兑换时提示报错")
	must(t, err)

	baseline, err := s.TicketActivity(nil)
	must(t, err)

	// Admin manually closes ticket with reason
	must(t, s.UpdateTicketStatus(ticket.Number, TicketStatusClosed, "已线下补发完成"))
	// Idempotent second close should not add duplicate system message
	must(t, s.UpdateTicketStatus(ticket.Number, TicketStatusClosed, "重复关闭"))

	var refreshed model.Ticket
	must(t, db.First(&refreshed, ticket.ID).Error)
	if refreshed.Status != TicketStatusClosed {
		t.Fatalf("expected status closed, got %s", refreshed.Status)
	}
	var msgs []model.TicketMessage
	must(t, db.Where("ticket_id = ?", ticket.ID).Order("id ASC").Find(&msgs).Error)
	if len(msgs) != 2 {
		t.Fatalf("expected 2 messages (customer + 1 system), got %d", len(msgs))
	}
	if msgs[1].Author != "system" || !strings.Contains(msgs[1].Content, "已线下补发完成") {
		t.Fatalf("unexpected system close message: %+v", msgs[1])
	}

	// System message must not trigger customer activity alert
	act, err := s.TicketActivity(&baseline.Cursor)
	must(t, err)
	if act.Count != 0 {
		t.Fatalf("system close message triggered customer ticket alert: %+v", act)
	}

	// Customer cannot reply to a closed ticket
	if err := s.ReplyTicket(ticket.Number, "再追问一下", "open", false, false, order.OrderNo, order.Contact); err == nil {
		t.Fatal("customer reply to closed ticket should fail")
	}

	// Admin reopens ticket -> customer can reply again
	must(t, s.UpdateTicketStatus(ticket.Number, TicketStatusOpen, ""))
	must(t, s.ReplyTicket(ticket.Number, "好的，我继续反馈细节", "open", false, false, order.OrderNo, order.Contact))

	// Wrong contact cannot close customer's ticket
	if err := s.CustomerCloseTicket(order.OrderNo, "wrong@example.test", ticket.Number); err == nil {
		t.Fatal("wrong contact closed ticket")
	}
	// Verified customer closes their own ticket
	must(t, s.CustomerCloseTicket(order.OrderNo, order.Contact, ticket.Number))
	must(t, db.First(&refreshed, ticket.ID).Error)
	if refreshed.Status != TicketStatusClosed {
		t.Fatalf("expected customer-closed status, got %s", refreshed.Status)
	}

	// Closed tickets should not count toward the 5-active-ticket cap
	for i := 0; i < 5; i++ {
		if _, err := s.CreateTicket(order.OrderNo, order.Contact, "新工单", "测试内容"); err != nil {
			t.Fatalf("expected closed ticket not to block creating ticket #%d: %v", i+1, err)
		}
	}
}

func TestTicketAutoCloseByTimeoutAndScope(t *testing.T) {
	s, db, p := operationsFixture(t)
	order, err := s.CreateOrder(CreateOrderReq{ProductID: p.ID, Quantity: 1, Contact: "auto@example.test"})
	must(t, err)

	oldWaiting, err := s.CreateTicket(order.OrderNo, order.Contact, "等待回复超时", "问题一")
	must(t, err)
	freshWaiting, err := s.CreateTicket(order.OrderNo, order.Contact, "等待回复未超时", "问题二")
	must(t, err)
	oldOpen, err := s.CreateTicket(order.OrderNo, order.Contact, "待处理很久", "问题三")
	must(t, err)
	oldResolved, err := s.CreateTicket(order.OrderNo, order.Contact, "已解决很久", "问题四")
	must(t, err)

	must(t, s.ReplyTicket(oldWaiting.Number, "请提供截图", TicketStatusWaiting, false, true, "", ""))
	must(t, s.ReplyTicket(freshWaiting.Number, "请提供截图", TicketStatusWaiting, false, true, "", ""))
	must(t, s.ReplyTicket(oldResolved.Number, "已处理", TicketStatusResolved, false, true, "", ""))

	staleTime := time.Now().Add(-80 * time.Hour)
	must(t, db.Model(&model.Ticket{}).Where("id IN ?", []uint{oldWaiting.ID, oldOpen.ID, oldResolved.ID}).UpdateColumn("updated_at", staleTime).Error)

	// Invalid settings rejected
	if err := s.UpdateSettings(map[string]string{"ticket_auto_close_hours": "-1"}); err == nil {
		t.Fatal("accepted negative ticket_auto_close_hours")
	}
	if err := s.UpdateSettings(map[string]string{"ticket_auto_close_hours": "900"}); err == nil {
		t.Fatal("accepted >720 ticket_auto_close_hours")
	}
	if err := s.UpdateSettings(map[string]string{"ticket_auto_close_scope": "invalid"}); err == nil {
		t.Fatal("accepted invalid ticket_auto_close_scope")
	}

	// Default config: 72h, scope=waiting -> closes ONLY oldWaiting
	closed, err := s.CloseExpiredTickets()
	must(t, err)
	if closed != 1 {
		t.Fatalf("expected 1 ticket auto-closed with default scope=waiting, got %d", closed)
	}
	statusOf := func(id uint) string {
		var row model.Ticket
		must(t, db.First(&row, id).Error)
		return row.Status
	}
	if statusOf(oldWaiting.ID) != TicketStatusClosed {
		t.Fatalf("expected oldWaiting closed, got %s", statusOf(oldWaiting.ID))
	}
	if statusOf(freshWaiting.ID) != TicketStatusWaiting || statusOf(oldOpen.ID) != TicketStatusOpen || statusOf(oldResolved.ID) != TicketStatusResolved {
		t.Fatalf("unexpected statuses after waiting-only sweep: fresh=%s open=%s resolved=%s",
			statusOf(freshWaiting.ID), statusOf(oldOpen.ID), statusOf(oldResolved.ID))
	}

	// Verify system auto-close message text
	var lastMsg model.TicketMessage
	must(t, db.Where("ticket_id = ?", oldWaiting.ID).Order("id DESC").First(&lastMsg).Error)
	if lastMsg.Author != "system" || !strings.Contains(lastMsg.Content, "72 小时") {
		t.Fatalf("unexpected auto-close system message: %+v", lastMsg)
	}

	// Scope waiting_resolved -> closes oldResolved, still keeps oldOpen
	must(t, s.UpdateSettings(map[string]string{"ticket_auto_close_scope": "waiting_resolved"}))
	closed, err = s.CloseExpiredTickets()
	must(t, err)
	if closed != 1 || statusOf(oldResolved.ID) != TicketStatusClosed || statusOf(oldOpen.ID) != TicketStatusOpen {
		t.Fatalf("waiting_resolved sweep failed: closed=%d resolved=%s open=%s", closed, statusOf(oldResolved.ID), statusOf(oldOpen.ID))
	}

	// Disabled (hours=0) -> closes nothing even with all_active
	must(t, s.UpdateSettings(map[string]string{"ticket_auto_close_hours": "0", "ticket_auto_close_scope": "all_active"}))
	closed, err = s.CloseExpiredTickets()
	must(t, err)
	if closed != 0 || statusOf(oldOpen.ID) != TicketStatusOpen {
		t.Fatalf("disabled auto-close still closed tickets: closed=%d open=%s", closed, statusOf(oldOpen.ID))
	}

	// Re-enable with 48h + all_active -> closes oldOpen
	must(t, s.UpdateSettings(map[string]string{"ticket_auto_close_hours": "48", "ticket_auto_close_scope": "all_active"}))
	closed, err = s.CloseExpiredTickets()
	must(t, err)
	if closed != 1 || statusOf(oldOpen.ID) != TicketStatusClosed {
		t.Fatalf("all_active sweep failed: closed=%d open=%s", closed, statusOf(oldOpen.ID))
	}
}

func TestStationTicketManualCloseTenantIsolation(t *testing.T) {
	s, _, p, _, _ := stationFixture(t)
	alice, err := s.ResolveStorefront("alice.example.test")
	must(t, err)
	bob, err := s.ResolveStorefront("bobby.example.test")
	must(t, err)

	order, err := alice.CreateOrder(CreateOrderReq{ProductID: p.ID, Quantity: 1, Contact: "alice-buyer@example.test"})
	must(t, err)
	ticket, err := alice.CreateTicket(order.OrderNo, order.Contact, "分站售后", "需要协助")
	must(t, err)

	// Bob must not close Alice's station ticket
	if err := bob.StationUpdateTicketStatus(ticket.Number, TicketStatusClosed, "hijack"); err == nil {
		t.Fatal("cross-tenant station closed another station's ticket")
	}
	// Alice can close and reopen her station ticket
	must(t, alice.StationUpdateTicketStatus(ticket.Number, TicketStatusClosed, "已处理完毕"))
	must(t, alice.StationUpdateTicketStatus(ticket.Number, TicketStatusOpen, ""))
}
