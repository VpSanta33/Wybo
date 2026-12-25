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
	"strconv"
	"strings"
	"time"
)

const (
	defaultCDKRedeemMode    = "self_hosted"
	defaultCDKRedeemBaseURL = "https://cdk.popopu.cc"
)

var cdkHTTP = &http.Client{Timeout: 35 * time.Second}

var validRedeemHints = map[string]string{
	"":         "",
	"auto":     "auto",
	"gpt":      "gpt",
	"chatgpt":  "gpt",
	"claude":   "claude",
	"grok":     "grok",
	"x":        "x",
	"twitter":  "x",
	"gemini":   "gemini",
	"nous":     "nous",
	"hermes":   "nous",
	"devin":    "devin",
	"opencode": "opencode",
}

func normalizeRedeemProductHint(v string) (string, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	norm, ok := validRedeemHints[v]
	return norm, ok
}

func inferProductType(hint, previewProduct, planKey, planFlow string) string {
	candidates := []string{previewProduct, planKey, planFlow, hint}
	for _, raw := range candidates {
		s := strings.ToLower(strings.TrimSpace(raw))
		if s == "" || s == "auto" {
			continue
		}
		if norm, ok := validRedeemHints[s]; ok && norm != "" && norm != "auto" {
			return norm
		}
		switch {
		case strings.Contains(s, "claude") || strings.Contains(s, "anthropic"):
			return "claude"
		case strings.Contains(s, "grok") || strings.Contains(s, "supergrok") || strings.Contains(s, "xai"):
			return "grok"
		case strings.Contains(s, "gemini") || strings.Contains(s, "google"):
			return "gemini"
		case strings.Contains(s, "nous") || strings.Contains(s, "hermes"):
			return "nous"
		case strings.Contains(s, "devin") || strings.Contains(s, "cognition"):
			return "devin"
		case strings.Contains(s, "opencode"):
			return "opencode"
		case strings.HasPrefix(s, "x_") || strings.HasPrefix(s, "x-") || strings.Contains(s, "x_premium") || strings.Contains(s, "twitter"):
			return "x"
		case strings.Contains(s, "gpt") || strings.Contains(s, "openai") || strings.Contains(s, "plus") || strings.Contains(s, "team") || strings.Contains(s, "pro"):
			return "gpt"
		}
	}
	return "gpt"
}

// productPreflightMode returns whether the product supports /preflight and whether
// /redeem expects preflight_token (true) or raw credential (false).
func productPreflightMode(productType string) (supportsPreflight bool, requiresPreflightToken bool) {
	switch strings.ToLower(strings.TrimSpace(productType)) {
	case "gpt", "x":
		return true, true
	case "claude", "grok", "opencode":
		return true, false
	case "gemini", "nous", "devin":
		return false, false
	default:
		return true, true
	}
}

func isRedemptionInProgress(status, stage string) bool {
	s := strings.ToLower(strings.TrimSpace(status))
	st := strings.ToLower(strings.TrimSpace(stage))
	switch s {
	case "queued", "awaiting_card", "funding_pending", "dispatching", "running",
		"requires_action", "pending", "plus_paid", "processing", "reserved", "submitted":
		return true
	}
	if strings.Contains(s, "review") || strings.Contains(st, "captcha") || strings.Contains(st, "review") {
		return true
	}
	return false
}

func isRedemptionSucceeded(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "completed", "succeeded", "success", "used", "consumed":
		return true
	default:
		return false
	}
}

func isRedemptionFailed(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "declined", "failed", "failed_precharge", "cancelled", "canceled", "expired", "error", "rejected":
		return true
	default:
		return false
	}
}

func maskEmail(email string) string {
	email = strings.TrimSpace(email)
	if email == "" || strings.Contains(email, "*") {
		return email
	}
	at := strings.IndexByte(email, '@')
	if at <= 0 {
		if len(email) <= 4 {
			return "****"
		}
		return email[:2] + "***" + email[len(email)-2:]
	}
	local, domain := email[:at], email[at:]
	r := []rune(local)
	switch {
	case len(r) <= 1:
		return "*" + domain
	case len(r) == 2:
		return string(r[0]) + "*" + domain
	default:
		return string(r[:2]) + "***" + domain
	}
}

// CDKAPIError represents a structured error from the upstream redemption service.
type CDKAPIError struct {
	HTTPStatus  int
	Code        int
	ErrorCode   string
	SafeMessage string
	Retryable   bool
}

func (e *CDKAPIError) Error() string {
	if e.SafeMessage != "" {
		return e.SafeMessage
	}
	return "站内兑换服务暂时不可用，请稍后重试"
}

