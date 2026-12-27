package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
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
		case strings.Contains(s, "gemini") || strings.Contains(s, "google") || strings.HasPrefix(s, "ai_"):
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
	HTTPStatus           int
	Code                 int
	ErrorCode            string
	ReasonCode           string
	BlockingCode         string
	AccountSummary       json.RawMessage
	SafeMessage          string
	Retryable            bool
	MerchantFundingAlert bool
}

func (e *CDKAPIError) Error() string {
	if e.SafeMessage != "" {
		return e.SafeMessage
	}
	return "站内兑换服务暂时不可用，请稍后重试"
}

var (
	urlPattern             = regexp.MustCompile(`(?i)https?://[^\s"'<>]+`)
	longSecretPattern      = regexp.MustCompile(`(?i)(Bearer\s+[A-Za-z0-9._-]+|sk-[A-Za-z0-9_-]{12,}|eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9._-]+)`)
	internalFundingPattern = regexp.MustCompile(
		`(?i)(可用余额|余额不足|平台余额|账户余额|商户余额|卡主余额|主账户余额|子账户余额|卡内余额|` +
			`资金授权|cdk\s*资金|注资|额度上限|资金上限|资金占用|资金不足|服务费不足|保证金|` +
			`无可用卡|卡池|选卡失败|开卡失败|发卡渠道|所有者资金|` +
			`insufficient\s+(?:spendable\s+)?(?:balance|funds?)|` +
			`funding\s+(?:cap|limit|auth|authorization|hold|insufficient|failed)|` +
			`cdk\s+funding|owner\s+(?:balance|funding)|spendable\s+balance|card\s+pool|no\s+available\s+card)`,
	)
)

const customerChannelBusyMessage = "当前充值通道暂时繁忙，请稍后重试或联系店主"

func isInternalMerchantFundingMessage(raw string) bool {
	return internalFundingPattern.MatchString(strings.TrimSpace(raw))
}

func isInternalMerchantFundingError(errorCode, raw string) bool {
	if isInternalMerchantFundingMessage(raw) {
		return true
	}
	code := strings.ToUpper(strings.TrimSpace(errorCode))
	if code == "" {
		return false
	}
	switch code {
	case "INSUFFICIENT_BALANCE", "INSUFFICIENT_FUNDS", "OWNER_BALANCE_LOW",
		"FUNDING_INSUFFICIENT", "FUNDING_CAP", "FUNDING_LIMIT", "FUNDING_AUTH_FAILED",
		"CDK_FUNDING_FAILED", "NO_AVAILABLE_CARD", "CARD_POOL_EMPTY", "CARD_ISSUE_FAILED":
		return true
	}
	return strings.Contains(code, "FUNDING") ||
		strings.Contains(code, "CARD_POOL") ||
		strings.Contains(code, "INSUFFICIENT_BALANCE") ||
		strings.Contains(code, "INSUFFICIENT_FUND") ||
		strings.Contains(code, "NO_AVAILABLE_CARD")
}

func isCDKLockedForRetry(cdkStatus string) bool {
	switch strings.ToLower(strings.TrimSpace(cdkStatus)) {
	case "used", "consumed", "disabled", "expired", "review", "frozen":
		return true
	default:
		return false
	}
}

// sanitizeOptionalUpstreamText strips URLs, secrets, and upstream domain names from
// non-error informational text. Unlike sanitizeUpstreamMessage, it returns "" when raw is empty.
func sanitizeOptionalUpstreamText(raw string) string {
	msg := strings.TrimSpace(raw)
	if msg == "" {
		return ""
	}
	if isInternalMerchantFundingMessage(msg) {
		return customerChannelBusyMessage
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
		return ""
	}
	runes := []rune(msg)
	if len(runes) > 180 {
		msg = string(runes[:180]) + "…"
	}
	return msg
}

