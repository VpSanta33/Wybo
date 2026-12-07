---
name: seo-check
description: 8-point SEO and GEO verification checklist for Wybo storefront pages (/, /guide, /guides/:slug, /p/:id) and sitemap.xml.
---

# Wybo SEO Check (8-Point Review)

Use this checklist whenever adding or updating a storefront page, product listing, or `/guides/:slug` topic guide.

## Checklist

1. **Title & Brand Separation**
   - `<title>` is under 60 characters and contains the target search phrase.
   - `site_name` remains a short brand name (e.g. `泡泡铺`), NOT stuffed with keywords; homepage SEO keywords belong in `site_seo_title`.
2. **One `<h1>` & Direct Answer**
   - Exactly one `<h1>` per page.
   - For `/guides/:slug` and `/guide`, the first two sentences directly answer the user's primary search intent.
3. **One Search Intent = One Page**
   - Verify no other existing guide or product page already targets the exact same primary search query (avoid keyword cannibalisation).
4. **Original / Live Value**
   - Every guide carries live or original value not duplicated from generic copy (e.g. live DB pricing/stock comparison table, auto-computed Codex per-point cost, real billing/upgrade/warranty rules).
5. **Internal Linking**
   - Every internal link resolves without 404.
   - Each active `/guides/:slug` page is linked from at least 3 internal pages (homepage `/`, `/guide`, matching `/p/:id` pages, and sibling guides).
   - Product detail pages link back to sibling packages in the same category and matching guide.
6. **Valid Structured Data & Sitemap**
   - Homepage emits `WebSite` + `OnlineStore` + `ItemList` JSON-LD (in category sort weight order).
   - Priced `/p/:id` emits `Product` (with `image`, `sku`, `brand`, `offers`) + `BreadcrumbList`; unpriced products emit no `Offer` JSON-LD.
   - `/guides/:slug` emits `Article` + `FAQPage` + `BreadcrumbList` and appears in `/sitemap.xml` with `<?xml version="1.0" encoding="UTF-8"?>` and `<lastmod>`.
   - Private/utility routes (`/orders`, `/admin`, paused stations) remain `noindex, nofollow`.
7. **Factual Integrity**
   - Never invent prices, official quotas, reviews, or unverified warranty promises.
   - Zero `[CHECK]` placeholders left in published copy.
8. **Rendering & Speed**
   - Desktop and mobile viewports render cleanly (wide comparison tables scroll horizontally without page overflow).
   - Indexable pages return `Cache-Control: no-cache`, and Nginx serves text/JS/CSS/XML with gzip enabled.

## Report Format

For any failure, report: `page | check # | observed issue | fix needed`.