var (
	urlPattern        = regexp.MustCompile(`(?i)https?://[^\s"'<>]+`)
	longSecretPattern = regexp.MustCompile(`(?i)(Bearer\s+[A-Za-z0-9._-]+|sk-[A-Za-z0-9_-]{12,}|eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9._-]+)`)
)

func sanitizeUpstreamMessage(errorCode, raw string, status int) string {
	code := strings.ToUpper(strings.TrimSpace(errorCode))
	switch code {
	case "CDK_NOT_FOUND", "NOT_FOUND":
		return "该卡密暂未被代充服务识别，请核对商品配置或联系店主"
	case "CDK_ALREADY_USED", "CDK_CONSUMED", "ALREADY_USED":
		return "该卡密已使用，无法重复兑换"
	case "CDK_DISABLED", "DISABLED":
		return "该卡密已停用，请联系店主处理"
	case "CDK_EXPIRED", "EXPIRED":
		return "该卡密已过期，请联系店主处理"
	case "CDK_IN_USE", "CDK_PROCESSING", "CDK_RESERVED", "ORDER_IN_PROGRESS":
		return "该卡密已有正在处理中的充值任务，请直接查看进度"
	case "TOKEN_EXPIRED", "REDEMPTION_TOKEN_EXPIRED", "INVALID_TOKEN":
		return "兑换会话已过期，请点击重新验码后再试"
	case "PREFLIGHT_EXPIRED", "PREFLIGHT_TOKEN_EXPIRED", "INVALID_PREFLIGHT_TOKEN":
		return "账号预检已过期，请重新执行安全检查"
	case "PREFLIGHT_UNSUPPORTED":
		return "当前商品无需预检，可直接提交充值"
	case "DEVICE_MISMATCH", "SESSION_MISMATCH":
		return "兑换会话校验不匹配，请点击重新验码"
	case "IDEMPOTENCY_CONFLICT":
		return "检测到重复提交参数不一致，请先刷新当前兑换状态"
	case "SUBSCRIPTION_ACTIVE", "ALREADY_SUBSCRIBED":
		return "目标账号当前已有有效会员订阅，请更换未订阅账号或等待到期"
	case "SUBSCRIPTION_RECOVERY_REQUIRED":
		return "目标账号处于订阅宽限期，请先确认解除原订阅后再充值"
	case "INVALID_SESSION", "SESSION_EXPIRED", "INVALID_CREDENTIAL", "AUTH_FAILED", "UNAUTHORIZED":
		return "账号凭据无效或已过期，请重新登录目标官网并获取最新凭据"
	case "GEMINI_CREDENTIAL_INVALID":
		return "Google 登录 Cookie 无效或已失效，请先在浏览器登录目标 Google 账号并使用插件重新复制"
	case "GEMINI_PREFLIGHT_UNAVAILABLE":
		return "Gemini 预检服务暂时不可用，请直接提交或稍后重试"
	case "INSUFFICIENT_BALANCE", "NO_AVAILABLE_CARD", "CARD_POOL_EMPTY", "CHANNEL_BUSY":
		return "充值通道当前繁忙，请稍后重试或联系店主"
	case "RATE_LIMITED", "TOO_MANY_REQUESTS":
		return "操作过于频繁，请稍等几秒再试"
	case "CAPTCHA_EXPIRED":
		return "本次 3DS 安全验证已超时，请等待任务刷新状态，切勿继续提交验证弹窗"
	}

	msg := strings.TrimSpace(raw)
	if msg == "" {
		if status == http.StatusTooManyRequests {
			return "操作过于频繁，请稍等几秒再试"
		}
		if status >= 500 {
			return "代充服务暂时繁忙，请稍后重试"
		}
		return "兑换请求未通过，请核对账号信息后重试"
	}
	msg = urlPattern.ReplaceAllString(msg, "")
	msg = longSecretPattern.ReplaceAllString(msg, "[已脱敏]")
	replacer := strings.NewReplacer(
		"zovocard.com", "代充服务",
		"zovocard", "代充服务",
		"popopu.cc", "代充服务",
		"\r", " ",
		"\n", " ",
	)
	msg = strings.TrimSpace(replacer.Replace(msg))
	if msg == "" {
		return "兑换请求未通过，请稍后重试或联系店主"
	}
	runes := []rune(msg)
	if len(runes) > 180 {
		msg = string(runes[:180]) + "…"
	}
	return msg
}

type cdkClient struct {
	mode    string
	baseURL string
	apiKey  string
	http    *http.Client
}

