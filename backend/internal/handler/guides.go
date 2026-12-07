package handler

import (
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wybo/backend/internal/model"
	"github.com/wybo/backend/internal/service"
	"github.com/wybo/backend/pkg/response"
)

type guideSection struct {
	Heading    string   `json:"heading"`
	Paragraphs []string `json:"paragraphs,omitempty"`
	Bullets    []string `json:"bullets,omitempty"`
}

type guideProductRow struct {
	ID           uint   `json:"id"`
	Name         string `json:"name"`
	Price        string `json:"price"`
	PriceCents   int64  `json:"price_cents"`
	UnitNote     string `json:"unit_note,omitempty"`
	Delivery     string `json:"delivery"`
	Availability string `json:"availability"`
	Highlight    string `json:"highlight"`
}

type guideSummary struct {
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	ShortTitle  string `json:"short_title"`
	Description string `json:"description"`
	Count       int    `json:"count"`
	LastMod     string `json:"last_mod,omitempty"`
}

type guideArticle struct {
	Slug        string            `json:"slug"`
	Title       string            `json:"title"`
	ShortTitle  string            `json:"short_title"`
	SEOTitle    string            `json:"seo_title"`
	Description string            `json:"description"`
	Lead        string            `json:"lead"`
	TableTitle  string            `json:"table_title"`
	UnitHeader  string            `json:"unit_header,omitempty"`
	Products    []guideProductRow `json:"products"`
	Sections    []guideSection    `json:"sections"`
	FAQs        []guideFAQ        `json:"faqs"`
	UpdatedAt   string            `json:"updated_at,omitempty"`
	Others      []guideSummary    `json:"others,omitempty"`
}

type guideSpec struct {
	Slug        string
	Title       string
	ShortTitle  string
	SEOTitle    string
	Description string
	Lead        string
	TableTitle  string
	UnitHeader  string
	Match       func(p model.Product) bool
	RowMeta     func(p model.Product) (unitNote, highlight string)
	Sections    []guideSection
	FAQs        []guideFAQ
}

var codexPointsRE = regexp.MustCompile(`(?i)(\d+)\s*点`)

func matchChatGPTPlan(p model.Product) bool {
	low := strings.ToLower(p.Name)
	return strings.Contains(low, "chatgpt") && (strings.Contains(low, "go") || strings.Contains(low, "plus") || strings.Contains(low, "pro"))
}

func matchGeminiPlan(p model.Product) bool {
	low := strings.ToLower(p.Name)
	return strings.Contains(low, "gemini")
}

func matchCodexCredits(p model.Product) bool {
	low := strings.ToLower(p.Name)
	return strings.Contains(low, "codex")
}

