package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/wybo/backend/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CardRedemptionView is the safe customer/admin representation of a card's in-site redemption state.
type CardRedemptionView struct {
	CardID                 uint            `json:"card_id"`
	ProductID              uint            `json:"product_id"`
	ProductName            string          `json:"product_name"`
	DirectRedeem           bool            `json:"direct_redeem"`
	ProductType            string          `json:"product_type"`
	PlanKey                string          `json:"plan_key"`
	PlanFlow               string          `json:"plan_flow"`
	SupportsPreflight      bool            `json:"supports_preflight"`
	RequiresPreflightToken bool            `json:"requires_preflight_token"`
	Status                 string          `json:"status"`
	Stage                  string          `json:"stage"`
	CDKStatus              string          `json:"cdk_status"`
	CanResubmit            bool            `json:"can_resubmit"`
	InProgress             bool            `json:"in_progress"`
	Succeeded              bool            `json:"succeeded"`
	NeedsCaptcha           bool            `json:"needs_captcha"`
	AccountEmailMasked     string          `json:"account_email_masked"`
	CardLastFour           string          `json:"card_last_four"`
	RenewalStatus          string          `json:"renewal_status"`
	LastMessage            string          `json:"last_message"`
	LastErrorCode          string          `json:"last_error_code"`
	Events                 []cdkOrderEvent `json:"events"`
	CaptchaKind            string          `json:"captcha_kind"`
	CaptchaState           string          `json:"captcha_state"`
	CaptchaExpiresAt       *time.Time      `json:"captcha_expires_at,omitempty"`
	TokenExpiresAt         *time.Time      `json:"token_expires_at,omitempty"`
	RemoteOrderID          int64           `json:"remote_order_id,omitempty"`
	AttemptNo              int             `json:"attempt_no"`
	CompletedAt            *time.Time      `json:"completed_at,omitempty"`
	LastSyncedAt           *time.Time      `json:"last_synced_at,omitempty"`
}

type RedeemPreviewResult struct {
	Redemption      CardRedemptionView `json:"redemption"`
	FundingCapMinor int64              `json:"funding_cap_minor,omitempty"`
	AlreadyActive   bool               `json:"already_active"`
}

type RedeemPromotionView struct {
	Kind            string `json:"kind"`
	Eligible        *bool  `json:"eligible"`
	DiscountPercent int    `json:"discount_percent,omitempty"`
	AmountMinor     int64  `json:"amount_minor,omitempty"`
	ListAmountMinor int64  `json:"list_amount_minor,omitempty"`
	Currency        string `json:"currency,omitempty"`
	AmountEstimated bool   `json:"amount_estimated,omitempty"`
	Note            string `json:"note,omitempty"`
}

type RedeemQuoteView struct {
	Plan              string  `json:"plan"`
	Country           string  `json:"country,omitempty"`
	Currency          string  `json:"currency,omitempty"`
	AmountMinor       int64   `json:"amount_minor,omitempty"`
	AmountMajor       float64 `json:"amount_major,omitempty"`
	ListAmountMinor   int64   `json:"list_amount_minor,omitempty"`
	Discounted        bool    `json:"discounted,omitempty"`
	MinorUnitExponent int     `json:"minor_unit_exponent"`
}

type RedeemPreflightResult struct {
	PreflightToken               string                         `json:"preflight_token,omitempty"`
	PreflightExpiresAt           *time.Time                     `json:"preflight_expires_at,omitempty"`
	PreflightSkipped             bool                           `json:"preflight_skipped"`
	SupportsPreflight            bool                           `json:"supports_preflight"`
	RequiresPreflightToken       bool                           `json:"requires_preflight_token"`
	Eligible                     bool                           `json:"eligible"`
	AccountEmail                 string                         `json:"account_email,omitempty"`
	AccountEmailMasked           string                         `json:"account_email_masked"`
	CurrentPlan                  string                         `json:"current_plan"`
	SubscriptionStatus           string                         `json:"subscription_status"`
	HasActiveSubscription        *bool                          `json:"has_active_subscription,omitempty"`
	IsDelinquent                 bool                           `json:"is_delinquent,omitempty"`
	PlanExpiresAt                *time.Time                     `json:"plan_expires_at,omitempty"`
	WillRenew                    *bool                          `json:"will_renew,omitempty"`
	SubscriptionSource           string                         `json:"subscription_source,omitempty"`
	BillingPeriod                string                         `json:"billing_period,omitempty"`
	BillingCurrency              string                         `json:"billing_currency,omitempty"`
	LastPaymentAt                *time.Time                     `json:"last_payment_at,omitempty"`
	LastPaymentAmount            string                         `json:"last_payment_amount,omitempty"`
	PaymentMethod                string                         `json:"payment_method,omitempty"`
	InvoiceURL                   string                         `json:"invoice_url,omitempty"`
	PaymentCountry               string                         `json:"payment_country,omitempty"`
	PaymentCurrency              string                         `json:"payment_currency,omitempty"`
	BlockingReason               string                         `json:"blocking_reason,omitempty"`
	QuoteError                   string                         `json:"quote_error,omitempty"`
	PlusHalfEligible             *bool                          `json:"plus_half_eligible,omitempty"`
	PlusHalfNote                 string                         `json:"plus_half_note,omitempty"`
	Promotions                   map[string]RedeemPromotionView `json:"promotions,omitempty"`
	Quotes                       map[string]RedeemQuoteView     `json:"quotes,omitempty"`
	SubscriptionRecoveryRequired bool                           `json:"subscription_recovery_required"`
	RecoveryMessage              string                         `json:"recovery_message"`
	Warnings                     []string                       `json:"warnings"`
	Message                      string                         `json:"message"`
}

type RedeemRecoverResult struct {
	Status    string                 `json:"status"`
	Message   string                 `json:"message"`
	Preflight *RedeemPreflightResult `json:"preflight,omitempty"`
}

type RedeemCaptchaParamsResult struct {
	PaymentIntentID string `json:"payment_intent_id"`
	PublishableKey  string `json:"publishable_key"`
	ClientSecret    string `json:"client_secret"`
	Last4           string `json:"last4"`
	ExpiresAtMS     int64  `json:"expires_at_ms"`
}

type RedeemCaptchaCompleteResult struct {
	Status       string             `json:"status"`
	Stage        string             `json:"stage"`
	Granted      bool               `json:"granted"`
	RetryAllowed bool               `json:"retry_allowed"`
	AttemptsLeft int                `json:"attempts_left"`
	Exhausted    bool               `json:"exhausted"`
	Expired      bool               `json:"expired"`
	UserMessage  string             `json:"user_message"`
	Redemption   CardRedemptionView `json:"redemption"`
}

func randomDeviceID() string {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	return "wybo-dev-" + hex.EncodeToString(buf)
}

func needsNativeCaptcha(status, stage, captchaKind string) bool {
	s := strings.ToLower(strings.TrimSpace(status))
	st := strings.ToLower(strings.TrimSpace(stage))
	ck := strings.ToLower(strings.TrimSpace(captchaKind))
	return (s == "pending" || s == "requires_action") && (st == "native_captcha" || ck == "stripe_3ds")
}

func buildCardRedemptionView(card model.Card, product *model.Product, rec *model.CardRedemption, includeAdmin bool) CardRedemptionView {
	productName := ""
	productHint := ""
	directRedeem := false
	if product != nil {
		productName = product.Name
		productHint = product.RedeemProductHint
		directRedeem = product.DirectRedeem
	}
	v := CardRedemptionView{
		CardID:       card.ID,
		ProductID:    card.ProductID,
		ProductName:  productName,
		DirectRedeem: directRedeem,
		Status:       "unredeemed",
		CDKStatus:    "unused",
		CanResubmit:  true,
		AttemptNo:    1,
		Events:       []cdkOrderEvent{},
	}
	if rec != nil {
		v.ProductType = rec.ProductType
		v.PlanKey = rec.PlanKey
		v.PlanFlow = rec.PlanFlow
		v.Status = firstNonEmpty(rec.Status, "unredeemed")
		v.Stage = rec.Stage
		v.CDKStatus = rec.CDKStatus
		v.CanResubmit = rec.CanResubmit
		v.AccountEmailMasked = rec.AccountEmailMasked
		v.CardLastFour = rec.CardLastFour
		v.RenewalStatus = rec.RenewalStatus
		v.LastMessage = rec.LastMessage
		v.LastErrorCode = rec.LastErrorCode
		v.CaptchaKind = rec.CaptchaKind
		v.CaptchaState = rec.CaptchaState
		v.CaptchaExpiresAt = rec.CaptchaExpiresAt
		v.TokenExpiresAt = rec.TokenExpiresAt
		v.AttemptNo = rec.AttemptNo
		v.CompletedAt = rec.CompletedAt
		v.LastSyncedAt = rec.LastSyncedAt
		if includeAdmin {
			v.RemoteOrderID = rec.RemoteOrderID
		}
		if rec.EventsJSON != "" {
			var evs []cdkOrderEvent
			if json.Unmarshal([]byte(rec.EventsJSON), &evs) == nil && evs != nil {
				if !includeAdmin {
					for i := range evs {
						if isInternalMerchantFundingMessage(string(evs[i].Message)) {
							evs[i].Message = flexString(customerChannelBusyMessage)
						}
					}
				}
				v.Events = evs
			}
		}
		if !includeAdmin && isInternalMerchantFundingMessage(v.LastMessage) {
			v.LastMessage = customerChannelBusyMessage
		}
	}
	if v.ProductType == "" {
		v.ProductType = inferProductType(productHint, "", v.PlanKey, productName)
	}
	v.SupportsPreflight, v.RequiresPreflightToken = productPreflightMode(v.ProductType)
	v.InProgress = isRedemptionInProgress(v.Status, v.Stage)
	v.Succeeded = isRedemptionSucceeded(v.Status) || strings.EqualFold(v.CDKStatus, "used") || strings.EqualFold(v.CDKStatus, "consumed")
	if v.Succeeded {
		v.InProgress = false
		v.CanResubmit = false
	} else if isRedemptionFailed(v.Status) && !isCDKLockedForRetry(v.CDKStatus) {
		v.CanResubmit = true
	}
	v.NeedsCaptcha = needsNativeCaptcha(v.Status, v.Stage, v.CaptchaKind)
	return v
}

