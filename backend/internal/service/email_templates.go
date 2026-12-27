package service

import (
	"fmt"
	"html"
	"net/url"
	"strings"

	"github.com/wybo/backend/internal/model"
)

func (s *Service) orderPublicBaseURL(o model.Order) string {
	if o.StationID != nil && validHTTPURL(o.StationHost) {
		return strings.TrimRight(strings.TrimSpace(o.StationHost), "/")
	}
	siteURL := strings.TrimRight(strings.TrimSpace(s.setting("site_url", "")), "/")
	if validHTTPURL(siteURL) {
		return siteURL
	}
	return ""
}

func (s *Service) orderShopName(o model.Order) string {
	if o.StationID != nil && strings.TrimSpace(o.AgentName) != "" {
		return strings.TrimSpace(o.AgentName)
	}
	return s.shopName()
}

func orderTrackingURL(baseURL, orderNo string) string {
	if !validHTTPURL(baseURL) || strings.TrimSpace(orderNo) == "" {
		return ""
	}
	return strings.TrimRight(baseURL, "/") + "/orders?order_no=" + url.QueryEscape(orderNo)
}

func buildDeliveryEmail(shopName, baseURL string, o model.Order, cards []model.Card, guides []OrderRedemption) (subject, textBody, htmlBody string) {
	subject = "您的商品已送达 · " + shopName
	orderLink := orderTrackingURL(baseURL, o.OrderNo)

	hasDirectRedeem := false
	for _, g := range guides {
		if g.DirectRedeem {
			hasDirectRedeem = true
			break
		}
	}

	// Plain-text fallback (kept compatible with existing expectations & text-only clients)
	var tb strings.Builder
	fmt.Fprintf(&tb, "订单 %s 已完成，以下是您的商品：\n\n", o.OrderNo)
	if hasDirectRedeem && orderLink != "" {
		fmt.Fprintf(&tb, "【推荐】本订单支持站内一键兑换充值，直接打开以下链接按引导完成充值：\n%s\n\n", orderLink)
	}
	for i, c := range cards {
		fmt.Fprintf(&tb, "%d. %s", i+1, c.Code)
		if c.Secret != "" {
			fmt.Fprintf(&tb, "  密码：%s", c.Secret)
		}
		tb.WriteString("\n")
	}
	tb.WriteString("\n兑换与使用：\n")
	for _, guide := range guides {
		fmt.Fprintf(&tb, "\n%s\n", guide.ProductName)
		if guide.RedeemURL != "" {
			fmt.Fprintf(&tb, "兑换入口：%s\n", guide.RedeemURL)
		}
		if guide.RedeemGuide != "" {
			fmt.Fprintln(&tb, guide.RedeemGuide)
		}
		if guide.RedeemURL == "" && guide.RedeemGuide == "" && !guide.DirectRedeem {
			tb.WriteString("请回到小铺查询订单，通过订单售后联系店主获取使用说明。\n")
		}
	}
	tb.WriteString("\n请妥善保管商品信息。\n" + shopName)
	textBody = tb.String()

	// Boutique light-pearl HTML template
	var cardsHTML strings.Builder
	for i, c := range cards {
		secretHTML := ""
		if strings.TrimSpace(c.Secret) != "" {
			secretHTML = fmt.Sprintf(`<div style="margin-top:6px;font-size:12px;color:#475467;">密码：<span style="font-family:ui-monospace,SFMono-Regular,Menlo,monospace;color:#101828;font-weight:600;">%s</span></div>`, html.EscapeString(c.Secret))
		}
		fmt.Fprintf(&cardsHTML,
			`<div style="background:#f3f5fa;border:1px solid #e4e7ec;border-radius:14px;padding:12px 14px;margin-bottom:10px;">
				<div style="font-size:11px;color:#667085;margin-bottom:4px;">卡密 #%d</div>
				<div style="font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:14px;font-weight:600;color:#101828;word-break:break-all;">%s</div>
				%s
			</div>`,
			i+1, html.EscapeString(c.Code), secretHTML,
		)
	}

	ctaHTML := ""
	if hasDirectRedeem && orderLink != "" {
		ctaHTML = fmt.Sprintf(
			`<div style="background:linear-gradient(135deg,#eff4ff 0%%,#f5f8ff 100%%);border:1px solid #d1e0ff;border-radius:16px;padding:18px 20px;margin:20px 0;">
				<div style="font-size:15px;font-weight:700;color:#101828;margin-bottom:6px;">支持站内一键直充 · 无需手动复制卡密</div>
				<div style="font-size:13px;line-height:1.6;color:#475467;margin-bottom:14px;">点击下方按钮进入订单页，即可自动带入卡密并完成账号安全预检与实时充值。</div>
				<a href="%s" style="display:inline-block;background:#101828;color:#ffffff;text-decoration:none;font-size:14px;font-weight:600;padding:11px 22px;border-radius:999px;">立即前往站内兑换充值 →</a>
			</div>`,
			html.EscapeString(orderLink),
		)
	} else if orderLink != "" {
		ctaHTML = fmt.Sprintf(
			`<div style="margin:18px 0 6px;">
				<a href="%s" style="display:inline-block;background:#101828;color:#ffffff;text-decoration:none;font-size:13px;font-weight:600;padding:10px 20px;border-radius:999px;">查看订单详情 →</a>
			</div>`,
			html.EscapeString(orderLink),
		)
	}

	var guidesHTML strings.Builder
	for _, guide := range guides {
		if guide.RedeemURL == "" && guide.RedeemGuide == "" {
			continue
		}
		linkBlock := ""
		if guide.RedeemURL != "" && validHTTPURL(guide.RedeemURL) {
			linkBlock = fmt.Sprintf(`<div style="margin:6px 0 8px;font-size:13px;">备用兑换入口：<a href="%s" style="color:#2563eb;text-decoration:none;word-break:break-all;">%s</a></div>`,
				html.EscapeString(guide.RedeemURL), html.EscapeString(guide.RedeemURL))
		}
		guideBlock := ""
		if strings.TrimSpace(guide.RedeemGuide) != "" {
			guideBlock = fmt.Sprintf(`<div style="font-size:13px;line-height:1.65;color:#475467;white-space:pre-line;">%s</div>`, html.EscapeString(guide.RedeemGuide))
		}
		fmt.Fprintf(&guidesHTML,
			`<div style="border-top:1px solid #eef0f4;padding-top:14px;margin-top:14px;">
				<div style="font-size:14px;font-weight:600;color:#101828;">%s</div>
				%s%s
			</div>`,
			html.EscapeString(guide.ProductName), linkBlock, guideBlock,
		)
	}

	htmlBody = fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"></head>
<body style="margin:0;padding:24px 12px;background:#f7f8fc;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,'PingFang SC','Microsoft YaHei',sans-serif;color:#101828;">
  <div style="max-width:580px;margin:0 auto;background:#ffffff;border:1px solid #eaecf0;border-radius:22px;padding:28px 26px;box-shadow:0 8px 28px rgba(16,24,40,0.05);">
    <div style="font-size:12px;font-weight:600;letter-spacing:0.06em;color:#2563eb;text-transform:uppercase;margin-bottom:8px;">%s</div>
    <h1 style="margin:0 0 8px;font-size:22px;line-height:1.3;color:#101828;">您的商品已送达</h1>
    <div style="font-size:13px;color:#667085;margin-bottom:18px;">订单号：<span style="font-family:ui-monospace,SFMono-Regular,Menlo,monospace;color:#344054;">%s</span></div>
    %s
    <div style="margin-top:16px;">
      <div style="font-size:13px;font-weight:600;color:#344054;margin-bottom:10px;">卡密凭证（请妥善保管）</div>
      %s
    </div>
    %s
    <div style="margin-top:24px;padding-top:16px;border-top:1px solid #eef0f4;font-size:12px;color:#98a2b3;">
      此邮件由 %s 自动发送，请勿将您的卡密或账号凭据泄露给他人。
    </div>
  </div>
</body>
</html>`,
		html.EscapeString(shopName),
		html.EscapeString(o.OrderNo),
		ctaHTML,
		cardsHTML.String(),
		guidesHTML.String(),
		html.EscapeString(shopName),
	)
	return subject, textBody, htmlBody
}

func buildUnredeemedReminderEmail(shopName, baseURL string, o model.Order, productNames []string, unredeemedCount int, supportHint string) (subject, textBody, htmlBody string) {
	subject = fmt.Sprintf("您有 %d 份待兑换充值订单 · %s", unredeemedCount, shopName)
	orderLink := orderTrackingURL(baseURL, o.OrderNo)
	joinedProducts := strings.Join(productNames, "、")
	if joinedProducts == "" {
		joinedProducts = "已购会员充值服务"
	}

	var tb strings.Builder
	fmt.Fprintf(&tb, "您好，您在 %s 购买的订单 %s（%s）已完成发卡，目前仍有 %d 份卡密尚未开始兑换充值。\n\n", shopName, o.OrderNo, joinedProducts, unredeemedCount)
	if orderLink != "" {
		fmt.Fprintf(&tb, "点击下方链接回到订单页，可一键开始站内兑换充值（系统已自动为您带入卡密）：\n%s\n\n", orderLink)
	} else {
		tb.WriteString("请回到小铺「订单查询」页面，凭下单时的订单号与联系方式继续完成站内兑换充值。\n\n")
	}
	if strings.TrimSpace(supportHint) != "" {
		fmt.Fprintf(&tb, "如在充值过程中遇到问题，请联系客服：%s\n\n", supportHint)
	}
	tb.WriteString("如您已完成兑换，请忽略此提醒。\n" + shopName)
	textBody = tb.String()

	ctaBlock := ""
	if orderLink != "" {
		ctaBlock = fmt.Sprintf(
			`<div style="margin:22px 0;">
				<a href="%s" style="display:inline-block;background:#2563eb;color:#ffffff;text-decoration:none;font-size:14px;font-weight:600;padding:12px 24px;border-radius:999px;">一键继续站内兑换充值 →</a>
			</div>`,
			html.EscapeString(orderLink),
		)
	}

	supportBlock := ""
	if strings.TrimSpace(supportHint) != "" {
		supportBlock = fmt.Sprintf(`<div style="margin-top:14px;padding:12px 14px;background:#f8f9fc;border-radius:12px;font-size:12px;color:#475467;">需要协助？客服联系：%s</div>`, html.EscapeString(supportHint))
	}

	htmlBody = fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"></head>
<body style="margin:0;padding:24px 12px;background:#f7f8fc;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,'PingFang SC','Microsoft YaHei',sans-serif;color:#101828;">
  <div style="max-width:560px;margin:0 auto;background:#ffffff;border:1px solid #eaecf0;border-radius:22px;padding:28px 26px;box-shadow:0 8px 28px rgba(16,24,40,0.05);">
    <div style="font-size:12px;font-weight:600;letter-spacing:0.06em;color:#2563eb;margin-bottom:8px;">%s · 兑换提醒</div>
    <h1 style="margin:0 0 10px;font-size:21px;line-height:1.35;color:#101828;">您的订单尚未完成充值兑换</h1>
    <p style="margin:0 0 16px;font-size:14px;line-height:1.65;color:#475467;">
      订单 <strong style="font-family:ui-monospace,SFMono-Regular,Menlo,monospace;color:#101828;">%s</strong> 中的
      <strong style="color:#101828;">%s</strong> 还有 <strong style="color:#2563eb;">%d 份</strong>卡密待兑换。站内向导会自动带入您的卡密并引导完成充值。
    </p>
    %s
    %s
    <div style="margin-top:22px;padding-top:16px;border-top:1px solid #eef0f4;font-size:12px;color:#98a2b3;">
      若您已在其他渠道完成兑换，请直接忽略本邮件 · %s
    </div>
  </div>
</body>
</html>`,
		html.EscapeString(shopName),
		html.EscapeString(o.OrderNo),
		html.EscapeString(joinedProducts),
		unredeemedCount,
		ctaBlock,
		supportBlock,
		html.EscapeString(shopName),
	)
	return subject, textBody, htmlBody
}

