package service

import (
	"errors"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/wybo/backend/internal/model"
	"gorm.io/gorm"
)

var allowedSettings = map[string]bool{
	"site_name": true, "site_brand": true, "site_seo_title": true, "site_logo": true, "site_favicon": true, "site_footer": true, "site_desc": true, "announcement": true,
	"customer_service": true, "support_qq_group": true, "support_qq": true, "support_telegram": true, "support_whatsapp": true,
	"station_apply_enabled": true, "default_redeem_url": true, "site_url": true, "bigejia_enabled": true, "bigejia_verify": true,
	"ticket_auto_close_hours": true, "ticket_auto_close_scope": true,
	"cdk_redeem_mode": true, "cdk_redeem_base_url": true, "cdk_reminder_enabled": true, "cdk_reminder_delay_minutes": true, "zovocard_api_key": true,
	"abandoned_reminder_enabled": true, "abandoned_reminder_delay_minutes": true,
	"renewal_reminder_enabled": true, "renewal_reminder_lead_days": true, "renewal_coupon_code": true,
	"turnstile_enabled": true, "turnstile_site_key": true, "turnstile_secret_key": true,
	"backup_retention_days": true, "runtime_alert_email": true, "stock_threshold": true, "stock_alert_email": true, "backup_interval_hours": true, "reconcile_enabled": true,
	"backup_passphrase": true,
	"backup_s3_enabled": true, "backup_s3_endpoint": true, "backup_s3_region": true, "backup_s3_bucket": true, "backup_s3_prefix": true, "backup_s3_access_id": true, "backup_s3_secret_key": true,
	"backup_tg_enabled": true, "backup_tg_bot_token": true, "backup_tg_chat_id": true,
	"resend_enabled": true, "resend_api_key": true, "resend_from": true,
	"order_push_enabled": true, "order_notify_email": true, "order_webhook_url": true, "order_webhook_secret": true,
	"order_bark_enabled": true, "order_bark_server": true, "order_bark_key": true, "order_bark_group": true,
	"tg_channel_enabled": true, "tg_channel_bot_token": true, "tg_channel_chat_id": true, "tg_channel_url": true, "tg_auto_broadcast_new": true, "tg_alert_chat_id": true,
	"pay_notify_base": true, "pay_return_url": true,
}

var (
	qqNumber         = regexp.MustCompile(`^[1-9][0-9]{0,19}$`)
	telegramUsername = regexp.MustCompile(`^[a-zA-Z0-9_]{1,32}$`)
	whatsAppNumber   = regexp.MustCompile(`^[1-9][0-9]{4,14}$`)
	phoneSeparators  = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "")
)

func contactIdentifier(value, host string) string {
	for _, prefix := range []string{"https://" + host + "/", host + "/"} {
		if id, ok := strings.CutPrefix(value, prefix); ok {
			return strings.TrimSuffix(id, "/")
		}
	}
	return value
}

func normalizeSupportContact(key, value string) (string, error) {
	if value == "" {
		return "", nil
	}
	switch key {
	case "support_qq_group", "support_qq":
		if !qqNumber.MatchString(value) {
			return "", errors.New("QQ 群号和 QQ 号须填写数字号码")
		}
	case "support_telegram":
		name := strings.TrimPrefix(contactIdentifier(value, "t.me"), "@")
		if !telegramUsername.MatchString(name) {
			return "", errors.New("Telegram 请填写用户名或 t.me 用户名链接")
		}
		return "@" + name, nil
	case "support_whatsapp":
		number := contactIdentifier(value, "wa.me")
		number = strings.TrimPrefix(phoneSeparators.Replace(number), "+")
		if !whatsAppNumber.MatchString(number) {
			return "", errors.New("WhatsApp 请填写含国家或地区码的电话号码，或对应的 wa.me 链接")
		}
		return "+" + number, nil
	}
	return value, nil
}