// OrderCardRedemptions returns per-card redemption state views for an order.
func (s *Service) OrderCardRedemptions(orderID uint, includeAdmin bool) ([]CardRedemptionView, error) {
	cards, err := s.OrderCards(orderID)
	if err != nil {
		return nil, err
	}
	if len(cards) == 0 {
		return []CardRedemptionView{}, nil
	}
	productIDs := make([]uint, 0, len(cards))
	cardIDs := make([]uint, 0, len(cards))
	seenProd := map[uint]bool{}
	for _, c := range cards {
		cardIDs = append(cardIDs, c.ID)
		if !seenProd[c.ProductID] {
			seenProd[c.ProductID] = true
			productIDs = append(productIDs, c.ProductID)
		}
	}
	var products []model.Product
	if err := s.db.Unscoped().Where("id IN ?", productIDs).Find(&products).Error; err != nil {
		return nil, err
	}
	prodByID := map[uint]*model.Product{}
	for i := range products {
		prodByID[products[i].ID] = &products[i]
	}
	var recs []model.CardRedemption
	if s.db.Migrator().HasTable(&model.CardRedemption{}) {
		if err := s.db.Where("card_id IN ?", cardIDs).Find(&recs).Error; err != nil {
			return nil, err
		}
	}
	recByCard := map[uint]*model.CardRedemption{}
	for i := range recs {
		recByCard[recs[i].CardID] = &recs[i]
	}
	out := make([]CardRedemptionView, 0, len(cards))
	for _, c := range cards {
		p := prodByID[c.ProductID]
		rec := recByCard[c.ID]
		if (p != nil && p.DirectRedeem) || rec != nil {
			out = append(out, buildCardRedemptionView(c, p, rec, includeAdmin))
		}
	}
	return out, nil
}

func (s *Service) loadCustomerRedeemTarget(orderNo, contact string, cardID uint) (*model.Order, *model.Card, *model.Product, error) {
	orderNo = strings.TrimSpace(orderNo)
	contact = strings.TrimSpace(contact)
	if orderNo == "" || contact == "" || cardID == 0 {
		return nil, nil, nil, ErrOrderNotFound
	}
	order, err := s.GetOrder(orderNo)
	if err != nil || order.Contact != contact {
		return nil, nil, nil, ErrOrderNotFound
	}
	if order.Status != model.OrderCompleted || order.RefundedCents > 0 {
		return nil, nil, nil, errors.New("当前订单状态不支持站内兑换")
	}
	var card model.Card
	if err := s.db.Where("id = ? AND order_id = ? AND status = ?", cardID, order.ID, model.CardSold).First(&card).Error; err != nil {
		return nil, nil, nil, errors.New("未找到该订单下的有效卡密")
	}
	var product model.Product
	if err := s.db.Unscoped().First(&product, card.ProductID).Error; err != nil {
		return nil, nil, nil, ErrProductNotFound
	}
	if !product.DirectRedeem {
		return nil, nil, nil, errors.New("该商品未开启站内直接兑换")
	}
	return order, &card, &product, nil
}

func (s *Service) ensureCardRedemption(orderID, cardID uint, product *model.Product) (*model.CardRedemption, error) {
	var rec model.CardRedemption
	err := s.db.Where("card_id = ?", cardID).First(&rec).Error
	if err == nil {
		if rec.DeviceID == "" {
			rec.DeviceID = randomDeviceID()
			_ = s.db.Model(&rec).Update("device_id", rec.DeviceID).Error
		}
		return &rec, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	rec = model.CardRedemption{
		OrderID:     orderID,
		CardID:      cardID,
		DeviceID:    randomDeviceID(),
		AttemptNo:   1,
		ProductType: inferProductType(product.RedeemProductHint, "", "", product.Name),
		Status:      "unredeemed",
		CDKStatus:   "unused",
		CanResubmit: true,
	}
	if err := s.db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "card_id"}}, DoNothing: true}).Create(&rec).Error; err != nil {
		return nil, err
	}
	if err := s.db.Where("card_id = ?", cardID).First(&rec).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

func (s *Service) readUpstreamCookie(rec *model.CardRedemption) string {
	if rec == nil || strings.TrimSpace(rec.UpstreamCookie) == "" {
		return ""
	}
	v, err := s.unseal(rec.UpstreamCookie)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(v)
}

func (s *Service) sealUpstreamCookie(cookie string) string {
	cookie = strings.TrimSpace(cookie)
	if cookie == "" {
		return ""
	}
	sealed, err := s.seal(cookie)
	if err != nil {
		return ""
	}
	return sealed
}

func (s *Service) RedeemStartPreview(ctx context.Context, orderNo, contact string, cardID uint) (*RedeemPreviewResult, error) {
	order, card, product, err := s.loadCustomerRedeemTarget(orderNo, contact, cardID)
	if err != nil {
		return nil, err
	}
	rec, err := s.ensureCardRedemption(order.ID, card.ID, product)
	if err != nil {
		return nil, err
	}
	client, err := s.newCDKClient()
	if err != nil {
		return nil, err
	}

	// If this card already has an active or completed redemption, sync and return it instead of resetting.
	if isRedemptionSucceeded(rec.Status) || isRedemptionInProgress(rec.Status, rec.Stage) {
		view, syncErr := s.syncCardRedemption(ctx, client, card, product, rec, false)
		if syncErr == nil {
			return &RedeemPreviewResult{Redemption: view, AlreadyActive: true}, nil
		}
		return &RedeemPreviewResult{
			Redemption:    buildCardRedemptionView(*card, product, rec, false),
			AlreadyActive: true,
		}, nil
	}

	prev, err := client.Preview(ctx, rec.DeviceID, s.readUpstreamCookie(rec), strings.TrimSpace(card.Code))
	if err != nil {
		var apiErr *CDKAPIError
		if errors.As(err, &apiErr) {
			code := strings.ToUpper(apiErr.ErrorCode)
			if code == "CDK_ALREADY_USED" || code == "CDK_CONSUMED" || code == "ALREADY_USED" ||
				code == "CDK_IN_USE" || code == "CDK_PROCESSING" || code == "CDK_RESERVED" ||
				code == "ORDER_IN_PROGRESS" || code == "CDK_UNAVAILABLE" {
				if view, syncErr := s.syncCardRedemption(ctx, client, card, product, rec, false); syncErr == nil {
					if view.Succeeded || view.InProgress {
						return &RedeemPreviewResult{Redemption: view, AlreadyActive: true}, nil
					}
				}
			}
			_ = s.db.Model(rec).Updates(map[string]interface{}{
				"last_error_code": apiErr.ErrorCode,
				"last_message":    apiErr.SafeMessage,
			}).Error
		}
		return nil, err
	}

	if prev.RedemptionToken == "" && prev.OrderID == 0 && !isRedemptionInProgress(string(prev.Status), "") && !isRedemptionSucceeded(string(prev.Status)) {
		return nil, errors.New("代充服务未返回有效兑换令牌，请稍后重试或联系店主核对代充配置")
	}

	now := time.Now()
	expiresAt := parseFlexibleTime(prev.ExpiresAtRaw)
	if expiresAt == nil {
		ttl := time.Duration(int64(prev.ExpiresIn)) * time.Second
		if ttl <= 0 {
			ttl = 15 * time.Minute
		}
		t := now.Add(ttl)
		expiresAt = &t
	}
	planKey := firstNonEmpty(string(prev.PlanKey), string(prev.Plan))
	productType := inferProductType(product.RedeemProductHint, firstNonEmpty(string(prev.ProductType), string(prev.Product)), planKey, firstNonEmpty(string(prev.PlanFlow), product.Name))

	updates := map[string]interface{}{
		"redemption_token": string(prev.RedemptionToken),
		"token_expires_at": expiresAt,
		"product_type":     productType,
		"plan_key":         planKey,
		"plan_flow":        string(prev.PlanFlow),
		"last_error_code":  "",
		"last_message":     "卡密验证通过，请填写目标账号凭据",
		"last_synced_at":   now,
	}
	if sealed := s.sealUpstreamCookie(prev.SessionCookie); sealed != "" {
		updates["upstream_cookie"] = sealed
	}
	prevActive := prev.Status != "" && (isRedemptionInProgress(string(prev.Status), "") || isRedemptionSucceeded(string(prev.Status)))
	if prevActive {
		updates["status"] = strings.ToLower(strings.TrimSpace(string(prev.Status)))
		if prev.CDKStatus != "" {
			updates["cdk_status"] = strings.ToLower(strings.TrimSpace(string(prev.CDKStatus)))
		}
		if prev.OrderID > 0 {
			updates["remote_order_id"] = int64(prev.OrderID)
		}
	} else {
		// Upstream preview authoritatively verified the CDK is redeemable; if the previous attempt
		// failed, reset local failed state and advance attempt_no so the customer can cleanly retry.
		if isRedemptionFailed(rec.Status) {
			nextAttempt := rec.AttemptNo + 1
			if nextAttempt < 2 {
				nextAttempt = 2
			}
			updates["attempt_no"] = nextAttempt
			updates["client_request_id"] = ""
			updates["status"] = "unredeemed"
			updates["stage"] = ""
			updates["can_resubmit"] = true
			updates["cdk_status"] = "unused"
			updates["events_json"] = ""
			updates["remote_order_id"] = int64(0)
			updates["captcha_kind"] = ""
			updates["captcha_state"] = ""
			updates["captcha_expires_at"] = nil
		}
		if prev.CDKStatus != "" && !strings.EqualFold(string(prev.CDKStatus), "unknown") {
			updates["cdk_status"] = strings.ToLower(strings.TrimSpace(string(prev.CDKStatus)))
		}
		if prev.OrderID > 0 && !isRedemptionFailed(rec.Status) {
			updates["remote_order_id"] = int64(prev.OrderID)
		}
	}
	if err := s.db.Model(rec).Updates(updates).Error; err != nil {
		return nil, err
	}
	_ = s.db.First(rec, rec.ID).Error

	return &RedeemPreviewResult{
		Redemption:      buildCardRedemptionView(*card, product, rec, false),
		FundingCapMinor: int64(prev.FundingCapMinor),
		AlreadyActive:   isRedemptionInProgress(rec.Status, rec.Stage) || isRedemptionSucceeded(rec.Status),
	}, nil
}

