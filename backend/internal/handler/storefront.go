package handler

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/wybo/backend/internal/model"
	"github.com/wybo/backend/internal/service"
	"github.com/wybo/backend/pkg/response"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

//go:embed storefront.html
var storefrontFragments string

func (h *Handler) storefrontTemplate() (*template.Template, error) {
	h.frontendMu.Lock()
	defer h.frontendMu.Unlock()
	if h.frontend != nil {
		return h.frontend, nil
	}
	raw, err := os.ReadFile(h.cfg.Server.FrontendIndex)
	if err != nil {
		return nil, err
	}
	before, rest, head := strings.Cut(string(raw), "<!--storefront-head-->")
	_, after, end := strings.Cut(rest, "<!--/storefront-head-->")
	const root = `<div id="root"></div>`
	if !head || !end || !strings.Contains(after, root) {
		return nil, errors.New("frontend index.html is missing storefront template markers")
	}
	shell := before + `{{template "metadata" .}}` + strings.Replace(after, root, `<div id="root">{{template "content" .}}</div>`, 1)
	h.frontend, err = template.New("index").Parse(shell + storefrontFragments)
	return h.frontend, err
}

type pageMetadata struct {
	Title         string         `json:"title"`
	Description   string         `json:"description"`
	URL           string         `json:"url"`
	Image         string         `json:"image"`
	Type          string         `json:"type"`
	PriceAmount   string         `json:"price_amount,omitempty"`
	PriceCurrency string         `json:"price_currency,omitempty"`
	Indexable     bool           `json:"indexable"`
	Structured    map[string]any `json:"structured,omitempty"`
	Breadcrumb    map[string]any `json:"breadcrumb,omitempty"`
}

type catalogueGroup struct {
	Name  string
	Links []service.CatalogueLink
}

type guideFAQ struct {
	Q string `json:"q"`
	A string `json:"a"`
}

var guideFAQs = []guideFAQ{
	{
		Q: "如何选购和下单？",
		A: "选择分类和商品，阅读商品说明，填写接收邮箱并确认数量。核对订单后前往付款，发货方式以商品页面为准。",
	},
	{
		Q: "付款后，在哪里领取卡密？",
		A: "支付完成后，在「订单查询」中输入订单号与下单时填写的联系方式，即可查看订单状态。已完成的真实订单会展示卡密，请妥善保存，勿向他人透露。",
	},
	{
		Q: "不小心关掉页面，订单还能找回来吗？",
		A: "可以。当前浏览器会保存最近的订单号，你可以到「订单查询」选中订单并填写原联系方式。如果更换了浏览器，需要手动输入订单号。请在下单后保存好订单号。",
	},
	{
		Q: "购买前，有什么需要注意的？",
		A: "请仔细阅读商品的适用地区、兑换方式、使用期限和售后说明。数字商品在卡密发放后通常无法撤回，遇到问题可先查看订单状态和购买指南，再通过店铺公布的联系方式联系店主。",
	},
}

type storefrontPage struct {
	Meta         pageMetadata
	Path         string
	Name         string
	Favicon      string
	CategoryName string
	Heading      string
	Body         string
	RedeemGuide  string
	Price        string
	Availability string
	ProductID    uint
	PaidOrders   int64
	Cover        string
	Links        []service.CatalogueLink
	Groups       []catalogueGroup
	Related      []service.CatalogueLink
	Guides       []guideSummary
	Article      *guideArticle
	FAQs         []guideFAQ
}

const guideDescription = "从选择套餐、填写接收邮箱到付款和领取商品，了解下单、查单和兑换流程。"

func breadcrumbList(origin, homeName, currentName, currentURL string) map[string]any {
	return map[string]any{
		"@context": "https://schema.org",
		"@type":    "BreadcrumbList",
		"itemListElement": []map[string]any{
			{"@type": "ListItem", "position": 1, "name": homeName, "item": origin + "/"},
			{"@type": "ListItem", "position": 2, "name": currentName, "item": currentURL},
		},
	}
}

func snippet(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > 150 {
		return string([]rune(s)[:149]) + "…"
	}
	return s
}

var (
	productPath = regexp.MustCompile(`^/p/([1-9][0-9]*)$`)
	guidePath   = regexp.MustCompile(`^/guides/([a-z0-9-]+)$`)
)

