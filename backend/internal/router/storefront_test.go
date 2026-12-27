package router

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/wybo/backend/internal/config"
	"github.com/wybo/backend/internal/model"
	"github.com/wybo/backend/internal/service"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestSearchPagesAndSitemaps(t *testing.T) {
	gin.SetMode(gin.TestMode)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "seo.db")+"?_pragma=synchronous(OFF)&_pragma=journal_mode(MEMORY)&_pragma=temp_store(MEMORY)"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	must(err)
	sql, err := db.DB()
	must(err)
	sql.SetMaxOpenConns(1)
	defer sql.Close()
	_ = db.Exec("PRAGMA synchronous = OFF; PRAGMA journal_mode = MEMORY; PRAGMA temp_store = MEMORY;").Error
	must(model.AutoMigrate(db))
	cfg := &config.Config{}
	cfg.Server.PublicHost, cfg.Server.StationRoot, cfg.Server.Mode = "shop.example.test", "example.test", "release"
	cfg.Server.FrontendIndex = filepath.Join(dir, "index.html")
	cfg.Upload.Dir = dir
	svc := service.New(db, cfg, zap.NewNop())
	must(svc.UpdateSettings(map[string]string{"site_name": "海岛集", "site_desc": "数字商品小店", "site_url": "https://shop.example.test/"}))
	listing := model.Product{Name: "茶 & 画", Description: "说明含有 </script> 字样。", Cover: "/uploads/tea.png", CategoryID: 1, PriceCents: 1234, DeliveryMode: model.DeliveryManual}
	other := model.Product{Name: "限定商品", CategoryID: 1}
	must(db.Create(&listing).Error)
	must(db.Create(&other).Error)
	agent := model.Agent{Name: "测试代理", Code: "affiliate123", Enabled: true}
	must(svc.SaveAgent(&agent, []model.AgentPrice{{ProductID: listing.ID, PriceCents: 999}}))
	station := model.Station{Slug: "harbor", SiteName: "港湾店", SiteBrand: "Harbor", Status: "active", Email: "manager@example.test"}
	_, err = svc.CreateStation(&station, 0, 0)
	must(err)
	must(svc.SaveStationProduct(station.ID, model.StationProduct{ProductID: listing.ID, WholesaleCents: 800, RetailCents: 1734, Authorized: true, Listed: true}, true))
	orders := []model.Order{
		{Status: model.OrderPaid, Contact: "buyer@example.test"},
		{Status: model.OrderCompleted, Contact: "buyer@example.test"},
		{Status: model.OrderCompleted, Contact: "returning-customer"},
		{Status: model.OrderPending, Contact: "unpaid"},
		{Status: model.OrderClosed, Contact: "expired"},
		{Status: model.OrderRefunded, Contact: "refunded"},
		{Status: model.OrderCompleted, Contact: "peer-order", PayMethod: "peer_wallet"},
		{Status: model.OrderPaid, Contact: "station-buyer", StationID: &station.ID},
	}
	for i, order := range orders {
		order.OrderNo = fmt.Sprintf("HISTORY-%d", i)
		order.TotalCents = 5 * listing.PriceCents
		must(db.Create(&order).Error)
		item := model.OrderItem{OrderID: order.ID, ProductID: listing.ID, Quantity: 5, UnitPriceCents: listing.PriceCents}
		if i == 0 {
			// Two lines of the same product in one paid order still count once.
			part := item
			part.Quantity = 2
			item.Quantity -= part.Quantity
			must(db.Create(&part).Error)
		}
		must(db.Create(&item).Error)
	}
	r := New(db, cfg, zap.NewNop())
	get := func(host, path string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest("GET", "https://"+host+path, nil)
		req.Header.Set("X-Forwarded-Host", "unrelated.example.test")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s%s: got %d, want %d", host, path, w.Code, want)
		}
		return w
	}
	mainHost, subHost := "shop.example.test", "harbor.example.test"
	productURL := fmt.Sprintf("/p/%d", listing.ID)
	otherURL := fmt.Sprintf("/p/%d", other.ID)
	get(mainHost, "/", 503)
	must(os.WriteFile(cfg.Server.FrontendIndex, []byte(`<html><head><!--storefront-head--><title>default</title><!--/storefront-head--><script src="/assets/app.js"></script></head><body><div id="root"></div></body></html>`), 0600))
	homeResp := get(mainHost, "/", 200)
	if homeResp.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("expected no-cache on indexable homepage, got %q", homeResp.Header().Get("Cache-Control"))
	}
	home := homeResp.Body.String()
	for _, fragment := range []string{"海岛集 · 数字商品商店", `href="` + productURL + `"`, `href="` + otherURL + `"`, "数字商品小店", "/assets/app.js", `name="twitter:card"`, `"@type":"OnlineStore"`, `"@type":"ItemList"`} {
		if !strings.Contains(home, fragment) {
			t.Fatal("missing homepage content", fragment)
		}
	}
	// Custom homepage SEO title applies to main homepage only, not guide, product pages, or sub-stations.
	customTitle := "海岛集 - ChatGPT Plus 代充与 Claude 会员服务"
	must(svc.UpdateSettings(map[string]string{"site_seo_title": customTitle}))
	if got := get(mainHost, "/", 200).Body.String(); !strings.Contains(got, "<title>"+customTitle+"</title>") || !strings.Contains(got, `property="og:title" content="`+customTitle+`"`) {
		t.Fatal("custom site_seo_title missing from homepage")
	}
	if strings.Contains(get(subHost, "/", 200).Body.String(), customTitle) {
		t.Fatal("main site_seo_title leaked to sub-station")
	}
	if svc.UpdateSettings(map[string]string{"site_seo_title": "bad\ntitle"}) == nil {
		t.Fatal("control character accepted in site_seo_title")
	}
	must(svc.UpdateSettings(map[string]string{"site_seo_title": ""}))
	if strings.Count(home, "<title>") != 1 {
		t.Fatal("page-specific initial HTML missing")
	}
	guideHTML := get(mainHost, "/guide", 200).Body.String()
	for _, fragment := range []string{"保存订单号", `"@type":"FAQPage"`, `"@type":"BreadcrumbList"`, "如何选购和下单？"} {
		if !strings.Contains(guideHTML, fragment) {
			t.Fatal("missing guide SEO fragment", fragment)
		}
	}
	structured := func(host, path string) map[string]any {
		t.Helper()
		page := get(host, path+"?agent=affiliate123", 200).Body.String()
		_, rest, found := strings.Cut(page, `type="application/ld+json">`)
		payload, _, _ := strings.Cut(rest, "</script>")
		if !found || strings.Contains(page, "affiliate123") || strings.Contains(page, "unrelated.example") {
			t.Fatal("unexpected canonical or structured data", path)
		}
		var item map[string]any
		must(json.Unmarshal([]byte(payload), &item))
		return item
	}
	for _, tc := range []struct{ host, price string }{{mainHost, "12.34"}, {subHost, "17.34"}} {
		item := structured(tc.host, productURL)
		offer := item["offers"].(map[string]any)
		shipping := offer["shippingDetails"].(map[string]any)
		rate := shipping["shippingRate"].(map[string]any)
		dest := shipping["shippingDestination"].(map[string]any)
		deliv := shipping["deliveryTime"].(map[string]any)
		handling := deliv["handlingTime"].(map[string]any)
		transit := deliv["transitTime"].(map[string]any)
		retPolicy := offer["hasMerchantReturnPolicy"].(map[string]any)
		if item["name"] != listing.Name || item["description"] != listing.Description || item["image"] != "https://"+tc.host+listing.Cover ||
			item["sku"] != fmt.Sprintf("P%d", listing.ID) ||
			offer["url"] != "https://"+tc.host+productURL || offer["priceCurrency"] != "CNY" || offer["price"] != tc.price || offer["availability"] != "https://schema.org/InStock" || offer["itemCondition"] != "https://schema.org/NewCondition" ||
			shipping["@type"] != "OfferShippingDetails" || rate["value"] != float64(0) || rate["currency"] != "CNY" || dest["addressCountry"] != "CN" ||
			handling["minValue"] != float64(0) || handling["maxValue"] != float64(1) || handling["unitCode"] != "DAY" ||
			transit["minValue"] != float64(0) || transit["maxValue"] != float64(0) || transit["unitCode"] != "DAY" ||
			retPolicy["@type"] != "MerchantReturnPolicy" || retPolicy["applicableCountry"] != "CN" || retPolicy["returnPolicyCategory"] != "https://schema.org/MerchantReturnNotPermitted" {
			t.Fatal(item)
		}
		prodHTML := get(tc.host, productURL, 200).Body.String()
		if !strings.Contains(prodHTML, `property="product:price:amount" content="`+tc.price+`"`) || !strings.Contains(prodHTML, `"@type":"BreadcrumbList"`) {
			t.Fatalf("missing product meta or breadcrumb on %s", tc.host)
		}
	}
	// Main product page links to sibling product in same category, while sub-station hides unauthorized sibling.
	if !strings.Contains(get(mainHost, productURL, 200).Body.String(), `href="`+otherURL+`"`) {
		t.Fatal("main product page missing sibling internal link")
	}
	if strings.Contains(get(subHost, productURL, 200).Body.String(), `href="`+otherURL+`"`) {
		t.Fatal("unauthorized sibling leaked onto sub-station product page")
	}
	// Priced product without cover still emits fallback image in Product JSON-LD.
	noCover := model.Product{Name: "无封面套餐", CategoryID: 1, PriceCents: 2500, DeliveryMode: model.DeliveryManual, RedeemGuide: "登录后输入兑换码"}
	must(db.Create(&noCover).Error)
	noCoverURL := fmt.Sprintf("/p/%d", noCover.ID)
	noCoverLD := structured(mainHost, noCoverURL)
	if noCoverLD["image"] != "https://"+mainHost+"/images/island-shop.webp" {
		t.Fatalf("missing fallback image in Product JSON-LD: %+v", noCoverLD)
	}
	if !strings.Contains(get(mainHost, noCoverURL, 200).Body.String(), "登录后输入兑换码") {
		t.Fatal("redeem guide missing from product SSR HTML")
	}
	must(db.Delete(&noCover).Error)
	for _, tc := range []struct {
		host       string
		price      int64
		paidOrders int
	}{{mainHost, 999, 4}, {subHost, 1734, 1}} {
		var detail struct {
			Code int
			Data model.Product
		}
		w := get(tc.host, fmt.Sprintf("/api/v1/products/%d?agent=affiliate123", listing.ID), 200)
		must(json.Unmarshal(w.Body.Bytes(), &detail))
		if detail.Code != 0 || detail.Data.ID != listing.ID || detail.Data.PriceCents != tc.price {
			t.Fatalf("wrong checkout product or price on %s: %s", tc.host, w.Body.String())
		}
		want := fmt.Sprintf(`"paid_order_count":%d`, tc.paidOrders)
		for _, body := range []string{w.Body.String(), get(tc.host, "/api/v1/products?keyword=茶", 200).Body.String()} {
			if !strings.Contains(body, want) || strings.Contains(body, "buyer@example.test") {
				t.Fatalf("wrong public paid order count on %s: %s", tc.host, body)
			}
		}
		if !strings.Contains(get(tc.host, productURL, 200).Body.String(), fmt.Sprintf("%d 笔付款", tc.paidOrders)) {
			t.Fatalf("paid order count missing from product page on %s", tc.host)
		}
	}
	if html := get(mainHost, otherURL, 200).Body.String(); !strings.Contains(html, "待定价") || !strings.Contains(html, "0 笔付款") || strings.Contains(html, "application/ld+json") {
		t.Fatal("unpriced product advertised as an offer")
	}
	must(db.Model(&listing).Update("delivery_mode", model.DeliveryAuto).Error)
	autoOffer := structured(mainHost, productURL)["offers"].(map[string]any)
	if autoOffer["availability"] != "https://schema.org/OutOfStock" {
		t.Fatal("sold-out product advertised in stock")
	}
	autoHandling := autoOffer["shippingDetails"].(map[string]any)["deliveryTime"].(map[string]any)["handlingTime"].(map[string]any)
	if autoHandling["maxValue"] != float64(0) {
		t.Fatalf("auto-delivery product should report 0-day handlingTime, got %+v", autoHandling)
	}
	if !strings.Contains(get(subHost, "/api/v1/page-meta?path="+productURL, 200).Body.String(), "茶") {
		t.Fatal("SPA metadata missing")
	}
	get("unknown.example.test", "/", 404)
	get(subHost, otherURL, 404)
	get(mainHost, "/p/no-such-product", 404)
	get(mainHost, "/p/18446744073709551615", 404)
	type sitemap struct {
		URLs     []string `xml:"url>loc"`
		LastMods []string `xml:"url>lastmod"`
		Maps     []string `xml:"sitemap>loc"`
	}
	readMap := func(host, path string) sitemap {
		t.Helper()
		raw := get(host, path, 200).Body.Bytes()
		if !strings.HasPrefix(string(raw), xml.Header) {
			t.Fatalf("%s%s missing XML declaration header: %q", host, path, string(raw[:min(40, len(raw))]))
		}
		var m sitemap
		must(xml.Unmarshal(raw, &m))
		return m
	}
	subMap := readMap(subHost, "/sitemap.xml")
	if strings.Join(subMap.URLs, ",") != "https://harbor.example.test/,https://harbor.example.test/guide,https://harbor.example.test"+productURL || len(subMap.LastMods) == 0 {
		t.Fatal(subMap)
	}
	if !strings.Contains(get(subHost, "/robots.txt", 200).Body.String(), "Sitemap: https://harbor.example.test/sitemap.xml") {
		t.Fatal("wrong robots host")
	}
	must(svc.SetStationStatus(station.ID, "paused"))
	if w := get(subHost, productURL, 200); !strings.Contains(w.Header().Get("X-Robots-Tag"), "noindex") || strings.Contains(w.Body.String(), "application/ld+json") {
		t.Fatal("paused station indexable")
	}
	get(subHost, "/sitemap.xml", 404)
	must(db.Model(&listing).Update("enabled", false).Error)
	get(mainHost, productURL, 404)
	must(db.Delete(&other).Error)
	get(mainHost, otherURL, 404)
	if len(readMap(mainHost, "/sitemap.xml").URLs) != 2 {
		t.Fatal("unlisted product still in sitemap")
	}

	// One more than a full product sitemap. Generate listings without creating stock or orders.
	must(db.Exec(`WITH RECURSIVE seq(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n<10001)
INSERT INTO products (category_id,name,enabled,price_cents) SELECT 1,'商品 ' || n,1,100 FROM seq`).Error)
	index := readMap(mainHost, "/sitemap.xml")
	if len(index.Maps) != 2 || index.Maps[1] != "https://shop.example.test/sitemap.xml?page=2" {
		t.Fatal(index.Maps)
	}
	first := readMap(mainHost, "/sitemap.xml?page=1")
	last := readMap(mainHost, "/sitemap.xml?page=2")
	if len(first.URLs) != 10002 || len(last.URLs) != 1 || first.URLs[len(first.URLs)-1] == last.URLs[0] {
		t.Fatal("sitemap page boundaries")
	}
	get(mainHost, "/sitemap.xml?page=3", 404)
}

