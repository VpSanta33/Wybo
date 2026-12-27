package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode"

	"github.com/wybo/backend/internal/model"
)

const standaloneSessionTTL = 45 * time.Minute

// standaloneSession is AES-GCM sealed inside an opaque session_token returned to the browser.
// Raw customer credentials (Session JSON, cookies, Stripe clientSecret) are NEVER stored here.
type standaloneSession struct {
	CodeHash        string `json:"ch"`
	Code            string `json:"cd"`
	DeviceID        string `json:"d"`
	UpstreamCookie  string `json:"c,omitempty"`
	RedemptionToken string `json:"rt,omitempty"`
	ProductType     string `json:"pt"`
	ProductName     string `json:"pn,omitempty"`
	PlanKey         string `json:"pk,omitempty"`
	PlanFlow        string `json:"pf,omitempty"`
	RemoteOrderID   int64  `json:"ro,omitempty"`
	ClientRequestID string `json:"req,omitempty"`
	AttemptNo       int    `json:"att"`
	Exp             int64  `json:"exp"`
}

type StandaloneRedeemSessionResult struct {
	SessionToken  string             `json:"session_token"`
	AlreadyActive bool               `json:"already_active"`
	ExpiresAt     *time.Time         `json:"expires_at,omitempty"`
	Redemption    CardRedemptionView `json:"redemption"`
}

type StandalonePreflightResult struct {
	SessionToken string `json:"session_token"`
	*RedeemPreflightResult
}

type StandaloneRecoverResult struct {
	SessionToken string `json:"session_token"`
	*RedeemRecoverResult
}

type StandaloneCaptchaCompleteResult struct {
	SessionToken string `json:"session_token"`
	*RedeemCaptchaCompleteResult
}

func (s *Service) sealStandaloneSession(st *standaloneSession) (string, error) {
	if st.AttemptNo <= 0 {
		st.AttemptNo = 1
	}
	st.Exp = time.Now().Add(standaloneSessionTTL).Unix()
	raw, err := json.Marshal(st)
	if err != nil {
		return "", err
	}
	return s.seal(string(raw))
}

func (s *Service) unsealStandaloneSession(token string) (*standaloneSession, error) {
	token = strings.TrimSpace(token)
	if token == "" || len(token) > 16384 {
		return nil, errors.New("兑换会话无效或已过期，请重新输入卡密验码")
	}
	plain, err := s.unseal(token)
	if err != nil {
		return nil, errors.New("兑换会话无效或已过期，请重新输入卡密验码")
	}
	var st standaloneSession
	if err := json.Unmarshal([]byte(plain), &st); err != nil || st.Code == "" || st.DeviceID == "" {
		return nil, errors.New("兑换会话无效，请重新输入卡密验码")
	}
	if st.Exp > 0 && time.Now().Unix() > st.Exp {
		return nil, errors.New("兑换会话已过期，请重新输入卡密验码")
	}
	if st.AttemptNo <= 0 {
		st.AttemptNo = 1
	}
	return &st, nil
}

func standaloneCodeHash(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:8])
}