func describePage(svc *service.Service, path string) (storefrontPage, int, error) {
	site := svc.SiteInfo()
	origin := svc.StorefrontOrigin()
	name := site["site_name"]
	p := storefrontPage{Path: path, Name: name, Heading: name, Body: site["site_desc"]}
	p.Favicon = site["site_favicon"]
	if p.Favicon == "" {
		p.Favicon = "/favicon.svg"
	}
	p.Meta = pageMetadata{Title: name, Type: "website", Indexable: origin != "" && site["station_status"] != "paused"}
	if origin != "" {
		p.Meta.URL = origin + path
		art := site["site_logo"]
		if art == "" {
			art = "/images/island-shop.webp"
		}
		p.Meta.Image = origin + art
	}
	switch path {
	case "/":
		p.Meta.Title = name + " · 数字商品商店"
		if seoTitle := strings.TrimSpace(site["site_seo_title"]); seoTitle != "" {
			p.Meta.Title = seoTitle
		}
		links, err := svc.CatalogueLinks(0, 100)
		if err != nil {
			return p, http.StatusServiceUnavailable, err
		}
		cats, err := svc.ListCategories()
		if err != nil {
			return p, http.StatusServiceUnavailable, err
		}
		byCat := map[uint][]service.CatalogueLink{}
		for _, item := range links {
			byCat[item.CategoryID] = append(byCat[item.CategoryID], item)
		}
		seenCat := map[uint]bool{}
		ordered := make([]service.CatalogueLink, 0, len(links))
		for _, cat := range cats {
			items := byCat[cat.ID]
			if len(items) == 0 {
				continue
			}
			seenCat[cat.ID] = true
			p.Groups = append(p.Groups, catalogueGroup{Name: cat.Name, Links: items})
			ordered = append(ordered, items...)
		}
		var ungrouped []service.CatalogueLink
		for _, item := range links {
			if !seenCat[item.CategoryID] {
				ungrouped = append(ungrouped, item)
			}
		}
		if len(ungrouped) > 0 {
			p.Groups = append(p.Groups, catalogueGroup{Name: "精选商品", Links: ungrouped})
			ordered = append(ordered, ungrouped...)
		}
		p.Links = ordered
		if guides, e := activeGuideSummaries(svc); e == nil {
			p.Guides = guides
		}
	case "/guide":
		p.Heading, p.Body, p.Meta.Title = "购买指南", guideDescription, "购买指南 · "+name
		p.FAQs = guideFAQs
		if guides, e := activeGuideSummaries(svc); e == nil {
			p.Guides = guides
		}
		if p.Meta.Indexable {
			entities := make([]map[string]any, 0, len(guideFAQs))
			for _, faq := range guideFAQs {
				entities = append(entities, map[string]any{
					"@type": "Question",
					"name":  faq.Q,
					"acceptedAnswer": map[string]any{
						"@type": "Answer",
						"text":  faq.A,
					},
				})
			}
			p.Meta.Structured = map[string]any{
				"@context":   "https://schema.org",
				"@type":      "FAQPage",
				"mainEntity": entities,
			}
			p.Meta.Breadcrumb = breadcrumbList(origin, name, "购买指南", p.Meta.URL)
		}
	default:
		if strings.HasPrefix(path, "/guides/") || path == "/guides" {
			var art *guideArticle
			var ok bool
			var err error
			if m := guidePath.FindStringSubmatch(path); m != nil {
				art, ok, err = resolveGuideArticle(svc, m[1])
			}
			if err != nil {
				return p, http.StatusServiceUnavailable, err
			}
			if !ok || art == nil {
				p.Heading, p.Body = "指南不存在", "返回购买指南或商店首页查看当前在售商品。"
				p.Meta = pageMetadata{Title: p.Heading + " · " + name, Description: p.Body, Type: "website"}
				return p, http.StatusNotFound, nil
			}
			p.Article = art
			p.Heading = art.Title
			p.Body = ""
			p.Meta.Title = art.SEOTitle + " · " + name
			p.Meta.Description = snippet(art.Description)
			p.Meta.Type = "article"
			if p.Meta.Indexable {
				articleNode := map[string]any{
					"@type":       "Article",
					"headline":    art.Title,
					"description": p.Meta.Description,
					"url":         p.Meta.URL,
					"inLanguage":  "zh-CN",
					"publisher":   map[string]any{"@type": "Organization", "name": name, "url": origin + "/"},
				}
				if p.Meta.Image != "" {
					articleNode["image"] = p.Meta.Image
				}
				if art.UpdatedAt != "" {
					articleNode["dateModified"] = art.UpdatedAt
				}
				graph := []any{articleNode}
				if len(art.FAQs) > 0 {
					entities := make([]map[string]any, 0, len(art.FAQs))
					for _, faq := range art.FAQs {
						entities = append(entities, map[string]any{
							"@type":          "Question",
							"name":           faq.Q,
							"acceptedAnswer": map[string]any{"@type": "Answer", "text": faq.A},
						})
					}
					graph = append(graph, map[string]any{"@type": "FAQPage", "mainEntity": entities})
				}
				p.Meta.Structured = map[string]any{"@context": "https://schema.org", "@graph": graph}
				p.Meta.Breadcrumb = map[string]any{
					"@context": "https://schema.org",
					"@type":    "BreadcrumbList",
					"itemListElement": []map[string]any{
						{"@type": "ListItem", "position": 1, "name": name, "item": origin + "/"},
						{"@type": "ListItem", "position": 2, "name": "购买指南", "item": origin + "/guide"},
						{"@type": "ListItem", "position": 3, "name": art.ShortTitle, "item": p.Meta.URL},
					},
				}
			}
			return p, http.StatusOK, nil
		}
		var prod *model.Product
		var err error
		if m := productPath.FindStringSubmatch(path); m != nil {
			if id, e := strconv.ParseInt(m[1], 10, strconv.IntSize); e == nil {
				prod, err = svc.GetProduct(uint(id))
			}
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) && !errors.Is(err, service.ErrProductNotFound) {
			return p, http.StatusServiceUnavailable, err
		}
		if prod == nil || !prod.Enabled {
			p.Heading, p.Body = "商品不存在或已下架", "返回商店查看当前上架的商品。"
			p.Meta = pageMetadata{Title: p.Heading + " · " + name, Description: p.Body, Type: "website"}
			return p, http.StatusNotFound, nil
		}
		p.ProductID = prod.ID
		p.Heading, p.Body, p.Cover, p.RedeemGuide = prod.Name, prod.Description, prod.Cover, strings.TrimSpace(prod.RedeemGuide)
		p.Meta.Title, p.Meta.Type = prod.Name+" · "+name, "product"
		if p.Body == "" {
			p.Body = "在" + name + "查看" + prod.Name + "的售价、发货方式与购买说明。"
		}
		if cats, e := svc.ListCategories(); e == nil {
			for _, cat := range cats {
				if cat.ID == prod.CategoryID {
					p.CategoryName = cat.Name
					break
				}
			}
		}
		if related, e := svc.RelatedLinks(prod.CategoryID, prod.ID, 12); e == nil {
			p.Related = related
		}
		p.Guides = matchingGuidesForProduct(*prod)
		if origin != "" && p.Cover != "" {
			p.Meta.Image = origin + p.Cover
		}
		brandName := p.CategoryName
		if brandName == "" {
			brandName = name
		}
		item := map[string]any{
			"@context":    "https://schema.org",
			"@type":       "Product",
			"name":        prod.Name,
			"sku":         fmt.Sprintf("P%d", prod.ID),
			"description": p.Body,
			"url":         p.Meta.URL,
			"brand":       map[string]any{"@type": "Brand", "name": brandName},
		}
		if p.CategoryName != "" {
			item["category"] = p.CategoryName
		}
		if p.Meta.Image != "" {
			item["image"] = p.Meta.Image
		}
		switch {
		case site["station_status"] == "paused":
			p.Availability = "店铺暂停营业"
		case prod.DeliveryMode == model.DeliveryManual:
			p.Availability = "手工发货"
		case prod.Stock > 0:
			p.Availability = "有货 · 自动发卡"
		default:
			p.Availability = "暂时售罄"
		}
		p.Price = "待定价"
		if prod.PriceCents > 0 {
			price := fmt.Sprintf("%d.%02d", prod.PriceCents/100, prod.PriceCents%100)
			p.Price = "¥" + price
			p.Meta.PriceAmount = price
			p.Meta.PriceCurrency = "CNY"
			availability := "OutOfStock"
			if prod.DeliveryMode == model.DeliveryManual || prod.Stock > 0 {
				availability = "InStock"
			}
			handlingMax := 0
			if prod.DeliveryMode == model.DeliveryManual {
				handlingMax = 1
			}
			item["offers"] = map[string]any{
				"@type":         "Offer",
				"url":           p.Meta.URL,
				"priceCurrency": "CNY",
				"price":         price,
				"itemCondition": "https://schema.org/NewCondition",
				"availability":  "https://schema.org/" + availability,
				"seller":        map[string]any{"@type": "Organization", "name": name},
				"shippingDetails": map[string]any{
					"@type": "OfferShippingDetails",
					"shippingRate": map[string]any{
						"@type":    "MonetaryAmount",
						"value":    0,
						"currency": "CNY",
					},
					"shippingDestination": map[string]any{
						"@type":          "DefinedRegion",
						"addressCountry": "CN",
					},
					"deliveryTime": map[string]any{
						"@type": "ShippingDeliveryTime",
						"handlingTime": map[string]any{
							"@type":    "QuantitativeValue",
							"minValue": 0,
							"maxValue": handlingMax,
							"unitCode": "DAY",
						},
						"transitTime": map[string]any{
							"@type":    "QuantitativeValue",
							"minValue": 0,
							"maxValue": 0,
							"unitCode": "DAY",
						},
					},
				},
				"hasMerchantReturnPolicy": map[string]any{
					"@type":                "MerchantReturnPolicy",
					"applicableCountry":    "CN",
					"returnPolicyCategory": "https://schema.org/MerchantReturnNotPermitted",
				},
			}
		}
		if p.Meta.Indexable && prod.PriceCents > 0 {
			p.Meta.Structured = item
			p.Meta.Breadcrumb = breadcrumbList(origin, name, prod.Name, p.Meta.URL)
		}
	}
	p.Meta.Description = snippet(p.Body)
	if p.Meta.Description == "" {
		p.Meta.Description = model.DefaultSiteDescription
	}
	if path == "/" && p.Meta.Indexable {
		website := map[string]any{
			"@type":       "WebSite",
			"name":        name,
			"url":         p.Meta.URL,
			"description": p.Meta.Description,
			"inLanguage":  "zh-CN",
		}
		if short := site["site_brand"]; short != "" && short != name {
			website["alternateName"] = short
		}
		store := map[string]any{
			"@type":       "OnlineStore",
			"name":        name,
			"url":         p.Meta.URL,
			"description": p.Meta.Description,
			"hasMerchantReturnPolicy": map[string]any{
				"@type":                "MerchantReturnPolicy",
				"applicableCountry":    "CN",
				"returnPolicyCategory": "https://schema.org/MerchantReturnNotPermitted",
			},
		}
		if p.Meta.Image != "" {
			store["image"] = p.Meta.Image
		}
		graph := []any{website, store}
		if len(p.Links) > 0 {
			limit := len(p.Links)
			if limit > 50 {
				limit = 50
			}
			elements := make([]map[string]any, 0, limit)
			for i := 0; i < limit; i++ {
				elements = append(elements, map[string]any{
					"@type":    "ListItem",
					"position": i + 1,
					"name":     p.Links[i].Name,
					"url":      origin + "/p/" + strconv.FormatUint(uint64(p.Links[i].ID), 10),
				})
			}
			graph = append(graph, map[string]any{
				"@type":           "ItemList",
				"name":            name + "商品目录",
				"numberOfItems":   len(elements),
				"itemListElement": elements,
			})
		}
		p.Meta.Structured = map[string]any{
			"@context": "https://schema.org",
			"@graph":   graph,
		}
	}
	return p, http.StatusOK, nil
}

