package handler

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wybo/backend/internal/service"
	"github.com/wybo/backend/pkg/response"
)

// SubscribeProductAlert lets visitors opt into new-arrival or product restock email alerts.
func (h *Handler) SubscribeProductAlert(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var req struct {
		Email     string `json:"email"`
		Kind      string `json:"kind"`
		ProductID uint   `json:"product_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, 400, "请填写有效的邮箱地址")
		return
	}
	sub, err := h.publicService(c).SubscribeProductAlert(req.Email, req.Kind, req.ProductID)
	if err != nil {
		response.Error(c, 400, err.Error())
		return
	}
	msg := "订阅成功！有新品上架或限量补货时会第一时间通知您。"
	if sub.Kind == "restock" {
		msg = "已登记到货提醒！该商品补货后将第一时间发邮件通知您。"
	}
	response.OK(c, gin.H{"subscribed": true, "kind": sub.Kind, "message": msg})
}

// UnsubscribeProductAlert handles 1-click email unsubscribe links cleanly.
func (h *Handler) UnsubscribeProductAlert(c *gin.Context) {
	token := strings.TrimSpace(c.Query("token"))
	email, err := h.svc.UnsubscribeProductAlert(token)
	shop := h.svc.SiteInfo()["site_name"]
	if shop == "" {
		shop = "泡泡铺"
	}
	origin := h.svc.StorefrontOrigin()
	homeHref := "/"
	if origin != "" {
		homeHref = origin + "/"
	}
	title := "已成功退订上新与补货通知"
	desc := fmt.Sprintf("邮箱 %s 将不再收到来自 %s 的上新与补货推送邮件（订单发货通知不受影响）。", email, shop)
	statusCode := http.StatusOK
	if err != nil {
		title = "退订链接无效或已失效"
		desc = err.Error()
		statusCode = http.StatusBadRequest
	}
	page := fmt.Sprintf(`<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex,nofollow"><title>%s · %s</title>
<style>body{margin:0;min-height:100vh;display:grid;place-items:center;padding:24px;background:#f8f7f3;color:#181715;font-family:-apple-system,BlinkMacSystemFont,'PingFang SC','Microsoft YaHei',sans-serif}.card{max-width:440px;width:100%%;background:#fff;border:1px solid #e7e3da;border-radius:24px;padding:30px 26px;text-align:center;box-shadow:0 16px 36px -22px rgba(24,23,21,.18)}h1{margin:0 0 10px;font-size:20px}p{margin:0 0 22px;font-size:14px;line-height:1.65;color:#66635c}a{display:inline-block;padding:10px 22px;border-radius:999px;background:#181715;color:#fff;text-decoration:none;font-size:13.5px;font-weight:600}</style>
</head><body><div class="card"><h1>%s</h1><p>%s</p><a href="%s">返回 %s</a></div></body></html>`,
		html.EscapeString(title),
		html.EscapeString(shop),
		html.EscapeString(title),
		html.EscapeString(desc),
		html.EscapeString(homeHref),
		html.EscapeString(shop),
	)
	c.Header("Cache-Control", "no-store")
	c.Data(statusCode, "text/html; charset=utf-8", []byte(page))
}

// AdminTestTelegram tests the configured Telegram Bot Token and Channel ID.
func (h *Handler) AdminTestTelegram(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	if err := h.svc.TestTelegramChannel(ctx); err != nil {
		response.Error(c, 400, err.Error())
		return
	}
	response.OK(c, gin.H{"message": "已成功向 Telegram 频道发送测试播报"})
}

// AdminBroadcastOverview returns subscriber metrics, channel states, and recent broadcast history.
func (h *Handler) AdminBroadcastOverview(c *gin.Context) {
	data, err := h.svc.BroadcastOverview()
	if err != nil {
		response.Error(c, 500, "加载上新触达数据失败")
		return
	}
	response.OK(c, data)
}

// AdminBroadcastTelegram sends a new-arrival/restock broadcast to the Telegram channel.
func (h *Handler) AdminBroadcastTelegram(c *gin.Context) {
	var req service.BroadcastReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, 400, "参数错误")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	rec, err := h.svc.BroadcastTelegram(ctx, c.GetUint("admin_id"), req)
	if err != nil {
		response.Error(c, 400, err.Error())
		return
	}
	response.OK(c, rec)
}

// AdminBroadcastEmail sends a new-arrival/restock email batch via Resend.
func (h *Handler) AdminBroadcastEmail(c *gin.Context) {
	var req service.BroadcastReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, 400, "参数错误")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 90*time.Second)
	defer cancel()
	rec, err := h.svc.BroadcastEmail(ctx, c.GetUint("admin_id"), req)
	if err != nil {
		response.Error(c, 400, err.Error())
		return
	}
	response.OK(c, rec)
}

// AdminDeleteSubscriber deletes one email subscription record.
func (h *Handler) AdminDeleteSubscriber(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		response.Error(c, 400, "订阅编号无效")
		return
	}
	if err := h.svc.DeleteSubscriber(uint(id)); err != nil {
		response.Error(c, 400, err.Error())
		return
	}
	response.OK(c, nil)
}