func buildStandaloneView(st *standaloneSession, status, stage, cdkStatus, maskedEmail, cardLast4, renewalStatus, errCode, lastMsg, captchaKind, captchaState string, captchaExp, completedAt *time.Time, events []cdkOrderEvent) CardRedemptionView {
	productType := st.ProductType
	if productType == "" {
		productType = "gpt"
	}
	supports, requires := productPreflightMode(productType)
	status = firstNonEmpty(strings.ToLower(strings.TrimSpace(status)), "unredeemed")
	cdkStatus = firstNonEmpty(strings.ToLower(strings.TrimSpace(cdkStatus)), "unused")
	if isInternalMerchantFundingMessage(lastMsg) {
		lastMsg = customerChannelBusyMessage
	}
	safeEvents := make([]cdkOrderEvent, 0, len(events))
	for _, ev := range events {
		msg := string(ev.Message)
		if isInternalMerchantFundingMessage(msg) {
			ev.Message = flexString(customerChannelBusyMessage)
		}
		safeEvents = append(safeEvents, ev)
	}
	inProg := isRedemptionInProgress(status, stage)
	succeeded := isRedemptionSucceeded(status) || strings.EqualFold(cdkStatus, "used") || strings.EqualFold(cdkStatus, "consumed")
	canResubmit := !succeeded && !inProg && !isCDKLockedForRetry(cdkStatus)
	if succeeded {
		inProg = false
		canResubmit = false
	}
	exp := time.Unix(st.Exp, 0)
	return CardRedemptionView{
		CardID:                 0,
		ProductID:              0,
		ProductName:            firstNonEmpty(st.ProductName, standaloneProductLabel(productType, st.PlanKey)),
		DirectRedeem:           true,
		ProductType:            productType,
		PlanKey:                st.PlanKey,
		PlanFlow:               st.PlanFlow,
		SupportsPreflight:      supports,
		RequiresPreflightToken: requires,
		Status:                 status,
		Stage:                  stage,
		CDKStatus:              cdkStatus,
		CanResubmit:            canResubmit,
		InProgress:             inProg,
		Succeeded:              succeeded,
		NeedsCaptcha:           !succeeded && needsNativeCaptcha(status, stage, captchaKind),
		AccountEmailMasked:     maskedEmail,
		CardLastFour:           cardLast4,
		RenewalStatus:          renewalStatus,
		LastMessage:            lastMsg,
		LastErrorCode:          errCode,
		CaptchaKind:            captchaKind,
		CaptchaState:           captchaState,
		CaptchaExpiresAt:       captchaExp,
		TokenExpiresAt:         &exp,
		AttemptNo:              st.AttemptNo,
		CompletedAt:            completedAt,
		Events:                 safeEvents,
	}
}

func standaloneProductLabel(productType, planKey string) string {
	base := map[string]string{
		"gpt":      "ChatGPT 会员直充",
		"claude":   "Claude 会员直充",
		"grok":     "Grok / SuperGrok 直充",
		"x":        "X Premium 直充",
		"gemini":   "Gemini / Google AI 直充",
		"nous":     "Nous Hermes 直充",
		"devin":    "Devin 会员直充",
		"opencode": "opencode 会员直充",
	}[strings.ToLower(strings.TrimSpace(productType))]
	if base == "" {
		base = "会员自助直充"
	}
	if strings.TrimSpace(planKey) != "" {
		return base + " · " + strings.ToUpper(strings.TrimSpace(planKey))
	}
	return base
}