func (s *Service) newCDKClient() (*cdkClient, error) {
	mode := strings.TrimSpace(s.setting("cdk_redeem_mode", defaultCDKRedeemMode))
	if mode != "zovocard" {
		mode = "self_hosted"
	}
	base := strings.TrimRight(strings.TrimSpace(s.setting("cdk_redeem_base_url", defaultCDKRedeemBaseURL)), "/")
	if base == "" {
		if mode == "zovocard" {
			base = "https://zovocard.com"
		} else {
			base = defaultCDKRedeemBaseURL
		}
	}
	if !validHTTPURL(base) {
		return nil, errors.New("站内代充服务地址未正确配置，请联系店主")
	}
	client := s.cdkHTTP
	if client == nil {
		client = cdkHTTP
	}
	return &cdkClient{
		mode:    mode,
		baseURL: base,
		apiKey:  strings.TrimSpace(s.setting("zovocard_api_key", "")),
		http:    client,
	}, nil
}

func (c *cdkClient) cdkPrefix() string {
	if c.mode == "zovocard" {
		return "/api/v1/cdk"
	}
	return "/api/v1/public/cdk"
}

type cdkEnvelope struct {
	Code      int             `json:"code"`
	Msg       string          `json:"msg"`
	Message   string          `json:"message"`
	Error     string          `json:"error"`
	ErrorCode string          `json:"error_code"`
	Data      json.RawMessage `json:"data"`
	Warnings  json.RawMessage `json:"warnings"`
	// Extra top-level fields returned by self-hosted /result-by-code
	CDKCode           string `json:"cdk_code"`
	RedemptionToken   string `json:"redemption_token"`
	HasSessionBinding bool   `json:"has_session_binding"`
}

func (c *cdkClient) doJSON(ctx context.Context, method, path, deviceID string, useAPIKey bool, body interface{}) ([]byte, *cdkEnvelope, int, error) {
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, nil, 0, err
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return nil, nil, 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if deviceID != "" {
		req.Header.Set("X-Redemption-Device", deviceID)
	}
	if useAPIKey && c.apiKey != "" {
		req.Header.Set("X-API-Key", c.apiKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, nil, 0, &CDKAPIError{
			SafeMessage: "无法连接代充服务，请稍后重试",
			Retryable:   true,
		}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, nil, resp.StatusCode, &CDKAPIError{
			HTTPStatus:  resp.StatusCode,
			SafeMessage: "读取代充服务响应失败，请稍后重试",
			Retryable:   true,
		}
	}

	var env cdkEnvelope
	_ = json.Unmarshal(raw, &env)
	rawErrMsg := firstNonEmpty(env.Msg, env.Message, env.Error)

	// Extract nested error_code inside data if present
	if env.ErrorCode == "" && len(env.Data) > 0 && env.Data[0] == '{' {
		var nested struct {
			ErrorCode string `json:"error_code"`
			Message   string `json:"message"`
			Msg       string `json:"msg"`
		}
		if json.Unmarshal(env.Data, &nested) == nil {
			if nested.ErrorCode != "" {
				env.ErrorCode = nested.ErrorCode
			}
			if rawErrMsg == "" {
				rawErrMsg = firstNonEmpty(nested.Message, nested.Msg)
			}
		}
	}

	if resp.StatusCode >= 400 || (env.Code != 0 && env.Code != 200) {
		return raw, &env, resp.StatusCode, &CDKAPIError{
			HTTPStatus:  resp.StatusCode,
			Code:        env.Code,
			ErrorCode:   env.ErrorCode,
			SafeMessage: sanitizeUpstreamMessage(env.ErrorCode, rawErrMsg, resp.StatusCode),
			Retryable:   resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests,
		}
	}
	return raw, &env, resp.StatusCode, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func parseFlexibleTime(raw json.RawMessage) *time.Time {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" || s == `""` {
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		var str string
		if json.Unmarshal(raw, &str) == nil && str != "" {
			for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05"} {
				if t, err := time.Parse(layout, str); err == nil {
					return &t
				}
			}
			if n, err := strconv.ParseInt(str, 10, 64); err == nil {
				return unixToTime(n)
			}
		}
		return nil
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return unixToTime(n)
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return unixToTime(int64(f))
	}
	return nil
}

func unixToTime(n int64) *time.Time {
	if n <= 0 {
		return nil
	}
	var t time.Time
	if n > 1e12 {
		t = time.UnixMilli(n)
	} else {
		t = time.Unix(n, 0)
	}
	return &t
}

// ============ Upstream DTOs ============

type cdkPreviewResp struct {
	RedemptionToken string          `json:"redemption_token"`
	ExpiresAtRaw    json.RawMessage `json:"expires_at"`
	ExpiresIn       int64           `json:"expires_in"`
	Plan            string          `json:"plan"`
	PlanKey         string          `json:"plan_key"`
	PlanFlow        string          `json:"plan_flow"`
	Product         string          `json:"product"`
	ProductType     string          `json:"product_type"`
	FundingCapMinor int64           `json:"funding_cap_minor"`
	CDKStatus       string          `json:"cdk_status"`
	Status          string          `json:"status"`
	OrderID         int64           `json:"order_id"`
}