func formatCurrencyAmount(minor int64, currency string, exponent int) string {
	if minor <= 0 {
		return ""
	}
	cur := strings.ToUpper(strings.TrimSpace(currency))
	if exponent < 0 {
		switch cur {
		case "JPY", "KRW", "CLP":
			exponent = 0
		default:
			exponent = 2
		}
	}
	div := 1.0
	for i := 0; i < exponent; i++ {
		div *= 10
	}
	val := float64(minor) / div
	numStr := fmt.Sprintf("%.*f", exponent, val)
	if cur == "" {
		return numStr
	}
	return cur + " " + numStr
}

func formatPaymentMethod(pm *cdkPaymentMethodInfo, fallbackLabel string) string {
	if pm != nil {
		if label := strings.TrimSpace(string(pm.Label)); label != "" {
			return label
		}
		brand := strings.ToUpper(strings.TrimSpace(firstNonEmpty(string(pm.Brand), string(pm.CardType))))
		last4 := strings.TrimSpace(firstNonEmpty(string(pm.Last4), string(pm.LastFour)))
		var parts []string
		if brand != "" && last4 != "" {
			parts = append(parts, fmt.Sprintf("%s **** %s", brand, last4))
		} else if last4 != "" {
			parts = append(parts, fmt.Sprintf("**** %s", last4))
		} else if brand != "" {
			parts = append(parts, brand)
		}
		if pm.ExpMonth > 0 && pm.ExpYear > 0 {
			parts = append(parts, fmt.Sprintf("卡片到期 %02d/%d", int(pm.ExpMonth), int(pm.ExpYear)))
		}
		if len(parts) > 0 {
			return strings.Join(parts, " · ")
		}
	}
	return strings.TrimSpace(fallbackLabel)
}

func isTrustedInvoiceURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	if !validHTTPURL(raw) {
		return false
	}
	lower := strings.ToLower(raw)
	for _, host := range []string{
		"https://invoice.stripe.com/",
		"https://pay.stripe.com/",
		"https://billing.stripe.com/",
		"https://chatgpt.com/",
		"https://openai.com/",
	} {
		if strings.HasPrefix(lower, host) {
			return true
		}
	}
	return false
}

func firstParsedTime(raws ...json.RawMessage) *time.Time {
	for _, raw := range raws {
		if t := parseFlexibleTime(raw); t != nil {
			return t
		}
	}
	return nil
}

func mergeSubscriptionSummary(out *RedeemPreflightResult, sub *cdkSubscriptionSummary) {
	if sub == nil {
		return
	}
	if out.AccountEmailMasked == "" && sub.MaskedAccount != "" {
		out.AccountEmailMasked = strings.TrimSpace(string(sub.MaskedAccount))
	}
	if out.CurrentPlan == "" {
		out.CurrentPlan = firstNonEmpty(string(sub.PlanType), string(sub.Plan), string(sub.SubscriptionPlan))
	}
	if out.HasActiveSubscription == nil && sub.HasActiveSubscription != nil {
		out.HasActiveSubscription = flexBoolPtr(sub.HasActiveSubscription)
	}
	if sub.IsDelinquent != nil && bool(*sub.IsDelinquent) {
		out.IsDelinquent = true
	}
	if out.SubscriptionStatus == "" {
		if sub.Status != "" {
			out.SubscriptionStatus = string(sub.Status)
		} else if sub.HasActiveSubscription != nil {
			if bool(*sub.HasActiveSubscription) {
				if out.IsDelinquent {
					out.SubscriptionStatus = "past_due"
				} else {
					out.SubscriptionStatus = "active"
				}
			} else {
				out.SubscriptionStatus = "inactive"
			}
		}
	}
	if out.PlanExpiresAt == nil {
		out.PlanExpiresAt = firstParsedTime(
			sub.ExpiresAtRaw,
			sub.ActiveUntilRaw,
			sub.PeriodEndRaw,
			sub.CurrentPeriodEndRaw,
			sub.RenewsAtRaw,
			sub.CancelsAtRaw,
		)
	}
	if out.WillRenew == nil {
		if sub.WillRenew != nil {
			out.WillRenew = flexBoolPtr(sub.WillRenew)
		} else if sub.AutoRenew != nil {
			out.WillRenew = flexBoolPtr(sub.AutoRenew)
		} else if sub.CancelAtPeriodEnd != nil {
			v := !bool(*sub.CancelAtPeriodEnd)
			out.WillRenew = &v
		}
	}
	if out.SubscriptionSource == "" {
		out.SubscriptionSource = firstNonEmpty(
			string(sub.PurchaseOriginPlatform),
			string(sub.OriginPlatform),
			string(sub.SubscriptionSource),
			string(sub.Source),
		)
	}
	if out.BillingPeriod == "" {
		out.BillingPeriod = strings.TrimSpace(string(sub.BillingPeriod))
	}
	if out.BillingCurrency == "" {
		out.BillingCurrency = strings.ToUpper(strings.TrimSpace(string(sub.BillingCurrency)))
	}
	if out.LastPaymentAt == nil {
		out.LastPaymentAt = parseFlexibleTime(sub.LastPaymentAtRaw)
	}
	if out.LastPaymentAmount == "" && sub.LastPaymentAmountMinor > 0 {
		out.LastPaymentAmount = formatCurrencyAmount(int64(sub.LastPaymentAmountMinor), firstNonEmpty(string(sub.LastPaymentCurrency), string(sub.BillingCurrency)), -1)
	}
}

func mergeBillingCheck(out *RedeemPreflightResult, bc *cdkBillingCheckResp) {
	if bc == nil {
		return
	}
	mergeSubscriptionSummary(out, bc.Summary)
	if out.InvoiceURL == "" && isTrustedInvoiceURL(string(bc.InvoiceURL)) {
		out.InvoiceURL = strings.TrimSpace(string(bc.InvoiceURL))
	}
	if len(bc.Invoices) > 0 {
		var latest *cdkBillingInvoice
		for i := range bc.Invoices {
			inv := &bc.Invoices[i]
			if bool(inv.Paid) || strings.EqualFold(string(inv.Status), "paid") {
				latest = inv
				break
			}
		}
		if latest == nil {
			latest = &bc.Invoices[0]
		}
		if out.LastPaymentAt == nil {
			out.LastPaymentAt = firstParsedTime(latest.PaidAtRaw, latest.CreatedAtRaw, latest.CreatedRaw)
		}
		if out.LastPaymentAmount == "" {
			amt := parseFlexibleInt64(latest.AmountPaidRaw)
			if amt <= 0 {
				amt = parseFlexibleInt64(latest.AmountMinorRaw)
			}
			if amt <= 0 {
				amt = parseFlexibleInt64(latest.TotalRaw)
			}
			exp := -1
			if len(latest.MinorUnitExpRaw) > 0 && string(latest.MinorUnitExpRaw) != "null" {
				exp = int(parseFlexibleInt64(latest.MinorUnitExpRaw))
			}
			if amt > 0 {
				out.LastPaymentAmount = formatCurrencyAmount(amt, string(latest.Currency), exp)
			}
		}
		if out.InvoiceURL == "" {
			if isTrustedInvoiceURL(string(latest.HostedInvoiceURL)) {
				out.InvoiceURL = strings.TrimSpace(string(latest.HostedInvoiceURL))
			} else if isTrustedInvoiceURL(string(latest.InvoicePDF)) {
				out.InvoiceURL = strings.TrimSpace(string(latest.InvoicePDF))
			}
		}
	}
}

func sanitizeOptionalText(raw string) string {
	return sanitizeOptionalUpstreamText(raw)
}