// StandaloneRedeemPreview validates an external CDK code without requiring a Wybo order.
func (s *Service) StandaloneRedeemPreview(ctx context.Context, code, existingSessionToken string) (*StandaloneRedeemSessionResult, error) {
	code = strings.TrimSpace(code)
	if len(code) < 4 || len(code) > 255 || strings.ContainsFunc(code, unicode.IsControl) {
		return nil, errors.New("请输入有效的卡密兑换码（4–255 位）")
	}
	client, err := s.newCDKClient()
	if err != nil {
		return nil, err
	}

	st := &standaloneSession{
		CodeHash:  standaloneCodeHash(code),
		Code:      code,
		DeviceID:  randomDeviceID(),
		AttemptNo: 1,
	}
	// If retrying with an existing session for the same code, increment attempt_no cleanly.
	if strings.TrimSpace(existingSessionToken) != "" {
		if prev, err := s.unsealStandaloneSession(existingSessionToken); err == nil && prev.Code == code {
			st.DeviceID = prev.DeviceID
			st.UpstreamCookie = prev.UpstreamCookie
			st.AttemptNo = prev.AttemptNo + 1
		}
	}

	// Best-effort local product name enrichment if the code belongs to a card sold in this shop.
	var card model.Card
	if s.db.Select("id, product_id").Where("code = ?", code).First(&card).Error == nil && card.ProductID > 0 {
		var prod model.Product
		if s.db.Unscoped().Select("name, redeem_product_hint").First(&prod, card.ProductID).Error == nil {
			st.ProductName = prod.Name
			st.ProductType = inferProductType(prod.RedeemProductHint, "", "", prod.Name)
		}
	}

	preview, previewErr := client.Preview(ctx, st.DeviceID, st.UpstreamCookie, code)
	if previewErr != nil {
		// If the code was already consumed or active, try syncing its existing order state.
		var apiErr *CDKAPIError
		if errors.As(previewErr, &apiErr) && (strings.EqualFold(apiErr.ErrorCode, "CDK_ALREADY_USED") ||
			strings.EqualFold(apiErr.ErrorCode, "CDK_CONSUMED") ||
			strings.EqualFold(apiErr.ErrorCode, "CDK_IN_PROGRESS") ||
			strings.EqualFold(apiErr.ErrorCode, "CDK_RESERVED")) {
			if synced, syncErr := s.syncStandaloneState(ctx, client, st); syncErr == nil && synced != nil {
				return synced, nil
			}
		}
		return nil, previewErr
	}

	if preview.SessionCookie != "" {
		st.UpstreamCookie = preview.SessionCookie
	}
	if preview.RedemptionToken != "" {
		st.RedemptionToken = string(preview.RedemptionToken)
	} else if preview.Token != "" {
		st.RedemptionToken = string(preview.Token)
	}
	st.ProductType = inferProductType(st.ProductType, firstNonEmpty(string(preview.ProductType), string(preview.Product)), firstNonEmpty(string(preview.PlanKey), string(preview.Plan)), string(preview.PlanFlow))
	if pk := firstNonEmpty(string(preview.PlanKey), string(preview.Plan)); pk != "" {
		st.PlanKey = pk
	}
	if preview.PlanFlow != "" {
		st.PlanFlow = string(preview.PlanFlow)
	}
	if preview.OrderID > 0 {
		st.RemoteOrderID = int64(preview.OrderID)
	}

	alreadyActive := preview.OrderID > 0 || isRedemptionInProgress(string(preview.Status), "") || isRedemptionSucceeded(string(preview.Status))
	if alreadyActive || strings.EqualFold(string(preview.CDKStatus), "used") || strings.EqualFold(string(preview.CDKStatus), "consumed") {
		if synced, syncErr := s.syncStandaloneState(ctx, client, st); syncErr == nil && synced != nil {
			synced.AlreadyActive = true
			return synced, nil
		}
	}

	tok, err := s.sealStandaloneSession(st)
	if err != nil {
		return nil, errors.New("创建兑换会话失败，请稍后重试")
	}
	exp := time.Unix(st.Exp, 0)
	view := buildStandaloneView(st,
		firstNonEmpty(string(preview.Status), "unredeemed"),
		"",
		firstNonEmpty(string(preview.CDKStatus), "unused"),
		"",
		"", "", "", sanitizeOptionalText(string(preview.Notice)), "", "", nil, nil, nil,
	)
	return &StandaloneRedeemSessionResult{
		SessionToken:  tok,
		AlreadyActive: alreadyActive,
		ExpiresAt:     &exp,
		Redemption:    view,
	}, nil
}