func sanitizeUpstreamMessage(errorCode, raw string, status int) string {
	code := strings.ToUpper(strings.TrimSpace(errorCode))
	switch code {
	case "CDK_NOT_FOUND", "NOT_FOUND", "CDK_INVALID_REQUEST":
		return "该卡密暂未被代充服务识别，请核对商品配置或联系店主"
	case "CDK_LOOKUP_NOT_FOUND", "CDK_ORDER_NOT_FOUND", "ORDER_NOT_FOUND":
		return "暂未查询到该卡密的兑换记录"
	case "CDK_ALREADY_USED", "CDK_CONSUMED", "ALREADY_USED":
		return "该卡密已使用，无法重复兑换"
	case "CDK_DISABLED", "DISABLED", "DIRECT_PRODUCT_DISABLED":
		return "该卡密或对应直充商品已停用，请联系店主处理"
	case "CDK_EXPIRED", "EXPIRED":
		return "该卡密已过期，请联系店主处理"
	case "CDK_IN_USE", "CDK_PROCESSING", "CDK_RESERVED", "ORDER_IN_PROGRESS", "CDK_UNAVAILABLE":
		return "该卡密已有正在处理中的充值任务或已使用，请点击刷新状态查看最新进度"
	case "TOKEN_EXPIRED", "REDEMPTION_TOKEN_EXPIRED", "INVALID_TOKEN",
		"CDK_SESSION_REQUIRED", "CDK_SESSION_INVALID", "CDK_SESSION_EXPIRED",
		"CDK_QUERY_SESSION_INVALID", "TOKEN_REQUIRED", "REDEMPTION_TOKEN_REQUIRED", "REDEMPTION_SESSION_INVALID":
		return "兑换会话已过期，请点击重新验码后再试"
	case "PREFLIGHT_EXPIRED", "PREFLIGHT_TOKEN_EXPIRED", "INVALID_PREFLIGHT_TOKEN",
		"PREFLIGHT_REQUIRED", "PREFLIGHT_VERIFICATION_MISSING", "PREFLIGHT_SUPERSEDED", "PREFLIGHT_MISMATCH", "PREFLIGHT_ALREADY_USED":
		return "账号预检已过期或失效，请重新执行安全检查"
	case "PREFLIGHT_UNSUPPORTED", "PREFLIGHT_NOT_ALLOWED":
		return "当前商品无需预检，可直接提交充值"
	case "PREFLIGHT_ACCOUNT_BLOCKED":
		return "目标账号当前不满足该套餐的充值条件，请核对账号订阅状态"
	case "DEVICE_MISMATCH", "SESSION_MISMATCH", "REDEMPTION_TOKEN_MISMATCH", "CDK_QUERY_FORBIDDEN":
		return "兑换会话校验不匹配，请点击重新验码"
	case "IDEMPOTENCY_CONFLICT", "CDK_REQUEST_CONFLICT":
		return "检测到重复提交参数不一致，请先刷新当前兑换状态"
	case "SUBSCRIPTION_ACTIVE", "ALREADY_SUBSCRIBED", "GPT_PLAN_ALREADY_ACTIVE":
		return "目标账号当前已有有效会员订阅，请更换未订阅账号或等待到期"
	case "GPT_CREDIT_REQUIRES_SUBSCRIPTION":
		return "该额度套餐仅支持已有有效订阅的目标账号"
	case "GPT_RENEW_TARGET_NOT_PRO", "GPT_RENEW_SUBSCRIPTION_EXPIRED":
		return "目标账号当前套餐状态不符合续费条件，请核对后重试"
	case "SUBSCRIPTION_RECOVERY_REQUIRED":
		return "目标账号处于订阅宽限期，请先确认解除原订阅后再充值"
	case "INVALID_SESSION", "SESSION_EXPIRED", "INVALID_CREDENTIAL", "AUTH_FAILED", "UNAUTHORIZED",
		"GPT_SESSION_INVALID", "GPT_SESSION_EXPIRED", "CLAUDE_SESSION_INVALID", "BILLING_INVALID_CREDENTIAL":
		return "账号凭据无效或已过期，请重新登录目标官网并获取最新凭据"
	case "GEMINI_CREDENTIAL_INVALID":
		return "Google 登录 Cookie 无效或已失效，请先在浏览器登录目标 Google 账号并使用插件重新复制"
	case "GEMINI_PREFLIGHT_UNAVAILABLE", "PREFLIGHT_UNAVAILABLE":
		return "预检服务暂时不可用，请稍后重试"
	case "INSUFFICIENT_BALANCE", "INSUFFICIENT_FUNDS", "BALANCE_INSUFFICIENT",
		"SPENDABLE_BALANCE_INSUFFICIENT", "OWNER_BALANCE_INSUFFICIENT",
		"FUNDING_INSUFFICIENT", "FUNDING_CAP_EXCEEDED", "FUNDING_LIMIT_EXCEEDED",
		"FUNDING_AUTH_FAILED", "FUNDING_FAILED", "CDK_FUNDING_INSUFFICIENT", "CDK_FUNDING_CAP_EXCEEDED",
		"NO_AVAILABLE_CARD", "CARD_POOL_EMPTY", "CHANNEL_BUSY",
		"CHANNEL_UNAVAILABLE", "CDK_SERVICE_UNAVAILABLE", "UPSTREAM_UNAVAILABLE":
		return customerChannelBusyMessage
	case "RATE_LIMITED", "TOO_MANY_REQUESTS", "CDK_RATE_LIMITED":
		return "操作过于频繁，请稍等几秒再试"
	case "CAPTCHA_EXPIRED":
		return "本次 3DS 安全验证已超时，请等待任务刷新状态，切勿继续提交验证弹窗"
	}
	if code != "" && (strings.HasPrefix(code, "CARD_") || strings.Contains(code, "FUNDING") || strings.Contains(code, "BALANCE")) {
		return customerChannelBusyMessage
	}

	if msg := sanitizeOptionalUpstreamText(raw); msg != "" {
		return msg
	}
	if status == http.StatusTooManyRequests {
		return "操作过于频繁，请稍等几秒再试"
	}
	if status == http.StatusNotFound {
		return "代充服务接口返回 404，请联系店主核对代充地址配置"
	}
	if status >= 500 {
		return "代充服务暂时繁忙，请稍后重试"
	}
	return "兑换请求未通过，请核对卡密与账号信息后重试"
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
	return "/api/v1/cdk"
}

type cdkEnvelope struct {
	CodeRaw           json.RawMessage `json:"code"`
	Msg               flexString      `json:"msg"`
	Message           flexString      `json:"message"`
	ErrorRaw          json.RawMessage `json:"error"`
	ErrorCode         flexString      `json:"error_code"`
	ReasonCode        flexString      `json:"reason_code"`
	Data              json.RawMessage `json:"data"`
	Warnings          json.RawMessage `json:"warnings"`
	CDKCode           flexString      `json:"cdk_code"`
	RedemptionToken   flexString      `json:"redemption_token"`
	HasSessionBinding flexBool        `json:"has_session_binding"`
}

func mergeCookieHeader(existing string, incoming []*http.Cookie) string {
	if len(incoming) == 0 {
		return strings.TrimSpace(existing)
	}
	order := make([]string, 0, len(incoming)+4)
	values := make(map[string]string, len(incoming)+4)
	for _, part := range strings.Split(existing, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		eq := strings.IndexByte(part, '=')
		if eq <= 0 {
			continue
		}
		name := strings.TrimSpace(part[:eq])
		val := strings.TrimSpace(part[eq+1:])
		if name == "" {
			continue
		}
		if _, seen := values[name]; !seen {
			order = append(order, name)
		}
		values[name] = val
	}
	for _, ck := range incoming {
		name := strings.TrimSpace(ck.Name)
		if name == "" {
			continue
		}
		if ck.MaxAge < 0 || (ck.Value == "" && !ck.Expires.IsZero() && ck.Expires.Before(time.Now())) {
			delete(values, name)
			continue
		}
		if _, seen := values[name]; !seen {
			order = append(order, name)
		}
		values[name] = ck.Value
	}
	parts := make([]string, 0, len(order))
	for _, name := range order {
		if val, ok := values[name]; ok {
			parts = append(parts, name+"="+val)
		}
	}
	return strings.Join(parts, "; ")
}

func parseEnvelopeCode(raw json.RawMessage) (num int, hasNum bool, strCode string) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return 0, false, ""
	}
	if strings.HasPrefix(s, `"`) {
		var str string
		if json.Unmarshal(raw, &str) == nil {
			return 0, false, strings.TrimSpace(str)
		}
		return 0, false, ""
	}
	var n int
	if json.Unmarshal(raw, &n) == nil {
		return n, true, ""
	}
	return 0, false, ""
}