func buildNewArrivalEmail(shopName, baseURL, tgChannelURL, title, summary, unsubURL string, products []model.Product) (subject, textBody, htmlBody string) {
	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" {
		cleanTitle = "新品上架与补货通知"
	}
	subject = cleanTitle + " · " + shopName

	var tb strings.Builder
	fmt.Fprintf(&tb, "%s\n\n", cleanTitle)
	if strings.TrimSpace(summary) != "" {
		fmt.Fprintf(&tb, "%s\n\n", strings.TrimSpace(summary))
	}
	for i, p := range products {
		priceText := fmt.Sprintf("¥%.2f", float64(p.PriceCents)/100)
		mode := "自动发卡"
		if p.DirectRedeem {
			mode = "站内直充"
		} else if p.DeliveryMode == model.DeliveryManual {
			mode = "手工发货"
		}
		fmt.Fprintf(&tb, "%d. %s — %s（%s）\n", i+1, p.Name, priceText, mode)
		if validHTTPURL(baseURL) {
			fmt.Fprintf(&tb, "   选购链接：%s/p/%d\n", strings.TrimRight(baseURL, "/"), p.ID)
		}
	}
	if validHTTPURL(tgChannelURL) {
		fmt.Fprintf(&tb, "\n关注 Telegram 上新通知频道：%s\n", tgChannelURL)
	}
	if validHTTPURL(unsubURL) {
		fmt.Fprintf(&tb, "\n不想再收到上新与补货邮件？一键退订：%s\n", unsubURL)
	}
	textBody = tb.String()

	var cardsHTML strings.Builder
	for _, p := range products {
		priceText := fmt.Sprintf("¥%.2f", float64(p.PriceCents)/100)
		mode := "自动发卡"
		if p.DirectRedeem {
			mode = "站内直充"
		} else if p.DeliveryMode == model.DeliveryManual {
			mode = "手工发货"
		}
		stockText := "现货供应"
		if p.DeliveryMode != model.DeliveryManual {
			if p.Stock > 0 {
				stockText = fmt.Sprintf("现货 %d 份", p.Stock)
			} else {
				stockText = "补货中"
			}
		}
		desc := strings.TrimSpace(strings.Split(p.Description, "\n")[0])
		if runes := []rune(desc); len(runes) > 78 {
			desc = string(runes[:78]) + "…"
		}
		descHTML := ""
		if desc != "" {
			descHTML = fmt.Sprintf(`<div style="margin-top:6px;font-size:13px;line-height:1.55;color:#66635c;">%s</div>`, html.EscapeString(desc))
		}
		buyBtn := ""
		if validHTTPURL(baseURL) {
			link := fmt.Sprintf("%s/p/%d", strings.TrimRight(baseURL, "/"), p.ID)
			buyBtn = fmt.Sprintf(`<a href="%s" style="display:inline-block;background:#181715;color:#ffffff;text-decoration:none;font-size:12.5px;font-weight:600;padding:8px 16px;border-radius:999px;">立即选购 →</a>`, html.EscapeString(link))
		}
		fmt.Fprintf(&cardsHTML,
			`<div style="background:#ffffff;border:1px solid #e7e3da;border-radius:18px;padding:16px 18px;margin-bottom:12px;">
				<div style="font-size:11px;font-weight:700;color:#4338ca;margin-bottom:4px;">%s · %s</div>
				<div style="font-size:16px;font-weight:700;color:#181715;">%s</div>
				%s
				<div style="margin-top:12px;padding-top:10px;border-top:1px dashed #e7e3da;display:flex;align-items:center;justify-content:space-between;">
					<span style="font-size:19px;font-weight:700;color:#181715;font-family:ui-monospace,SFMono-Regular,Menlo,monospace;">%s</span>
					<span style="margin-left:12px;">%s</span>
				</div>
			</div>`,
			html.EscapeString(mode),
			html.EscapeString(stockText),
			html.EscapeString(p.Name),
			descHTML,
			html.EscapeString(priceText),
			buyBtn,
		)
	}

	summaryHTML := ""
	if strings.TrimSpace(summary) != "" {
		summaryHTML = fmt.Sprintf(`<p style="margin:0 0 18px;font-size:14px;line-height:1.65;color:#66635c;white-space:pre-line;">%s</p>`, html.EscapeString(strings.TrimSpace(summary)))
	}

	tgHTML := ""
	if validHTTPURL(tgChannelURL) {
		tgHTML = fmt.Sprintf(`<div style="margin-top:18px;padding:14px 16px;border-radius:14px;background:#f2efe9;font-size:12.5px;color:#66635c;">想更早收到上新与限量补货通知？ <a href="%s" style="color:#181715;font-weight:700;text-decoration:underline;">加入 Telegram 通知频道 ↗</a></div>`, html.EscapeString(tgChannelURL))
	}

	unsubHTML := ""
	if validHTTPURL(unsubURL) {
		unsubHTML = fmt.Sprintf(` · <a href="%s" style="color:#928e85;text-decoration:underline;">一键退订此类通知</a>`, html.EscapeString(unsubURL))
	}

	htmlBody = fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"></head>
