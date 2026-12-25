package handler

import (
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/wybo/backend/internal/model"
)

const (
	bigejiaFormat   = "bigejia.v1"
	bigejiaCurrency = "CNY"
	bigejiaMaxItems = 500
	bigejiaMaxBytes = 1024 * 1024 // 1 MB
)

type bigejiaItem struct {
	ID     string  `json:"id"`
	Title  string  `json:"title"`
	Price  float64 `json:"price"`
	Status string  `json:"status"`
	Stock  *int    `json:"stock,omitempty"`
	URL    string  `json:"url"`
}

type bigejiaFeed struct {
	Format   string        `json:"format"`
	Name     string        `json:"name"`
	Currency string        `json:"currency"`
	Verify   string        `json:"verify,omitempty"`
	Items    []bigejiaItem `json:"items"`
}

// BigejiaFeed serves /bigejia.json conforming to the bigejia.v1 price-comparison feed spec.
func (h *Handler) BigejiaFeed(c *gin.Context) {
	svc := h.publicService(c)
	origin := svc.StorefrontOrigin()
	site := svc.SiteInfo()
	c.Header("Cache-Control", "no-cache")
	if origin == "" || site["station_status"] == "paused" || !svc.BigejiaEnabled() {
		c.Status(http.StatusNotFound)
		return
	}

	lowThreshold := svc.StockThreshold()
	items := make([]bigejiaItem, 0, 32)
	const pageSize = 200
	for page := 1; len(items) < bigejiaMaxItems; page++ {
		products, total, err := svc.ListProducts(0, "", page, pageSize)
		if err != nil {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		if len(products) == 0 {
			break
		}
		for _, p := range products {
			if len(items) >= bigejiaMaxItems {
				break
			}
			title := strings.TrimSpace(p.Name)
			if title == "" || p.PriceCents <= 0 {
				continue
			}
			var (
				status string
				stock  *int
			)
			if p.DeliveryMode == model.DeliveryManual {
				status = "in_stock"
			} else if p.Stock <= 0 {
				status = "out_of_stock"
			} else {
				s := p.Stock
				stock = &s
				if lowThreshold > 0 && p.Stock <= lowThreshold {
					status = "low_stock"
				} else {
					status = "in_stock"
				}
			}
			items = append(items, bigejiaItem{
				ID:     "p-" + strconv.FormatUint(uint64(p.ID), 10),
				Title:  title,
				Price:  math.Round(float64(p.PriceCents)) / 100,
				Status: status,
				Stock:  stock,
				URL:    origin + "/p/" + strconv.FormatUint(uint64(p.ID), 10),
			})
		}
		if int64(page*pageSize) >= total {
			break
		}
	}

	name := strings.TrimSpace(site["site_name"])
	if name == "" {
		name = model.DefaultSiteName
	}
	feed := bigejiaFeed{
		Format:   bigejiaFormat,
		Name:     name,
		Currency: bigejiaCurrency,
		Verify:   svc.BigejiaVerify(),
		Items:    items,
	}

	payload, err := json.MarshalIndent(feed, "", "  ")
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if len(payload) > bigejiaMaxBytes {
		payload, err = json.Marshal(feed)
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		for len(payload) > bigejiaMaxBytes && len(feed.Items) > 0 {
			feed.Items = feed.Items[:len(feed.Items)-1]
			payload, err = json.Marshal(feed)
			if err != nil {
				c.Status(http.StatusInternalServerError)
				return
			}
		}
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
}