var storefrontGuideSpecs = []guideSpec{
	{
		Slug:        "chatgpt-plans",
		Title:       "ChatGPT Go、Plus 与 Pro（5x/20x/50x）菲区套餐区别与选购指南",
		ShortTitle:  "ChatGPT 套餐区别与菲区卡充指南",
		SEOTitle:    "ChatGPT Go/Plus/Pro 5x 20x 50x 菲区代充区别与选购指南",
		Description: "实时对比 ChatGPT Go、Plus 与 Pro 5x/20x/50x 菲区套餐售价、库存、账号升级路径、账单查询与 30 天质保退赔规则。",
		Lead:        "日常轻度对话与高性价比入门可选 ChatGPT Go 或 Plus（需无订阅免费版账号，不可覆盖）；重度推理与高频开发需求可按需选择 Pro 5x、20x 或 50x，支持从低档菲区套餐逐级升级。以下价格与库存实时同步自店铺当前上架数据。",
		TableTitle:  "当前在售 ChatGPT 套餐实时对比",
		UnitHeader:  "升级/适用账号",
		Match:       matchChatGPTPlan,
		RowMeta: func(p model.Product) (string, string) {
			low := strings.ToLower(p.Name)
			switch {
			case strings.Contains(low, "50x"):
				return "可由菲区 GO/Plus/Pro 100/200 升级", "卡付带账单 · 30 天质保掉订阅（封号不保）"
			case strings.Contains(low, "20x"):
				return "可由菲区 GO/Plus/Pro 100 升级", "卡付带账单 · 30 天质保掉订阅（封号不保）"
			case strings.Contains(low, "5x"):
				return "可由菲区 GO/Plus 升级", "卡付带账单 · 30 天质保掉订阅（封号不保）"
			case strings.Contains(low, "plus"):
				return "仅限无订阅免费版账号", "24 小时全自动卡充（约 30 秒）· 掉订阅按天退赔"
			case strings.Contains(low, "go"):
				return "入门月付套餐（菲区）", "适合轻度日常使用，详见商品页说明"
			default:
				return "以商品页说明为准", "请核对当前商品页适用条件"
			}
		},
		Sections: []guideSection{
			{
				Heading: "下单前必核对的账号条件",
				Bullets: []string{
					"会员不可覆盖：ChatGPT Plus 仅支持当前没有任何有效订阅的免费版账号进行信用卡充值，已有 Plus 订阅无法直接叠加。",
					"欠费账号不可充：如账号存在未取消续费的欠费订阅，请先处理完毕再下单。",
					"Pro 档位升级路径：Pro 5x 可由菲区 Go / Plus 升级；Pro 20x 可由菲区 Go / Plus / Pro 100 升级；Pro 50x 可由菲区 Go / Plus / Pro 100 / Pro 200 升级。",
					"账单可查：正规卡付带账单，开通后可在 ChatGPT 页面「左下角头像 → 设置 → 账单」查看对应记录。",
				},
			},
			{
				Heading: "充值异常、支付与质保规则",
				Bullets: []string{
					"黑号拒付处理：个别风控账号可能出现拒付，遇到拒付可先重试；多次重试仍失败时，建议更换账号充值。",
					"质保与退赔：Plus 正规卡充质保 30 天订阅，掉订阅按剩余天数退赔；Pro 5x/20x/50x 质保 30 天掉订阅，账号自身封号不在质保售后范围内。",
					"支付提示：支持支付宝、微信及 USDT 等店铺已启用渠道；使用链上付款时请注意补足网络手续费，避免因实收金额不足导致无法自动回调。",
				},
			},
		},
		FAQs: []guideFAQ{
			{
				Q: "账号里还有未到期的 ChatGPT Plus，可以直接续费覆盖吗？",
				A: "不可以。Plus 菲区卡充不支持覆盖已有订阅，必须等当前订阅完全到期、恢复为免费版账号后才能充值。",
			},
			{
				Q: "如何确认是正规卡充？账单在哪里看？",
				A: "充值完成后，登录 ChatGPT 点击左下角头像，进入「设置 → 账单」即可查看对应的订阅账单记录。",
			},
			{
				Q: "ChatGPT 掉订阅或封号怎么售后？",
				A: "Plus 与 Pro 均提供 30 天掉订阅质保（Plus 掉订阅按天数退赔），具体以各商品页说明为准；因个人使用环境或违规导致的账号封号不在质保范围内。",
			},
			{
				Q: "Plus 和 Pro 5x/20x/50x 之间可以升级吗？",
				A: "可以。Pro 5x 支持从菲区 Go/Plus 升级，Pro 20x 支持从菲区 Go/Plus/Pro 100 升级，Pro 50x 支持从菲区 Go/Plus/Pro 100/Pro 200 升级。",
			},
		},
	},
	{
		Slug:        "gemini-plans",
		Title:       "Gemini AI Plus、Pro 与 Ultra 美区正价套餐对比与选购指南",
		ShortTitle:  "Gemini AI 美区正价套餐对比",
		SEOTitle:    "Gemini AI Plus/Pro/Ultra 20TB 美区正价套餐对比与选购指南",
		Description: "实时对比 Gemini AI Plus、Pro（月付/年付）与 Ultra（含 20TB）美区正价套餐当前售价、发货方式、库存状态与兑换流程。",
		Lead:        "轻度体验可选 Gemini AI Plus 月付，常规高频办公与开发建议选 Gemini AI Pro（支持月付或年付），需要更高配额或 20TB 云端存储空间则选择 Gemini AI Ultra 系列。下表价格与库存实时同步自当前在售商品。",
		TableTitle:  "当前在售 Gemini AI 美区正价套餐对比",
		UnitHeader:  "周期 / 规格",
		Match:       matchGeminiPlan,
		RowMeta: func(p model.Product) (string, string) {
			low := strings.ToLower(p.Name)
			cycle := "月付 · 美区正价"
			if strings.Contains(p.Name, "年付") {
				cycle = "年付 · 美区正价"
			}
			switch {
			case strings.Contains(low, "ultra") && strings.Contains(low, "20tb"):
				return cycle + " · 20TB", "旗舰档位 + 20TB 存储方案，下单前请确认库存"
			case strings.Contains(low, "ultra"):
				return cycle, "旗舰档位，适合重度 AI 工作流"
			case strings.Contains(low, "pro") && strings.Contains(p.Name, "年付"):
				return cycle, "长期订阅省去每月续费"
			case strings.Contains(low, "pro"):
				return cycle, "主力均衡档位，支持按月灵活订阅"
			case strings.Contains(low, "plus"):
				return cycle, "入门尝鲜档位，按月付费"
			default:
				return cycle, "以商品详情页说明为准"
			}
		},
		Sections: []guideSection{
			{
				Heading: "Plus、Pro、Ultra 怎么按需选择？",
				Bullets: []string{
					"Gemini AI Plus（月付）：适合首次体验或轻度日常问答，单月投入最低，方便先测试自身网络和使用场景。",
					"Gemini AI Pro（月付 / 年付）：适合每天高频使用写作、编程、长文档分析的用户；确定长期使用可直接对比年付与月付实时售价。",
					"Gemini AI Ultra / Ultra 20TB（月付）：适合有重度 AI 配额需求或同时需要 20TB Google 大容量存储的进阶用户。",
				},
			},
			{
				Heading: "下单、支付与兑换说明",
				Bullets: []string{
					"下单时请填写可正常收件的邮箱，并妥善保存系统生成的订单号。",
					"自动发货商品付款到账后，可在「我的订单」凭订单号和下单邮箱领取卡密，并按页面提供的兑换入口完成操作。",
					"若目标档位暂时显示「暂时售罄」，可通过首页或订单页联系方式咨询客服确认补货时间；单笔金额超过渠道限额时也可联系客服下单。",
				},
			},
		},
		FAQs: []guideFAQ{
			{
				Q: "Gemini AI Pro 月付和年付应该选哪个？",
				A: "如果刚开始使用，建议先选月付确认适合自己的工作流与网络环境；确认长期稳定使用后，可结合上表实时售价选择年付。",
			},
			{
				Q: "Gemini AI Ultra 和 Ultra 20TB 有什么区别？",
				A: "两款均为美区正价旗舰月付档位，其中 Ultra 20TB 明确包含 20TB 存储规格；下单前请点击对应商品页核对最新售价、库存与说明。",
			},
			{
				Q: "付款后在哪里兑换 Gemini 套餐？",
				A: "付款成功后进入「我的订单」，输入订单号与下单邮箱即可查看卡密及对应兑换链接（已配置兑换说明的商品会在订单页一并展示）。",
			},
		},
	},
	{
		Slug:        "codex-credits",
		Title:       "Codex 点数额度怎么选？单点成本对比与充值须知",
		ShortTitle:  "Codex 点数单价对比与充值须知",
		SEOTitle:    "Codex 点数额度充值价格对比（250～25000 点单价计算与须知）",
		Description: "实时计算 Codex 250～25000 点各档位单点成本（元/点），说明 GPT Free 账号限制、卡付账单查询、拒付处理与质保规则。",
		Lead:        "Codex 额度点支持 250 至 25000 点多档充值，单次档位越高、每点折合成本越低；注意 GPT Free 免费版账号无法购买 Codex 额度。下表根据当前商品售价自动计算每点单价。",
		TableTitle:  "Codex 各档位实时售价与单点成本对比",
		UnitHeader:  "折合单点成本",
		Match:       matchCodexCredits,
		RowMeta: func(p model.Product) (string, string) {
			unit := "—"
			if m := codexPointsRE.FindStringSubmatch(p.Name); m != nil && p.PriceCents > 0 {
				if pts, err := strconv.ParseInt(m[1], 10, 64); err == nil && pts > 0 {
					unit = fmt.Sprintf("¥%.3f / 点", float64(p.PriceCents)/100.0/float64(pts))
				}
			}
			return unit, "卡付带账单 · 即充即用 · 质保到账"
		},
		Sections: []guideSection{
			{
				Heading: "充值前必须了解的 4 条规则",
				Bullets: []string{
					"不支持免费版账号：GPT FREE 账号无法购买 Codex 额度，请确保待充值账号已具备有效付费订阅。",
					"卡付带账单：充值完成后可在「左下角头像 → 设置 → 账单」核对对应账单记录。",
					"黑号拒付处理：个别风控账号可能出现拒付，遇到时可重试；多次重试仍失败的账号请更换其他账号充值。",
					"即充即用与质保：手工发货按单处理，额度点即充即用，质保到账。",
				},
			},
			{
				Heading: "如何挑选合适档位？",
				Bullets: []string{
					"初次充值或不确定账号风控状态时，建议先选 250 点或 500 点小额档位测试到账。",
					"持续使用 Codex 进行日常开发的个人或团队，可参考上表「折合单点成本」，优先选择 1000～25000 点档位降低单位成本。",
					"若订单金额超过支付宝/微信单笔收款限额，可选择 USDT 支付或直接联系客服协助下单。",
				},
			},
		},
		FAQs: []guideFAQ{
			{
				Q: "GPT Free 免费账号可以直接充值 Codex 额度吗？",
				A: "不可以。根据平台规则，GPT FREE 账号无法购买 Codex 额度点，需要具备有效付费订阅的账号才能充值。",
			},
			{
				Q: "Codex 额度是自动发卡还是手工发货？有账单吗？",
				A: "以各档位商品页标注为准（当前 Codex 额度为手工发货）。均为卡付带账单，到账后可在「左下角头像 → 设置 → 账单」查看，质保到账。",
			},
			{
				Q: "充值时提示拒付怎么办？",
				A: "个别风控/黑号会出现拒付情况，可先尝试重试；若多次重试仍失败，建议更换正常账号进行充值。",
			},
		},
	},
}