func (h *Handler) StorefrontPage(c *gin.Context) {
	svc := h.publicService(c)
	p, status, err := describePage(svc, c.Request.URL.Path)
	if err == nil && p.ProductID != 0 {
		var counts map[uint]int64
		counts, err = svc.PaidOrderCounts(p.ProductID)
		p.PaidOrders = counts[p.ProductID]
	}
	var body bytes.Buffer
	if err == nil {
		var frontend *template.Template
		if frontend, err = h.storefrontTemplate(); err == nil {
			err = frontend.Execute(&body, p)
		}
	}
	if err != nil {
		h.logger.Warn("render storefront", zap.Error(err))
		c.Header("Retry-After", "60")
		c.Status(http.StatusServiceUnavailable)
		return
	}
	if p.Meta.Indexable {
		c.Header("Cache-Control", "no-cache")
	} else {
		c.Header("Cache-Control", "no-store")
		c.Header("X-Robots-Tag", "noindex, nofollow")
	}
	c.Data(status, "text/html; charset=utf-8", body.Bytes())
}

// PageMetadata keeps the document head in sync on client-side navigation.
func (h *Handler) PageMetadata(c *gin.Context) {
	p, _, err := describePage(h.publicService(c), c.Query("path"))
	if err != nil {
		response.Error(c, http.StatusServiceUnavailable, "暂时无法读取页面信息")
		return
	}
	response.OK(c, p.Meta)
}
