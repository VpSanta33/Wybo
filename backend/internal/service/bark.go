package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/wybo/backend/internal/model"
	"gorm.io/gorm"
)

const defaultBarkServer = "https://api.day.app"

const (
	barkStockout     = "stockout_bark"
	barkTicket       = "ticket_bark"
	barkAfterSale    = "aftersale_bark"
	barkRedeemAlert  = "redeem_alert_bark"
	emailRedeemAlert = "redeem_alert_email"
	tgRedeemAlert    = "redeem_alert_tg"
)

var barkEventTitles = map[string]string{
	barkStockout:    "商品已售罄",
	barkTicket:      "售后工单",
	barkAfterSale:   "新售后单",
	barkRedeemAlert: "直充通道异常告警",
}

var barkDeviceKey = regexp.MustCompile(`^[A-Za-z0-9_-]{1,255}$`)

// Keep the event and its originating change in the same transaction. The
// worker reads the saved device key only when it actually sends the push.
func queueBarkEvent(tx *gorm.DB, channel string, orderID uint, key, body string) (bool, error) {
	var switches int64
	err := tx.Model(&model.Setting{}).Where("key IN ? AND value = ?", []string{"order_push_enabled", "order_bark_enabled"}, "true").Count(&switches).Error
	if err != nil || switches != 2 {
		return false, err
	}
	err = enqueueNotification(tx, model.Notification{OrderID: orderID, Channel: channel, EventKey: key, Body: body})
	return err == nil, err
}

// The caller holds the product row lock and supplies its sellable stock.
func syncStockoutBark(tx *gorm.DB, p model.Product) error {
	empty := p.Enabled && p.DeliveryMode != model.DeliveryManual && p.Stock <= 0
	if empty == p.StockoutBarkQueued {
		return nil
	}
	if empty {
		body := fmt.Sprintf("商品：%s（#%d）\n可售库存已降至 0，请及时补货。", p.Name, p.ID)
		queued, err := queueBarkEvent(tx, barkStockout, 0, randomID(), body)
		if err != nil || !queued {
			return err
		}
	}
	return tx.Model(&model.Product{}).Where("id = ?", p.ID).UpdateColumn("stockout_bark_queued", empty).Error
}

// Bark's REST API keeps the device key in the JSON body, rather than in URLs.
func barkEndpoint(server string) (string, error) {
	if server == "" {
		server = defaultBarkServer
	}
	u, err := url.Parse(server)
	if err != nil || !validHTTPURL(server) || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", errors.New("Bark 服务器地址须为不带参数、账号密码或设备 Key 的 HTTP(S) 地址")
	}
	u.Path = strings.TrimSuffix(strings.TrimRight(u.Path, "/"), "/push") + "/push"
	u.RawPath = ""
	return u.String(), nil
}