func (c *cdkClient) doJSON(ctx context.Context, method, path, deviceID, cookie string, useAPIKey bool, body interface{}) ([]byte, []byte, *cdkEnvelope, string, int, error) {
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, nil, nil, cookie, 0, err
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return nil, nil, nil, cookie, 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if deviceID != "" {
		req.Header.Set("X-Redemption-Device", deviceID)
	}
	if strings.TrimSpace(cookie) != "" {
		req.Header.Set("Cookie", strings.TrimSpace(cookie))
	}
	if useAPIKey && c.apiKey != "" {
		req.Header.Set("X-API-Key", c.apiKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, nil, nil, cookie, 0, &CDKAPIError{
			SafeMessage: "无法连接代充服务，请稍后重试",
			Retryable:   true,
		}
	}
	defer resp.Body.Close()
	nextCookie := mergeCookieHeader(cookie, resp.Cookies())
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, nil, nil, nextCookie, resp.StatusCode, &CDKAPIError{
			HTTPStatus:  resp.StatusCode,
			SafeMessage: "读取代充服务响应失败，请稍后重试",
			Retryable:   true,
		}
	}

	var env cdkEnvelope
	_ = json.Unmarshal(raw, &env)
	codeNum, hasCodeNum, codeStr := parseEnvelopeCode(env.CodeRaw)
	rawErrMsg := firstNonEmpty(string(env.Msg), string(env.Message))
	errCode := firstNonEmpty(string(env.ErrorCode), codeStr)
	reasonCode := strings.TrimSpace(string(env.ReasonCode))
	blockingCode := ""
	var accountSummary json.RawMessage
	hasErrorField := false

	// Support both flat string `"error": "..."` and nested `"error": {"code":"...","message":"..."}` (cdk.popopu.cc).
	// Ignore benign falsy/empty values like `"error": false`, `"error": 0`, `"error": []`, or `"error": {}`.
	errRawTrim := strings.TrimSpace(string(env.ErrorRaw))
	if errRawTrim != "" && errRawTrim != "null" && errRawTrim != `""` && errRawTrim != "false" && errRawTrim != "0" && errRawTrim != "[]" && errRawTrim != "{}" {
		if strings.HasPrefix(errRawTrim, `"`) {
			var s string
			if json.Unmarshal(env.ErrorRaw, &s) == nil && strings.TrimSpace(s) != "" {
				hasErrorField = true
				rawErrMsg = firstNonEmpty(rawErrMsg, s)
			}
		} else if strings.HasPrefix(errRawTrim, "{") {
			hasErrorField = true
			var errObj struct {
				Code           flexString      `json:"code"`
				Message        flexString      `json:"message"`
				Msg            flexString      `json:"msg"`
				ReasonCode     flexString      `json:"reason_code"`
				UpstreamCode   flexString      `json:"upstream_code"`
				BlockingCode   flexString      `json:"blocking_code"`
				AccountSummary json.RawMessage `json:"account_summary"`
			}
			if json.Unmarshal(env.ErrorRaw, &errObj) == nil {
				errCode = firstNonEmpty(errCode, string(errObj.Code), string(errObj.ReasonCode))
				reasonCode = firstNonEmpty(reasonCode, string(errObj.ReasonCode))
				rawErrMsg = firstNonEmpty(rawErrMsg, string(errObj.Message), string(errObj.Msg))
				blockingCode = strings.TrimSpace(string(errObj.BlockingCode))
				if len(errObj.AccountSummary) > 0 && string(errObj.AccountSummary) != "null" {
					accountSummary = errObj.AccountSummary
				}
			}
		} else if errRawTrim == "true" {
			hasErrorField = true
		}
	}

	// Extract nested error_code inside data if present.
	if errCode == "" && isJSONObject(env.Data) {
		var nested struct {
			ErrorCode flexString `json:"error_code"`
			Message   flexString `json:"message"`
			Msg       flexString `json:"msg"`
		}
		if json.Unmarshal(env.Data, &nested) == nil {
			if nested.ErrorCode != "" {
				errCode = string(nested.ErrorCode)
			}
			if rawErrMsg == "" {
				rawErrMsg = firstNonEmpty(string(nested.Message), string(nested.Msg))
			}
		}
	}

	if resp.StatusCode >= 400 || hasErrorField || (hasCodeNum && codeNum != 0 && codeNum != 200) {
		effectiveCode := firstNonEmpty(errCode, reasonCode)
		if strings.EqualFold(effectiveCode, "upstream_error") && reasonCode != "" {
			effectiveCode = reasonCode
		}
		cleanPath := path
		if idx := strings.IndexByte(cleanPath, '?'); idx >= 0 {
			cleanPath = cleanPath[:idx]
		}
		log.Printf("[cdk] upstream error method=%s path=%s status=%d code=%s reason=%s", method, cleanPath, resp.StatusCode, effectiveCode, reasonCode)
		return raw, nil, &env, nextCookie, resp.StatusCode, &CDKAPIError{
			HTTPStatus:           resp.StatusCode,
			Code:                 codeNum,
			ErrorCode:            effectiveCode,
			ReasonCode:           reasonCode,
			BlockingCode:         blockingCode,
			AccountSummary:       accountSummary,
			SafeMessage:          sanitizeUpstreamMessage(effectiveCode, rawErrMsg, resp.StatusCode),
			Retryable:            resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests,
			MerchantFundingAlert: isInternalMerchantFundingError(effectiveCode, rawErrMsg),
		}
	}

	// Unwrap {"code":0,"data":{...}} envelopes while supporting flat top-level JSON responses (cdk.popopu.cc).
	trimmedRaw := bytes.TrimSpace(raw)
	if len(trimmedRaw) > 0 && !json.Valid(trimmedRaw) {
		return raw, nil, &env, nextCookie, resp.StatusCode, &CDKAPIError{
			HTTPStatus:  resp.StatusCode,
			SafeMessage: "代充服务返回了非 JSON 响应，请联系店主检查代充地址配置",
			Retryable:   true,
		}
	}
	payload := trimmedRaw
	if isJSONObject(env.Data) && (hasCodeNum || codeStr != "" || env.Msg != "" || env.RedemptionToken == "") {
		// Unwrap standard envelopes ({"code":0,"data":{...}}) or pure {"data":{...}} wrappers
		// when top-level does not already carry flat redemption fields.
		if hasCodeNum || codeStr != "" || env.Msg != "" {
			payload = bytes.TrimSpace(env.Data)
		} else {
			var probe map[string]json.RawMessage
			if json.Unmarshal(trimmedRaw, &probe) == nil {
				_, hasOrder := probe["order"]
				_, hasStatus := probe["status"]
				_, hasPreflight := probe["preflight_token"]
				_, hasCDKCode := probe["cdk_code"]
				if !hasOrder && !hasStatus && !hasPreflight && !hasCDKCode {
					payload = bytes.TrimSpace(env.Data)
				}
			}
		}
	}
	return raw, payload, &env, nextCookie, resp.StatusCode, nil
}

