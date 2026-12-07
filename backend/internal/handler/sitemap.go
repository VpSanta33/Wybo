package handler

import (
	"encoding/xml"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

const sitemapNamespace = "http://www.sitemaps.org/schemas/sitemap/0.9"
const sitemapPageSize = 10000

type sitemapLocation struct {
	URL     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}
type sitemapDocument struct {
	XMLName xml.Name
	NS      string            `xml:"xmlns,attr"`
	URLs    []sitemapLocation `xml:"url"`
	Maps    []sitemapLocation `xml:"sitemap"`
}

func (h *Handler) Robots(c *gin.Context) {
	svc := h.publicService(c)
	rules := "User-agent: *\nDisallow: /api/v1/admin/\nDisallow: /api/v1/station/admin/\nDisallow: /api/v1/orders/\n"
	if origin := svc.StorefrontOrigin(); origin != "" && svc.SiteInfo()["station_status"] != "paused" {
		rules += "Sitemap: " + origin + "/sitemap.xml\n"
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(rules))
}

func (h *Handler) Sitemap(c *gin.Context) {
	svc := h.publicService(c)
	origin := svc.StorefrontOrigin()
	c.Header("Cache-Control", "no-cache")
	if origin == "" || svc.SiteInfo()["station_status"] == "paused" {
		c.Status(http.StatusNotFound)
		return
	}
	total, err := svc.CatalogueSize()
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	pages := max(int64(1), (total+sitemapPageSize-1)/sitemapPageSize)
	d := sitemapDocument{XMLName: xml.Name{Local: "urlset"}, NS: sitemapNamespace}
	if _, hasPage := c.GetQuery("page"); !hasPage && pages > 1 {
		d.XMLName.Local = "sitemapindex"
		for i := int64(1); i <= pages; i++ {
			d.Maps = append(d.Maps, sitemapLocation{URL: origin + "/sitemap.xml?page=" + strconv.FormatInt(i, 10)})
		}
	} else {
		page, e := strconv.Atoi(c.DefaultQuery("page", "1"))
		if e != nil || page < 1 || int64(page) > pages {
			c.Status(http.StatusNotFound)
			return
		}
		items, e := svc.CatalogueLinks((page-1)*sitemapPageSize, sitemapPageSize)
		if e != nil {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		var latest time.Time
		for _, item := range items {
			if item.UpdatedAt.After(latest) {
				latest = item.UpdatedAt
			}
		}
		if page == 1 {
			homeMod := ""
			if !latest.IsZero() {
				homeMod = latest.UTC().Format(time.RFC3339)
			}
			d.URLs = []sitemapLocation{{URL: origin + "/", LastMod: homeMod}, {URL: origin + "/guide"}}
			if guides, ge := activeGuideSummaries(svc); ge == nil {
				for _, g := range guides {
					d.URLs = append(d.URLs, sitemapLocation{URL: origin + "/guides/" + g.Slug, LastMod: g.LastMod})
				}
			}
		}
		for _, item := range items {
			mod := ""
			if !item.UpdatedAt.IsZero() {
				mod = item.UpdatedAt.UTC().Format(time.RFC3339)
			}
			d.URLs = append(d.URLs, sitemapLocation{URL: origin + "/p/" + strconv.FormatUint(uint64(item.ID), 10), LastMod: mod})
		}
	}
	payload, err := xml.Marshal(d)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	out := make([]byte, 0, len(xml.Header)+len(payload))
	out = append(out, xml.Header...)
	out = append(out, payload...)
	c.Data(http.StatusOK, "application/xml; charset=utf-8", out)
}