func guideAvailability(p model.Product, paused bool) (delivery, availability string) {
	if p.DeliveryMode == model.DeliveryManual {
		delivery = "手工发货"
	} else {
		delivery = "自动发卡"
	}
	switch {
	case paused:
		availability = "店铺暂停营业"
	case p.DeliveryMode == model.DeliveryManual:
		availability = "按需发货"
	case p.Stock > 0:
		availability = fmt.Sprintf("有货（%d）", p.Stock)
	default:
		availability = "暂时售罄"
	}
	return delivery, availability
}

func loadStorefrontProducts(svc *service.Service) ([]model.Product, error) {
	list, _, err := svc.ListProducts(0, "", 1, 200)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func buildGuideArticle(spec guideSpec, products []model.Product, paused bool) (guideArticle, bool) {
	var matched []model.Product
	var latest time.Time
	for _, prod := range products {
		if !prod.Enabled || !spec.Match(prod) {
			continue
		}
		matched = append(matched, prod)
		if prod.UpdatedAt.After(latest) {
			latest = prod.UpdatedAt
		}
	}
	if len(matched) == 0 {
		return guideArticle{}, false
	}
	sort.SliceStable(matched, func(i, j int) bool {
		if matched[i].PriceCents != matched[j].PriceCents {
			if matched[i].PriceCents == 0 {
				return false
			}
			if matched[j].PriceCents == 0 {
				return true
			}
			return matched[i].PriceCents < matched[j].PriceCents
		}
		return matched[i].ID < matched[j].ID
	})
	rows := make([]guideProductRow, 0, len(matched))
	for _, prod := range matched {
		price := "待定价"
		if prod.PriceCents > 0 {
			price = fmt.Sprintf("¥%d.%02d", prod.PriceCents/100, prod.PriceCents%100)
		}
		delivery, avail := guideAvailability(prod, paused)
		unit, highlight := spec.RowMeta(prod)
		rows = append(rows, guideProductRow{
			ID:           prod.ID,
			Name:         prod.Name,
			Price:        price,
			PriceCents:   prod.PriceCents,
			UnitNote:     unit,
			Delivery:     delivery,
			Availability: avail,
			Highlight:    highlight,
		})
	}
	updated := ""
	if !latest.IsZero() {
		updated = latest.UTC().Format(time.RFC3339)
	}
	return guideArticle{
		Slug:        spec.Slug,
		Title:       spec.Title,
		ShortTitle:  spec.ShortTitle,
		SEOTitle:    spec.SEOTitle,
		Description: spec.Description,
		Lead:        spec.Lead,
		TableTitle:  spec.TableTitle,
		UnitHeader:  spec.UnitHeader,
		Products:    rows,
		Sections:    spec.Sections,
		FAQs:        spec.FAQs,
		UpdatedAt:   updated,
	}, true
}

func activeGuideSummaries(svc *service.Service) ([]guideSummary, error) {
	products, err := loadStorefrontProducts(svc)
	if err != nil {
		return nil, err
	}
	paused := svc.SiteInfo()["station_status"] == "paused"
	out := make([]guideSummary, 0, len(storefrontGuideSpecs))
	for _, spec := range storefrontGuideSpecs {
		art, ok := buildGuideArticle(spec, products, paused)
		if !ok {
			continue
		}
		out = append(out, guideSummary{
			Slug:        art.Slug,
			Title:       art.Title,
			ShortTitle:  art.ShortTitle,
			Description: art.Description,
			Count:       len(art.Products),
			LastMod:     art.UpdatedAt,
		})
	}
	return out, nil
}

func matchingGuidesForProduct(prod model.Product) []guideSummary {
	var out []guideSummary
	for _, spec := range storefrontGuideSpecs {
		if spec.Match(prod) {
			out = append(out, guideSummary{
				Slug:        spec.Slug,
				Title:       spec.Title,
				ShortTitle:  spec.ShortTitle,
				Description: spec.Description,
			})
		}
	}
	return out
}

func resolveGuideArticle(svc *service.Service, slug string) (*guideArticle, bool, error) {
	products, err := loadStorefrontProducts(svc)
	if err != nil {
		return nil, false, err
	}
	paused := svc.SiteInfo()["station_status"] == "paused"
	var found *guideArticle
	var others []guideSummary
	for _, spec := range storefrontGuideSpecs {
		art, ok := buildGuideArticle(spec, products, paused)
		if !ok {
			continue
		}
		if spec.Slug == slug {
			cp := art
			found = &cp
		} else {
			others = append(others, guideSummary{
				Slug:        art.Slug,
				Title:       art.Title,
				ShortTitle:  art.ShortTitle,
				Description: art.Description,
				Count:       len(art.Products),
				LastMod:     art.UpdatedAt,
			})
		}
	}
	if found == nil {
		return nil, false, nil
	}
	found.Others = others
	return found, true, nil
}

// PublicGuides 返回当前店铺有对应在售商品的选购指南摘要列表。
func (h *Handler) PublicGuides(c *gin.Context) {
	list, err := activeGuideSummaries(h.publicService(c))
	if err != nil {
		response.Error(c, http.StatusServiceUnavailable, "暂时无法加载选购指南")
		return
	}
	response.OK(c, list)
}

// PublicGuideDetail 返回单篇选购指南详情（含实时价格与库存）。
func (h *Handler) PublicGuideDetail(c *gin.Context) {
	art, ok, err := resolveGuideArticle(h.publicService(c), strings.TrimSpace(c.Param("slug")))
	if err != nil {
		response.Error(c, http.StatusServiceUnavailable, "暂时无法加载选购指南")
		return
	}
	if !ok {
		response.Error(c, http.StatusNotFound, "指南不存在")
		return
	}
	response.OK(c, art)
}