// ============ Tolerant JSON field decoders for upstream self-hosted / ZovoCard APIs ============

type flexString string

func (s *flexString) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*s = ""
		return nil
	}
	if trimmed[0] == '"' {
		var str string
		if err := json.Unmarshal(trimmed, &str); err == nil {
			*s = flexString(str)
		}
		return nil
	}
	if trimmed[0] == '{' || trimmed[0] == '[' {
		// Ignore nested objects/arrays gracefully instead of aborting the whole struct unmarshal.
		*s = ""
		return nil
	}
	*s = flexString(string(trimmed))
	return nil
}

func (s flexString) String() string { return string(s) }

type flexInt64 int64

func (n *flexInt64) UnmarshalJSON(data []byte) error {
	*n = flexInt64(parseFlexibleInt64(data))
	return nil
}

type flexInt int

func (n *flexInt) UnmarshalJSON(data []byte) error {
	*n = flexInt(parseFlexibleInt64(data))
	return nil
}

type flexFloat64 float64

func (f *flexFloat64) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*f = 0
		return nil
	}
	if trimmed[0] == '"' {
		var str string
		if json.Unmarshal(trimmed, &str) == nil {
			if v, err := strconv.ParseFloat(strings.TrimSpace(str), 64); err == nil {
				*f = flexFloat64(v)
			}
		}
		return nil
	}
	if v, err := strconv.ParseFloat(string(trimmed), 64); err == nil {
		*f = flexFloat64(v)
	}
	return nil
}

type flexBool bool

func (b *flexBool) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*b = false
		return nil
	}
	switch strings.ToLower(strings.Trim(string(trimmed), `"`)) {
	case "true", "1", "yes":
		*b = true
	default:
		*b = false
	}
	return nil
}

func flexBoolPtr(v *flexBool) *bool {
	if v == nil {
		return nil
	}
	b := bool(*v)
	return &b
}

func isJSONObject(raw json.RawMessage) bool {
	t := bytes.TrimSpace(raw)
	return len(t) > 0 && t[0] == '{'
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
	RedemptionToken flexString      `json:"redemption_token"`
	Token           flexString      `json:"token"`
	ExpiresAtRaw    json.RawMessage `json:"expires_at"`
	ExpiresIn       flexInt64       `json:"expires_in"`
	Plan            flexString      `json:"plan"`
	PlanKey         flexString      `json:"plan_key"`
	PlanFlow        flexString      `json:"plan_flow"`
	Product         flexString      `json:"product"`
	ProductType     flexString      `json:"product_type"`
	FundingCapMinor flexInt64       `json:"funding_cap_minor"`
	CDKStatus       flexString      `json:"cdk_status"`
	Status          flexString      `json:"status"`
	OrderID         flexInt64       `json:"order_id"`
	Notice          flexString      `json:"notice"`
	SessionCookie   string          `json:"-"`
}

func (c *cdkClient) Preview(ctx context.Context, deviceID, cookie, code string) (*cdkPreviewResp, error) {
	_, payload, env, nextCookie, _, err := c.doJSON(ctx, http.MethodPost, c.cdkPrefix()+"/preview", deviceID, cookie, false, map[string]string{
		"code": code,
	})
	if err != nil {
		return nil, err
	}
	var out cdkPreviewResp
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &out); err != nil {
			log.Printf("[cdk] preview unmarshal failed: %v", err)
			return nil, errors.New("解析验码响应失败")
		}
	}
	if out.RedemptionToken == "" {
		out.RedemptionToken = flexString(firstNonEmpty(string(out.Token), string(env.RedemptionToken)))
	}
	out.SessionCookie = nextCookie
	return &out, nil
}

type cdkPromotionInfo struct {
	Kind            flexString `json:"kind"`
	Eligible        *flexBool  `json:"eligible"`
	DiscountPercent flexInt    `json:"discount_percent"`
	AmountMinor     flexInt64  `json:"amount_minor"`
	ListAmountMinor flexInt64  `json:"list_amount_minor"`
	Currency        flexString `json:"currency"`
	AmountEstimated flexBool   `json:"amount_estimated"`
	Reason          flexString `json:"reason"`
	Message         flexString `json:"message"`
}

type cdkPlanQuote struct {
	Country              flexString  `json:"country"`
	Currency             flexString  `json:"currency"`
	Plan                 flexString  `json:"plan"`
	AmountMinor          flexInt64   `json:"amountMinor"`
	AmountMinorSnake     flexInt64   `json:"amount_minor"`
	AmountMajor          flexFloat64 `json:"amountMajor"`
	AmountMajorSnake     flexFloat64 `json:"amount_major"`
	ListAmountMinor      flexInt64   `json:"listAmountMinor"`
	ListAmountMinorSnake flexInt64   `json:"list_amount_minor"`
	Discounted           flexBool    `json:"discounted"`
	MinorUnitExponent    *flexInt    `json:"minorUnitExponent"`
	MinorUnitExpSnake    *flexInt    `json:"minor_unit_exponent"`
}

type cdkPaymentMethodInfo struct {
	Brand    flexString `json:"brand"`
	CardType flexString `json:"card_brand"`
	Last4    flexString `json:"last4"`
	LastFour flexString `json:"last_four"`
	ExpMonth flexInt    `json:"exp_month"`
	ExpYear  flexInt    `json:"exp_year"`
	Label    flexString `json:"label"`
}