func formatPreflightResult(productType string, pf *cdkPreflightResp) *RedeemPreflightResult {
	supports, reqToken := productPreflightMode(productType)
	token := firstNonEmpty(string(pf.PreflightToken), string(pf.PreflightTokenCamel))
	rawEmail := firstNonEmpty(string(pf.AccountEmail), string(pf.AccountEmailCamel), string(pf.Email), string(pf.Account))
	maskedEmail := firstNonEmpty(maskEmail(rawEmail), strings.TrimSpace(string(pf.MaskedAccount)))
	currentPlan := firstNonEmpty(string(pf.CurrentPlan), string(pf.CurrentPlanCamel), string(pf.PlanType), string(pf.PlanTypeCamel))
	subStatus := firstNonEmpty(string(pf.SubscriptionStatus), string(pf.SubscriptionStatusCamel))
	blockingReason := sanitizeOptionalText(firstNonEmpty(string(pf.BlockingReason), string(pf.BlockingReasonCamel)))
	quoteError := sanitizeOptionalText(firstNonEmpty(string(pf.QuoteError), string(pf.QuoteErrorCamel)))

	if pf.Eligibility != nil {
		if currentPlan == "" && pf.Eligibility.CurrentPlan != "" {
			currentPlan = string(pf.Eligibility.CurrentPlan)
		}
		if subStatus == "" && pf.Eligibility.CurrentState != "" {
			subStatus = string(pf.Eligibility.CurrentState)
		}
		if pf.Eligibility.Allowed != nil && !bool(*pf.Eligibility.Allowed) && blockingReason == "" && pf.Eligibility.BlockingCode != "" {
			blockingReason = sanitizeUpstreamMessage(string(pf.Eligibility.BlockingCode), "", 400)
		}
	}

	eligible := true
	if pf.Eligible != nil {
		eligible = bool(*pf.Eligible)
	} else if pf.Available != nil {
		eligible = bool(*pf.Available)
	} else if pf.CanRedeem != nil {
		eligible = bool(*pf.CanRedeem)
	} else if pf.CanRedeemCamel != nil {
		eligible = bool(*pf.CanRedeemCamel)
	}
	if pf.Eligibility != nil && pf.Eligibility.Allowed != nil && !bool(*pf.Eligibility.Allowed) {
		eligible = false
	}
	if bool(pf.SubscriptionRecoveryRequired) || blockingReason != "" || quoteError != "" {
		eligible = false
	}

	exp := firstParsedTime(pf.PreflightExpiresAtRaw, pf.PreflightExpiresCamel, pf.ExpiresAtRaw)
	warnings := parseCDKWarnings(pf.TopWarningsRaw, pf.WarningsRaw)
	msg := sanitizeOptionalText(firstNonEmpty(string(pf.Message), string(pf.Summary)))
	recoveryMsg := sanitizeOptionalText(string(pf.RecoveryMessage))

	out := &RedeemPreflightResult{
		PreflightToken:               token,
		PreflightExpiresAt:           exp,
		SupportsPreflight:            supports,
		RequiresPreflightToken:       reqToken && token != "",
		Eligible:                     eligible,
		AccountEmail:                 rawEmail,
		AccountEmailMasked:           maskedEmail,
		CurrentPlan:                  currentPlan,
		SubscriptionStatus:           subStatus,
		PaymentCountry:               strings.ToUpper(strings.TrimSpace(string(pf.PaymentCountry))),
		PaymentCurrency:              strings.ToUpper(strings.TrimSpace(string(pf.PaymentCurrency))),
		BlockingReason:               blockingReason,
		QuoteError:                   quoteError,
		SubscriptionRecoveryRequired: bool(pf.SubscriptionRecoveryRequired),
		RecoveryMessage:              recoveryMsg,
		Warnings:                     warnings,
		Message:                      msg,
	}

	// Merge flat subscription fields on preflight response first.
	if pf.HasActiveSubscription != nil {
		out.HasActiveSubscription = flexBoolPtr(pf.HasActiveSubscription)
	}
	if pf.IsDelinquent != nil && bool(*pf.IsDelinquent) {
		out.IsDelinquent = true
	}
	if pf.WillRenew != nil {
		out.WillRenew = flexBoolPtr(pf.WillRenew)
	} else if pf.AutoRenew != nil {
		out.WillRenew = flexBoolPtr(pf.AutoRenew)
	} else if pf.CancelAtPeriodEnd != nil {
		v := !bool(*pf.CancelAtPeriodEnd)
		out.WillRenew = &v
	}
	out.PlanExpiresAt = firstParsedTime(
		pf.PlanExpiresAtRaw,
		pf.ActiveUntilRaw,
		pf.PeriodEndRaw,
		pf.CurrentPeriodEndRaw,
		pf.RenewsAtRaw,
		pf.CancelsAtRaw,
	)
	out.SubscriptionSource = firstNonEmpty(string(pf.PurchaseOriginPlatform), string(pf.SubscriptionSource))
	out.LastPaymentAt = parseFlexibleTime(pf.LastPaymentAtRaw)
	if pf.LastPaymentAmountMinor > 0 {
		out.LastPaymentAmount = formatCurrencyAmount(int64(pf.LastPaymentAmountMinor), firstNonEmpty(string(pf.LastPaymentCurrency), string(pf.PaymentCurrency)), -1)
	}

	// Merge nested subscription / subscription_info objects if provided by upstream.
	mergeSubscriptionSummary(out, pf.Subscription)
	mergeSubscriptionSummary(out, pf.SubscriptionInfo)

	// Payment method formatting (VISA **** 6183 · 卡片到期 11/2031).
	out.PaymentMethod = formatPaymentMethod(pf.PaymentMethod, string(pf.PaymentMethodText))

	// Promotions (GPT Plus half-price / Grok first-month discount).
	if len(pf.Promotions) > 0 {
		out.Promotions = make(map[string]RedeemPromotionView, len(pf.Promotions))
		for k, p := range pf.Promotions {
			note := sanitizeOptionalText(firstNonEmpty(string(p.Message), string(p.Reason)))
			out.Promotions[k] = RedeemPromotionView{
				Kind:            string(p.Kind),
				Eligible:        flexBoolPtr(p.Eligible),
				DiscountPercent: int(p.DiscountPercent),
				AmountMinor:     int64(p.AmountMinor),
				ListAmountMinor: int64(p.ListAmountMinor),
				Currency:        strings.ToUpper(strings.TrimSpace(string(p.Currency))),
				AmountEstimated: bool(p.AmountEstimated),
				Note:            note,
			}
		}
		if ph, ok := pf.Promotions["plus_half"]; ok {
			out.PlusHalfEligible = flexBoolPtr(ph.Eligible)
			if ph.Eligible != nil {
				if bool(*ph.Eligible) {
					if ph.DiscountPercent > 0 {
						out.PlusHalfNote = fmt.Sprintf("具备半价资格（立享 %d%% 折扣）", int(ph.DiscountPercent))
					} else {
						out.PlusHalfNote = "具备 Plus 半价资格"
					}
				} else {
					out.PlusHalfNote = firstNonEmpty(sanitizeOptionalText(firstNonEmpty(string(ph.Message), string(ph.Reason))), "该账号无半价资格")
				}
			} else {
				out.PlusHalfNote = "上游未给出半价结论"
			}
		} else if pa, ok := pf.Promotions["plus_auto"]; ok {
			out.PlusHalfEligible = flexBoolPtr(pa.Eligible)
			if pa.Eligible != nil && bool(*pa.Eligible) {
				out.PlusHalfNote = "可享 Plus 半价促销"
			} else if pa.Eligible != nil {
				out.PlusHalfNote = "无半价资格（将按标准 Plus 开通）"
			}
		}
	}

	// Live quotes map.
	if len(pf.Quotes) > 0 {
		out.Quotes = make(map[string]RedeemQuoteView, len(pf.Quotes))
		for k, q := range pf.Quotes {
			amtMinor := int64(q.AmountMinor)
			if amtMinor == 0 {
				amtMinor = int64(q.AmountMinorSnake)
			}
			amtMajor := float64(q.AmountMajor)
			if amtMajor == 0 {
				amtMajor = float64(q.AmountMajorSnake)
			}
			listMinor := int64(q.ListAmountMinor)
			if listMinor == 0 {
				listMinor = int64(q.ListAmountMinorSnake)
			}
			expUnit := 2
			if q.MinorUnitExponent != nil {
				expUnit = int(*q.MinorUnitExponent)
			} else if q.MinorUnitExpSnake != nil {
				expUnit = int(*q.MinorUnitExpSnake)
			}
			out.Quotes[k] = RedeemQuoteView{
				Plan:              firstNonEmpty(string(q.Plan), k),
				Country:           strings.ToUpper(strings.TrimSpace(string(q.Country))),
				Currency:          strings.ToUpper(strings.TrimSpace(string(q.Currency))),
				AmountMinor:       amtMinor,
				AmountMajor:       amtMajor,
				ListAmountMinor:   listMinor,
				Discounted:        bool(q.Discounted) || (listMinor > 0 && amtMinor > 0 && listMinor > amtMinor),
				MinorUnitExponent: expUnit,
			}
		}
	}

	// Derive sensible subscription status if only currentPlan was returned.
	if out.SubscriptionStatus == "" && out.CurrentPlan != "" {
		lp := strings.ToLower(strings.TrimSpace(out.CurrentPlan))
		if lp == "free" || lp == "none" || lp == "inactive" {
			out.SubscriptionStatus = "inactive"
		} else {
			out.SubscriptionStatus = "active"
		}
	}
	return out
}

func (s *Service) RedeemPreflight(ctx context.Context, orderNo, contact string, cardID uint, session string) (*RedeemPreflightResult, error) {
	session = strings.TrimSpace(session)
	if session == "" || len(session) > 262144 {
		return nil, errors.New("请填写有效的账号凭据（大小不超过 256KB）")
	}
	order, _, product, err := s.loadCustomerRedeemTarget(orderNo, contact, cardID)
	if err != nil {
		return nil, err
	}
	rec, err := s.ensureCardRedemption(order.ID, cardID, product)
	if err != nil {
		return nil, err
	}
	if rec.RedemptionToken == "" || (rec.TokenExpiresAt != nil && time.Now().After(*rec.TokenExpiresAt)) {
		return nil, errors.New("兑换会话已过期，请先重新验码")
	}
	supports, _ := productPreflightMode(rec.ProductType)
	if !supports {
		return &RedeemPreflightResult{
			PreflightSkipped:       true,
			SupportsPreflight:      false,
			RequiresPreflightToken: false,
			Eligible:               true,
			Warnings:               []string{},
			Message:                "该商品无需安全预检，请直接确认提交充值",
		}, nil
	}
	client, err := s.newCDKClient()
	if err != nil {
		return nil, err
	}
	pf, err := client.Preflight(ctx, rec.DeviceID, s.readUpstreamCookie(rec), rec.RedemptionToken, session, rec.ProductType == "gpt")
	if err != nil {
		var apiErr *CDKAPIError
		if errors.As(err, &apiErr) {
			if strings.EqualFold(apiErr.ErrorCode, "PREFLIGHT_UNSUPPORTED") || strings.EqualFold(apiErr.ErrorCode, "PREFLIGHT_NOT_ALLOWED") {
				return &RedeemPreflightResult{
					PreflightSkipped:       true,
					SupportsPreflight:      false,
					RequiresPreflightToken: false,
					Eligible:               true,
					Warnings:               []string{},
					Message:                "当前商品无需预检，可直接确认提交充值",
				}, nil
			}
			if strings.EqualFold(apiErr.ErrorCode, "PREFLIGHT_ACCOUNT_BLOCKED") {
				var summary cdkSubscriptionSummary
				if len(apiErr.AccountSummary) > 0 {
					_ = json.Unmarshal(apiErr.AccountSummary, &summary)
				}
				reason := apiErr.SafeMessage
				if apiErr.BlockingCode != "" {
					reason = sanitizeUpstreamMessage(apiErr.BlockingCode, apiErr.SafeMessage, 400)
				}
				out := &RedeemPreflightResult{
					SupportsPreflight: true,
					Eligible:          false,
					BlockingReason:    reason,
					Warnings:          []string{},
					Message:           reason,
				}
				mergeSubscriptionSummary(out, &summary)
				if rec.ProductType == "gpt" && (out.PlanExpiresAt == nil || out.WillRenew == nil || out.SubscriptionSource == "" || out.LastPaymentAt == nil) {
					bctx, cancel := context.WithTimeout(ctx, 8*time.Second)
					bc, berr := client.BillingCheck(bctx, session)
					cancel()
					if berr == nil && bc != nil {
						mergeBillingCheck(out, bc)
					}
				}
				if out.AccountEmailMasked != "" {
					_ = s.db.Model(rec).Update("account_email_masked", out.AccountEmailMasked).Error
				}
				return out, nil
			}
		}
		return nil, err
	}
	if sealed := s.sealUpstreamCookie(pf.SessionCookie); sealed != "" && sealed != rec.UpstreamCookie {
		_ = s.db.Model(rec).Update("upstream_cookie", sealed).Error
	}
	out := formatPreflightResult(rec.ProductType, pf)

	// Best-effort enrichment for GPT accounts using documented billing/subscription inspection endpoint
	// so customer sees full expiry, auto-renew, subscription source, and latest payment details.
	if rec.ProductType == "gpt" && (out.PlanExpiresAt == nil || out.WillRenew == nil || out.SubscriptionSource == "" || out.LastPaymentAt == nil) {
		bctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		bc, berr := client.BillingCheck(bctx, session)
		cancel()
		if berr == nil && bc != nil {
			mergeBillingCheck(out, bc)
		}
	}

	if out.AccountEmailMasked != "" {
		_ = s.db.Model(rec).Update("account_email_masked", out.AccountEmailMasked).Error
	}
	return out, nil
}