func (c *cdkClient) Preview(ctx context.Context, deviceID, code string) (*cdkPreviewResp, error) {
	_, env, _, err := c.doJSON(ctx, http.MethodPost, c.cdkPrefix()+"/preview", deviceID, false, map[string]string{
		"code": code,
	})
	if err != nil {
		return nil, err
	}
	var out cdkPreviewResp
	if len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, &out); err != nil {
			return nil, errors.New("解析验码响应失败")
		}
	}
	if out.RedemptionToken == "" {
		out.RedemptionToken = env.RedemptionToken
	}
	return &out, nil
}

type cdkPromotionInfo struct {
	Kind            string `json:"kind"`
	Eligible        *bool  `json:"eligible"`
	DiscountPercent int    `json:"discount_percent"`
	AmountMinor     int64  `json:"amount_minor"`
	ListAmountMinor int64  `json:"list_amount_minor"`
	Currency        string `json:"currency"`
	AmountEstimated bool   `json:"amount_estimated"`
	Reason          string `json:"reason"`
	Message         string `json:"message"`
}

type cdkPlanQuote struct {
	Country              string  `json:"country"`
	Currency             string  `json:"currency"`
	Plan                 string  `json:"plan"`
	AmountMinor          int64   `json:"amountMinor"`
	AmountMinorSnake     int64   `json:"amount_minor"`
	AmountMajor          float64 `json:"amountMajor"`
	AmountMajorSnake     float64 `json:"amount_major"`
	ListAmountMinor      int64   `json:"listAmountMinor"`
	ListAmountMinorSnake int64   `json:"list_amount_minor"`
	Discounted           bool    `json:"discounted"`
	MinorUnitExponent    *int    `json:"minorUnitExponent"`
	MinorUnitExpSnake    *int    `json:"minor_unit_exponent"`
}

type cdkPaymentMethodInfo struct {
	Brand    string `json:"brand"`
	CardType string `json:"card_brand"`
	Last4    string `json:"last4"`
	LastFour string `json:"last_four"`
	ExpMonth int    `json:"exp_month"`
	ExpYear  int    `json:"exp_year"`
	Label    string `json:"label"`
}

type cdkSubscriptionSummary struct {
	AccountID              string          `json:"account_id"`
	PlanType               string          `json:"plan_type"`
	Plan                   string          `json:"plan"`
	SubscriptionPlan       string          `json:"subscription_plan"`
	Status                 string          `json:"status"`
	HasActiveSubscription  *bool           `json:"has_active_subscription"`
	WillRenew              *bool           `json:"will_renew"`
	AutoRenew              *bool           `json:"auto_renew"`
	CancelAtPeriodEnd      *bool           `json:"cancel_at_period_end"`
	ExpiresAtRaw           json.RawMessage `json:"expires_at"`
	ActiveUntilRaw         json.RawMessage `json:"active_until"`
	PeriodEndRaw           json.RawMessage `json:"period_end"`
	CurrentPeriodEndRaw    json.RawMessage `json:"current_period_end"`
	RenewsAtRaw            json.RawMessage `json:"renews_at"`
	CancelsAtRaw           json.RawMessage `json:"cancels_at"`
	BillingCurrency        string          `json:"billing_currency"`
	BillingPeriod          string          `json:"billing_period"`
	PurchaseOriginPlatform string          `json:"purchase_origin_platform"`
	OriginPlatform         string          `json:"origin_platform"`
	SubscriptionSource     string          `json:"subscription_source"`
	Source                 string          `json:"source"`
	Processor              string          `json:"processor"`
	IsDelinquent           *bool           `json:"is_delinquent"`
	LastPaymentAtRaw       json.RawMessage `json:"last_payment_at"`
	LastPaymentAmountMinor int64           `json:"last_payment_amount_minor"`
	LastPaymentCurrency    string          `json:"last_payment_currency"`
	LastPaymentStatus      string          `json:"last_payment_status"`
}

type cdkBillingInvoice struct {
	ID               string          `json:"id"`
	Number           string          `json:"number"`
	Status           string          `json:"status"`
	Paid             bool            `json:"paid"`
	Currency         string          `json:"currency"`
	Total            int64           `json:"total"`
	AmountPaid       int64           `json:"amount_paid"`
	CreatedRaw       json.RawMessage `json:"created"`
	Description      string          `json:"description"`
	HostedInvoiceURL string          `json:"hosted_invoice_url"`
	InvoicePDF       string          `json:"invoice_pdf"`
}