func (s *Service) GetSettings() (map[string]string, error) {
	var rows []model.Setting
	if err := s.db.Find(&rows).Error; err != nil {
		return nil, err
	}
	m := s.SiteInfo()
	for _, r := range rows {
		if r.Key == "admin_path" || strings.HasPrefix(r.Key, "migration:") || ((r.Key == "site_name" || r.Key == "site_brand") && strings.TrimSpace(r.Value) == "") {
			continue
		}
		if sensitiveKey(r.Key) && r.Value != "" {
			m[r.Key] = maskedSecret
		} else {
			m[r.Key] = r.Value
		}
	}
	m["pay_notify_base"] = s.setting("pay_notify_base", s.cfg.Pay.NotifyBase)
	m["pay_return_url"] = s.setting("pay_return_url", s.cfg.Pay.ReturnURL)
	m["default_redeem_url"] = s.setting("default_redeem_url", defaultRedeemURL)
	m["cdk_redeem_mode"] = s.setting("cdk_redeem_mode", defaultCDKRedeemMode)
	m["cdk_redeem_base_url"] = s.setting("cdk_redeem_base_url", defaultCDKRedeemBaseURL)
	m["cdk_reminder_enabled"] = s.setting("cdk_reminder_enabled", "true")
	m["cdk_reminder_delay_minutes"] = s.setting("cdk_reminder_delay_minutes", "15")
	m["abandoned_reminder_enabled"] = s.setting("abandoned_reminder_enabled", "false")
	m["abandoned_reminder_delay_minutes"] = s.setting("abandoned_reminder_delay_minutes", "10")
	m["renewal_reminder_enabled"] = s.setting("renewal_reminder_enabled", "false")
	m["renewal_reminder_lead_days"] = s.setting("renewal_reminder_lead_days", "3")
	m["renewal_coupon_code"] = s.setting("renewal_coupon_code", "")
	m["bigejia_enabled"] = s.setting("bigejia_enabled", "true")
	m["bigejia_verify"] = s.setting("bigejia_verify", defaultBigejiaVerify)
	m["ticket_auto_close_hours"] = s.setting("ticket_auto_close_hours", "72")
	m["ticket_auto_close_scope"] = s.setting("ticket_auto_close_scope", "waiting")
	m["tg_channel_enabled"] = s.setting("tg_channel_enabled", "false")
	m["tg_channel_chat_id"] = s.setting("tg_channel_chat_id", "")
	m["tg_channel_url"] = s.setting("tg_channel_url", "")
	m["tg_auto_broadcast_new"] = s.setting("tg_auto_broadcast_new", "false")
	m["tg_alert_chat_id"] = s.setting("tg_alert_chat_id", "")
	m["backup_s3_enabled"] = s.setting("backup_s3_enabled", "false")
	m["backup_s3_endpoint"] = s.setting("backup_s3_endpoint", "")
	m["backup_s3_region"] = s.setting("backup_s3_region", "auto")
	m["backup_s3_bucket"] = s.setting("backup_s3_bucket", "")
	m["backup_s3_prefix"] = s.setting("backup_s3_prefix", "")
	m["backup_s3_access_id"] = s.setting("backup_s3_access_id", "")
	m["backup_tg_enabled"] = s.setting("backup_tg_enabled", "false")
	m["backup_tg_chat_id"] = s.setting("backup_tg_chat_id", "")
	return m, nil
}

const defaultBigejiaVerify = "hmd-706d27f1"

// BigejiaEnabled reports whether /bigejia.json price feed is publicly served.
func (s *Service) BigejiaEnabled() bool {
	return s.setting("bigejia_enabled", "true") != "false"
}

// BigejiaVerify returns the optional top-level ownership verification token for main-store /bigejia.json.
func (s *Service) BigejiaVerify() string {
	if s.station != nil {
		return ""
	}
	return strings.TrimSpace(s.setting("bigejia_verify", defaultBigejiaVerify))
}

