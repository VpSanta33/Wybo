package service

import (
	"testing"

	"github.com/wybo/backend/internal/model"
)

func TestTicketWithImagesValidationAndPersistence(t *testing.T) {
	svc, _, prod := operationsFixture(t)
	order, err := svc.CreateOrder(CreateOrderReq{
		ProductID: prod.ID,
		Quantity:  1,
		Contact:   "buyer-img@example.com",
		Email:     "buyer-img@example.com",
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}

	// Reject external URL, path traversal, SVG, and > 4 images
	for _, bad := range [][]string{
		{"https://evil.example.com/a.png"},
		{"/uploads/../secret.png"},
		{"/uploads/ticket-abc.svg"},
		{"javascript:alert(1)"},
		{
			"/uploads/ticket-1.png",
			"/uploads/ticket-2.png",
			"/uploads/ticket-3.png",
			"/uploads/ticket-4.png",
			"/uploads/ticket-5.png",
		},
	} {
		if _, err := svc.CreateTicketWithImages(order.OrderNo, order.Contact, "报错截图", "请查看", bad); err == nil {
			t.Fatalf("expected error for invalid images %v", bad)
		}
	}

	// Valid create with screenshots (deduplicated)
	imgs := []string{"/uploads/ticket-err01.png", "/uploads/ticket-err02.jpg", "/uploads/ticket-err01.png"}
	ticket, err := svc.CreateTicketWithImages(order.OrderNo, order.Contact, "充值报错截图", "如图所示报错", imgs)
	if err != nil {
		t.Fatalf("CreateTicketWithImages: %v", err)
	}

	// Valid image-only reply from customer and merchant
	if err := svc.ReplyTicketWithImages(ticket.Number, "", "open", false, false, order.OrderNo, order.Contact, []string{"/uploads/ticket-err03.png"}); err != nil {
		t.Fatalf("customer image-only reply: %v", err)
	}
	if err := svc.ReplyTicketWithImages(ticket.Number, "请按截图操作", "waiting", false, true, "", "", []string{"/uploads/ticket-guide01.jpg"}); err != nil {
		t.Fatalf("merchant reply with image: %v", err)
	}

	threads, err := svc.CustomerTickets(order.OrderNo, order.Contact)
	if err != nil || len(threads) != 1 {
		t.Fatalf("CustomerTickets: len=%d err=%v", len(threads), err)
	}
	msgs, ok := threads[0]["messages"].([]model.TicketMessage)
	if !ok || len(msgs) != 3 {
		t.Fatalf("expected 3 messages, got %#v", threads[0]["messages"])
	}
	if len(msgs[0].Images) != 2 || msgs[0].Images[0] != "/uploads/ticket-err01.png" || msgs[0].Images[1] != "/uploads/ticket-err02.jpg" {
		t.Fatalf("unexpected create message images: %#v", msgs[0].Images)
	}
	if len(msgs[1].Images) != 1 || msgs[1].Images[0] != "/uploads/ticket-err03.png" {
		t.Fatalf("unexpected customer reply images: %#v", msgs[1].Images)
	}
	if len(msgs[2].Images) != 1 || msgs[2].Images[0] != "/uploads/ticket-guide01.jpg" {
		t.Fatalf("unexpected merchant reply images: %#v", msgs[2].Images)
	}
}
