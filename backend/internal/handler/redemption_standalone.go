package handler

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wybo/backend/pkg/response"
)

// StandaloneRedeemPreview validates an external CDK code and opens a stateless sealed session.
func (h *Handler) StandaloneRedeemPreview(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	var req struct {
		Code         string `json:"code"`
		SessionToken string `json:"session_token"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Code) == "" {
		response.Error(c, 400, "请输入卡密兑换码")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	res, err := h.publicService(c).StandaloneRedeemPreview(ctx, req.Code, req.SessionToken)
	if err != nil {
		redemptionReplyErr(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.OK(c, res)
}

// StandaloneRedeemPreflight performs account preflight using a sealed standalone session.
func (h *Handler) StandaloneRedeemPreflight(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 280<<10)
	var req struct {
		SessionToken string `json:"session_token"`
		Session      string `json:"session"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.SessionToken) == "" {
		response.Error(c, 400, "兑换会话无效，请重新验码")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 35*time.Second)
	defer cancel()
	res, err := h.publicService(c).StandaloneRedeemPreflight(ctx, req.SessionToken, req.Session)
	if err != nil {
		redemptionReplyErr(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.OK(c, res)
}

// StandaloneRedeemRecover attempts grace-period subscription recovery for a standalone session.
func (h *Handler) StandaloneRedeemRecover(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
	var req struct {
		SessionToken   string `json:"session_token"`
		PreflightToken string `json:"preflight_token"`
		Confirmed      bool   `json:"confirmed"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.SessionToken) == "" {
		response.Error(c, 400, "参数错误")
		return
	}
	if !req.Confirmed {
		response.Error(c, 400, "请先勾选确认恢复宽限期订阅")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 35*time.Second)
	defer cancel()
	res, err := h.publicService(c).StandaloneRedeemRecover(ctx, req.SessionToken, req.PreflightToken)
	if err != nil {
		redemptionReplyErr(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.OK(c, res)
}

// StandaloneRedeemSubmit submits an idempotent recharge order for a standalone CDK.
func (h *Handler) StandaloneRedeemSubmit(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 280<<10)
	var req struct {
		SessionToken   string `json:"session_token"`
		PreflightToken string `json:"preflight_token"`
		Session        string `json:"session"`
		Authorized     bool   `json:"authorized"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.SessionToken) == "" {
		response.Error(c, 400, "参数错误")
		return
	}
	if !req.Authorized {
		response.Error(c, 400, "请先勾选确认授权本次账号充值")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 40*time.Second)
	defer cancel()
	res, err := h.publicService(c).StandaloneRedeemSubmit(ctx, req.SessionToken, req.PreflightToken, req.Session)
	if err != nil {
		redemptionReplyErr(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.OK(c, res)
}

// StandaloneRedeemStatus syncs live status for a standalone CDK redemption session.
func (h *Handler) StandaloneRedeemStatus(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
	var req struct {
		SessionToken string `json:"session_token"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.SessionToken) == "" {
		response.Error(c, 400, "兑换会话无效，请重新验码")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
	defer cancel()
	res, err := h.publicService(c).StandaloneRedeemStatus(ctx, req.SessionToken)
	if err != nil {
		redemptionReplyErr(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.OK(c, res)
}

// StandaloneRedeemCaptchaParams returns ephemeral Stripe 3DS verification parameters.
func (h *Handler) StandaloneRedeemCaptchaParams(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
	var req struct {
		SessionToken string `json:"session_token"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.SessionToken) == "" {
		response.Error(c, 400, "兑换会话无效")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
	defer cancel()
	res, err := h.publicService(c).StandaloneRedeemCaptchaParams(ctx, req.SessionToken)
	if err != nil {
		redemptionReplyErr(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.OK(c, res)
}

// StandaloneRedeemCaptchaComplete informs upstream after Stripe 3DS verification completes.
func (h *Handler) StandaloneRedeemCaptchaComplete(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
	var req struct {
		SessionToken string `json:"session_token"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.SessionToken) == "" {
		response.Error(c, 400, "兑换会话无效")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
	defer cancel()
	res, err := h.publicService(c).StandaloneRedeemCaptchaComplete(ctx, req.SessionToken)
	if err != nil {
		redemptionReplyErr(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.OK(c, res)
}