func TestStorefrontTopicGuidesAndSitemap(t *testing.T) {
	gin.SetMode(gin.TestMode)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "guides.db")+"?_pragma=synchronous(OFF)&_pragma=journal_mode(MEMORY)&_pragma=temp_store(MEMORY)"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	must(err)
	sql, err := db.DB()
	must(err)
	sql.SetMaxOpenConns(1)
	defer sql.Close()
	_ = db.Exec("PRAGMA synchronous = OFF; PRAGMA journal_mode = MEMORY; PRAGMA temp_store = MEMORY;").Error
	must(model.AutoMigrate(db))
	cfg := &config.Config{}
	cfg.Server.PublicHost, cfg.Server.StationRoot, cfg.Server.Mode = "shop.example.test", "example.test", "release"
	cfg.Server.FrontendIndex = filepath.Join(dir, "index.html")
	cfg.Upload.Dir = dir
	must(os.WriteFile(cfg.Server.FrontendIndex, []byte(`<html><head><!--storefront-head--><title>default</title><!--/storefront-head--></head><body><div id="root"></div></body></html>`), 0600))

	svc := service.New(db, cfg, zap.NewNop())
	must(svc.UpdateSettings(map[string]string{"site_name": "泡泡铺", "site_desc": "AI 会员商店", "site_url": "https://shop.example.test"}))
	catGPT, err := svc.CreateCategory("ChatGPT", 1)
	must(err)
	catCodex, err := svc.CreateCategory("Codex额度", 2)
	must(err)
	gptPlus := model.Product{Name: "ChatGPT Plus 一个月(菲区)", CategoryID: catGPT.ID, PriceCents: 11500, DeliveryMode: model.DeliveryAuto, Stock: 5, Enabled: true}
	codex250 := model.Product{Name: "Codex 250点数", CategoryID: catCodex.ID, PriceCents: 7500, DeliveryMode: model.DeliveryManual, Enabled: true}
	must(db.Create(&gptPlus).Error)
	must(db.Create(&codex250).Error)

	// Sub-station only lists ChatGPT Plus (not Codex or Gemini).
	station := model.Station{Slug: "sub", SiteName: "子站", SiteBrand: "Sub", Status: "active", Email: "sub@example.test"}
	_, err = svc.CreateStation(&station, 0, 0)
	must(err)
	must(svc.SaveStationProduct(station.ID, model.StationProduct{ProductID: gptPlus.ID, WholesaleCents: 10000, RetailCents: 12900, Authorized: true, Listed: true}, true))

	r := New(db, cfg, zap.NewNop())
	get := func(host, path string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest("GET", "https://"+host+path, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s%s: got %d, want %d (%s)", host, path, w.Code, want, w.Body.String())
		}
		return w
	}

	// Main site activates chatgpt-plans and codex-credits, NOT gemini-plans (no Gemini products yet).
	gptGuide := get("shop.example.test", "/guides/chatgpt-plans", 200).Body.String()
	for _, frag := range []string{"¥115.00", `href="/p/` + fmt.Sprint(gptPlus.ID) + `"`, `"@type":"Article"`, `"@type":"FAQPage"`, `"@type":"BreadcrumbList"`, `href="/guides/codex-credits"`} {
		if !strings.Contains(gptGuide, frag) {
			t.Fatalf("chatgpt guide missing %q", frag)
		}
	}
	codexGuide := get("shop.example.test", "/guides/codex-credits", 200).Body.String()
	if !strings.Contains(codexGuide, "¥0.300 / 点") || !strings.Contains(codexGuide, "¥75.00") {
		t.Fatalf("codex unit cost missing from guide SSR")
	}
	get("shop.example.test", "/guides/gemini-plans", 404)
	get("shop.example.test", "/guides/does-not-exist", 404)

	// Bidirectional internal links from /, /guide, and /p/:id.
	for _, p := range []string{"/", "/guide", fmt.Sprintf("/p/%d", gptPlus.ID)} {
		if !strings.Contains(get("shop.example.test", p, 200).Body.String(), `href="/guides/chatgpt-plans"`) {
			t.Fatalf("%s missing link to /guides/chatgpt-plans", p)
		}
	}

	// Main sitemap includes active guides only.
	mainMap := get("shop.example.test", "/sitemap.xml", 200).Body.String()
	if !strings.Contains(mainMap, "https://shop.example.test/guides/chatgpt-plans") ||
		!strings.Contains(mainMap, "https://shop.example.test/guides/codex-credits") ||
		strings.Contains(mainMap, "https://shop.example.test/guides/gemini-plans") {
		t.Fatalf("unexpected main sitemap guides: %s", mainMap)
	}

	// Sub-station gets retail price (¥129.00) on chatgpt-plans and 404 on codex-credits.
	if subGPT := get("sub.example.test", "/guides/chatgpt-plans", 200).Body.String(); !strings.Contains(subGPT, "¥129.00") || strings.Contains(subGPT, "¥115.00") {
		t.Fatalf("sub-station guide used wrong price")
	}
	get("sub.example.test", "/guides/codex-credits", 404)

	// Public JSON API reflects active guides and live product rows.
	var listResp struct {
		Code int `json:"code"`
		Data []struct {
			Slug string `json:"slug"`
		} `json:"data"`
	}
	must(json.Unmarshal(get("shop.example.test", "/api/v1/guides", 200).Body.Bytes(), &listResp))
	if listResp.Code != 0 || len(listResp.Data) != 2 {
		t.Fatalf("unexpected /api/v1/guides response: %+v", listResp)
	}
	var detailResp struct {
		Code int `json:"code"`
		Data struct {
			Slug     string `json:"slug"`
			Products []struct {
				UnitNote string `json:"unit_note"`
			} `json:"products"`
		} `json:"data"`
	}
	must(json.Unmarshal(get("shop.example.test", "/api/v1/guides/codex-credits", 200).Body.Bytes(), &detailResp))
	if detailResp.Code != 0 || detailResp.Data.Slug != "codex-credits" || len(detailResp.Data.Products) != 1 || detailResp.Data.Products[0].UnitNote != "¥0.300 / 点" {
		t.Fatalf("unexpected /api/v1/guides/codex-credits response: %+v", detailResp)
	}
}