func (s *Service) RedeemRecoverSubscription(ctx context.Context, orderNo, contact string, cardID uint, preflightToken string) (*RedeemRecoverResult, error) {
	preflightToken = strings.TrimSpace(preflightToken)
	if preflightToken == "" || len(preflightToken) > 1024 {
		return nil, errors.New("缺少有效的预检凭证，请重新执行安全检查")
	}
	order, _, product, err := s.loadCustomerRedeemTarget(orderNo, contact, cardID)
	if err != nil {
		return nil, err
	}
	rec, err := s.ensureCardRedemption(order.ID, cardID, product)
	if err != nil {
		return nil, err
	}
	if rec.RedemptionToken == "" || (rec.TokenExpiresAt != nil && time.Now().After(*rec.TokenExpiresAt)) {
		return nil, errors.New("兑换会话已过期，请重新验码后再试")
	}
	client, err := s.newCDKClient()
	if err != nil {
		return nil, err
	}
	resp, err := client.RecoverSubscription(ctx, rec.DeviceID, s.readUpstreamCookie(rec), rec.RedemptionToken, preflightToken)
	if err != nil {
		return nil, err
	}
	if sealed := s.sealUpstreamCookie(resp.SessionCookie); sealed != "" && sealed != rec.UpstreamCookie {
		_ = s.db.Model(rec).Update("upstream_cookie", sealed).Error
	}
	out := &RedeemRecoverResult{
		Status:  string(resp.Status),
		Message: sanitizeOptionalText(string(resp.Message)),
	}
	if resp.Preflight != nil {
		out.Preflight = formatPreflightResult(rec.ProductType, resp.Preflight)
	}
	return out, nil
}

func (s *Service) RedeemSubmit(ctx context.Context, orderNo, contact string, cardID uint, preflightToken, session string) (*CardRedemptionView, error) {
	preflightToken = strings.TrimSpace(preflightToken)
	session = strings.TrimSpace(session)

	order, card, product, err := s.loadCustomerRedeemTarget(orderNo, contact, cardID)
	if err != nil {
		return nil, err
	}
	rec, err := s.ensureCardRedemption(order.ID, card.ID, product)
	if err != nil {
		return nil, err
	}
	client, err := s.newCDKClient()
	if err != nil {
		return nil, err
	}

	var (
		prevStatus      string
		deviceID        string
		upstreamCookie  string
		redemptionToken string
		clientReqID     string
		productType     string
		alreadyDone     bool
	)

	// Acquire row lock briefly to enforce single-flight and idempotent ClientRequestID persistence.
	err = s.db.Transaction(func(tx *gorm.DB) error {
		var cur model.CardRedemption
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&cur, rec.ID).Error; err != nil {
			return err
		}
		if isRedemptionSucceeded(cur.Status) || strings.EqualFold(cur.CDKStatus, "used") || strings.EqualFold(cur.CDKStatus, "consumed") {
			alreadyDone = true
			*rec = cur
			return nil
		}
		if isRedemptionInProgress(cur.Status, cur.Stage) {
			alreadyDone = true
			*rec = cur
			return nil
		}
		if cur.RedemptionToken == "" || (cur.TokenExpiresAt != nil && time.Now().After(*cur.TokenExpiresAt)) {
			return errors.New("兑换会话已过期，请先重新验码")
		}
		_, requiresToken := productPreflightMode(cur.ProductType)
		if requiresToken {
			if cur.ProductType == "x" && preflightToken == "" && session != "" {
				// Self-hosted cdk.popopu.cc accepts raw credential for X when preflight returns no token.
				if len(session) > 262144 {
					return errors.New("请填写有效的账号凭据后再提交充值（大小不超过 256KB）")
				}
			} else {
				if preflightToken == "" {
					return errors.New("请先完成安全检查，再提交充值")
				}
				session = "" // GPT / X with preflight_token must NEVER re-send raw credential on /redeem
			}
		} else {
			if session == "" || len(session) > 262144 {
				return errors.New("请填写有效的账号凭据后再提交充值（大小不超过 256KB）")
			}
			preflightToken = "" // Claude / Grok / Gemini / Hermes / Devin / opencode send credential directly
		}

		prevStatus = cur.Status
		attemptNo := cur.AttemptNo
		if attemptNo <= 0 {
			attemptNo = 1
		}
		reqID := cur.ClientRequestID
		if isRedemptionFailed(cur.Status) {
			if isCDKLockedForRetry(cur.CDKStatus) || (!cur.CanResubmit && strings.EqualFold(cur.CDKStatus, "reserved")) {
				return errors.New("当前卡密状态暂不支持直接重试，请先点击刷新状态或联系店主核实")
			}
			attemptNo++
			reqID = fmt.Sprintf("wybo-%s-c%d-a%d", order.OrderNo, card.ID, attemptNo)
		} else if reqID == "" {
			reqID = fmt.Sprintf("wybo-%s-c%d-a%d", order.OrderNo, card.ID, attemptNo)
		}

		if err := tx.Model(&cur).Updates(map[string]interface{}{
			"attempt_no":        attemptNo,
			"client_request_id": reqID,
			"status":            "submitted",
			"stage":             "submitting",
			"last_error_code":   "",
		}).Error; err != nil {
			return err
		}
		deviceID = cur.DeviceID
		upstreamCookie = s.readUpstreamCookie(&cur)
		redemptionToken = cur.RedemptionToken
		clientReqID = reqID
		productType = cur.ProductType
		*rec = cur
		return nil
	})
	if err != nil {
		return nil, err
	}
	if alreadyDone {
		view, syncErr := s.syncCardRedemption(ctx, client, card, product, rec, false)
		if syncErr == nil {
			return &view, nil
		}
		v := buildCardRedemptionView(*card, product, rec, false)
		return &v, nil
	}

	resp, err := client.Redeem(ctx, deviceID, upstreamCookie, redemptionToken, preflightToken, session, clientReqID)
	if err != nil {
		var apiErr *CDKAPIError
		if errors.As(err, &apiErr) && apiErr.MerchantFundingAlert {
			s.queueMerchantRedeemFundingAlert(order.ID, order.OrderNo, product.Name, apiErr.ErrorCode, card.ID, rec.AttemptNo)
		}
		if errors.As(err, &apiErr) && apiErr.HTTPStatus >= 400 && apiErr.HTTPStatus < 500 {
			restoreStatus := prevStatus
			if restoreStatus == "" || restoreStatus == "submitted" {
				restoreStatus = "unredeemed"
			}
			updates := map[string]interface{}{
				"status":          restoreStatus,
				"stage":           "",
				"last_error_code": apiErr.ErrorCode,
				"last_message":    apiErr.SafeMessage,
			}
			// Keep ClientRequestID on IDEMPOTENCY_CONFLICT so user can sync; clear on validation errors.
			if !strings.EqualFold(apiErr.ErrorCode, "IDEMPOTENCY_CONFLICT") {
				updates["client_request_id"] = ""
			}
			_ = s.db.Model(&model.CardRedemption{}).Where("id = ?", rec.ID).Updates(updates).Error
			return nil, err
		}
		// Indeterminate network/5xx error: keep ClientRequestID intact and mark syncing so user polls instead of duplicating.
		_ = s.db.Model(&model.CardRedemption{}).Where("id = ?", rec.ID).Updates(map[string]interface{}{
			"status":       "pending",
			"stage":        "syncing",
			"last_message": "充值请求已发出但未收到即时回执，正在自动同步状态，请勿重复提交",
		}).Error
		_ = s.db.First(rec, rec.ID).Error
		v := buildCardRedemptionView(*card, product, rec, false)
		return &v, nil
	}

	now := time.Now()
	status := strings.ToLower(strings.TrimSpace(string(resp.Status)))
	if status == "" {
		status = "awaiting_card"
	}
	stage := strings.TrimSpace(string(resp.Stage))
	if stage == "" {
		stage = "cdk_accepted"
	}
	updates := map[string]interface{}{
		"remote_order_id": int64(resp.OrderID),
		"product_type":    productType,
		"status":          status,
		"stage":           stage,
		"can_resubmit":    false,
		"last_error_code": "",
		"last_message":    firstNonEmpty(sanitizeOptionalText(string(resp.Message)), "已受理充值任务，正在排队处理"),
		"last_synced_at":  now,
	}
	if sealed := s.sealUpstreamCookie(resp.SessionCookie); sealed != "" {
		updates["upstream_cookie"] = sealed
	}
	if resp.CDKStatus != "" {
		updates["cdk_status"] = strings.ToLower(strings.TrimSpace(string(resp.CDKStatus)))
	} else {
		updates["cdk_status"] = "processing"
	}
	if isRedemptionSucceeded(status) {
		updates["completed_at"] = now
		updates["cdk_status"] = "used"
	}
	_ = s.db.Model(&model.CardRedemption{}).Where("id = ?", rec.ID).Updates(updates).Error
	_ = s.db.First(rec, rec.ID).Error
	v := buildCardRedemptionView(*card, product, rec, false)
	return &v, nil
}