<body style="margin:0;padding:24px 12px;background:#f8f7f3;font-family:-apple-system,BlinkMacSystemFont,'SF Pro Text','PingFang SC','Microsoft YaHei',sans-serif;color:#181715;">
  <div style="max-width:580px;margin:0 auto;background:#ffffff;border:1px solid #e7e3da;border-radius:24px;padding:28px 24px;">
    <div style="display:inline-block;padding:4px 11px;border-radius:999px;background:#f2efe9;font-size:11.5px;font-weight:700;color:#4338ca;margin-bottom:12px;">✨ %s · 上新速报</div>
    <h1 style="margin:0 0 10px;font-size:22px;line-height:1.3;color:#181715;">%s</h1>
    %s
    %s
    %s
    <div style="margin-top:22px;padding-top:14px;border-top:1px solid #f0ede6;font-size:11.5px;color:#928e85;">
      您收到此邮件是因为您在 %s 订阅了上新/补货通知或曾在此下单%s
    </div>
  </div>
</body>
</html>`,
		html.EscapeString(shopName),
		html.EscapeString(cleanTitle),
		summaryHTML,
		cardsHTML.String(),
		tgHTML,
		html.EscapeString(shopName),
		unsubHTML,
	)
	return subject, textBody, htmlBody
}

func buildAbandonedOrderEmail(shopName, baseURL string, o model.Order, productNames []string, remainingMin int, supportHint string) (subject, textBody, htmlBody string) {
	subject = fmt.Sprintf("您有一笔待支付订单尚未完成 · %s", shopName)
	orderLink := orderTrackingURL(baseURL, o.OrderNo)
	joinedProducts := strings.Join(productNames, "、")
	if joinedProducts == "" {
		joinedProducts = "已选数字商品"
	}
	amount := fmt.Sprintf("¥%.2f", float64(o.TotalCents)/100)
	remainText := "即将过期"
	if remainingMin > 0 {
		remainText = fmt.Sprintf("约 %d 分钟内有效", remainingMin)
	}

	var tb strings.Builder
	fmt.Fprintf(&tb, "您好，您在 %s 提交的订单 %s（%s，金额 %s）尚未完成支付（%s）。\n\n", shopName, o.OrderNo, joinedProducts, amount, remainText)
	if orderLink != "" {
		fmt.Fprintf(&tb, "点击下方链接可一键回到订单页继续付款，付款后将自动发货：\n%s\n\n", orderLink)
	}
	if strings.TrimSpace(supportHint) != "" {
		fmt.Fprintf(&tb, "若支付过程遇到疑问，请联系客服：%s\n\n", supportHint)
	}
	tb.WriteString("如果您已重新下单或不需要此订单，直接忽略即可，订单超时后将自动关闭。\n" + shopName)
	textBody = tb.String()

	ctaBlock := ""
	if orderLink != "" {
		ctaBlock = fmt.Sprintf(
			`<div style="margin:22px 0;">
				<a href="%s" style="display:inline-block;background:#181715;color:#ffffff;text-decoration:none;font-size:14px;font-weight:600;padding:12px 24px;border-radius:999px;">继续完成支付 →</a>
			</div>`,
			html.EscapeString(orderLink),
		)
	}
	supportBlock := ""
	if strings.TrimSpace(supportHint) != "" {
		supportBlock = fmt.Sprintf(`<div style="margin-top:14px;padding:12px 14px;background:#f8f7f3;border-radius:12px;font-size:12px;color:#66635c;">支付遇阻？联系客服：%s</div>`, html.EscapeString(supportHint))
	}

	htmlBody = fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"></head>
<body style="margin:0;padding:24px 12px;background:#f8f7f3;font-family:-apple-system,BlinkMacSystemFont,'SF Pro Text','PingFang SC','Microsoft YaHei',sans-serif;color:#181715;">
  <div style="max-width:560px;margin:0 auto;background:#ffffff;border:1px solid #e7e3da;border-radius:22px;padding:28px 26px;">
    <div style="font-size:12px;font-weight:700;letter-spacing:0.05em;color:#4338ca;margin-bottom:8px;">%s · 订单提醒</div>
    <h1 style="margin:0 0 10px;font-size:21px;line-height:1.35;color:#181715;">您的订单尚未完成支付</h1>
    <p style="margin:0 0 16px;font-size:14px;line-height:1.65;color:#66635c;">
      订单 <strong style="font-family:ui-monospace,SFMono-Regular,Menlo,monospace;color:#181715;">%s</strong>（%s）金额 <strong style="color:#181715;">%s</strong>，目前仍处于待支付状态（%s）。付款后系统将自动秒发并支持站内一键直充。
    </p>
    %s
    %s
    <div style="margin-top:22px;padding-top:14px;border-top:1px solid #f0ede6;font-size:12px;color:#928e85;">
      如您已放弃购买或已重新下单，可忽略此邮件，超时将自动释放库存 · %s
    </div>
  </div>
</body>
</html>`,
		html.EscapeString(shopName),
		html.EscapeString(o.OrderNo),
		html.EscapeString(joinedProducts),
		html.EscapeString(amount),
		html.EscapeString(remainText),
		ctaBlock,
		supportBlock,
		html.EscapeString(shopName),
	)
	return subject, textBody, htmlBody
}