type cdkBillingCheckResp struct {
	Summary    *cdkSubscriptionSummary `json:"summary"`
	Invoices   []cdkBillingInvoice     `json:"invoices"`
	InvoiceURL string                  `json:"invoice_url"`
}

type cdkPreflightResp struct {
	PreflightToken               string                      `json:"preflight_token"`
	PreflightTokenCamel          string                      `json:"preflightToken"`
	PreflightExpiresAtRaw        json.RawMessage             `json:"preflight_expires_at"`
	PreflightExpiresCamel        json.RawMessage             `json:"preflightExpiresAt"`
	ExpiresAtRaw                 json.RawMessage             `json:"expires_at"`
	Eligible                     *bool                       `json:"eligible"`
	CanRedeem                    *bool                       `json:"can_redeem"`
	CanRedeemCamel               *bool                       `json:"canRedeem"`
	AccountEmail                 string                      `json:"account_email"`
	AccountEmailCamel            string                      `json:"accountEmail"`
	Email                        string                      `json:"email"`
	CurrentPlan                  string                      `json:"current_plan"`
	CurrentPlanCamel             string                      `json:"currentPlan"`
	PlanType                     string                      `json:"plan_type"`
	PlanTypeCamel                string                      `json:"planType"`
	SubscriptionStatus           string                      `json:"subscription_status"`
	SubscriptionStatusCamel      string                      `json:"subscriptionStatus"`
	HasActiveSubscription        *bool                       `json:"has_active_subscription"`
	WillRenew                    *bool                       `json:"will_renew"`
	AutoRenew                    *bool                       `json:"auto_renew"`
	CancelAtPeriodEnd            *bool                       `json:"cancel_at_period_end"`
	ActiveUntilRaw               json.RawMessage             `json:"active_until"`
	PeriodEndRaw                 json.RawMessage             `json:"period_end"`
	CurrentPeriodEndRaw          json.RawMessage             `json:"current_period_end"`
	PlanExpiresAtRaw             json.RawMessage             `json:"plan_expires_at"`
	RenewsAtRaw                  json.RawMessage             `json:"renews_at"`
	CancelsAtRaw                 json.RawMessage             `json:"cancels_at"`
	PurchaseOriginPlatform       string                      `json:"purchase_origin_platform"`
	SubscriptionSource           string                      `json:"subscription_source"`
	IsDelinquent                 *bool                       `json:"is_delinquent"`
	LastPaymentAtRaw             json.RawMessage             `json:"last_payment_at"`
	LastPaymentAmountMinor       int64                       `json:"last_payment_amount_minor"`
	LastPaymentCurrency          string                      `json:"last_payment_currency"`
	LastPaymentStatus            string                      `json:"last_payment_status"`
	PaymentMethod                *cdkPaymentMethodInfo       `json:"payment_method"`
	PaymentMethodCamel           *cdkPaymentMethodInfo       `json:"paymentMethod"`
	DefaultPaymentMethod         *cdkPaymentMethodInfo       `json:"default_payment_method"`
	DefaultCard                  *cdkPaymentMethodInfo       `json:"default_card"`
	PaymentMethodText            string                      `json:"payment_method_label"`
	PaymentCountry               string                      `json:"payment_country"`
	PaymentCurrency              string                      `json:"payment_currency"`
	BlockingReason               string                      `json:"blocking_reason"`
	BlockingReasonCamel          string                      `json:"blockingReason"`
	QuoteError                   string                      `json:"quote_error"`
	QuoteErrorCamel              string                      `json:"quoteError"`
	Promotions                   map[string]cdkPromotionInfo `json:"promotions"`
	Quotes                       map[string]cdkPlanQuote     `json:"quotes"`
	Subscription                 *cdkSubscriptionSummary     `json:"subscription"`
	SubscriptionInfo             *cdkSubscriptionSummary     `json:"subscription_info"`
	SubscriptionRecoveryRequired bool                        `json:"subscription_recovery_required"`
	RecoveryMessage              string                      `json:"recovery_message"`
	WarningsRaw                  json.RawMessage             `json:"warnings"`
	TopWarningsRaw               json.RawMessage             `json:"-"`
	Message                      string                      `json:"message"`
}