func (s *Service) sendBark(ctx context.Context, title, body string) error {
	key := s.setting("order_bark_key", "")
	if !barkDeviceKey.MatchString(key) {
		return errors.New("请先保存有效的 Bark 设备 Key")
	}
	endpoint, err := barkEndpoint(s.setting("order_bark_server", ""))
	if err != nil {
		return err
	}
	group := s.setting("order_bark_group", "")
	if group == "" {
		group = s.shopName() + " 成交订单"
	}
	data, _ := json.Marshal(map[string]string{
		"device_key": key, "title": title, "body": body, "group": group, "level": "active",
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return errors.New("无法创建 Bark 推送请求")
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	// A redirect must not forward the device key or order information elsewhere.
	client := *notificationHTTP
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("Bark 连接失败或超时，请检查服务器地址与网络")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Bark 返回 HTTP %d，请检查服务器与设备 Key", resp.StatusCode)
	}
	var result struct {
		Code int `json:"code"`
	}
	data, err = io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil || json.Unmarshal(data, &result) != nil {
		return errors.New("Bark 响应格式无效，未确认推送成功")
	}
	if result.Code != 200 {
		// Do not persist arbitrary provider messages, which may contain the key.
		return fmt.Errorf("Bark 未接受推送（code=%d），请检查设备 Key 与服务状态", result.Code)
	}
	return nil
}

// TestBark uses saved settings and sends no real order or customer information.
func (s *Service) TestBark(ctx context.Context) error {
	return s.sendBark(ctx, s.shopName()+" · Bark 测试通知", "这是一条测试通知，Bark 连接配置已生效。\n开启推送总开关和 Bark 后，成交、售罄、直充通道异常和售后都会通知。\n本消息不代表真实订单或收款。")
}

// queueMerchantRedeemFundingAlert queues deduplicated private merchant alerts (Bark, merchant email,
// and dedicated private Telegram alert chat) when upstream CDK redemption hits a merchant balance,
// funding authorization, or card-pool constraint. It never leaks customer credentials or card codes,
// and never broadcasts internal alerts to the public customer Telegram channel.
func (s *Service) queueMerchantRedeemFundingAlert(orderID uint, orderNo, productName, errorCode string, cardID uint, attemptNo int) {
	if attemptNo <= 0 {
		attemptNo = 1
	}
	eventKey := fmt.Sprintf("funding-c%d-a%d", cardID, attemptNo)
	if cardID == 0 {
		eventKey = fmt.Sprintf("funding-standalone-%d", attemptNo)
	}
	codeText := strings.TrimSpace(errorCode)
	if codeText == "" {
		codeText = "CHANNEL_FUNDING_OR_POOL_LIMIT"
	}
	name := strings.TrimSpace(productName)
	if name == "" {
		name = "站内直充商品"
	}
	orderLine := strings.TrimSpace(orderNo)
	if orderLine == "" {
		orderLine = "独立卡密兑换"
	}
	body := fmt.Sprintf("订单：%s\n商品：%s\n错误码：%s\n说明：上游代充通道提示余额、资金授权或发卡池受限。客户侧已自动展示“当前充值通道暂时繁忙”，请及时核查代充卡台余额与卡池状态。", orderLine, name, codeText)

	_, _ = queueBarkEvent(s.db, barkRedeemAlert, orderID, eventKey, body)

	if s.setting("order_push_enabled", "false") == "true" &&
		s.setting("resend_enabled", "false") == "true" &&
		strings.TrimSpace(s.setting("order_notify_email", "")) != "" {
		_ = enqueueNotification(s.db, model.Notification{
			OrderID:  orderID,
			Channel:  emailRedeemAlert,
			EventKey: eventKey,
			Body:     body,
		})
	}

	if strings.TrimSpace(s.setting("tg_alert_chat_id", "")) != "" &&
		strings.TrimSpace(s.setting("tg_channel_bot_token", "")) != "" {
		_ = enqueueNotification(s.db, model.Notification{
			OrderID:  orderID,
			Channel:  tgRedeemAlert,
			EventKey: eventKey,
			Body:     body,
		})
	}
}

func barkMoney(cents int64) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	return fmt.Sprintf("%s¥%d.%02d", sign, cents/100, cents%100)
}

func (s *Service) sendBarkOrder(ctx context.Context, o model.Order) error {
	if s.setting("order_bark_enabled", "false") != "true" {
		return errNotificationDisabled
	}
	items, err := s.OrderItems(o.ID)
	if err != nil {
		return errors.New("读取订单商品失败，请稍后重试")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "订单：%s\n", o.OrderNo)
	for i, item := range items {
		if i == 3 {
			fmt.Fprintf(&b, "另有 %d 项商品\n", len(items)-i)
			break
		}
		name := []rune(strings.Join(strings.Fields(item.ProductName), " "))
		if len(name) > 100 {
			name = append(name[:100], '…')
		}
		fmt.Fprintf(&b, "商品：%s ×%d\n", string(name), item.Quantity)
	}
	fmt.Fprintf(&b, "实收：%s\n", barkMoney(o.TotalCents))
	if o.CostCents != nil {
		fmt.Fprintf(&b, "成本：%s\n销售利润：%s（未扣手续费、佣金等）\n", barkMoney(*o.CostCents), barkMoney(o.TotalCents-*o.CostCents))
	} else {
		b.WriteString("成本与销售利润：待补全\n")
	}
	method := map[string]string{"stripe": "Stripe", "epay": "易支付", "niuniupay": "牛牛支付", "cyberpay": "赛博支付", "dujiaopay": "DujiaoPay", "bepusdt": "BEpusdt"}[o.PayMethod]
	if method == "" {
		method = o.PayMethod
	}
	status := "已付款，待发货"
	if o.Status == model.OrderCompleted {
		status = "已完成发货"
	}
	fmt.Fprintf(&b, "渠道：%s\n状态：%s", method, status)
	if o.StationHost != "" {
		fmt.Fprintf(&b, "\n分站：%s", o.StationHost)
	}
	if o.PaidAt != nil {
		fmt.Fprintf(&b, "\n成交时间：%s", o.PaidAt.In(businessLocation()).Format("2006-01-02 15:04:05"))
	}
	return s.sendBark(ctx, s.shopName()+" · 新成交订单", b.String())
}