// StandaloneRedeemPreflight runs account preflight and best-effort GPT billing inspection.
func (s *Service) StandaloneRedeemPreflight(ctx context.Context, sessionToken, session string) (*StandalonePreflightResult, error) {
	session = strings.TrimSpace(session)
	if session == "" || len(session) > 262144 {
		return nil, errors.New("请填写有效的账号凭据（大小不超过 256KB）")
	}
	st, err := s.unsealStandaloneSession(sessionToken)
	if err != nil {
		return nil, err
	}
	if st.RedemptionToken == "" {
		return nil, errors.New("兑换会话已过期，请重新验码")
	}
	supports, _ := productPreflightMode(st.ProductType)
	if !supports {
		tok, _ := s.sealStandaloneSession(st)
		return &StandalonePreflightResult{
			SessionToken: tok,
			RedeemPreflightResult: &RedeemPreflightResult{
				PreflightSkipped:       true,
				SupportsPreflight:      false,
				RequiresPreflightToken: false,
				Eligible:               true,
				Warnings:               []string{},
				Message:                "该商品无需安全预检，请直接确认提交充值",
			},
		}, nil
	}
	client, err := s.newCDKClient()
	if err != nil {
		return nil, err
	}
	pf, err := client.Preflight(ctx, st.DeviceID, st.UpstreamCookie, st.RedemptionToken, session, st.ProductType == "gpt")
	if err != nil {
		var apiErr *CDKAPIError
		if errors.As(err, &apiErr) {
			if strings.EqualFold(apiErr.ErrorCode, "PREFLIGHT_UNSUPPORTED") || strings.EqualFold(apiErr.ErrorCode, "PREFLIGHT_NOT_ALLOWED") {
				tok, _ := s.sealStandaloneSession(st)
				return &StandalonePreflightResult{
					SessionToken: tok,
					RedeemPreflightResult: &RedeemPreflightResult{
						PreflightSkipped:       true,
						SupportsPreflight:      false,
						RequiresPreflightToken: false,
						Eligible:               true,
						Warnings:               []string{},
						Message:                "当前商品无需预检，可直接确认提交充值",
					},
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
				if st.ProductType == "gpt" && (out.PlanExpiresAt == nil || out.WillRenew == nil || out.SubscriptionSource == "" || out.LastPaymentAt == nil) {
					bctx, cancel := context.WithTimeout(ctx, 8*time.Second)
					bc, berr := client.BillingCheck(bctx, session)
					cancel()
					if berr == nil && bc != nil {
						mergeBillingCheck(out, bc)
					}
				}
				tok, _ := s.sealStandaloneSession(st)
				return &StandalonePreflightResult{SessionToken: tok, RedeemPreflightResult: out}, nil
			}
		}
		return nil, err
	}
	if pf.SessionCookie != "" {
		st.UpstreamCookie = pf.SessionCookie
	}
	out := formatPreflightResult(st.ProductType, pf)
	if st.ProductType == "gpt" && (out.PlanExpiresAt == nil || out.WillRenew == nil || out.SubscriptionSource == "" || out.LastPaymentAt == nil) {
		bctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		bc, berr := client.BillingCheck(bctx, session)
		cancel()
		if berr == nil && bc != nil {
			mergeBillingCheck(out, bc)
		}
	}
	tok, err := s.sealStandaloneSession(st)
	if err != nil {
		return nil, err
	}
	return &StandalonePreflightResult{SessionToken: tok, RedeemPreflightResult: out}, nil
}

// StandaloneRedeemRecover attempts grace-period subscription recovery.
func (s *Service) StandaloneRedeemRecover(ctx context.Context, sessionToken, preflightToken string) (*StandaloneRecoverResult, error) {
	preflightToken = strings.TrimSpace(preflightToken)
	if preflightToken == "" || len(preflightToken) > 1024 {
		return nil, errors.New("缺少有效的预检凭证，请重新执行安全检查")
	}
	st, err := s.unsealStandaloneSession(sessionToken)
	if err != nil {
		return nil, err
	}
	if st.RedemptionToken == "" {
		return nil, errors.New("兑换会话已过期，请重新验码")
	}
	client, err := s.newCDKClient()
	if err != nil {
		return nil, err
	}
	resp, err := client.RecoverSubscription(ctx, st.DeviceID, st.UpstreamCookie, st.RedemptionToken, preflightToken)
	if err != nil {
		return nil, err
	}
	if resp.SessionCookie != "" {
		st.UpstreamCookie = resp.SessionCookie
	}
	out := &RedeemRecoverResult{
		Status:  string(resp.Status),
		Message: sanitizeOptionalText(string(resp.Message)),
	}
	if resp.Preflight != nil {
		out.Preflight = formatPreflightResult(st.ProductType, resp.Preflight)
	}
	tok, err := s.sealStandaloneSession(st)
	if err != nil {
		return nil, err
	}
	return &StandaloneRecoverResult{SessionToken: tok, RedeemRecoverResult: out}, nil
}

// StandaloneRedeemSubmit submits the standalone CDK recharge order idempotently.
func (s *Service) StandaloneRedeemSubmit(ctx context.Context, sessionToken, preflightToken, session string) (*StandaloneRedeemSessionResult, error) {
	preflightToken = strings.TrimSpace(preflightToken)
	session = strings.TrimSpace(session)
	st, err := s.unsealStandaloneSession(sessionToken)
	if err != nil {
		return nil, err
	}
	if st.RedemptionToken == "" {
		return nil, errors.New("兑换会话已过期，请先重新验码")
	}
	_, requiresToken := productPreflightMode(st.ProductType)
	if requiresToken {
		if st.ProductType == "x" && preflightToken == "" && session != "" {
			if len(session) > 262144 {
				return nil, errors.New("请填写有效的账号凭据后再提交充值（大小不超过 256KB）")
			}
		} else {
			if preflightToken == "" {
				return nil, errors.New("请先完成安全检查，再提交充值")
			}
			session = ""
		}
	} else {
		if session == "" || len(session) > 262144 {
			return nil, errors.New("请填写有效的账号凭据后再提交充值（大小不超过 256KB）")
		}
		preflightToken = ""
	}

	if st.ClientRequestID == "" {
		st.ClientRequestID = fmt.Sprintf("wybo-cdk-%s-a%d", st.CodeHash, st.AttemptNo)
	}
	client, err := s.newCDKClient()
	if err != nil {
		return nil, err
	}
	resp, err := client.Redeem(ctx, st.DeviceID, st.UpstreamCookie, st.RedemptionToken, preflightToken, session, st.ClientRequestID)
	if err != nil {
		var apiErr *CDKAPIError
		if errors.As(err, &apiErr) {
			if apiErr.MerchantFundingAlert {
				s.queueMerchantRedeemFundingAlert(0, "独立兑换-"+st.CodeHash, st.ProductName, apiErr.ErrorCode, 0, st.AttemptNo)
			}
			if apiErr.HTTPStatus >= 400 && apiErr.HTTPStatus < 500 {
				return nil, err
			}
		}
		// Indeterminate 5xx/network error: keep ClientRequestID & return syncing view so frontend polls.
		tok, _ := s.sealStandaloneSession(st)
		exp := time.Unix(st.Exp, 0)
		return &StandaloneRedeemSessionResult{
			SessionToken: tok,
			ExpiresAt:    &exp,
			Redemption: buildStandaloneView(st, "pending", "syncing", "processing",
				"", "", "", "", "充值请求已发出但未收到即时回执，正在自动同步状态，请勿重复提交", "", "", nil, nil, nil),
		}, nil
	}

	if resp.SessionCookie != "" {
		st.UpstreamCookie = resp.SessionCookie
	}
	if resp.OrderID > 0 {
		st.RemoteOrderID = int64(resp.OrderID)
	} else if resp.ID > 0 {
		st.RemoteOrderID = int64(resp.ID)
	}
	tok, err := s.sealStandaloneSession(st)
	if err != nil {
		return nil, err
	}
	exp := time.Unix(st.Exp, 0)
	status := firstNonEmpty(strings.ToLower(strings.TrimSpace(string(resp.Status))), "queued")
	stage := firstNonEmpty(strings.TrimSpace(string(resp.Stage)), "cdk_accepted")
	msg := firstNonEmpty(sanitizeOptionalText(string(resp.Message)), "已受理充值任务，正在排队执行")
	return &StandaloneRedeemSessionResult{
		SessionToken: tok,
		ExpiresAt:    &exp,
		Redemption:   buildStandaloneView(st, status, stage, "processing", "", "", "", "", msg, "", "", nil, nil, nil),
	}, nil
}

// StandaloneRedeemStatus syncs live status for a standalone redemption session.
func (s *Service) StandaloneRedeemStatus(ctx context.Context, sessionToken string) (*StandaloneRedeemSessionResult, error) {
	st, err := s.unsealStandaloneSession(sessionToken)
	if err != nil {
		return nil, err
	}
	client, err := s.newCDKClient()
	if err != nil {
		return nil, err
	}
	return s.syncStandaloneState(ctx, client, st)
}

func (s *Service) syncStandaloneState(ctx context.Context, client *cdkClient, st *standaloneSession) (*StandaloneRedeemSessionResult, error) {
	var (
		res    *cdkResultResp
		lookup *cdkLookupResp
		err    error
	)
	if st.RedemptionToken != "" {
		res, err = client.Result(ctx, st.DeviceID, st.UpstreamCookie, st.RedemptionToken)
	}
	if (res == nil || res.Order == nil) && client.mode == "self_hosted" {
		if r2, e2 := client.ResultByCode(ctx, st.DeviceID, st.UpstreamCookie, st.Code); e2 == nil && r2 != nil {
			res = r2
			err = nil
		}
	}
	if (res == nil || res.Order == nil) && client.apiKey != "" && st.RemoteOrderID > 0 {
		if r3, e3 := client.OpenAPIOrder(ctx, st.RemoteOrderID); e3 == nil && r3 != nil {
			res = r3
			err = nil
		}
	}
	if client.mode == "self_hosted" {
		if l, le := client.LookupCDK(ctx, st.Code); le == nil && l != nil {
			lookup = l
		} else if res == nil && err == nil {
			err = le
		}
	}
	if res == nil && lookup == nil {
		if err != nil {
			return nil, err
		}
		return nil, errors.New("暂未查询到该卡密的充值状态")
	}

	var (
		status        = "unredeemed"
		stage         = ""
		cdkStatus     = "unused"
		maskedEmail   = ""
		cardLast4     = ""
		renewalStatus = ""
		errCode       = ""
		lastMsg       = ""
		captchaKind   = ""
		captchaState  = ""
		captchaExp    *time.Time
		completedAt   *time.Time
		events        []cdkOrderEvent
	)

	if res != nil {
		if res.SessionCookie != "" {
			st.UpstreamCookie = res.SessionCookie
		}
		if res.RedemptionToken != "" && st.RedemptionToken == "" {
			st.RedemptionToken = string(res.RedemptionToken)
		}
		latestEventMsg := ""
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
			events = append(events, cdkOrderEvent{
				Stage:     flexString(stageVal),
				Status:    flexString(statusVal),
				Message:   flexString(cleanMsg),
				CreatedAt: ev.CreatedAt,
			})
		}
		if o := res.Order; o != nil {
			if o.OrderID > 0 {
				st.RemoteOrderID = int64(o.OrderID)
			}
			if o.Status != "" {
				status = strings.ToLower(strings.TrimSpace(string(o.Status)))
			}
			stage = strings.TrimSpace(string(o.Stage))
			if o.CDKStatus != "" && !strings.EqualFold(string(o.CDKStatus), "unknown") {
				cdkStatus = strings.ToLower(strings.TrimSpace(string(o.CDKStatus)))
			}
			maskedEmail = maskEmail(firstNonEmpty(string(o.AccountEmail), string(o.Email)))
			cardLast4 = firstNonEmpty(string(o.CardLastFour), string(o.Last4))
			renewalStatus = firstNonEmpty(string(o.RenewalStatus), string(o.AutoRenewStatus))
			errCode = string(o.ErrorCode)
			msg := firstNonEmpty(string(o.UserMessage), string(o.FailureMessage), string(o.ErrorMessage), string(o.Message))
			switch {
			case isRedemptionSucceeded(status):
				errCode = ""
				if cdkStatus == "unused" {
					cdkStatus = "used"
				}
				lastMsg = firstNonEmpty(sanitizeOptionalText(msg), latestEventMsg, "会员充值已完成")
			case isRedemptionFailed(status):
				if isInternalMerchantFundingError(errCode, msg) {
					log.Printf("[cdk-standalone] remote order %d failed due to merchant funding/channel constraint (code=%s)", st.RemoteOrderID, errCode)
					s.queueMerchantRedeemFundingAlert(0, "独立兑换-"+st.CodeHash, st.ProductName, errCode, 0, st.AttemptNo)
				}
				if msg != "" || errCode != "" {
					lastMsg = sanitizeUpstreamMessage(errCode, msg, 400)
				} else {
					lastMsg = latestEventMsg
				}
			default:
				lastMsg = firstNonEmpty(sanitizeOptionalText(msg), latestEventMsg)
			}
			captchaKind = string(o.CaptchaKind)
			captchaState = string(o.CaptchaState)
			captchaExp = parseFlexibleTime(o.CaptchaExpires)
			completedAt = parseFlexibleTime(o.CompletedAtRaw)
			if plan := firstNonEmpty(string(o.PlanKey), string(o.Plan)); plan != "" {
				st.PlanKey = plan
			}
			if o.PlanFlow != "" {
				st.PlanFlow = string(o.PlanFlow)
			}
			if pt := inferProductType(st.ProductType, string(o.Product), st.PlanKey, st.PlanFlow); pt != "" {
				st.ProductType = pt
			}
		}
	}

	if lookup != nil {
		if ls := strings.ToLower(strings.TrimSpace(string(lookup.Status))); ls != "" && ls != "unknown" {
			if status == "unredeemed" || isRedemptionSucceeded(ls) {
				cdkStatus = ls
				if isRedemptionSucceeded(ls) || bool(lookup.Used) {
					status = "completed"
					if lastMsg == "" {
						lastMsg = "会员充值已完成"
					}
				}
			}
		} else if bool(lookup.Used) {
			cdkStatus = "used"
			status = "completed"
			if lastMsg == "" {
				lastMsg = "会员充值已完成"
			}
		}
		if maskedEmail == "" && lookup.AccountEmail != "" {
			maskedEmail = maskEmail(string(lookup.AccountEmail))
		}
	}

	tok, err := s.sealStandaloneSession(st)
	if err != nil {
		return nil, err
	}
	exp := time.Unix(st.Exp, 0)
	return &StandaloneRedeemSessionResult{
		SessionToken:  tok,
		AlreadyActive: isRedemptionInProgress(status, stage) || isRedemptionSucceeded(status),
		ExpiresAt:     &exp,
		Redemption:    buildStandaloneView(st, status, stage, cdkStatus, maskedEmail, cardLast4, renewalStatus, errCode, lastMsg, captchaKind, captchaState, captchaExp, completedAt, events),
	}, nil
}