type cdkSubscriptionSummary struct {
	AccountID              flexString      `json:"account_id"`
	MaskedAccount          flexString      `json:"masked_account"`
	PlanType               flexString      `json:"plan_type"`
	Plan                   flexString      `json:"plan"`
	SubscriptionPlan       flexString      `json:"subscription_plan"`
	Status                 flexString      `json:"status"`
	HasActiveSubscription  *flexBool       `json:"has_active_subscription"`
	WillRenew              *flexBool       `json:"will_renew"`
	AutoRenew              *flexBool       `json:"auto_renew"`
	CancelAtPeriodEnd      *flexBool       `json:"cancel_at_period_end"`
	ExpiresAtRaw           json.RawMessage `json:"expires_at"`
	ActiveUntilRaw         json.RawMessage `json:"active_until"`
	PeriodEndRaw           json.RawMessage `json:"period_end"`
	CurrentPeriodEndRaw    json.RawMessage `json:"current_period_end"`
	RenewsAtRaw            json.RawMessage `json:"renews_at"`
	CancelsAtRaw           json.RawMessage `json:"cancels_at"`
	BillingCurrency        flexString      `json:"billing_currency"`
	BillingPeriod          flexString      `json:"billing_period"`
	PurchaseOriginPlatform flexString      `json:"purchase_origin_platform"`
	OriginPlatform         flexString      `json:"origin_platform"`
	SubscriptionSource     flexString      `json:"subscription_source"`
	Source                 flexString      `json:"source"`
	Processor              flexString      `json:"processor"`
	IsDelinquent           *flexBool       `json:"is_delinquent"`
	LastPaymentAtRaw       json.RawMessage `json:"last_payment_at"`
	LastPaymentAmountMinor flexInt64       `json:"last_payment_amount_minor"`
	LastPaymentCurrency    flexString      `json:"last_payment_currency"`
	LastPaymentStatus      flexString      `json:"last_payment_status"`
}

func parseFlexibleInt64(raw json.RawMessage) int64 {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" || s == `""` {
		return 0
	}
	if strings.HasPrefix(s, `"`) {
		var str string
		if json.Unmarshal(raw, &str) == nil {
			str = strings.TrimSpace(str)
			if n, err := strconv.ParseInt(str, 10, 64); err == nil {
				return n
			}
			if f, err := strconv.ParseFloat(str, 64); err == nil {
				return int64(f)
			}
		}
		return 0
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return int64(f)
	}
	return 0
}

type cdkBillingInvoice struct {
	ID                flexString      `json:"id"`
	Number            flexString      `json:"number"`
	Status            flexString      `json:"status"`
	Paid              flexBool        `json:"paid"`
	Currency          flexString      `json:"currency"`
	TotalRaw          json.RawMessage `json:"total"`
	AmountPaidRaw     json.RawMessage `json:"amount_paid"`
	AmountMinorRaw    json.RawMessage `json:"amount_minor"`
	MinorUnitExpRaw   json.RawMessage `json:"minor_unit_exponent"`
	CreatedRaw        json.RawMessage `json:"created"`
	CreatedAtRaw      json.RawMessage `json:"created_at"`
	PaidAtRaw         json.RawMessage `json:"paid_at"`
	Description       flexString      `json:"description"`
	HostedInvoiceURL  flexString      `json:"hosted_invoice_url"`
	InvoicePDF        flexString      `json:"invoice_pdf"`
}

type cdkBillingCheckResp struct {
	Summary    *cdkSubscriptionSummary `json:"summary"`
	Invoices   []cdkBillingInvoice     `json:"invoices"`
	InvoiceURL flexString              `json:"invoice_url"`
}

type cdkEligibility struct {
	Allowed      *flexBool  `json:"allowed"`
	Purpose      flexString `json:"purpose"`
	BlockingCode flexString `json:"blocking_code"`
	CurrentPlan  flexString `json:"current_plan"`
	CurrentState flexString `json:"current_state"`
	TargetPlan   flexString `json:"target_plan"`
	Source       flexString `json:"source"`
}

type cdkPreflightResp struct {
	PreflightToken               flexString                  `json:"preflight_token"`
	PreflightTokenCamel          flexString                  `json:"preflightToken"`
	PreflightExpiresAtRaw        json.RawMessage             `json:"preflight_expires_at"`
	PreflightExpiresCamel        json.RawMessage             `json:"preflightExpiresAt"`
	ExpiresAtRaw                 json.RawMessage             `json:"expires_at"`
	Eligible                     *flexBool                   `json:"eligible"`
	Available                    *flexBool                   `json:"available"`
	CanRedeem                    *flexBool                   `json:"can_redeem"`
	CanRedeemCamel               *flexBool                   `json:"canRedeem"`
	EligibilityRaw               json.RawMessage             `json:"eligibility"`
	Eligibility                  *cdkEligibility             `json:"-"`
	AccountEmail                 flexString                  `json:"account_email"`
	AccountEmailCamel            flexString                  `json:"accountEmail"`
	MaskedAccount                flexString                  `json:"masked_account"`
	Account                      flexString                  `json:"account"`
	Email                        flexString                  `json:"email"`
	CurrentPlan                  flexString                  `json:"current_plan"`
	CurrentPlanCamel             flexString                  `json:"currentPlan"`
	PlanType                     flexString                  `json:"plan_type"`
	PlanTypeCamel                flexString                  `json:"planType"`
	SubscriptionStatus           flexString                  `json:"subscription_status"`
	SubscriptionStatusCamel      flexString                  `json:"subscriptionStatus"`
	HasActiveSubscription        *flexBool                   `json:"has_active_subscription"`
	WillRenew                    *flexBool                   `json:"will_renew"`
	AutoRenew                    *flexBool                   `json:"auto_renew"`
	CancelAtPeriodEnd            *flexBool                   `json:"cancel_at_period_end"`
	ActiveUntilRaw               json.RawMessage             `json:"active_until"`
	PeriodEndRaw                 json.RawMessage             `json:"period_end"`
	CurrentPeriodEndRaw          json.RawMessage             `json:"current_period_end"`
	PlanExpiresAtRaw             json.RawMessage             `json:"plan_expires_at"`
	RenewsAtRaw                  json.RawMessage             `json:"renews_at"`
	CancelsAtRaw                 json.RawMessage             `json:"cancels_at"`
	PurchaseOriginPlatform       flexString                  `json:"purchase_origin_platform"`
	SubscriptionSource           flexString                  `json:"subscription_source"`
	IsDelinquent                 *flexBool                   `json:"is_delinquent"`
	LastPaymentAtRaw             json.RawMessage             `json:"last_payment_at"`
	LastPaymentAmountMinor       flexInt64                   `json:"last_payment_amount_minor"`
	LastPaymentCurrency          flexString                  `json:"last_payment_currency"`
	LastPaymentStatus            flexString                  `json:"last_payment_status"`
	PaymentMethodRaw             json.RawMessage             `json:"payment_method"`
	PaymentMethodCamelRaw        json.RawMessage             `json:"paymentMethod"`
	DefaultPaymentMethodRaw      json.RawMessage             `json:"default_payment_method"`
	DefaultCardRaw               json.RawMessage             `json:"default_card"`
	PaymentMethod                *cdkPaymentMethodInfo       `json:"-"`
	PaymentMethodText            flexString                  `json:"payment_method_label"`
	PaymentCountry               flexString                  `json:"payment_country"`
	PaymentCurrency              flexString                  `json:"payment_currency"`
	BlockingReason               flexString                  `json:"blocking_reason"`
	BlockingReasonCamel          flexString                  `json:"blockingReason"`
	QuoteError                   flexString                  `json:"quote_error"`
	QuoteErrorCamel              flexString                  `json:"quoteError"`
	PromotionsRaw                json.RawMessage             `json:"promotions"`
	QuotesRaw                    json.RawMessage             `json:"quotes"`
	Promotions                   map[string]cdkPromotionInfo `json:"-"`
	Quotes                       map[string]cdkPlanQuote     `json:"-"`
	SubscriptionRaw              json.RawMessage             `json:"subscription"`
	SubscriptionInfoRaw          json.RawMessage             `json:"subscription_info"`
	Subscription                 *cdkSubscriptionSummary     `json:"-"`
	SubscriptionInfo             *cdkSubscriptionSummary     `json:"-"`
	SubscriptionRecoveryRequired flexBool                    `json:"subscription_recovery_required"`
	RecoveryMessage              flexString                  `json:"recovery_message"`
	WarningsRaw                  json.RawMessage             `json:"warnings"`
	TopWarningsRaw               json.RawMessage             `json:"-"`
	Summary                      flexString                  `json:"summary"`
	Message                      flexString                  `json:"message"`
	SessionCookie                string                      `json:"-"`
}

