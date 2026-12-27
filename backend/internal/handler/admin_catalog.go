package handler

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/wybo/backend/internal/model"
	"github.com/wybo/backend/internal/service"
	"github.com/wybo/backend/pkg/response"
)

// AdminCreateCategory 新增分类
func (h *Handler) AdminCreateCategory(c *gin.Context) {
	var req struct {
		Name string `json:"name"`
		Sort int    `json:"sort"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, 400, "参数错误，请检查分类名称与整数权重")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		response.Error(c, 400, "分类名必填")
		return
	}
	cat, err := h.svc.CreateCategory(req.Name, req.Sort)
	if errors.Is(err, service.ErrCategoryName) || errors.Is(err, service.ErrCategorySort) {
		response.Error(c, 400, err.Error())
		return
	}
	if err != nil {
		response.Error(c, 500, "创建失败")
		return
	}
	response.OK(c, cat)
}

// AdminListCategories 分类列表
func (h *Handler) AdminListCategories(c *gin.Context) {
	list, err := h.svc.AdminCategories()
	if err != nil {
		response.Error(c, 500, "查询失败")
		return
	}
	response.OK(c, list)
}

// AdminCreateProduct 新增商品
func (h *Handler) AdminCreateProduct(c *gin.Context) {
	var req struct {
		Enabled            *bool  `json:"enabled"`
		CategoryID         uint   `json:"category_id"`
		Name               string `json:"name"`
		Region             string `json:"region"`
		Description        string `json:"description"`
		Cover              string `json:"cover"`
		DeliveryMode       string `json:"delivery_mode"`
		PriceCents         int64  `json:"price_cents"`
		CostCents          *int64 `json:"cost_cents"`
		OriginalPriceCents int64  `json:"original_price_cents"`
		RedeemURL          string `json:"redeem_url"`
		RedeemGuide        string `json:"redeem_guide"`
		DirectRedeem       bool   `json:"direct_redeem"`
		RedeemProductHint  string `json:"redeem_product_hint"`
		BillingCycleDays   int    `json:"billing_cycle_days"`
		IsNew              bool   `json:"is_new"`
		Featured           bool   `json:"featured"`
		Sort               int    `json:"sort"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, 400, "参数错误")
		return
	}
	if req.CategoryID == 0 || req.Name == "" || req.PriceCents < 0 || (req.CostCents != nil && *req.CostCents < 0) {
		response.Error(c, 400, "分类和名称必填，价格不能为负数（0 表示待定价）")
		return
	}
	if req.BillingCycleDays < -1 || req.BillingCycleDays > 3650 {
		response.Error(c, 400, "订阅周期天数无效（支持 -1 关闭、0 自动识别或 1–3650 天）")
		return
	}
	p := &model.Product{
		CategoryID: req.CategoryID, Name: req.Name, Region: req.Region, Description: req.Description,
		Cover: req.Cover, DeliveryMode: req.DeliveryMode, PriceCents: req.PriceCents, OriginalPriceCents: req.OriginalPriceCents,
		CostCents: req.CostCents,
		RedeemURL: req.RedeemURL, RedeemGuide: req.RedeemGuide,
		DirectRedeem: req.DirectRedeem, RedeemProductHint: req.RedeemProductHint,
		BillingCycleDays: req.BillingCycleDays,
		IsNew: req.IsNew, Featured: req.Featured,
		Sort: req.Sort, Enabled: true,
	}
	if req.Enabled != nil {
		p.Enabled = *req.Enabled
	}
	if err := h.svc.CreateProduct(p); err != nil {
		response.Error(c, 400, err.Error())
		return
	}
	if p.Enabled && p.PriceCents > 0 {
		copied := *p
		go h.svc.AutoBroadcastNewProduct(&copied)
	}
	response.OK(c, p)
}

// AdminListProducts 商品列表
func (h *Handler) AdminListProducts(c *gin.Context) {
	page, size := pageSize(c)
	list, total, err := h.svc.AdminProducts(page, size)
	if err != nil {
		response.Error(c, 500, "查询失败")
		return
	}
	if c.GetString("admin_role") == "support" {
		for i := range list {
			list[i].CostCents = nil
		}
	}
	response.OK(c, gin.H{"list": list, "total": total})
}