func (s *Service) RedeemSyncStatus(ctx context.Context, orderNo, contact string, cardID uint) (*CardRedemptionView, error) {
	order, card, product, err := s.loadCustomerRedeemTarget(orderNo, contact, cardID)
	if err != nil {
		return nil, err
	}
	rec, err := s.ensureCardRedemption(order.ID, card.ID, product)
	if err != nil {
		return nil, err
	}
	client, err := s.newCDKClient()
	if err != nil {
		return nil, err
	}
	view, err := s.syncCardRedemption(ctx, client, card, product, rec, false)
	if err != nil {
		return nil, err
	}
	return &view, nil
}

// AdminSyncOrderRedemptions refreshes upstream redemption state for every direct-redeem card on an order.
func (s *Service) AdminSyncOrderRedemptions(ctx context.Context, orderNo string) ([]CardRedemptionView, error) {
	order, err := s.GetOrder(orderNo)
	if err != nil {
		return nil, err
	}
	cards, err := s.OrderCards(order.ID)
	if err != nil {
		return nil, err
	}
	client, err := s.newCDKClient()
	if err != nil {
		return nil, err
	}
	views := make([]CardRedemptionView, 0, len(cards))
	for i := range cards {
		var product model.Product
		if err := s.db.Unscoped().First(&product, cards[i].ProductID).Error; err != nil {
			continue
		}
		if !product.DirectRedeem {
			continue
		}
		rec, err := s.ensureCardRedemption(order.ID, cards[i].ID, &product)
		if err != nil {
			return nil, err
		}
		view, syncErr := s.syncCardRedemption(ctx, client, &cards[i], &product, rec, true)
		if syncErr != nil {
			view = buildCardRedemptionView(cards[i], &product, rec, true)
			view.LastMessage = syncErr.Error()
		}
		views = append(views, view)
	}
	return views, nil
}

func (s *Service) syncCardRedemption(ctx context.Context, client *cdkClient, card *model.Card, product *model.Product, rec *model.CardRedemption, includeAdmin bool) (CardRedemptionView, error) {
	var (
		res    *cdkResultResp
		lookup *cdkLookupResp
		err    error
	)

	cookie := s.readUpstreamCookie(rec)
	if rec.RedemptionToken != "" {
		res, err = client.Result(ctx, rec.DeviceID, cookie, rec.RedemptionToken)
	}
	if (res == nil || res.Order == nil) && client.mode == "self_hosted" {
		if r2, e2 := client.ResultByCode(ctx, rec.DeviceID, cookie, strings.TrimSpace(card.Code)); e2 == nil && r2 != nil {
			res = r2
			err = nil
		}
	}
	if (res == nil || res.Order == nil) && client.apiKey != "" && rec.RemoteOrderID > 0 {
		if r3, e3 := client.OpenAPIOrder(ctx, rec.RemoteOrderID); e3 == nil && r3 != nil {
			res = r3
			err = nil
		}
	}
	if client.mode == "self_hosted" {
		if l, le := client.LookupCDK(ctx, strings.TrimSpace(card.Code)); le == nil && l != nil {
			lookup = l
		} else if res == nil && err == nil {
			err = le
		}
	}

	if res == nil && lookup == nil {
		if err != nil {
			return buildCardRedemptionView(*card, product, rec, includeAdmin), err
		}
		return buildCardRedemptionView(*card, product, rec, includeAdmin), nil
	}

	now := time.Now()
	updates := map[string]interface{}{
		"last_synced_at": now,
	}
	if res != nil {
		if res.RedemptionToken != "" && rec.RedemptionToken == "" {
			updates["redemption_token"] = string(res.RedemptionToken)
		}
		latestEventMsg := ""
		if len(res.Events) > 0 {
			safeEvents := make([]cdkOrderEvent, 0, len(res.Events))
			for _, ev := range res.Events {
				cleanMsg := sanitizeOptionalText(firstNonEmpty(string(ev.PublicMessage), string(ev.Message), string(ev.Detail)))
				stageVal := firstNonEmpty(string(ev.Stage), string(ev.PublicCode))
				statusVal := strings.TrimSpace(string(ev.Status))
				if stageVal == "" && statusVal == "" && cleanMsg == "" {
					continue
				}
				if cleanMsg != "" {
					latestEventMsg = cleanMsg
				}
				safeEvents = append(safeEvents, cdkOrderEvent{
					Stage:     flexString(stageVal),
					Status:    flexString(statusVal),
					Message:   flexString(cleanMsg),
					CreatedAt: ev.CreatedAt,
				})
			}
			if raw, e := json.Marshal(safeEvents); e == nil {
				updates["events_json"] = string(raw)
			}
		}
		if o := res.Order; o != nil {
			orderStatus := strings.ToLower(strings.TrimSpace(string(o.Status)))
			if o.OrderID > 0 {
				updates["remote_order_id"] = int64(o.OrderID)
			}
			if orderStatus != "" {
				updates["status"] = orderStatus
			}
			if o.Stage != "" {
				updates["stage"] = strings.TrimSpace(string(o.Stage))
			}
			if o.CDKStatus != "" && !strings.EqualFold(string(o.CDKStatus), "unknown") {
				updates["cdk_status"] = strings.ToLower(strings.TrimSpace(string(o.CDKStatus)))
			}
			if o.CanResubmit != nil {
				updates["can_resubmit"] = bool(*o.CanResubmit)
			}
			if email := maskEmail(firstNonEmpty(string(o.AccountEmail), string(o.Email))); email != "" {
				updates["account_email_masked"] = email
			}
			if last4 := firstNonEmpty(string(o.CardLastFour), string(o.Last4)); last4 != "" {
				updates["card_last_four"] = last4
			}
			if renew := firstNonEmpty(string(o.RenewalStatus), string(o.AutoRenewStatus)); renew != "" {
				updates["renewal_status"] = renew
			}
			if o.ErrorCode != "" {
				updates["last_error_code"] = string(o.ErrorCode)
			}
			msg := firstNonEmpty(string(o.UserMessage), string(o.FailureMessage), string(o.ErrorMessage), string(o.Message))
			switch {
			case isRedemptionSucceeded(orderStatus):
				updates["last_error_code"] = ""
				updates["can_resubmit"] = false
				if _, hasCDK := updates["cdk_status"]; !hasCDK {
					updates["cdk_status"] = "used"
				}
				updates["last_message"] = firstNonEmpty(sanitizeOptionalText(msg), latestEventMsg, "会员充值已完成")
			case isRedemptionFailed(orderStatus):
				if isInternalMerchantFundingError(string(o.ErrorCode), msg) {
					log.Printf("[cdk] order %d failed due to merchant funding/channel constraint (code=%s)", int64(o.OrderID), string(o.ErrorCode))
					var orderNo string
					_ = s.db.Model(&model.Order{}).Select("order_no").Where("id = ?", rec.OrderID).Scan(&orderNo).Error
					s.queueMerchantRedeemFundingAlert(rec.OrderID, orderNo, product.Name, string(o.ErrorCode), card.ID, rec.AttemptNo)
				}
				if o.CanResubmit == nil && !isCDKLockedForRetry(string(o.CDKStatus)) {
					updates["can_resubmit"] = true
					if _, hasCDK := updates["cdk_status"]; !hasCDK && strings.EqualFold(rec.CDKStatus, "processing") {
						updates["cdk_status"] = "unused"
					}
				}
				if msg != "" || o.ErrorCode != "" {
					updates["last_message"] = sanitizeUpstreamMessage(string(o.ErrorCode), msg, 400)
				} else if latestEventMsg != "" {
					updates["last_message"] = latestEventMsg
				}
			default:
				if clean := firstNonEmpty(sanitizeOptionalText(msg), latestEventMsg); clean != "" {
					updates["last_message"] = clean
				} else if strings.Contains(rec.LastMessage, "兑换请求未通过") {
					updates["last_message"] = "充值任务正在处理中，请稍候"
				}
			}
			if o.CaptchaKind != "" {
				updates["captcha_kind"] = string(o.CaptchaKind)
			}
			if o.CaptchaState != "" {
				updates["captcha_state"] = string(o.CaptchaState)
			}
			if exp := parseFlexibleTime(o.CaptchaExpires); exp != nil {
				updates["captcha_expires_at"] = exp
			}
			if completedAt := parseFlexibleTime(o.CompletedAtRaw); completedAt != nil {
				updates["completed_at"] = completedAt
			} else if isRedemptionSucceeded(orderStatus) && rec.CompletedAt == nil {
				updates["completed_at"] = now
			}
			if plan := firstNonEmpty(string(o.PlanKey), string(o.Plan)); plan != "" {
				updates["plan_key"] = plan
			}
			if o.PlanFlow != "" {
				updates["plan_flow"] = string(o.PlanFlow)
			}
			if pt := inferProductType(product.RedeemProductHint, string(o.Product), firstNonEmpty(string(o.PlanKey), string(o.Plan)), string(o.PlanFlow)); pt != "" && rec.ProductType == "" {
				updates["product_type"] = pt
			}
		}
	}
	if lookup != nil {
		orderAlreadySucceeded := false
		if st, ok := updates["status"].(string); ok && isRedemptionSucceeded(st) {
			orderAlreadySucceeded = true
		} else if isRedemptionSucceeded(rec.Status) {
			orderAlreadySucceeded = true
		}
		lookupStatus := strings.ToLower(strings.TrimSpace(string(lookup.Status)))
		if lookupStatus != "" && !(orderAlreadySucceeded && lookupStatus == "unknown") && !(lookupStatus == "unknown" && updates["cdk_status"] != nil) {
			updates["cdk_status"] = lookupStatus
		}
		if !orderAlreadySucceeded {
			if lookup.Found && (bool(lookup.Used) || isCDKLockedForRetry(lookupStatus) || lookupStatus == "processing" || lookupStatus == "reserved") {
				updates["can_resubmit"] = false
			} else if bool(lookup.CanResubmit) {
				updates["can_resubmit"] = true
			}
		}
		if lookup.AccountEmail != "" {
			updates["account_email_masked"] = maskEmail(string(lookup.AccountEmail))
		}
		if lookup.Plan != "" && rec.PlanKey == "" {
			updates["plan_key"] = string(lookup.Plan)
		}
		if bool(lookup.Used) || lookupStatus == "used" || lookupStatus == "consumed" {
			if _, hasStatus := updates["status"]; !hasStatus {
				updates["status"] = "completed"
			}
			updates["can_resubmit"] = false
			if rec.CompletedAt == nil {
				if usedAt := parseFlexibleTime(lookup.UsedAtRaw); usedAt != nil {
					updates["completed_at"] = usedAt
				} else {
					updates["completed_at"] = now
				}
			}
		} else if lookupStatus == "processing" || lookupStatus == "reserved" {
			if _, hasStatus := updates["status"]; !hasStatus {
				updates["status"] = "processing"
			}
			updates["can_resubmit"] = false
		} else if lookup.Found && lookupStatus == "failed" {
			if _, hasStatus := updates["status"]; !hasStatus {
				updates["status"] = "failed"
			}
		}
		if cleanLookupMsg := sanitizeOptionalText(string(lookup.Message)); cleanLookupMsg != "" {
			if _, hasMsg := updates["last_message"]; !hasMsg {
				updates["last_message"] = cleanLookupMsg
			}
		}
	}

	if err := s.db.Model(rec).Updates(updates).Error; err != nil {
		return buildCardRedemptionView(*card, product, rec, includeAdmin), err
	}
	_ = s.db.First(rec, rec.ID).Error
	return buildCardRedemptionView(*card, product, rec, includeAdmin), nil
}