func (pf *cdkPreflightResp) hydrateNested() {
	if isJSONObject(pf.EligibilityRaw) {
		var el cdkEligibility
		if json.Unmarshal(pf.EligibilityRaw, &el) == nil {
			pf.Eligibility = &el
		}
	}
	for _, raw := range []json.RawMessage{pf.PaymentMethodRaw, pf.PaymentMethodCamelRaw, pf.DefaultPaymentMethodRaw, pf.DefaultCardRaw} {
		t := bytes.TrimSpace(raw)
		if len(t) == 0 || bytes.Equal(t, []byte("null")) {
			continue
		}
		if t[0] == '{' {
			var pm cdkPaymentMethodInfo
			if json.Unmarshal(t, &pm) == nil {
				pf.PaymentMethod = &pm
				break
			}
		} else if t[0] == '"' && pf.PaymentMethodText == "" {
			var s string
			if json.Unmarshal(t, &s) == nil {
				pf.PaymentMethodText = flexString(s)
			}
		}
	}
	if isJSONObject(pf.PromotionsRaw) {
		var promos map[string]cdkPromotionInfo
		if json.Unmarshal(pf.PromotionsRaw, &promos) == nil {
			pf.Promotions = promos
		}
	}
	if isJSONObject(pf.QuotesRaw) {
		var quotes map[string]cdkPlanQuote
		if json.Unmarshal(pf.QuotesRaw, &quotes) == nil {
			pf.Quotes = quotes
		}
	}
	if isJSONObject(pf.SubscriptionRaw) {
		var sub cdkSubscriptionSummary
		if json.Unmarshal(pf.SubscriptionRaw, &sub) == nil {
			pf.Subscription = &sub
		}
	}
	if isJSONObject(pf.SubscriptionInfoRaw) {
		var sub cdkSubscriptionSummary
		if json.Unmarshal(pf.SubscriptionInfoRaw, &sub) == nil {
			pf.SubscriptionInfo = &sub
		}
	}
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
				add(sanitizeOptionalUpstreamText(str))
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
				msg := firstNonEmpty(obj.Message, obj.MessageEN)
				if msg != "" {
					add(sanitizeOptionalUpstreamText(msg))
				} else if obj.Code != "" {
					add(sanitizeUpstreamMessage(obj.Code, "", 200))
				}
			}
		}
	}
	return out
}