func TestBigejiaPriceFeed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "bigejia.db")+"?_pragma=synchronous(OFF)&_pragma=journal_mode(MEMORY)&_pragma=temp_store(MEMORY)"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	must(err)
	sqlDB, err := db.DB()
	must(err)
	sqlDB.SetMaxOpenConns(1)
	defer sqlDB.Close()
	_ = db.Exec("PRAGMA synchronous = OFF; PRAGMA journal_mode = MEMORY; PRAGMA temp_store = MEMORY;").Error
	must(model.AutoMigrate(db))

	cfg := &config.Config{}
	cfg.Server.PublicHost, cfg.Server.StationRoot, cfg.Server.Mode = "shop.example.test", "example.test", "release"
	cfg.Server.FrontendIndex = filepath.Join(dir, "index.html")
	cfg.Upload.Dir = dir
	svc := service.New(db, cfg, zap.NewNop())
	must(svc.UpdateSettings(map[string]string{
		"site_name":       "泡泡铺",
		"site_url":        "https://shop.example.test",
		"stock_threshold": "5",
	}))

	cat, err := svc.CreateCategory("AI 会员", 0)
	must(err)
	pInStock := model.Product{Name: "ChatGPT Plus 1个月 直充", CategoryID: cat.ID, PriceCents: 12800, DeliveryMode: model.DeliveryAuto, Stock: 12, Enabled: true, Sort: 1}
	pLowStock := model.Product{Name: "SuperGrok 1个月", CategoryID: cat.ID, PriceCents: 18950, DeliveryMode: model.DeliveryAuto, Stock: 3, Enabled: true, Sort: 2}
	pOutStock := model.Product{Name: "Claude Pro 1个月", CategoryID: cat.ID, PriceCents: 15000, DeliveryMode: model.DeliveryAuto, Stock: 0, Enabled: true, Sort: 3}
	pManual := model.Product{Name: "手工代充套餐", CategoryID: cat.ID, PriceCents: 9999, DeliveryMode: model.DeliveryManual, Stock: 0, Enabled: true, Sort: 4}
	pPending := model.Product{Name: "待定价商品", CategoryID: cat.ID, PriceCents: 0, DeliveryMode: model.DeliveryAuto, Stock: 5, Enabled: true, Sort: 5}
	pDisabled := model.Product{Name: "已下架商品", CategoryID: cat.ID, PriceCents: 5000, DeliveryMode: model.DeliveryAuto, Stock: 5, Enabled: false, Sort: 6}
	for _, p := range []*model.Product{&pInStock, &pLowStock, &pOutStock, &pManual, &pPending, &pDisabled} {
		must(db.Create(p).Error)
	}
	must(db.Model(&pDisabled).Update("enabled", false).Error)

	station := model.Station{Slug: "sub", SiteName: "分站小铺", SiteBrand: "Sub", Status: "active", Email: "sub@example.test"}
	_, err = svc.CreateStation(&station, 0, 0)
	must(err)
	must(svc.SaveStationProduct(station.ID, model.StationProduct{ProductID: pInStock.ID, WholesaleCents: 10000, RetailCents: 13800, Authorized: true, Listed: true}, true))

	r := New(db, cfg, zap.NewNop())
	doReq := func(method, host, path string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "https://"+host+path, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s%s: got %d, want %d", method, host, path, w.Code, want)
		}
		return w
	}

	// HEAD works cleanly
	head := doReq("HEAD", "shop.example.test", "/bigejia.json", 200)
	if !strings.Contains(head.Header().Get("Content-Type"), "application/json") || head.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("unexpected HEAD headers: %v", head.Header())
	}

	// Main store feed matches bigejia.v1 spec
	w := doReq("GET", "shop.example.test", "/bigejia.json", 200)
	if len(w.Body.Bytes()) > 1024*1024 {
		t.Fatalf("bigejia.json exceeds 1MB: %d", len(w.Body.Bytes()))
	}
	var feed struct {
		Format   string `json:"format"`
		Name     string `json:"name"`
		Currency string `json:"currency"`
		Verify   string `json:"verify"`
		Items    []struct {
			ID     string  `json:"id"`
			Title  string  `json:"title"`
			Price  float64 `json:"price"`
			Status string  `json:"status"`
			Stock  *int    `json:"stock"`
			URL    string  `json:"url"`
		} `json:"items"`
	}
	must(json.Unmarshal(w.Body.Bytes(), &feed))
	if feed.Format != "bigejia.v1" || feed.Name != "泡泡铺" || feed.Currency != "CNY" || feed.Verify != "hmd-706d27f1" {
		t.Fatalf("unexpected feed envelope: %+v", feed)
	}
	if len(feed.Items) != 4 {
		t.Fatalf("expected 4 priced enabled items, got %d: %+v", len(feed.Items), feed.Items)
	}
	byTitle := map[string]int{}
	for i, it := range feed.Items {
		byTitle[it.Title] = i
	}
	if it := feed.Items[byTitle[pInStock.Name]]; it.Price != 128 || it.Status != "in_stock" || it.Stock == nil || *it.Stock != 12 || it.URL != fmt.Sprintf("https://shop.example.test/p/%d", pInStock.ID) {
		t.Fatalf("unexpected in_stock item: %+v", it)
	}
	if it := feed.Items[byTitle[pLowStock.Name]]; it.Price != 189.5 || it.Status != "low_stock" || it.Stock == nil || *it.Stock != 3 {
		t.Fatalf("unexpected low_stock item: %+v", it)
	}
	if it := feed.Items[byTitle[pOutStock.Name]]; it.Price != 150 || it.Status != "out_of_stock" || it.Stock != nil {
		t.Fatalf("unexpected out_of_stock item: %+v", it)
	}
	if it := feed.Items[byTitle[pManual.Name]]; it.Price != 99.99 || it.Status != "in_stock" || it.Stock != nil {
		t.Fatalf("unexpected manual item: %+v", it)
	}

	// Sub-station gets station name, retail price, and authorized items only (no main-store verify token)
	subW := doReq("GET", "sub.example.test", "/bigejia.json", 200)
	if strings.Contains(subW.Body.String(), `"verify"`) {
		t.Fatalf("main verify token leaked to sub-station: %s", subW.Body.String())
	}
	var subFeed struct {
		Name  string `json:"name"`
		Items []struct {
			Price float64 `json:"price"`
			URL   string  `json:"url"`
		} `json:"items"`
	}
	must(json.Unmarshal(subW.Body.Bytes(), &subFeed))
	if subFeed.Name != "分站小铺" || len(subFeed.Items) != 1 || subFeed.Items[0].Price != 138 || subFeed.Items[0].URL != fmt.Sprintf("https://sub.example.test/p/%d", pInStock.ID) {
		t.Fatalf("unexpected sub-station feed: %+v", subFeed)
	}

	// Clearing bigejia_verify removes verify field cleanly; setting a new one updates it
	must(svc.UpdateSettings(map[string]string{"bigejia_verify": ""}))
	if cleared := doReq("GET", "shop.example.test", "/bigejia.json", 200).Body.String(); strings.Contains(cleared, `"verify"`) {
		t.Fatalf("verify field not omitted when cleared: %s", cleared)
	}
	must(svc.UpdateSettings(map[string]string{"bigejia_verify": "hmd-custom99"}))
	if updated := doReq("GET", "shop.example.test", "/bigejia.json", 200).Body.String(); !strings.Contains(updated, `"verify": "hmd-custom99"`) {
		t.Fatalf("updated verify field missing: %s", updated)
	}

	// Paused station returns 404
	must(svc.SetStationStatus(station.ID, "paused"))
	doReq("GET", "sub.example.test", "/bigejia.json", 404)

	// Disabling bigejia_enabled removes the feed (404), re-enabling restores it (200)
	must(svc.UpdateSettings(map[string]string{"bigejia_enabled": "false"}))
	doReq("GET", "shop.example.test", "/bigejia.json", 404)
	must(svc.UpdateSettings(map[string]string{"bigejia_enabled": "true"}))
	doReq("GET", "shop.example.test", "/bigejia.json", 200)

	// Cap at 500 items max even when catalog has > 500 products
	must(db.Exec(`WITH RECURSIVE seq(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n<520)
INSERT INTO products (category_id,name,enabled,price_cents,delivery_mode,stock) SELECT 1,'批量商品 ' || n,1,1000,'auto',10 FROM seq`).Error)
	capW := doReq("GET", "shop.example.test", "/bigejia.json", 200)
	if len(capW.Body.Bytes()) > 1024*1024 {
		t.Fatalf("500-item feed exceeds 1MB: %d", len(capW.Body.Bytes()))
	}
	must(json.Unmarshal(capW.Body.Bytes(), &feed))
	if len(feed.Items) != 500 {
		t.Fatalf("expected cap at 500 items, got %d", len(feed.Items))
	}
}