func (s *Service) RedeemCaptchaParams(ctx context.Context, orderNo, contact string, cardID uint) (*RedeemCaptchaParamsResult, error) {
	order, _, product, err := s.loadCustomerRedeemTarget(orderNo, contact, cardID)
	if err != nil {
		return nil, err
	}
	rec, err := s.ensureCardRedemption(order.ID, cardID, product)
	if err != nil {
		return nil, err
	}
	if rec.RedemptionToken == "" {
		return nil, errors.New("当前卡片无有效兑换会话")
	}
	client, err := s.newCDKClient()
	if err != nil {
		return nil, err
	}
	params, err := client.NativeCaptchaParams(ctx, rec.DeviceID, s.readUpstreamCookie(rec), rec.RedemptionToken)
	if err != nil {
		return nil, err
	}
	if params.ExpiresAtMS > 0 {
		t := time.UnixMilli(int64(params.ExpiresAtMS))
		_ = s.db.Model(rec).Updates(map[string]interface{}{
			"captcha_kind":       "stripe_3ds",
			"captcha_expires_at": t,
			"card_last_four":     firstNonEmpty(string(params.Last4), rec.CardLastFour),
		}).Error
	}
	// Never persist or log params.ClientSecret.
	return &RedeemCaptchaParamsResult{
		PaymentIntentID: string(params.PaymentIntentID),
		PublishableKey:  string(params.PublishableKey),
		ClientSecret:    string(params.ClientSecret),
		Last4:           string(params.Last4),
		ExpiresAtMS:     int64(params.ExpiresAtMS),
	}, nil
}

func (s *Service) RedeemCaptchaComplete(ctx context.Context, orderNo, contact string, cardID uint) (*RedeemCaptchaCompleteResult, error) {
	order, card, product, err := s.loadCustomerRedeemTarget(orderNo, contact, cardID)
	if err != nil {
		return nil, err
	}
	rec, err := s.ensureCardRedemption(order.ID, card.ID, product)
	if err != nil {
		return nil, err
	}
	if rec.RedemptionToken == "" {
		return nil, errors.New("当前卡片无有效兑换会话")
	}
	client, err := s.newCDKClient()
	if err != nil {
		return nil, err
	}
	resp, err := client.NativeCaptchaComplete(ctx, rec.DeviceID, s.readUpstreamCookie(rec), rec.RedemptionToken)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	updates := map[string]interface{}{
		"last_synced_at": now,
	}
	if resp.Status != "" {
		updates["status"] = strings.ToLower(strings.TrimSpace(string(resp.Status)))
	}
	if resp.Stage != "" {
		updates["stage"] = strings.TrimSpace(string(resp.Stage))
	}
	if bool(resp.Granted) {
		updates["captcha_state"] = "granted"
	} else if bool(resp.Expired) {
		updates["captcha_state"] = "expired"
	} else if bool(resp.Exhausted) {
		updates["captcha_state"] = "exhausted"
	}
	safeMsg := sanitizeOptionalText(string(resp.UserMessage))
	if safeMsg != "" {
		updates["last_message"] = safeMsg
	}
	_ = s.db.Model(rec).Updates(updates).Error
	_ = s.db.First(rec, rec.ID).Error

	return &RedeemCaptchaCompleteResult{
		Status:       string(resp.Status),
		Stage:        string(resp.Stage),
		Granted:      bool(resp.Granted),
		RetryAllowed: bool(resp.RetryAllowed),
		AttemptsLeft: int(resp.AttemptsLeft),
		Exhausted:    bool(resp.Exhausted),
		Expired:      bool(resp.Expired),
		UserMessage:  safeMsg,
		Redemption:   buildCardRedemptionView(*card, product, rec, false),
	}, nil
}

// CheckCardsRedeemGuard blocks refunds and card replacements if any direct-redeem card
// is already consumed or currently processing on the redemption service, unless force == true.
// Must be called BEFORE opening a DB write transaction so upstream HTTP calls never hold DB locks.
func (s *Service) CheckCardsRedeemGuard(ctx context.Context, orderNo string, cardID uint, force bool) error {
	if force {
		return nil
	}
	order, err := s.GetOrder(orderNo)
	if err != nil {
		return nil // let the caller's transaction return the canonical ErrOrderNotFound
	}
	q := s.db.Where("order_id = ? AND status = ?", order.ID, model.CardSold)
	if cardID > 0 {
		q = q.Where("id = ?", cardID)
	}
	var cards []model.Card
	if err := q.Find(&cards).Error; err != nil || len(cards) == 0 {
		return nil
	}
	client, _ := s.newCDKClient()
	for i := range cards {
		var product model.Product
		if err := s.db.Unscoped().First(&product, cards[i].ProductID).Error; err != nil || !product.DirectRedeem {
			continue
		}
		var rec model.CardRedemption
		hasRec := s.db.Migrator().HasTable(&model.CardRedemption{}) && s.db.Where("card_id = ?", cards[i].ID).First(&rec).Error == nil
		if hasRec {
			if isRedemptionSucceeded(rec.Status) || strings.EqualFold(rec.CDKStatus, "used") || strings.EqualFold(rec.CDKStatus, "consumed") {
				return fmt.Errorf("拦截操作：卡密 #%d 已完成兑换使用（%s），禁止直接退款或换卡；如已人工核实请勾选强制执行", cards[i].ID, firstNonEmpty(rec.AccountEmailMasked, "已核销"))
			}
			if isRedemptionInProgress(rec.Status, rec.Stage) {
				return fmt.Errorf("拦截操作：卡密 #%d 正在站内充值处理中（状态：%s），请先同步兑换结果；如已人工核实请勾选强制执行", cards[i].ID, rec.Status)
			}
		}
		if client != nil && client.mode == "self_hosted" {
			checkCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
			lookup, lerr := client.LookupCDK(checkCtx, strings.TrimSpace(cards[i].Code))
			cancel()
			if lerr == nil && lookup != nil && lookup.Found {
				st := strings.ToLower(strings.TrimSpace(string(lookup.Status)))
				if bool(lookup.Used) || st == "used" || st == "consumed" || st == "completed" {
					if recPtr, e := s.ensureCardRedemption(order.ID, cards[i].ID, &product); e == nil {
						now := time.Now()
						_ = s.db.Model(recPtr).Updates(map[string]interface{}{
							"status":               "completed",
							"cdk_status":           "used",
							"can_resubmit":         false,
							"account_email_masked": maskEmail(string(lookup.AccountEmail)),
							"last_synced_at":       now,
						}).Error
					}
					return fmt.Errorf("拦截操作：代充服务实时查询显示卡密 #%d 已被核销使用，禁止直接退款或换卡；如已人工核实请勾选强制执行", cards[i].ID)
				}
				if isRedemptionInProgress(st, "") {
					return fmt.Errorf("拦截操作：代充服务实时查询显示卡密 #%d 正在处理中（%s），禁止直接退款或换卡；如已人工核实请勾选强制执行", cards[i].ID, st)
				}
			}
		}
	}
	return nil
}

// QueueUnredeemedReminders sweeps completed direct-redeem orders whose payment
// exceeded the configured delay (default 15 minutes) and still have unredeemed cards.
func (s *Service) QueueUnredeemedReminders() int {
	if s.setting("resend_enabled", "false") != "true" || s.setting("cdk_reminder_enabled", "true") != "true" {
		return 0
	}
	delayMin := 15
	if raw := strings.TrimSpace(s.setting("cdk_reminder_delay_minutes", "15")); raw != "" {
		if n, err := fmt.Sscanf(raw, "%d", &delayMin); err != nil || n != 1 {
			delayMin = 15
		}
	}
	if delayMin < 5 {
		delayMin = 5
	}
	if delayMin > 1440 {
		delayMin = 1440
	}
	now := time.Now()
	cutoff := now.Add(-time.Duration(delayMin) * time.Minute)
	earliest := now.Add(-7 * 24 * time.Hour)

	var candidates []model.Order
	if err := s.db.Where(
		"status = ? AND paid_at IS NOT NULL AND paid_at <= ? AND paid_at >= ? AND email <> '' AND redeem_reminder_sent_at IS NULL AND refunded_cents = 0",
		model.OrderCompleted, cutoff, earliest,
	).Order("id ASC").Limit(50).Find(&candidates).Error; err != nil {
		return 0
	}

	queued := 0
	for _, o := range candidates {
		views, err := s.OrderCardRedemptions(o.ID, false)
		if err != nil {
			continue
		}
		hasDirect := false
		unredeemed := 0
		for _, v := range views {
			if !v.DirectRedeem {
				continue
			}
			hasDirect = true
			if !v.Succeeded && !v.InProgress {
				unredeemed++
			}
		}
		if !hasDirect || unredeemed == 0 {
			_ = s.db.Model(&model.Order{}).Where("id = ? AND redeem_reminder_sent_at IS NULL", o.ID).Update("redeem_reminder_sent_at", now).Error
			continue
		}
		err = s.db.Transaction(func(tx *gorm.DB) error {
			res := tx.Model(&model.Order{}).Where("id = ? AND redeem_reminder_sent_at IS NULL", o.ID).Update("redeem_reminder_sent_at", now)
			if res.Error != nil || res.RowsAffected != 1 {
				return res.Error
			}
			if err := enqueueNotification(tx, model.Notification{
				OrderID:  o.ID,
				Channel:  "redeem_reminder",
				EventKey: "redeem_reminder",
			}); err != nil {
				return err
			}
			queued++
			return nil
		})
		_ = err
	}
	return queued
}