func parseCDKWarnings(raws ...json.RawMessage) []string {
	out := make([]string, 0)
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	for _, raw := range raws {
		trimmed := strings.TrimSpace(string(raw))
		if trimmed == "" || trimmed == "null" || trimmed == "[]" {
			continue
		}
		var arr []json.RawMessage
		if json.Unmarshal(raw, &arr) != nil {
			continue
		}
		for _, item := range arr {
			var str string
			if json.Unmarshal(item, &str) == nil {
				add(sanitizeUpstreamMessage("", str, 200))
				continue
			}
			var obj struct {
				Code      string   `json:"code"`
				Missing   []string `json:"missing"`
				Message   string   `json:"message"`
				MessageEN string   `json:"message_en"`
			}
			if json.Unmarshal(item, &obj) == nil {
				if strings.EqualFold(obj.Code, "GPT_SESSION_INCOMPLETE") && len(obj.Missing) > 0 {
					add(fmt.Sprintf("Session JSON 缺少建议字段（%s），建议重新完整复制 chatgpt.com/api/auth/session 页面的全部内容，否则可能影响付款成功率", strings.Join(obj.Missing, "、")))
					continue
				}
				msg := firstNonEmpty(obj.Message, obj.MessageEN, obj.Code)
				add(sanitizeUpstreamMessage(obj.Code, msg, 200))
			}
		}
	}
	return out
}

func (c *cdkClient) Preflight(ctx context.Context, deviceID, redemptionToken, session string) (*cdkPreflightResp, error) {
	payload := map[string]interface{}{
		"redemption_token": redemptionToken,
		"credential": map[string]string{
			"mode":    "session",
			"session": session,
		},
	}
	_, env, _, err := c.doJSON(ctx, http.MethodPost, c.cdkPrefix()+"/preflight", deviceID, false, payload)
	if err != nil {
		return nil, err
	}
	var out cdkPreflightResp
	if len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, &out); err != nil {
			return nil, errors.New("解析预检响应失败")
		}
	}
	out.TopWarningsRaw = env.Warnings
	return &out, nil
}

// BillingCheck queries the documented billing/subscription inspection endpoint for GPT accounts
// (self_hosted: POST /api/v1/public/billing/check; zovocard: POST /openapi/v1/gpt-direct/subscription-check).
func (c *cdkClient) BillingCheck(ctx context.Context, session string) (*cdkBillingCheckResp, error) {
	if strings.TrimSpace(session) == "" {
		return nil, nil
	}
	var (
		path      string
		useAPIKey bool
		payload   map[string]string
	)
	if c.mode == "self_hosted" {
		path = "/api/v1/public/billing/check"
		payload = map[string]string{"session": session, "token_input": session}
	} else if c.apiKey != "" {
		path = "/openapi/v1/gpt-direct/subscription-check"
		useAPIKey = true
		payload = map[string]string{"session": session}
	} else {
		return nil, nil
	}

	b, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if useAPIKey && c.apiKey != "" {
		req.Header.Set("X-API-Key", c.apiKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("billing check status %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}

	// Check envelope code first (per §6.19a: HTTP 200 with code!=0 means failure).
	var env cdkEnvelope
	if json.Unmarshal(raw, &env) == nil {
		if env.Code != 0 && env.Code != 200 {
			return nil, fmt.Errorf("billing check code %d", env.Code)
		}
		if len(env.Data) > 0 && env.Data[0] == '{' {
			var wrapped cdkBillingCheckResp
			if json.Unmarshal(env.Data, &wrapped) == nil && (wrapped.Summary != nil || len(wrapped.Invoices) > 0) {
				return &wrapped, nil
			}
		}
	}
	var top cdkBillingCheckResp
	if json.Unmarshal(raw, &top) == nil && (top.Summary != nil || len(top.Invoices) > 0 || top.InvoiceURL != "") {
		return &top, nil
	}
	return nil, nil
}

type cdkRecoverResp struct {
	Status    string            `json:"status"`
	Message   string            `json:"message"`
	Preflight *cdkPreflightResp `json:"preflight"`
}

func (c *cdkClient) RecoverSubscription(ctx context.Context, deviceID, redemptionToken, preflightToken string) (*cdkRecoverResp, error) {
	payload := map[string]interface{}{
		"redemption_token": redemptionToken,
		"preflight_token":  preflightToken,
		"confirmed":        true,
	}
	_, env, status, err := c.doJSON(ctx, http.MethodPost, c.cdkPrefix()+"/recover-subscription", deviceID, false, payload)
	if err != nil && c.mode == "self_hosted" && status == http.StatusNotFound {
		_, env, _, err = c.doJSON(ctx, http.MethodPost, "/api/v1/cdk/recover-subscription", deviceID, false, payload)
	}
	if err != nil {
		return nil, err
	}
	var out cdkRecoverResp
	if len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, &out); err != nil {
			return nil, errors.New("解析订阅解除响应失败")
		}
	}
	return &out, nil
}

type cdkRedeemResp struct {
	ID                 int64  `json:"id"`
	OrderID            int64  `json:"order_id"`
	Status             string `json:"status"`
	Stage              string `json:"stage"`
	CDKStatus          string `json:"cdk_status"`
	AsyncCardSelection bool   `json:"async_card_selection"`
	Message            string `json:"message"`
}

func (c *cdkClient) Redeem(ctx context.Context, deviceID, redemptionToken, preflightToken, session, clientRequestID string) (*cdkRedeemResp, error) {
	payload := map[string]interface{}{
		"redemption_token":  redemptionToken,
		"client_request_id": clientRequestID,
	}
	if preflightToken != "" {
		payload["preflight_token"] = preflightToken
	} else {
		payload["credential"] = map[string]string{
			"mode":    "session",
			"session": session,
		}
	}
	_, env, _, err := c.doJSON(ctx, http.MethodPost, c.cdkPrefix()+"/redeem", deviceID, false, payload)
	if err != nil {
		return nil, err
	}
	var out cdkRedeemResp
	if len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, &out); err != nil {
			return nil, errors.New("解析提交充值响应失败")
		}
	}
	if out.OrderID == 0 && out.ID > 0 {
		out.OrderID = out.ID
	}
	return &out, nil
}