func buildRenewalReminderEmail(shopName, baseURL string, o model.Order, productID uint, productName, expiresDate, couponCode, supportHint string) (subject, textBody, htmlBody string) {
	subject = fmt.Sprintf("您的「%s」即将到期，提前续费不断档 · %s", productName, shopName)
	buyLink := strings.TrimRight(baseURL, "/")
	if validHTTPURL(baseURL) && productID > 0 {
		buyLink = fmt.Sprintf("%s/p/%d", strings.TrimRight(baseURL, "/"), productID)
	}
	couponCode = strings.TrimSpace(couponCode)

	var tb strings.Builder
	fmt.Fprintf(&tb, "您好，您在 %s 购买的「%s」（订单 %s）预计将在 %s 左右到期。\n\n", shopName, productName, o.OrderNo, expiresDate)
	if couponCode != "" {
		fmt.Fprintf(&tb, "老客续费专属优惠码：%s（下单时填写即可享受续费优惠）\n\n", couponCode)
	}
	if validHTTPURL(buyLink) {
		fmt.Fprintf(&tb, "一键前往续费：\n%s\n\n", buyLink)
	}
	if strings.TrimSpace(supportHint) != "" {
		fmt.Fprintf(&tb, "如需续费协助，请联系客服：%s\n\n", supportHint)
	}
	tb.WriteString("感谢您的支持，祝您使用愉快！\n" + shopName)
	textBody = tb.String()

	couponBlock := ""
	if couponCode != "" {
		couponBlock = fmt.Sprintf(
			`<div style="margin:18px 0;padding:16px 18px;border-radius:16px;background:linear-gradient(135deg,#eef2ff 0%%,#f5f3ff 100%%);border:1px dashed #818cf8;">
				<div style="font-size:12px;font-weight:600;color:#4338ca;margin-bottom:4px;">老客续费专属优惠码</div>
				<div style="font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:20px;font-weight:800;letter-spacing:0.06em;color:#181715;">%s</div>
				<div style="font-size:12px;color:#66635c;margin-top:4px;">在结算弹窗展开「使用优惠码」粘贴即可生效</div>
			</div>`,
			html.EscapeString(couponCode),
		)
	}
	ctaBlock := ""
	if validHTTPURL(buyLink) {
		ctaBlock = fmt.Sprintf(
			`<div style="margin:20px 0 8px;">
				<a href="%s" style="display:inline-block;background:#181715;color:#ffffff;text-decoration:none;font-size:14px;font-weight:600;padding:12px 24px;border-radius:999px;">立即续费「%s」→</a>
			</div>`,
			html.EscapeString(buyLink),
			html.EscapeString(productName),
		)
	}
	supportBlock := ""
	if strings.TrimSpace(supportHint) != "" {
		supportBlock = fmt.Sprintf(`<div style="margin-top:14px;padding:12px 14px;background:#f8f7f3;border-radius:12px;font-size:12px;color:#66635c;">需要帮助？客服联系：%s</div>`, html.EscapeString(supportHint))
	}

	htmlBody = fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"></head>
<body style="margin:0;padding:24px 12px;background:#f8f7f3;font-family:-apple-system,BlinkMacSystemFont,'SF Pro Text','PingFang SC','Microsoft YaHei',sans-serif;color:#181715;">
  <div style="max-width:560px;margin:0 auto;background:#ffffff;border:1px solid #e7e3da;border-radius:22px;padding:28px 26px;">
    <div style="font-size:12px;font-weight:700;letter-spacing:0.05em;color:#4338ca;margin-bottom:8px;">%s · 到期续费提醒</div>
    <h1 style="margin:0 0 10px;font-size:21px;line-height:1.35;color:#181715;">您的会员服务即将到期</h1>
    <p style="margin:0 0 14px;font-size:14px;line-height:1.65;color:#66635c;">
      您此前购买的 <strong style="color:#181715;">%s</strong> 预计将于 <strong style="color:#4338ca;">%s</strong> 左右到期。为避免使用中断，建议提前续费并直接站内一键充值。
    </p>
    %s
    %s
    %s
    <div style="margin-top:22px;padding-top:14px;border-top:1px solid #f0ede6;font-size:12px;color:#928e85;">
      如您已完成续费请忽略此邮件 · %s
    </div>
  </div>
</body>
</html>`,
		html.EscapeString(shopName),
		html.EscapeString(productName),
		html.EscapeString(expiresDate),
		couponBlock,
		ctaBlock,
		supportBlock,
		html.EscapeString(shopName),
	)
	return subject, textBody, htmlBody
}