// StandaloneRedeemCaptchaParams fetches ephemeral Stripe 3DS params without persisting clientSecret.
func (s *Service) StandaloneRedeemCaptchaParams(ctx context.Context, sessionToken string) (*RedeemCaptchaParamsResult, error) {
	st, err := s.unsealStandaloneSession(sessionToken)
	if err != nil {
		return nil, err
	}
	if st.RedemptionToken == "" {
		return nil, errors.New("当前无有效兑换会话")
	}
	client, err := s.newCDKClient()
	if err != nil {
		return nil, err
	}
	params, err := client.NativeCaptchaParams(ctx, st.DeviceID, st.UpstreamCookie, st.RedemptionToken)
	if err != nil {
		return nil, err
	}
	return &RedeemCaptchaParamsResult{
		PaymentIntentID: string(params.PaymentIntentID),
		PublishableKey:  string(params.PublishableKey),
		ClientSecret:    string(params.ClientSecret),
		Last4:           string(params.Last4),
		ExpiresAtMS:     int64(params.ExpiresAtMS),
	}, nil
}

// StandaloneRedeemCaptchaComplete reports completion of Stripe 3DS verification.
func (s *Service) StandaloneRedeemCaptchaComplete(ctx context.Context, sessionToken string) (*StandaloneCaptchaCompleteResult, error) {
	st, err := s.unsealStandaloneSession(sessionToken)
	if err != nil {
		return nil, err
	}
	if st.RedemptionToken == "" {
		return nil, errors.New("当前无有效兑换会话")
	}
	client, err := s.newCDKClient()
	if err != nil {
		return nil, err
	}
	resp, err := client.NativeCaptchaComplete(ctx, st.DeviceID, st.UpstreamCookie, st.RedemptionToken)
	if err != nil {
		return nil, err
	}
	synced, syncErr := s.syncStandaloneState(ctx, client, st)
	var view CardRedemptionView
	tok := sessionToken
	if syncErr == nil && synced != nil {
		view = synced.Redemption
		tok = synced.SessionToken
	} else {
		tok, _ = s.sealStandaloneSession(st)
		view = buildStandaloneView(st, string(resp.Status), string(resp.Stage), "processing", "", "", "", "", sanitizeOptionalText(string(resp.UserMessage)), "stripe_3ds", "", nil, nil, nil)
	}
	return &StandaloneCaptchaCompleteResult{
		SessionToken: tok,
		RedeemCaptchaCompleteResult: &RedeemCaptchaCompleteResult{
			Status:       string(resp.Status),
			Stage:        string(resp.Stage),
			Granted:      bool(resp.Granted),
			RetryAllowed: bool(resp.RetryAllowed),
			AttemptsLeft: int(resp.AttemptsLeft),
			Exhausted:    bool(resp.Exhausted),
			Expired:      bool(resp.Expired),
			UserMessage:  sanitizeOptionalText(string(resp.UserMessage)),
			Redemption:   view,
		},
	}, nil
}