type cdkOrderEvent struct {
	Stage     string `json:"stage"`
	Status    string `json:"status"`
	Message   string `json:"message"`
	CreatedAt string `json:"created_at"`
}

type cdkOrderSnapshot struct {
	ID              int64           `json:"id"`
	OrderID         int64           `json:"order_id"`
	Status          string          `json:"status"`
	Stage           string          `json:"stage"`
	CDKStatus       string          `json:"cdk_status"`
	CanResubmit     *bool           `json:"can_resubmit"`
	Product         string          `json:"product"`
	Plan            string          `json:"plan"`
	PlanKey         string          `json:"plan_key"`
	PlanFlow        string          `json:"plan_flow"`
	AccountEmail    string          `json:"account_email"`
	Email           string          `json:"email"`
	CardLastFour    string          `json:"card_last_four"`
	Last4           string          `json:"last4"`
	RenewalStatus   string          `json:"renewal_status"`
	AutoRenewStatus string          `json:"auto_renew_status"`
	FailureMessage  string          `json:"failure_message"`
	ErrorMessage    string          `json:"error_message"`
	ErrorCode       string          `json:"error_code"`
	UserMessage     string          `json:"user_message"`
	Message         string          `json:"message"`
	CaptchaKind     string          `json:"captcha_kind"`
	CaptchaState    string          `json:"captcha_state"`
	CaptchaExpires  json.RawMessage `json:"captcha_expires_at"`
	CompletedAtRaw  json.RawMessage `json:"completed_at"`
}

type cdkResultResp struct {
	Order           *cdkOrderSnapshot `json:"order"`
	Events          []cdkOrderEvent   `json:"events"`
	RedemptionToken string            `json:"redemption_token"`
}

func parseResultEnvelope(env *cdkEnvelope) (*cdkResultResp, error) {
	out := &cdkResultResp{RedemptionToken: env.RedemptionToken}
	if len(env.Data) == 0 || string(env.Data) == "null" {
		return out, nil
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		return nil, errors.New("解析充值进度响应失败")
	}
	// Some endpoints place order fields directly under data instead of data.order.
	if out.Order == nil {
		var flat cdkOrderSnapshot
		if json.Unmarshal(env.Data, &flat) == nil && (flat.Status != "" || flat.ID > 0 || flat.OrderID > 0) {
			out.Order = &flat
		}
	}
	if out.Order != nil && out.Order.OrderID == 0 && out.Order.ID > 0 {
		out.Order.OrderID = out.Order.ID
	}
	return out, nil
}

func (c *cdkClient) Result(ctx context.Context, deviceID, redemptionToken string) (*cdkResultResp, error) {
	q := url.Values{}
	q.Set("token", redemptionToken)
	_, env, _, err := c.doJSON(ctx, http.MethodGet, c.cdkPrefix()+"/result?"+q.Encode(), deviceID, false, nil)
	if err != nil {
		return nil, err
	}
	return parseResultEnvelope(env)
}

func (c *cdkClient) ResultByCode(ctx context.Context, deviceID, code string) (*cdkResultResp, error) {
	if c.mode != "self_hosted" {
		return nil, &CDKAPIError{HTTPStatus: http.StatusNotFound, ErrorCode: "UNSUPPORTED", SafeMessage: "当前模式不支持按卡密查单"}
	}
	q := url.Values{}
	q.Set("code", code)
	_, env, _, err := c.doJSON(ctx, http.MethodGet, "/api/v1/public/cdk/result-by-code?"+q.Encode(), deviceID, false, nil)
	if err != nil {
		return nil, err
	}
	return parseResultEnvelope(env)
}