func TestPublicRecentSalesMaskedAndStationScoped(t *testing.T) {
	gin.SetMode(gin.TestMode)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "sales.db")+"?_pragma=synchronous(OFF)&_pragma=journal_mode(MEMORY)&_pragma=temp_store(MEMORY)"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	must(err)
	sqlDB, err := db.DB()
	must(err)
	sqlDB.SetMaxOpenConns(1)
	defer sqlDB.Close()
	must(model.AutoMigrate(db))

	cfg := &config.Config{}
	cfg.Server.PublicHost, cfg.Server.StationRoot, cfg.Server.Mode = "shop.example.test", "example.test", "release"
	cfg.Server.FrontendIndex = filepath.Join(dir, "index.html")
	cfg.Upload.Dir = dir
	svc := service.New(db, cfg, zap.NewNop())

	// Masking unit checks
	if got := service.MaskPublicBuyer("1233456@qq.com"); got != "1233***@qq.com" {
		t.Fatalf("expected 1233***@qq.com, got %q", got)
	}
	if got := service.MaskPublicBuyer("ab@qq.com"); got != "a***@qq.com" {
		t.Fatalf("expected a***@qq.com, got %q", got)
	}
	if got := service.MaskPublicBuyer("13800138056"); got != "138****56" {
		t.Fatalf("expected 138****56, got %q", got)
	}

	pMain := model.Product{Name: "ChatGPT Plus 1个月", CategoryID: 1, PriceCents: 11500, DeliveryMode: model.DeliveryAuto, Stock: 5, Enabled: true}
	pDisabled := model.Product{Name: "已下架商品", CategoryID: 1, PriceCents: 1000, DeliveryMode: model.DeliveryAuto, Stock: 5, Enabled: true}
	must(db.Create(&pMain).Error)
	must(db.Create(&pDisabled).Error)
	must(db.Model(&pDisabled).Update("enabled", false).Error)

	station := model.Station{Slug: "sub", SiteName: "分站小铺", SiteBrand: "Sub", Status: "active", Email: "s@example.test"}
	_, err = svc.CreateStation(&station, 0, 0)
	must(err)
	must(svc.SaveStationProduct(station.ID, model.StationProduct{ProductID: pMain.ID, WholesaleCents: 10000, RetailCents: 12000, Authorized: true, Listed: true}, true))

	now := time.Now().UTC()
	paid1 := now.Add(-2 * time.Minute)
	paid2 := now.Add(-10 * time.Minute)
	paidStation := now.Add(-1 * time.Minute)

	seedOrder := func(o model.Order, prodID uint, prodName string, qty int) {
		must(db.Create(&o).Error)
		must(db.Create(&model.OrderItem{OrderID: o.ID, ProductID: prodID, ProductName: prodName, Quantity: qty, UnitPriceCents: 11500}).Error)
	}
	// Main shop real paid order (must appear masked)
	seedOrder(model.Order{OrderNo: "ORD-MAIN-1", Status: model.OrderCompleted, Contact: "1233456@qq.com", Email: "1233456@qq.com", TotalCents: 11500, PaidAt: &paid1}, pMain.ID, pMain.Name, 1)
	// Main shop pending / refunded / peer_wallet / disabled product orders (must be excluded)
	seedOrder(model.Order{OrderNo: "ORD-PEND", Status: model.OrderPending, Contact: "pending@qq.com", TotalCents: 11500}, pMain.ID, pMain.Name, 1)
	seedOrder(model.Order{OrderNo: "ORD-REF", Status: model.OrderCompleted, Contact: "refund@qq.com", TotalCents: 11500, RefundedCents: 11500, PaidAt: &paid2}, pMain.ID, pMain.Name, 1)
	seedOrder(model.Order{OrderNo: "ORD-PEER", Status: model.OrderCompleted, Contact: "peer@qq.com", PayMethod: "peer_wallet", TotalCents: 11500, PaidAt: &paid2}, pMain.ID, pMain.Name, 1)
	seedOrder(model.Order{OrderNo: "ORD-DIS", Status: model.OrderCompleted, Contact: "dis@qq.com", TotalCents: 1000, PaidAt: &paid2}, pDisabled.ID, pDisabled.Name, 1)
	// Sub-station order (must ONLY appear on sub.example.test, NOT on main shop)
	seedOrder(model.Order{OrderNo: "ORD-SUB-1", StationID: &station.ID, Status: model.OrderCompleted, Contact: "station999@gmail.com", Email: "station999@gmail.com", TotalCents: 12000, PaidAt: &paidStation}, pMain.ID, pMain.Name, 2)

	r := New(db, cfg, zap.NewNop())
	fetchSales := func(host string) (string, []service.RecentSaleItem) {
		req := httptest.NewRequest("GET", "https://"+host+"/api/v1/sales/recent", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatalf("%s /api/v1/sales/recent status=%d body=%s", host, w.Code, w.Body.String())
		}
		var resp struct {
			Code int                      `json:"code"`
			Data []service.RecentSaleItem `json:"data"`
		}
		must(json.Unmarshal(w.Body.Bytes(), &resp))
		return w.Body.String(), resp.Data
	}

	mainRaw, mainItems := fetchSales("shop.example.test")
	if len(mainItems) != 1 || mainItems[0].Buyer != "1233***@qq.com" || mainItems[0].ProductName != pMain.Name || mainItems[0].Quantity != 1 {
		t.Fatalf("unexpected main recent sales: %+v raw=%s", mainItems, mainRaw)
	}
	if strings.Contains(mainRaw, "1233456@qq.com") || strings.Contains(mainRaw, "ORD-MAIN-1") || strings.Contains(mainRaw, "station999") {
		t.Fatalf("sensitive info or sub-station order leaked in main recent sales: %s", mainRaw)
	}

	subRaw, subItems := fetchSales("sub.example.test")
	if len(subItems) != 1 || subItems[0].Buyer != "stat***@gmail.com" || subItems[0].Quantity != 2 {
		t.Fatalf("unexpected sub-station recent sales: %+v raw=%s", subItems, subRaw)
	}
	if strings.Contains(subRaw, "station999@gmail.com") || strings.Contains(subRaw, "1233***@qq.com") {
		t.Fatalf("raw email or main order leaked in sub-station sales: %s", subRaw)
	}
}