func (c *cdkClient) Preflight(ctx context.Context, deviceID, cookie, redemptionToken, session string, includeDetails bool) (*cdkPreflightResp, error) {
	cred := map[string]interface{}{
		"mode":    "session",
		"session": session,
	}
	if includeDetails && c.mode == "self_hosted" {
		cred["include_details"] = true
	}
	payload := map[string]interface{}{
		"redemption_token": redemptionToken,
		"credential":       cred,
	}
	_, respPayload, env, nextCookie, _, err := c.doJSON(ctx, http.MethodPost, c.cdkPrefix()+"/preflight", deviceID, cookie, false, payload)
	if err != nil {
		return nil, err
	}
	var out cdkPreflightResp
	if len(respPayload) > 0 {
		if err := json.Unmarshal(respPayload, &out); err != nil {
			log.Printf("[cdk] preflight unmarshal failed: %v", err)
			return nil, errors.New("解析预检响应失败")
		}
		out.hydrateNested()
	}
	out.TopWarningsRaw = env.Warnings
	out.SessionCookie = nextCookie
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
		codeNum, hasCodeNum, _ := parseEnvelopeCode(env.CodeRaw)
		if hasCodeNum && codeNum != 0 && codeNum != 200 {
			return nil, fmt.Errorf("billing check code %d", codeNum)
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
	Status        flexString        `json:"status"`
	Message       flexString        `json:"message"`
	PreflightRaw  json.RawMessage   `json:"preflight"`
	Preflight     *cdkPreflightResp `json:"-"`
	SessionCookie string            `json:"-"`
}

func (c *cdkClient) RecoverSubscription(ctx context.Context, deviceID, cookie, redemptionToken, preflightToken string) (*cdkRecoverResp, error) {
	payload := map[string]interface{}{
		"redemption_token": redemptionToken,
		"preflight_token":  preflightToken,
		"confirmed":        true,
	}
	_, respPayload, _, nextCookie, _, err := c.doJSON(ctx, http.MethodPost, c.cdkPrefix()+"/recover-subscription", deviceID, cookie, false, payload)
	if err != nil {
		return nil, err
	}
	var out cdkRecoverResp
	if len(respPayload) > 0 {
		if err := json.Unmarshal(respPayload, &out); err != nil {
			log.Printf("[cdk] recover unmarshal failed: %v", err)
			return nil, errors.New("解析订阅解除响应失败")
		}
		if isJSONObject(out.PreflightRaw) {
			var pf cdkPreflightResp
			if json.Unmarshal(out.PreflightRaw, &pf) == nil {
				pf.hydrateNested()
				out.Preflight = &pf
			}
		}
	}
	out.SessionCookie = nextCookie
	return &out, nil
}

type cdkRedeemResp struct {
	ID                 flexInt64       `json:"id"`
	OrderID            flexInt64       `json:"order_id"`
	Status             flexString      `json:"status"`
	Stage              flexString      `json:"stage"`
	CDKStatus          flexString      `json:"cdk_status"`
	AsyncCardSelection flexBool        `json:"async_card_selection"`
	Message            flexString      `json:"message"`
	OrderRaw           json.RawMessage `json:"order"`
	SessionCookie      string          `json:"-"`
}

func (c *cdkClient) Redeem(ctx context.Context, deviceID, cookie, redemptionToken, preflightToken, session, clientRequestID string) (*cdkRedeemResp, error) {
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
	_, respPayload, _, nextCookie, _, err := c.doJSON(ctx, http.MethodPost, c.cdkPrefix()+"/redeem", deviceID, cookie, false, payload)
	if err != nil {
		return nil, err
	}
	var out cdkRedeemResp
	if len(respPayload) > 0 {
		if err := json.Unmarshal(respPayload, &out); err != nil {
			log.Printf("[cdk] redeem unmarshal failed: %v", err)
			return nil, errors.New("解析提交充值响应失败")
		}
	}
	if isJSONObject(out.OrderRaw) {
		var inner cdkRedeemResp
		if json.Unmarshal(out.OrderRaw, &inner) == nil {
			if inner.Message == "" {
				inner.Message = out.Message
			}
			if inner.Status == "" {
				inner.Status = out.Status
			}
			if inner.CDKStatus == "" {
				inner.CDKStatus = out.CDKStatus
			}
			out = inner
		}
	}
	if out.OrderID == 0 && out.ID > 0 {
		out.OrderID = out.ID
	}
	out.SessionCookie = nextCookie
	return &out, nil
}

type cdkOrderEvent struct {
	Stage         flexString `json:"stage"`
	Status        flexString `json:"status"`
	Message       flexString `json:"message"`
	PublicMessage flexString `json:"public_message,omitempty"`
	PublicCode    flexString `json:"public_code,omitempty"`
	Detail        flexString `json:"detail,omitempty"`
	CreatedAt     flexString `json:"created_at"`
}

type cdkOrderSnapshot struct {
	ID              flexInt64       `json:"id"`
	OrderID         flexInt64       `json:"order_id"`
	Status          flexString      `json:"status"`
	Stage           flexString      `json:"stage"`
	CDKStatus       flexString      `json:"cdk_status"`
	CanResubmit     *flexBool       `json:"can_resubmit"`
	Product         flexString      `json:"product"`
	Plan            flexString      `json:"plan"`
	PlanKey         flexString      `json:"plan_key"`
	PlanFlow        flexString      `json:"plan_flow"`
	AccountEmail    flexString      `json:"account_email"`
	Email           flexString      `json:"email"`
	CardLastFour    flexString      `json:"card_last_four"`
	Last4           flexString      `json:"last4"`
	RenewalStatus   flexString      `json:"renewal_status"`
	AutoRenewStatus flexString      `json:"auto_renew_status"`
	FailureMessage  flexString      `json:"failure_message"`
	ErrorMessage    flexString      `json:"error_message"`
	ErrorCode       flexString      `json:"error_code"`
	UserMessage     flexString      `json:"user_message"`
	Message         flexString      `json:"message"`
	CaptchaKind     flexString      `json:"captcha_kind"`
	CaptchaState    flexString      `json:"captcha_state"`
	CaptchaExpires  json.RawMessage `json:"captcha_expires_at"`
	CompletedAtRaw  json.RawMessage `json:"completed_at"`
}

type cdkResultResp struct {
	OrderRaw        json.RawMessage   `json:"order"`
	EventsRaw       json.RawMessage   `json:"events"`
	Order           *cdkOrderSnapshot `json:"-"`
	Events          []cdkOrderEvent   `json:"-"`
	RedemptionToken flexString        `json:"redemption_token"`
	SessionCookie   string            `json:"-"`
}

func parseResultPayload(payload []byte, env *cdkEnvelope) (*cdkResultResp, error) {
	out := &cdkResultResp{}
	if env != nil {
		out.RedemptionToken = flexString(env.RedemptionToken)
	}
	if len(payload) == 0 || string(payload) == "null" {
		return out, nil
	}
	if err := json.Unmarshal(payload, out); err != nil {
		log.Printf("[cdk] result unmarshal failed: %v", err)
		return nil, errors.New("解析充值进度响应失败")
	}
	if isJSONObject(out.OrderRaw) {
		var ord cdkOrderSnapshot
		if json.Unmarshal(out.OrderRaw, &ord) == nil {
			out.Order = &ord
		}
	}
	if t := bytes.TrimSpace(out.EventsRaw); len(t) > 0 && t[0] == '[' {
		var evs []cdkOrderEvent
		if json.Unmarshal(t, &evs) == nil {
			out.Events = evs
		}
	}
	// Some endpoints place order fields directly at top-level instead of under order.
	if out.Order == nil {
		var flat cdkOrderSnapshot
		if json.Unmarshal(payload, &flat) == nil && (flat.Status != "" || flat.ID > 0 || flat.OrderID > 0) {
			out.Order = &flat
		}
	}
	if out.Order != nil && out.Order.OrderID == 0 && out.Order.ID > 0 {
		out.Order.OrderID = out.Order.ID
	}
	return out, nil
}

func (c *cdkClient) Result(ctx context.Context, deviceID, cookie, redemptionToken string) (*cdkResultResp, error) {
	var (
		payload    []byte
		env        *cdkEnvelope
		nextCookie string
		status     int
		err        error
	)
	if c.mode == "self_hosted" {
		// cdk.popopu.cc expects POST /api/v1/cdk/result {"token": "..."} with session Cookie.
		_, payload, env, nextCookie, status, err = c.doJSON(ctx, http.MethodPost, c.cdkPrefix()+"/result", deviceID, cookie, false, map[string]string{
			"token": redemptionToken,
		})
		if err != nil && status == http.StatusMethodNotAllowed {
			q := url.Values{}
			q.Set("token", redemptionToken)
			_, payload, env, nextCookie, _, err = c.doJSON(ctx, http.MethodGet, c.cdkPrefix()+"/result?"+q.Encode(), deviceID, cookie, false, nil)
		}
	} else {
		q := url.Values{}
		q.Set("token", redemptionToken)
		_, payload, env, nextCookie, _, err = c.doJSON(ctx, http.MethodGet, c.cdkPrefix()+"/result?"+q.Encode(), deviceID, cookie, false, nil)
	}
	if err != nil {
		return nil, err
	}
	res, err := parseResultPayload(payload, env)
	if err != nil {
		return nil, err
	}
	res.SessionCookie = nextCookie
	return res, nil
}

func (c *cdkClient) ResultByCode(ctx context.Context, deviceID, cookie, code string) (*cdkResultResp, error) {
	if c.mode != "self_hosted" {
		return nil, &CDKAPIError{HTTPStatus: http.StatusNotFound, ErrorCode: "UNSUPPORTED", SafeMessage: "当前模式不支持按卡密查单"}
	}
	q := url.Values{}
	q.Set("code", code)
	_, payload, env, nextCookie, _, err := c.doJSON(ctx, http.MethodGet, c.cdkPrefix()+"/result-by-code?"+q.Encode(), deviceID, cookie, false, nil)
	if err != nil {
		return nil, err
	}
	res, err := parseResultPayload(payload, env)
	if err != nil {
		return nil, err
	}
	res.SessionCookie = nextCookie
	return res, nil
}

// OpenAPIOrder queries the authoritative ZovoCard OpenAPI endpoint when an API key is configured.
func (c *cdkClient) OpenAPIOrder(ctx context.Context, remoteOrderID int64) (*cdkResultResp, error) {
	if c.apiKey == "" || remoteOrderID <= 0 {
		return nil, nil
	}
	path := fmt.Sprintf("/openapi/v1/gpt-direct/cdk-orders/%d", remoteOrderID)
	_, payload, env, _, _, err := c.doJSON(ctx, http.MethodGet, path, "", "", true, nil)
	if err != nil {
		return nil, err
	}
	return parseResultPayload(payload, env)
}

type cdkLookupResp struct {
	Found        bool            `json:"-"`
	CDKCode      flexString      `json:"cdk_code"`
	Status       flexString      `json:"status"`
	Used         flexBool        `json:"used"`
	CanResubmit  flexBool        `json:"can_resubmit"`
	Message      flexString      `json:"message"`
	AccountEmail flexString      `json:"account_email"`
	Plan         flexString      `json:"plan"`
	UsedAtRaw    json.RawMessage `json:"used_at"`
	Notes        flexString      `json:"notes"`
}

func (c *cdkClient) LookupCDK(ctx context.Context, code string) (*cdkLookupResp, error) {
	if c.mode != "self_hosted" {
		return nil, nil
	}
	// cdk.popopu.cc exposes POST /api/v1/lookup/cdk {"code": "..."}; fall back to GET if 405.
	_, payload, _, _, status, err := c.doJSON(ctx, http.MethodPost, "/api/v1/lookup/cdk", "", "", false, map[string]string{
		"code": code,
	})
	if err != nil && status == http.StatusMethodNotAllowed {
		q := url.Values{}
		q.Set("code", code)
		_, payload, _, _, status, err = c.doJSON(ctx, http.MethodGet, "/api/v1/lookup/cdk?"+q.Encode(), "", "", false, nil)
	}
	if err != nil {
		var apiErr *CDKAPIError
		if status == http.StatusNotFound || (errors.As(err, &apiErr) && strings.EqualFold(apiErr.ErrorCode, "cdk_lookup_not_found")) {
			return &cdkLookupResp{Found: false, Status: "unused", Used: false, CanResubmit: true}, nil
		}
		return nil, err
	}
	var out cdkLookupResp
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &out); err != nil {
			log.Printf("[cdk] lookup unmarshal failed: %v", err)
			return nil, errors.New("解析卡密状态失败")
		}
	}
	out.Found = true
	return &out, nil
}