// OpenAPIOrder queries the authoritative ZovoCard OpenAPI endpoint when an API key is configured.
func (c *cdkClient) OpenAPIOrder(ctx context.Context, remoteOrderID int64) (*cdkResultResp, error) {
	if c.apiKey == "" || remoteOrderID <= 0 {
		return nil, nil
	}
	path := fmt.Sprintf("/openapi/v1/gpt-direct/cdk-orders/%d", remoteOrderID)
	_, env, _, err := c.doJSON(ctx, http.MethodGet, path, "", true, nil)
	if err != nil {
		return nil, err
	}
	return parseResultEnvelope(env)
}

type cdkLookupResp struct {
	Found        bool            `json:"-"`
	CDKCode      string          `json:"cdk_code"`
	Status       string          `json:"status"`
	Used         bool            `json:"used"`
	CanResubmit  bool            `json:"can_resubmit"`
	Message      string          `json:"message"`
	AccountEmail string          `json:"account_email"`
	Plan         string          `json:"plan"`
	UsedAtRaw    json.RawMessage `json:"used_at"`
	Notes        string          `json:"notes"`
}

func (c *cdkClient) LookupCDK(ctx context.Context, code string) (*cdkLookupResp, error) {
	if c.mode != "self_hosted" {
		return nil, nil
	}
	q := url.Values{}
	q.Set("code", code)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/v1/lookup/cdk?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, &CDKAPIError{SafeMessage: "无法连接代充服务查询卡密状态", Retryable: true}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	// Self-hosted site returns 404 when a CDK has never been redeemed/recorded there yet.
	if resp.StatusCode == http.StatusNotFound {
		return &cdkLookupResp{Found: false, Status: "unused", Used: false, CanResubmit: true}, nil
	}
	if resp.StatusCode >= 400 {
		var errObj struct {
			Error   string `json:"error"`
			Msg     string `json:"msg"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(raw, &errObj)
		return nil, &CDKAPIError{
			HTTPStatus:  resp.StatusCode,
			SafeMessage: sanitizeUpstreamMessage("", firstNonEmpty(errObj.Msg, errObj.Message, errObj.Error), resp.StatusCode),
			Retryable:   resp.StatusCode >= 500,
		}
	}
	var out cdkLookupResp
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, errors.New("解析卡密状态失败")
	}
	// If wrapped inside {"code":0,"data":{...}}, unwrap cleanly too.
	if out.Status == "" {
		var env cdkEnvelope
		if json.Unmarshal(raw, &env) == nil && len(env.Data) > 0 {
			_ = json.Unmarshal(env.Data, &out)
		}
	}
	out.Found = true
	return &out, nil
}

type cdkNativeCaptchaParams struct {
	PaymentIntentID string          `json:"paymentIntentId"`
	PublishableKey  string          `json:"publishableKey"`
	ClientSecret    string          `json:"clientSecret"`
	Last4           string          `json:"last4"`
	ExpiresAtRaw    json.RawMessage `json:"expiresAt"`
	ExpiresAtMS     int64           `json:"expires_at_ms"`
}

func (c *cdkClient) NativeCaptchaParams(ctx context.Context, deviceID, redemptionToken string) (*cdkNativeCaptchaParams, error) {
	q := url.Values{}
	q.Set("token", redemptionToken)
	_, env, _, err := c.doJSON(ctx, http.MethodGet, c.cdkPrefix()+"/native-captcha/params?"+q.Encode(), deviceID, false, nil)
	if err != nil {
		return nil, err
	}
	var out cdkNativeCaptchaParams
	if len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, &out); err != nil {
			return nil, errors.New("解析安全验证参数失败")
		}
	}
	if out.ExpiresAtMS == 0 {
		if t := parseFlexibleTime(out.ExpiresAtRaw); t != nil {
			out.ExpiresAtMS = t.UnixMilli()
		}
	}
	return &out, nil
}

type cdkNativeCaptchaComplete struct {
	Status       string `json:"status"`
	Stage        string `json:"stage"`
	Granted      bool   `json:"granted"`
	RetryAllowed bool   `json:"retry_allowed"`
	AttemptsLeft int    `json:"attempts_left"`
	Exhausted    bool   `json:"exhausted"`
	Expired      bool   `json:"expired"`
	UserMessage  string `json:"user_message"`
}

func (c *cdkClient) NativeCaptchaComplete(ctx context.Context, deviceID, redemptionToken string) (*cdkNativeCaptchaComplete, error) {
	_, env, _, err := c.doJSON(ctx, http.MethodPost, c.cdkPrefix()+"/native-captcha/complete", deviceID, false, map[string]string{
		"token": redemptionToken,
	})
	if err != nil {
		return nil, err
	}
	var out cdkNativeCaptchaComplete
	if len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, &out); err != nil {
			return nil, errors.New("解析验证提交响应失败")
		}
	}
	return &out, nil
}