type AdminRedemptionSummary struct {
	Attention    int64 `json:"attention"`
	InProgress   int64 `json:"in_progress"`
	NeedsCaptcha int64 `json:"needs_captcha"`
	Failed       int64 `json:"failed"`
	Unredeemed   int64 `json:"unredeemed"`
	Succeeded    int64 `json:"succeeded"`
	Total        int64 `json:"total"`
}

type AdminRedemptionListItem struct {
	OrderID            uint       `json:"order_id"`
	OrderNo            string     `json:"order_no"`
	OrderEmail         string     `json:"order_email"`
	PaidAt             *time.Time `json:"paid_at,omitempty"`
	CardID             uint       `json:"card_id"`
	ProductID          uint       `json:"product_id"`
	ProductName        string     `json:"product_name"`
	ProductType        string     `json:"product_type"`
	PlanKey            string     `json:"plan_key"`
	RemoteOrderID      int64      `json:"remote_order_id,omitempty"`
	Bucket             string     `json:"bucket"` // needs_captcha | failed | in_progress | unredeemed | succeeded
	Status             string     `json:"status"`
	Stage              string     `json:"stage"`
	CDKStatus          string     `json:"cdk_status"`
	AttemptNo          int        `json:"attempt_no"`
	AccountEmailMasked string     `json:"account_email_masked"`
	LastErrorCode      string     `json:"last_error_code"`
	LastMessage        string     `json:"last_message"`
	NeedsCaptcha       bool       `json:"needs_captcha"`
	StaleUnredeemed    bool       `json:"stale_unredeemed"`
	LastSyncedAt       *time.Time `json:"last_synced_at,omitempty"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

type AdminRedemptionListResult struct {
	Summary AdminRedemptionSummary    `json:"summary"`
	List    []AdminRedemptionListItem `json:"list"`
	Total   int64                     `json:"total"`
	Page    int                       `json:"page"`
	Size    int                       `json:"size"`
}

// AdminListRedemptions lists direct-redeem cards across completed orders alongside
// any existing CardRedemption state so merchants can monitor active jobs, 3DS prompts,
// failed retries, and stale unredeemed orders in one queue. Raw card codes and
// upstream cookies are never selected or returned.
func (s *Service) AdminListRedemptions(filter, query string, page, size int) (*AdminRedemptionListResult, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	filter = strings.ToLower(strings.TrimSpace(filter))
	if filter == "" {
		filter = "all"
	}
	kw := strings.ToLower(strings.TrimSpace(query))

	type joinedRow struct {
		OrderID            uint
		OrderNo            string
		OrderEmail         string
		PaidAt             *time.Time
		OrderUpdatedAt     time.Time
		CardID             uint
		ProductID          uint
		ProductName        string
		RedeemProductHint  string
		RecID              uint
		ProductType        string
		PlanKey            string
		RemoteOrderID      int64
		Status             string
		Stage              string
		CDKStatus          string
		CaptchaKind        string
		AttemptNo          int
		AccountEmailMasked string
		LastErrorCode      string
		LastMessage        string
		LastSyncedAt       *time.Time
		RecUpdatedAt       *time.Time
	}

	var rows []joinedRow
	err := s.db.Table("cards").
		Select(`orders.id AS order_id, orders.order_no, orders.email AS order_email, orders.paid_at, orders.updated_at AS order_updated_at,
			cards.id AS card_id, cards.product_id, products.name AS product_name, products.redeem_product_hint,
			COALESCE(card_redemptions.id, 0) AS rec_id,
			COALESCE(card_redemptions.product_type, '') AS product_type,
			COALESCE(card_redemptions.plan_key, '') AS plan_key,
			COALESCE(card_redemptions.remote_order_id, 0) AS remote_order_id,
			COALESCE(card_redemptions.status, '') AS status,
			COALESCE(card_redemptions.stage, '') AS stage,
			COALESCE(card_redemptions.cdk_status, '') AS cdk_status,
			COALESCE(card_redemptions.captcha_kind, '') AS captcha_kind,
			COALESCE(card_redemptions.attempt_no, 0) AS attempt_no,
			COALESCE(card_redemptions.account_email_masked, '') AS account_email_masked,
			COALESCE(card_redemptions.last_error_code, '') AS last_error_code,
			COALESCE(card_redemptions.last_message, '') AS last_message,
			card_redemptions.last_synced_at,
			card_redemptions.updated_at AS rec_updated_at`).
		Joins("JOIN orders ON orders.id = cards.order_id").
		Joins("JOIN products ON products.id = cards.product_id").
		Joins("LEFT JOIN card_redemptions ON card_redemptions.card_id = cards.id").
		Where("orders.status = ? AND orders.refunded_cents = 0 AND products.direct_redeem = ?", model.OrderCompleted, true).
		Order("COALESCE(card_redemptions.updated_at, orders.paid_at, orders.created_at) DESC, cards.id DESC").
		Limit(2000).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	now := time.Now()
	staleCutoff := now.Add(-15 * time.Minute)
	var summary AdminRedemptionSummary
	filtered := make([]AdminRedemptionListItem, 0, len(rows))

	for _, r := range rows {
		rawStatus := firstNonEmpty(r.Status, "unredeemed")
		cdkStatus := firstNonEmpty(r.CDKStatus, "unused")
		succeeded := isRedemptionSucceeded(rawStatus) || strings.EqualFold(cdkStatus, "used") || strings.EqualFold(cdkStatus, "consumed")
		needsCap := !succeeded && needsNativeCaptcha(rawStatus, r.Stage, r.CaptchaKind)
		inProg := !succeeded && !needsCap && isRedemptionInProgress(rawStatus, r.Stage)
		failed := !succeeded && !needsCap && !inProg && isRedemptionFailed(rawStatus)

		bucket := "unredeemed"
		switch {
		case succeeded:
			bucket = "succeeded"
		case needsCap:
			bucket = "needs_captcha"
		case failed:
			bucket = "failed"
		case inProg:
			bucket = "in_progress"
		default:
			bucket = "unredeemed"
		}

		staleUnredeemed := bucket == "unredeemed" && r.PaidAt != nil && r.PaidAt.Before(staleCutoff)
		needsAttention := bucket == "needs_captcha" || bucket == "failed" || staleUnredeemed

		summary.Total++
		switch bucket {
		case "succeeded":
			summary.Succeeded++
		case "needs_captcha":
			summary.NeedsCaptcha++
		case "failed":
			summary.Failed++
		case "in_progress":
			summary.InProgress++
		case "unredeemed":
			summary.Unredeemed++
		}
		if needsAttention {
			summary.Attention++
		}

		// Filter by bucket
		switch filter {
		case "attention":
			if !needsAttention {
				continue
			}
		case "in_progress", "needs_captcha", "failed", "unredeemed", "succeeded":
			if bucket != filter {
				continue
			}
		}

		productType := r.ProductType
		if productType == "" {
			productType = inferProductType(r.RedeemProductHint, "", r.PlanKey, r.ProductName)
		}

		if kw != "" {
			haystack := strings.ToLower(fmt.Sprintf("%s %s %s %s %s %d %s",
				r.OrderNo, r.OrderEmail, r.AccountEmailMasked, r.ProductName, r.LastErrorCode, r.RemoteOrderID, productType))
			if !strings.Contains(haystack, kw) {
				continue
			}
		}

		updatedAt := r.OrderUpdatedAt
		if r.RecUpdatedAt != nil && !r.RecUpdatedAt.IsZero() {
			updatedAt = *r.RecUpdatedAt
		} else if r.PaidAt != nil && !r.PaidAt.IsZero() {
			updatedAt = *r.PaidAt
		}
		attemptNo := r.AttemptNo
		if attemptNo <= 0 && r.RecID > 0 {
			attemptNo = 1
		}

		filtered = append(filtered, AdminRedemptionListItem{
			OrderID:            r.OrderID,
			OrderNo:            r.OrderNo,
			OrderEmail:         r.OrderEmail,
			PaidAt:             r.PaidAt,
			CardID:             r.CardID,
			ProductID:          r.ProductID,
			ProductName:        r.ProductName,
			ProductType:        productType,
			PlanKey:            r.PlanKey,
			RemoteOrderID:      r.RemoteOrderID,
			Bucket:             bucket,
			Status:             rawStatus,
			Stage:              r.Stage,
			CDKStatus:          cdkStatus,
			AttemptNo:          attemptNo,
			AccountEmailMasked: r.AccountEmailMasked,
			LastErrorCode:      r.LastErrorCode,
			LastMessage:        r.LastMessage,
			NeedsCaptcha:       needsCap,
			StaleUnredeemed:    staleUnredeemed,
			LastSyncedAt:       r.LastSyncedAt,
			UpdatedAt:          updatedAt,
		})
	}

	total := int64(len(filtered))
	start := (page - 1) * size
	if start >= len(filtered) {
		return &AdminRedemptionListResult{
			Summary: summary,
			List:    []AdminRedemptionListItem{},
			Total:   total,
			Page:    page,
			Size:    size,
		}, nil
	}
	end := start + size
	if end > len(filtered) {
		end = len(filtered)
	}
	return &AdminRedemptionListResult{
		Summary: summary,
		List:    filtered[start:end],
		Total:   total,
		Page:    page,
		Size:    size,
	}, nil
}