func TestProductRegionPersistenceAndPublicAPI(t *testing.T) {
	gin.SetMode(gin.TestMode)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "region.db")+"?_pragma=synchronous(OFF)&_pragma=journal_mode(MEMORY)&_pragma=temp_store(MEMORY)"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	must(err)
	sqlDB, err := db.DB()
	must(err)
	sqlDB.SetMaxOpenConns(1)
	defer sqlDB.Close()
	must(model.AutoMigrate(db))

	cfg := &config.Config{}
	cfg.Server.PublicHost, cfg.Server.Mode = "shop.example.test", "release"
	cfg.Server.FrontendIndex = filepath.Join(dir, "index.html")
	cfg.Upload.Dir = dir
	svc := service.New(db, cfg, zap.NewNop())

	cat, err := svc.CreateCategory("Google AI", 0)
	must(err)
	p := &model.Product{
		CategoryID:   cat.ID,
		Name:         "Google AI Plus 月付",
		Region:       "  土耳其 ",
		PriceCents:   3600,
		DeliveryMode: model.DeliveryAuto,
		Enabled:      true,
	}
	must(svc.CreateProduct(p))
	if p.Region != "土耳其" {
		t.Fatalf("expected trimmed region 土耳其, got %q", p.Region)
	}
	must(svc.UpdateProduct(p.ID, map[string]interface{}{"region": "美区"}))

	r := New(db, cfg, zap.NewNop())
	req := httptest.NewRequest("GET", fmt.Sprintf("https://shop.example.test/api/v1/products/%d", p.ID), nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"region":"美区"`) {
		t.Fatalf("expected region in public product API, status=%d body=%s", w.Code, w.Body.String())
	}
}