// StockThreshold returns the configured low-stock warning threshold (default 5).
func (s *Service) StockThreshold() int {
	n, err := strconv.Atoi(strings.TrimSpace(s.setting("stock_threshold", "5")))
	if err != nil || n < 0 {
		return 5
	}
	return n
}
func (s *Service) UpdateSettings(values map[string]string) error {
	for k, v := range values {
		value, err := normalizeSupportContact(k, strings.TrimSpace(v))
		if err != nil {
			return err
		}
		values[k] = value
	}
	for k, v := range values {
		if (k == "order_bark_enabled" || k == "order_push_enabled") && v != "true" && v != "false" {
			return errors.New("店主推送开关无效")
		}
		if k == "order_bark_server" {
			if _, err := barkEndpoint(v); err != nil {
				return err
			}
		}
		if k == "order_bark_key" && v != "" && v != maskedSecret && !barkDeviceKey.MatchString(v) {
			return errors.New("Bark 设备 Key 须为字母、数字、短横线或下划线，请勿填写整条推送链接")
		}
		if k == "order_bark_group" && !validGatewayDisplayName(v) {
			return errors.New("Bark 消息分组最多 60 个字，不能包含换行")
		}
		if k == "stock_threshold" || k == "backup_interval_hours" || k == "backup_retention_days" {
			n, e := strconv.Atoi(v)
			if e != nil || n < 0 || (k == "backup_retention_days" && n > 3650) || (k == "stock_threshold" && n > 10000) || (k == "backup_interval_hours" && (n > 720 || (n > 0 && n < 1))) {
				return errors.New("预警阈值或备份间隔无效")
			}
		}
		if (k == "stock_alert_email" || k == "reconcile_enabled" || k == "runtime_alert_email" || k == "backup_s3_enabled" || k == "backup_tg_enabled") && v != "true" && v != "false" {
			return errors.New("开关配置无效")
		}
		if k == "backup_passphrase" && v != "" && v != maskedSecret {
			if len(v) < 8 || len(v) > 256 || strings.ContainsFunc(v, unicode.IsControl) {
				return errors.New("备份加密口令须为 8–256 位字符，且不能包含换行或控制字符")
			}
		}
		if k == "backup_s3_endpoint" && v != "" && !validHTTPURL(v) {
			return errors.New("R2 / S3 Endpoint 须为有效的 HTTP(S) 地址")
		}
		if k == "backup_s3_region" && v != "" && !s3RegionPattern.MatchString(strings.ToLower(v)) {
			return errors.New("R2 / S3 Region 格式无效（Cloudflare R2 请填写 auto）")
		}
		if k == "backup_s3_bucket" && v != "" && !s3BucketPattern.MatchString(v) {
			return errors.New("R2 / S3 Bucket 名称无效（3–63 位小写字母、数字、点或短横线）")
		}
		if k == "backup_s3_prefix" && v != "" {
			if len(v) > 128 || strings.ContainsFunc(v, unicode.IsControl) {
				return errors.New("R2 / S3 目录前缀无效（最多 128 字符）")
			}
			values[k] = normalizeS3Prefix(v)
		}
		if (k == "backup_s3_access_id" || k == "backup_s3_secret_key" || k == "backup_tg_bot_token") && v != "" && v != maskedSecret {
			if len(v) > 256 || strings.ContainsFunc(v, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) {
				return errors.New("异地备份凭据格式无效（不能包含空格或换行）")
			}
		}
		if k == "backup_tg_chat_id" && v != "" {
			if len(v) > 128 || strings.ContainsFunc(v, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) {
				return errors.New("Telegram 备份 Chat ID 格式无效")
			}
		}
		if !allowedSettings[k] {
			return errors.New("不支持的设置项：" + k)
		}
		if (k == "site_logo" || k == "site_favicon") && !validGatewayLogo(v) {
			return errors.New("请上传有效的网站 Logo 或浏览器图标")
		}
		if (k == "site_name" || k == "site_brand") && (!validGatewayDisplayName(v) || v == "") {
			return errors.New("网站名称和品牌名称须为 1–60 个字，不能包含换行")
		}
		if k == "site_seo_title" && (utf8.RuneCountInString(v) > 120 || strings.ContainsFunc(v, unicode.IsControl)) {
			return errors.New("首页 SEO 标题最多 120 个字，不能包含换行或控制字符")
		}
		if k == "bigejia_verify" && (utf8.RuneCountInString(v) > 120 || strings.ContainsFunc(v, unicode.IsControl)) {
			return errors.New("比个价验证码最多 120 个字符，不能包含换行或控制字符")
		}
		if k == "ticket_auto_close_hours" {
			n, e := strconv.Atoi(v)
			if e != nil || n < 0 || n > 720 {
				return errors.New("工单超时关闭时长须在 0–720 小时之间（0 表示关闭自动超时）")
			}
		}
		if k == "ticket_auto_close_scope" && v != "waiting" && v != "waiting_resolved" && v != "all_active" {
			return errors.New("工单超时关闭范围配置无效")
		}
		if (k == "turnstile_enabled" || k == "station_apply_enabled" || k == "bigejia_enabled" || k == "tg_channel_enabled" || k == "tg_auto_broadcast_new") && v != "true" && v != "false" {
			return errors.New("开关配置无效")
		}
		if k == "tg_channel_bot_token" && v != "" && v != maskedSecret {
			if len(v) > 256 || strings.ContainsFunc(v, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) {
				return errors.New("Telegram Bot Token 格式无效")
			}
		}
		if (k == "tg_channel_chat_id" || k == "tg_alert_chat_id") && v != "" {
			if len(v) > 128 || strings.ContainsFunc(v, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) {
				return errors.New("Telegram Chat ID 格式无效（填写 @用户名 或数字 ID）")
			}
		}
		if k == "tg_channel_url" && v != "" && !validHTTPURL(v) {
			return errors.New("Telegram 公开频道链接需填写有效的 https:// 链接")
		}
		if k == "cdk_redeem_mode" && v != "" && v != "self_hosted" && v != "zovocard" {
			return errors.New("站内代充模式仅支持自托管站 (self_hosted) 或 ZovoCard 直连 (zovocard)")
		}
		if (k == "cdk_reminder_enabled" || k == "abandoned_reminder_enabled" || k == "renewal_reminder_enabled") && v != "true" && v != "false" {
			return errors.New("自动邮件提醒开关无效")
		}
		if k == "cdk_reminder_delay_minutes" {
			n, e := strconv.Atoi(v)
			if e != nil || n < 5 || n > 1440 {
				return errors.New("未兑换提醒延迟须在 5–1440 分钟之间")
			}
		}
		if k == "abandoned_reminder_delay_minutes" {
			n, e := strconv.Atoi(v)
			if e != nil || n < 3 || n > 60 {
				return errors.New("未支付挽回延迟须在 3–60 分钟之间")
			}
		}
		if k == "renewal_reminder_lead_days" {
			n, e := strconv.Atoi(v)
			if e != nil || n < 1 || n > 15 {
				return errors.New("续费提前提醒天数须在 1–15 天之间")
			}
		}
		if k == "renewal_coupon_code" && v != "" {
			if len(v) > 32 || strings.ContainsFunc(v, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) {
				return errors.New("续费优惠码格式无效（最多 32 字符且不含空格）")
			}
		}
		if k == "zovocard_api_key" && v != "" && v != maskedSecret {
			if len(v) > 256 || strings.ContainsFunc(v, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) {
				return errors.New("ZovoCard API Key 格式无效")
			}
		}
		if len(v) > 4096 {
			return errors.New("设置内容过长")
		}
		if (k == "default_redeem_url" || k == "cdk_redeem_base_url" || k == "site_url" || k == "order_webhook_url" || k == "pay_notify_base" || k == "pay_return_url") && v != "" && !validHTTPURL(v) {
			return errors.New("请填写有效的 HTTP(S) 地址")
		}
		if (k == "resend_from" || k == "order_notify_email") && v != "" {
			if _, err := mail.ParseAddress(v); err != nil {
				return errors.New("邮箱格式不正确")
			}
		}
	}
	barkEnabled := s.setting("order_bark_enabled", "false")
	if v, ok := values["order_bark_enabled"]; ok {
		barkEnabled = v
	}
	if barkEnabled == "true" {
		key := values["order_bark_key"]
		if key == "" || key == maskedSecret {
			key = s.setting("order_bark_key", "")
		}
		if !barkDeviceKey.MatchString(key) {
			return errors.New("启用 Bark 前请填写并保存设备 Key")
		}
	}
	enabled := s.setting("turnstile_enabled", "false")
	if v, ok := values["turnstile_enabled"]; ok {
		enabled = v
	}
	if enabled == "true" {
		merged := func(key string) string {
			v, ok := values[key]
			if !ok || (sensitiveKey(key) && (v == "" || v == maskedSecret)) {
				return s.setting(key, "")
			}
			return v
		}
		if !validHTTPURL(merged("site_url")) || merged("turnstile_site_key") == "" || merged("turnstile_secret_key") == "" {
			return errors.New("启用人机验证前，请填写站点域名、Turnstile Site Key 和 Secret Key")
		}
	}
	if values["resend_enabled"] == "true" {
		key := values["resend_api_key"]
		if key == "" || key == maskedSecret {
			key = s.setting("resend_api_key", "")
		}
		from := values["resend_from"]
		if from == "" {
			from = s.setting("resend_from", "")
		}
		if key == "" || from == "" {
			return errors.New("启用邮件前请配置 Resend API Key 和发件邮箱")
		}
	}
	mergedSetting := func(key, def string) string {
		v, ok := values[key]
		if !ok || (sensitiveKey(key) && (v == "" || v == maskedSecret)) {
			return s.setting(key, def)
		}
		return strings.TrimSpace(v)
	}
	backupS3On := mergedSetting("backup_s3_enabled", "false") == "true"
	backupTGOn := mergedSetting("backup_tg_enabled", "false") == "true"
	if backupS3On || backupTGOn {
		if mergedSetting("backup_passphrase", "") == "" {
			return errors.New("启用异地备份前，请先设置至少 8 位的 AES-256 备份加密口令（禁止明文外发数据库）")
		}
	}
	if backupS3On {
		if _, err := s.validateBackupS3Config(BackupS3Config{
			Endpoint:  mergedSetting("backup_s3_endpoint", ""),
			Region:    mergedSetting("backup_s3_region", "auto"),
			Bucket:    mergedSetting("backup_s3_bucket", ""),
			Prefix:    mergedSetting("backup_s3_prefix", ""),
			AccessID:  mergedSetting("backup_s3_access_id", ""),
			SecretKey: mergedSetting("backup_s3_secret_key", ""),
		}); err != nil {
			return err
		}
	}
	if backupTGOn {
		tgChat := mergedSetting("backup_tg_chat_id", "")
		pubChat := mergedSetting("tg_channel_chat_id", "")
		if tgChat == "" {
			return errors.New("启用私密 Telegram 备份前，请填写私密存档频道或私聊 Chat ID")
		}
		if pubChat != "" && strings.EqualFold(tgChat, pubChat) {
			return errors.New("安全拦截：备份 Chat ID 不能与公开客户通知频道相同，请改用私密存档频道或私聊 ID")
		}
		tok := mergedSetting("backup_tg_bot_token", "")
		if tok == "" {
			tok = mergedSetting("tg_channel_bot_token", "")
		}
		if tok == "" {
			return errors.New("启用私密 Telegram 备份前，请填写 Telegram Bot Token")
		}
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		for k, v := range values {
			v = strings.TrimSpace(v)
			if sensitiveKey(k) {
				if v == maskedSecret || v == "" {
					continue
				}
				var err error
				v, err = s.seal(v)
				if err != nil {
					return err
				}
			}
			if err := tx.Where("key = ?", k).Assign(map[string]interface{}{"value": v}).FirstOrCreate(&model.Setting{Key: k}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		s.InvalidatePublicCache()
	}
	return err
}
func (s *Service) PayURLs() (string, string) {
	return s.setting("pay_notify_base", s.cfg.Pay.NotifyBase), s.setting("pay_return_url", s.cfg.Pay.ReturnURL)
}
