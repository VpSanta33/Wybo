package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wybo/backend/internal/service"
	"github.com/wybo/backend/pkg/response"
)

func parseCardIDParam(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("cardId"), 10, 32)
	if err != nil || id == 0 {
		return 0, false
	}
	return uint(id), true
}

func redemptionReplyErr(c *gin.Context, err error) {
	if errors.Is(err, service.ErrOrderNotFound) {
		response.Error(c, 404, "订单不存在")
		return
	}
	var apiErr *service.CDKAPIError
	if errors.As(err, &apiErr) {
		status := http.StatusBadRequest
		if apiErr.HTTPStatus == http.StatusTooManyRequests {
			status = http.StatusTooManyRequests
		} else if apiErr.HTTPStatus >= 500 || apiErr.HTTPStatus == 0 {
			status = http.StatusBadGateway
		}
		c.JSON(status, gin.H{
			"code":       status,
			"message":    apiErr.SafeMessage,
			"error_code": apiErr.ErrorCode,
		})
		return
	}
	response.Error(c, 400, err.Error())
}

// RedeemPreview starts/resumes an in-site redemption preview for one delivered card.
func (h *Handler) RedeemPreview(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	cardID, ok := parseCardIDParam(c)
	if !ok {
		response.Error(c, 400, "卡密编号无效")
		return
	}
	var req struct {
		Contact string `json:"contact"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Contact) == "" {
		response.Error(c, 400, "请提供订单联系方式")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 35*time.Second)
	defer cancel()
	res, err := h.publicService(c).RedeemStartPreview(ctx, c.Param("orderNo"), req.Contact, cardID)
	if err != nil {
		redemptionReplyErr(c, err)
		return
	}
	response.OK(c, res)
}

// RedeemPreflight validates customer account credentials via upstream preflight without storing them.
func (h *Handler) RedeemPreflight(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 320*1024)
	cardID, ok := parseCardIDParam(c)
	if !ok {
		response.Error(c, 400, "卡密编号无效")
		return
	}
	var req struct {
		Contact string `json:"contact"`
		Session string `json:"session"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Contact) == "" || strings.TrimSpace(req.Session) == "" {
		response.Error(c, 400, "请填写完整的联系方式与账号凭据")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 35*time.Second)
	defer cancel()
	res, err := h.publicService(c).RedeemPreflight(ctx, c.Param("orderNo"), req.Contact, cardID, req.Session)
	if err != nil {
		redemptionReplyErr(c, err)
		return
	}
	response.OK(c, res)
}

// RedeemRecoverSubscription cancels an eligible grace-period subscription after explicit customer confirmation.
func (h *Handler) RedeemRecoverSubscription(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	cardID, ok := parseCardIDParam(c)
	if !ok {
		response.Error(c, 400, "卡密编号无效")
		return
	}
	var req struct {
		Contact        string `json:"contact"`
		PreflightToken string `json:"preflight_token"`
		Confirmed      bool   `json:"confirmed"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || !req.Confirmed || strings.TrimSpace(req.Contact) == "" || strings.TrimSpace(req.PreflightToken) == "" {
		response.Error(c, 400, "请先阅读提示并勾选确认解除宽限期原订阅")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 35*time.Second)
	defer cancel()
	res, err := h.publicService(c).RedeemRecoverSubscription(ctx, c.Param("orderNo"), req.Contact, cardID, req.PreflightToken)
	if err != nil {
		redemptionReplyErr(c, err)
		return
	}
	response.OK(c, res)
}

// RedeemSubmit submits the recharge order idempotently.
func (h *Handler) RedeemSubmit(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 320*1024)
	cardID, ok := parseCardIDParam(c)
	if !ok {
		response.Error(c, 400, "卡密编号无效")
		return
	}
	var req struct {
		Contact        string `json:"contact"`
		PreflightToken string `json:"preflight_token"`
		Session        string `json:"session"`
		Authorized     bool   `json:"authorized"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Contact) == "" {
		response.Error(c, 400, "参数错误")
		return
	}
	if !req.Authorized {
		response.Error(c, 400, "请先勾选确认授权本次账号充值")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 40*time.Second)
	defer cancel()
	res, err := h.publicService(c).RedeemSubmit(ctx, c.Param("orderNo"), req.Contact, cardID, req.PreflightToken, req.Session)
	if err != nil {
		redemptionReplyErr(c, err)
		return
	}
	response.OK(c, res)
}

// RedeemStatus syncs and returns the live redemption state for one card.
func (h *Handler) RedeemStatus(c *gin.Context) {
	cardID, ok := parseCardIDParam(c)
	if !ok {
		response.Error(c, 400, "卡密编号无效")
		return
	}
	contact := strings.TrimSpace(c.Query("contact"))
	if contact == "" {
		contact = strings.TrimSpace(c.GetHeader("X-Order-Contact"))
	}
	if contact == "" {
		response.Error(c, 404, "订单不存在")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
	defer cancel()
	res, err := h.publicService(c).RedeemSyncStatus(ctx, c.Param("orderNo"), contact, cardID)
	if err != nil {
		redemptionReplyErr(c, err)
		return
	}
	response.OK(c, res)
}

// RedeemCaptchaParams fetches ephemeral Stripe 3DS verification parameters for the order's browser.
func (h *Handler) RedeemCaptchaParams(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	cardID, ok := parseCardIDParam(c)
	if !ok {
		response.Error(c, 400, "卡密编号无效")
		return
	}
	var req struct {
		Contact string `json:"contact"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Contact) == "" {
		response.Error(c, 400, "请提供订单联系方式")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
	defer cancel()
	res, err := h.publicService(c).RedeemCaptchaParams(ctx, c.Param("orderNo"), req.Contact, cardID)
	if err != nil {
		redemptionReplyErr(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.OK(c, res)
}

// RedeemCaptchaComplete informs the upstream redemption service after Stripe 3DS action finishes.
func (h *Handler) RedeemCaptchaComplete(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	cardID, ok := parseCardIDParam(c)
	if !ok {
		response.Error(c, 400, "卡密编号无效")
		return
	}
	var req struct {
		Contact string `json:"contact"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Contact) == "" {
		response.Error(c, 400, "请提供订单联系方式")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
	defer cancel()
	res, err := h.publicService(c).RedeemCaptchaComplete(ctx, c.Param("orderNo"), req.Contact, cardID)
	if err != nil {
		redemptionReplyErr(c, err)
		return
	}
	response.OK(c, res)
}

// AdminSyncOrderRedemptions triggers a live upstream sync for all direct-redeem cards on an order.
func (h *Handler) AdminSyncOrderRedemptions(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 35*time.Second)
	defer cancel()
	rows, err := h.svc.AdminSyncOrderRedemptions(ctx, c.Param("orderNo"))
	if err != nil {
		redemptionReplyErr(c, err)
		return
	}
	response.OK(c, gin.H{"card_redemptions": rows})
}

// AdminListRedemptions lists direct-redeem monitor queue and summary counters.
func (h *Handler) AdminListRedemptions(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	res, err := h.svc.AdminListRedemptions(c.Query("filter"), c.Query("q"), page, size)
	if err != nil {
		response.Error(c, 500, "加载直充监控列表失败")
		return
	}
	response.OK(c, res)
}