type cdkNativeCaptchaParams struct {
	PaymentIntentID flexString      `json:"paymentIntentId"`
	PublishableKey  flexString      `json:"publishableKey"`
	ClientSecret    flexString      `json:"clientSecret"`
	Last4           flexString      `json:"last4"`
	ExpiresAtRaw    json.RawMessage `json:"expiresAt"`
	ExpiresAtMS     flexInt64       `json:"expires_at_ms"`
}

func (c *cdkClient) NativeCaptchaParams(ctx context.Context, deviceID, cookie, redemptionToken string) (*cdkNativeCaptchaParams, error) {
	q := url.Values{}
	q.Set("token", redemptionToken)
	_, payload, _, _, _, err := c.doJSON(ctx, http.MethodGet, c.cdkPrefix()+"/native-captcha/params?"+q.Encode(), deviceID, cookie, false, nil)
	if err != nil {
		return nil, err
	}
	var out cdkNativeCaptchaParams
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &out); err != nil {
			log.Printf("[cdk] captcha params unmarshal failed: %v", err)
			return nil, errors.New("解析安全验证参数失败")
		}
	}
	if out.ExpiresAtMS == 0 {
		if t := parseFlexibleTime(out.ExpiresAtRaw); t != nil {
			out.ExpiresAtMS = flexInt64(t.UnixMilli())
		}
	}
	return &out, nil
}

type cdkNativeCaptchaComplete struct {
	Status       flexString `json:"status"`
	Stage        flexString `json:"stage"`
	Granted      flexBool   `json:"granted"`
	RetryAllowed flexBool   `json:"retry_allowed"`
	AttemptsLeft flexInt    `json:"attempts_left"`
	Exhausted    flexBool   `json:"exhausted"`
	Expired      flexBool   `json:"expired"`
	UserMessage  flexString `json:"user_message"`
}

func (c *cdkClient) NativeCaptchaComplete(ctx context.Context, deviceID, cookie, redemptionToken string) (*cdkNativeCaptchaComplete, error) {
	_, payload, _, _, _, err := c.doJSON(ctx, http.MethodPost, c.cdkPrefix()+"/native-captcha/complete", deviceID, cookie, false, map[string]string{
		"token": redemptionToken,
	})
	if err != nil {
		return nil, err
	}
	var out cdkNativeCaptchaComplete
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &out); err != nil {
			log.Printf("[cdk] captcha complete unmarshal failed: %v", err)
			return nil, errors.New("解析验证提交响应失败")
		}
	}
	return &out, nil
}
