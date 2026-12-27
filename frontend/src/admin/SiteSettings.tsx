import { useState, type FormEvent, type KeyboardEvent } from "react";
import { useSearchParams } from "react-router-dom";
import {
  BellRing,
  CreditCard,
  ExternalLink,
  Globe,
  Mail,
  Save,
  Send,
  ShieldCheck,
  Upload,
  Webhook,
  Zap,
} from "lucide-react";
import { SiteLogo, useSite } from "../Site";
import { supportChannels } from "../SupportContacts";
import { adminApi, useAdminQuery } from "./api";
import { Banner, Busy, Field, PageHeading, QueryError } from "./ui";

const tabs = [
  {
    id: "general",
    title: "基本信息",
    icon: Globe,
    keys: [
      "site_name",
      "site_brand",
      "site_seo_title",
      "site_logo",
      "site_favicon",
      "site_desc",
      "announcement",
      "customer_service",
      ...supportChannels.map(({ key }) => key),
      "site_footer",
      "default_redeem_url",
      "bigejia_enabled",
      "bigejia_verify",
    ],
  },
  {
    id: "protection",
    title: "下单防护",
    icon: ShieldCheck,
    keys: [
      "site_url",
      "turnstile_enabled",
      "turnstile_site_key",
      "turnstile_secret_key",
    ],
  },
  {
    id: "email",
    title: "邮件与推送",
    icon: Mail,
    keys: [
      "resend_enabled",
      "resend_api_key",
      "resend_from",
      "order_push_enabled",
      "order_notify_email",
      "order_webhook_url",
      "order_webhook_secret",
      "order_bark_enabled",
      "order_bark_server",
      "order_bark_key",
      "order_bark_group",
      "tg_channel_enabled",
      "tg_channel_bot_token",
      "tg_channel_chat_id",
      "tg_channel_url",
      "tg_auto_broadcast_new",
      "tg_alert_chat_id",
      "abandoned_reminder_enabled",
      "abandoned_reminder_delay_minutes",
      "renewal_reminder_enabled",
      "renewal_reminder_lead_days",
      "renewal_coupon_code",
    ],
  },
  {
    id: "payment",
    title: "支付地址",
    icon: CreditCard,
    keys: ["pay_notify_base", "pay_return_url"],
  },
  {
    id: "redemption",
    title: "站内代充",
    icon: Zap,
    keys: [
      "cdk_redeem_mode",
      "cdk_redeem_base_url",
      "zovocard_api_key",
      "cdk_reminder_enabled",
      "cdk_reminder_delay_minutes",
    ],
  },
];
const barkKeys = ["order_bark_server", "order_bark_key", "order_bark_group"];
const tgKeys = [
  "tg_channel_enabled",
  "tg_channel_bot_token",
  "tg_channel_chat_id",
  "tg_channel_url",
];
export function Settings({ notify }: { notify: (message: string) => void }) {
  const q = useAdminQuery<Record<string, string>>("/settings");
  if (q.loading) return <Busy />;
  if (q.error) return <QueryError error={q.error} reload={q.reload} />;
  return <SettingsForm initial={q.data || {}} notify={notify} />;
}
function SettingsForm({
  initial,
  notify,
}: {
  initial: Record<string, string>;
  notify: (message: string) => void;
}) {
  const [v, setV] = useState(initial);
  const [saved, setSaved] = useState(initial);
  const [params, setParams] = useSearchParams();
  const active = tabs.find((tab) => tab.id === params.get("tab")) || tabs[0];
  const [busy, setBusy] = useState(false);
  const [uploading, setUploading] = useState("");
  const [error, setError] = useState("");
  const [barkTesting, setBarkTesting] = useState(false);
  const [barkResult, setBarkResult] = useState<{
    message: string;
    success: boolean;
  } | null>(null);
  const [tgTesting, setTgTesting] = useState(false);
  const [tgResult, setTgResult] = useState<{
    message: string;
    success: boolean;
  } | null>(null);
  const { refresh } = useSite();
  const set = (key: string, value: string) => {
    if (barkKeys.includes(key)) setBarkResult(null);
    if (tgKeys.includes(key)) setTgResult(null);
    setV((current) => ({ ...current, [key]: value }));
  };
  const dirty = (keys: string[]) =>
    keys.some((key) => (v[key] || "") !== (saved[key] || ""));
  function selectTab(id: string) {
    setParams({ tab: id }, { replace: true });
    setError("");
  }
  function tabKey(event: KeyboardEvent<HTMLButtonElement>, index: number) {
    let next = index;
    if (event.key === "ArrowRight") next = (index + 1) % tabs.length;
    else if (event.key === "ArrowLeft")
      next = (index + tabs.length - 1) % tabs.length;
    else if (event.key === "Home") next = 0;
    else if (event.key === "End") next = tabs.length - 1;
    else return;
    event.preventDefault();
    selectTab(tabs[next].id);
    document.getElementById(`settings-tab-${tabs[next].id}`)?.focus();
  }
  function input(
    key: string,
    label: string,
    hint?: string,
    type = "text",
    maxLength = 255,
  ) {
    return (
      <Field key={key} label={label} hint={hint}>
        <input
          type={type}
          name={key}
          maxLength={maxLength}
          autoComplete={type === "password" ? "new-password" : "off"}
          value={v[key] || ""}
          required={key === "site_name" || key === "site_brand"}
          onChange={(e) => set(key, e.target.value)}
        />
      </Field>
    );
  }
  function toggle(key: string, title: string, hint: string) {
    return (
      <label className="a-switch-row">
        <span>
          <strong>{title}</strong>
          <small>{hint}</small>
        </span>
        <input
          type="checkbox"
          role="switch"
          checked={v[key] === "true"}
          onChange={(e) => set(key, String(e.target.checked))}
        />
      </label>
    );
  }
  async function uploadImage(key: string, file: File) {
    setError("");
    if (file.size > 2 * 1024 * 1024 || !/\.(png|jpe?g|gif)$/i.test(file.name)) {
      setError("请选择不超过 2 MB 的 PNG、JPG 或 GIF 图片");
      return;
    }
    setUploading(key);
    try {
      const data = new FormData();
      data.append("file", file);
      const result = await adminApi<{ url: string }>("/settings/image", {
        method: "POST",
        body: data,
      });
      set(key, result.url);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setUploading("");
    }
  }
  function imageField(key: string, title: string, hint: string) {
    return (
      <div className="a-site-image-field">
        <span className="a-site-image-label">{title}</span>
        <div className="a-site-image-controls">
          <span className="a-site-image-preview">
            <SiteLogo url={v[key]} />
          </span>
          <div>
            <div className="a-logo-actions">
              <label className="a-button a-logo-upload">
                <Upload size={15} />
                {uploading === key ? "上传中…" : "上传" + title}
                <input
                  type="file"
                  aria-label={"上传" + title}
                  accept="image/png,image/jpeg,image/gif"
                  disabled={!!uploading || busy}
                  onChange={(e) => {
                    const file = e.target.files?.[0];
                    e.target.value = "";
                    if (file) void uploadImage(key, file);
                  }}
                />
              </label>
              {v[key] && (
                <button
                  type="button"
                  className="a-button"
                  onClick={() => set(key, "")}
                  disabled={!!uploading || busy}
                >
                  恢复默认{title}
                </button>
              )}
            </div>
            <small>{hint}</small>
          </div>
        </div>
      </div>
    );
  }
  async function save(event: FormEvent) {
    event.preventDefault();
    if (busy || uploading || barkTesting) return;
    setBusy(true);
    setError("");
    try {
      const body = Object.fromEntries(
        active.keys.filter((key) => key in v).map((key) => [key, v[key]]),
      );
      await adminApi("/settings", {
        method: "PUT",
        body: JSON.stringify(body),
      });
      const latest = await adminApi<Record<string, string>>("/settings");
      const patch = Object.fromEntries(
        active.keys.map((key) => [key, latest[key] || ""]),
      );
      setV((current) => ({ ...current, ...patch }));
      setSaved((current) => ({ ...current, ...patch }));
      await refresh();
      notify(active.title + "已保存");
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function testTelegram() {
    if (
      tgTesting ||
      busy ||
      dirty(tgKeys) ||
      saved.tg_channel_enabled !== "true" ||
      !saved.tg_channel_bot_token ||
      !saved.tg_channel_chat_id
    )
      return;
    setTgTesting(true);
    setTgResult(null);
    try {
      const res = await adminApi<{ message?: string }>("/settings/telegram/test", {
        method: "POST",
      });
      setTgResult({
        success: true,
        message: res.message || "测试播报已发送到 Telegram 频道",
      });
    } catch (e) {
      setTgResult({
        success: false,
        message: (e as Error).message,
      });
    } finally {
      setTgTesting(false);
    }
  }
  async function testBark() {
    if (barkTesting || busy || dirty(barkKeys) || !saved.order_bark_key)
      return;
    setBarkTesting(true);
    setBarkResult(null);
    try {
      const result = await adminApi<{ message: string }>("/settings/bark/test", {
        method: "POST",
      });
      setBarkResult({ message: result.message, success: true });
    } catch (e) {
      setBarkResult({ message: (e as Error).message, success: false });
    } finally {
      setBarkTesting(false);
    }
  }
  return (
    <>
      <PageHeading
        title="站点设置"
        description="从小铺的模样，到每一笔安心的订单。"
      />
      <div className="a-site-tabs" role="tablist" aria-label="站点设置分类">
        {tabs.map((tab, index) => {
          const Icon = tab.icon;
          return (
            <button
              key={tab.id}
              type="button"
              role="tab"
              id={`settings-tab-${tab.id}`}
              aria-controls={`settings-panel-${tab.id}`}
              aria-selected={tab.id === active.id}
              tabIndex={tab.id === active.id ? 0 : -1}
              disabled={busy || !!uploading || barkTesting}
              onClick={() => selectTab(tab.id)}
              onKeyDown={(e) => tabKey(e, index)}
            >
              <Icon size={17} />
              {tab.title}
              {dirty(tab.keys) && (
                <span className="a-unsaved-dot" aria-label="有未保存修改" />
              )}
            </button>
          );
        })}
      </div>
      <form
        onSubmit={save}
        className="a-settings-form a-site-settings"
        role="tabpanel"
        id={`settings-panel-${active.id}`}
        aria-labelledby={`settings-tab-${active.id}`}
      >
        {error && <Banner>{error}</Banner>}
        <fieldset className="a-settings-fields" disabled={busy || barkTesting}>
          {active.id === "general" && (
            <>
              <section className="a-panel a-settings-panel">
                <div className="a-settings-intro">
                  <i className="a-icon-blue">
                    <Globe size={22} />
                  </i>
                  <h2>小铺品牌</h2>
                  <p>
                    首页、订单页、浏览器标签和后台品牌同步使用，保存后生效。
                  </p>
                </div>
                <div>
                  <div className="a-form-grid">
                    {input(
                      "site_name",
                      "网站名称",
                      "建议填写简短品牌名（如「泡泡铺」），用于店铺抬头与商品页标题后缀；SEO 关键词请填在下方「首页 SEO 标题」。",
                      "text",
                      60,
                    )}
                    {input(
                      "site_brand",
                      "品牌短名称",
                      "例如 Popo，用于 Logo 旁的品牌文字。",
                      "text",
                      60,
                    )}
                  </div>
                  {imageField(
                    "site_logo",
                    "网站 Logo",
                    "正方形透明底更清晰；PNG / JPG / GIF，最大 2 MB。",
                  )}
                  {imageField(
                    "site_favicon",
                    "浏览器图标",
                    "建议 64 × 64 或 128 × 128；留空使用默认海岛图标。",
                  )}
                  <div className="a-site-brand-preview">
                    <SiteLogo url={v.site_logo} />
                    <div>
                      <strong>{v.site_brand || "品牌短名称"}</strong>
                      <small>{v.site_name || "网站名称"}</small>
                    </div>
                    <span>品牌预览</span>
                  </div>
                </div>
              </section>
              <section className="a-panel a-settings-panel">
                <div className="a-settings-intro">
                  <h2>客服联系方式</h2>
                  <p>填写的渠道会显示在商店首页和「联系客服」中。清空并保存即可隐藏。</p>
                </div>
                <div>
                  <div className="a-form-grid">
                    {supportChannels.map(({ key, label, hint }) => input(key, label, hint))}
                  </div>
                  {input("customer_service", "其他联系方式或客服说明")}
                </div>
              </section>
              <section className="a-panel a-settings-panel">
                <div className="a-settings-intro">
                  <h2>内容与兑换</h2>
                  <p>设置店铺介绍、公告和购买后的兑换入口。</p>
                </div>
                <div>
                  {input(
                    "site_seo_title",
                    "首页 SEO 标题",
                    "显示在 Google 等搜索结果和浏览器标签页，建议 30–60 字并包含核心业务词（如「泡泡铺 - ChatGPT Plus/Pro 代充、Claude Pro 与 Codex 额度」）；留空默认「网站名称 · 数字商品商店」。",
                    "text",
                    120,
                  )}
                  <Field label="网站简介" hint="显示在商店首页，也是 Google 搜索摘要；建议写成 60–140 字的自然句子，避免纯关键词堆砌。">
                    <textarea
                      rows={2}
                      maxLength={500}
                      value={v.site_desc || ""}
                      onChange={(e) => set("site_desc", e.target.value)}
                    />
                  </Field>
                  {(() => {
                    const brandName = (v.site_name || "泡泡铺").trim();
                    const previewTitle =
                      v.site_seo_title?.trim() || `${brandName} · 数字商品商店`;
                    const previewDesc =
                      v.site_desc?.trim() ||
                      "数字商品、会员服务与兑换码，支持在线下单和订单查询。";
                    const previewUrl = (
                      v.site_url || window.location.origin
                    ).replace(/\/$/, "");
                    const titleLen = [...previewTitle].length;
                    const descLen = [...previewDesc].length;
                    const nameTooLong = [...brandName].length > 15;
                    return (
                      <div className="a-seo-preview" aria-label="Google 搜索结果预览">
                        <div className="a-seo-preview-head">
                          <span>Google 搜索结果预览</span>
                          <small>
                            标题 {titleLen} 字{titleLen > 60 ? "（偏长）" : ""} · 摘要{" "}
                            {descLen} 字{descLen > 150 ? "（将被截断）" : ""}
                          </small>
                        </div>
                        <div className="a-seo-preview-url">
                          <strong>{brandName}</strong>
                          <span>{previewUrl}</span>
                        </div>
                        <p className="a-seo-preview-title">{previewTitle}</p>
                        <p className="a-seo-preview-desc">{previewDesc}</p>
                        <small className="a-seo-preview-sub">
                          商品页标题示例：ChatGPT Plus 一个月 · {brandName}
                          {nameTooLong &&
                            "（提示：网站名称偏长，建议恢复为简短品牌名，把关键词填在「首页 SEO 标题」）"}
                        </small>
                      </div>
                    );
                  })()}
                  {input("announcement", "首页公告")}
                  {input("site_footer", "页脚文案")}
                  {input(
                    "default_redeem_url",
                    "默认兑换地址",
                    "未单独设置兑换地址的商品使用此入口，订单页和发货邮件同步生效；留空关闭默认入口。",
                    "url",
                  )}
                  <Field
                    label="比个价价目表（/bigejia.json）"
                    hint={`开启后在 ${((v.site_url || window.location.origin).replace(/\/$/, ""))}/bigejia.json 自动提供 bigejia.v1 实时价目表（CNY、同步库存状态）；关闭后返回 404 即下架。`}
                  >
                    <label className="a-check">
                      <input
                        type="checkbox"
                        checked={v.bigejia_enabled !== "false"}
                        onChange={(e) =>
                          set("bigejia_enabled", e.target.checked ? "true" : "false")
                        }
                      />
                      <span>公开输出 /bigejia.json 价目表</span>
                    </label>
                  </Field>
                  {input(
                    "bigejia_verify",
                    "比个价认领验证码（verify）",
                    "输出在 /bigejia.json 最外层 verify 字段用于认领店铺；认领成功后清空保存即可移除。",
                    "text",
                    120,
                  )}
                </div>
              </section>
            </>
          )}
          {active.id === "protection" && (
            <>
              <section className="a-panel a-settings-panel">
                <div className="a-settings-intro">
                  <i className="a-icon-blue">
                    <ShieldCheck size={22} />
                  </i>
                  <h2>Cloudflare Turnstile</h2>
                  <p>
                    提交订单前验证访问者，减少机器人占单。域名和密钥由你自行配置。
                  </p>
                  <a
                    href="https://dash.cloudflare.com/?to=/:account/turnstile"
                    target="_blank"
                    rel="noreferrer"
                  >
                    打开 Turnstile 控制台 <ExternalLink size={13} />
                  </a>
                </div>
                <div>
                  {toggle(
                    "turnstile_enabled",
                    "启用下单人机验证",
                    "开启后，网页与直接调用下单接口都必须通过验证。",
                  )}
                  {input(
                    "site_url",
                    "网站正式地址",
                    "用于生成主站商品的标准网址和站点地图。启用 Cloudflare 验证时，域名须与允许的主机名一致。",
                    "url",
                  )}
                  {input(
                    "turnstile_site_key",
                    "Turnstile Site Key",
                    "公开的网站密钥，可显示在前台。",
                  )}
                  {input(
                    "turnstile_secret_key",
                    "Turnstile Secret Key",
                    "仅在服务器加密保存；******** 或留空沿用已保存的密钥。",
                    "password",
                  )}
                </div>
              </section>
              <section className="a-panel a-turnstile-help">
                <h2>三步完成配置</h2>
                <ol>
                  <li>
                    在 Cloudflare 的 Turnstile 中添加小组件，选择 Managed
                    模式，添加网站主机名（例如 shop.example.com，不带 https://
                    或路径）。
                  </li>
                  <li>
                    将对应的 Site Key 和 Secret Key 填到上方，填写网站正式地址。
                  </li>
                  <li>
                    开启下单人机验证并保存，打开前台核对订单时会显示验证组件。
                  </li>
                </ol>
                <p>
                  验证未通过、过期或服务无法连接时，订单不会创建，库存也不会被占用。已有订单付款与支付回调照常处理。现有下单频率限制继续生效。
                </p>
              </section>
            </>
          )}
          {active.id === "email" && (
            <>
              <section className="a-panel a-settings-panel">
                <div className="a-settings-intro">
                  <i className="a-icon-violet">
                    <BellRing size={22} />
                  </i>
                  <h2>店主通知</h2>
                  <p>通过 Bark 接收成交通知、商品售罄提醒和售后消息。</p>
                  <a
                    href="https://bark.day.app/"
                    target="_blank"
                    rel="noreferrer"
                  >
                    Bark 使用说明 <ExternalLink size={13} />
                  </a>
                </div>
                <div>
                  {toggle(
                    "order_push_enabled",
                    "启用店主推送",
                    "控制 Bark 通知、店主成交邮件和成交 Webhook。",
                  )}
                  {v.order_push_enabled !== "true" &&
                    (v.order_bark_enabled === "true" || v.order_webhook_url?.trim() || v.order_notify_email?.trim()) && (
                      <Banner>
                        <strong>店主推送总开关已关闭</strong>
                        <p>开启并保存后，将按下方配置发送通知。顾客发货邮件由邮件通知开关单独控制。</p>
                        <button type="button" className="a-button" onClick={() => set("order_push_enabled", "true")}>
                          开启店主推送（需保存）
                        </button>
                      </Banner>
                    )}
                  <p className="a-note">开启后，已成交但遗漏通知的订单可到「支付对账」点击「核对渠道」补发；已发送的通知不会重复发送。</p>
                  <h3>Bark 手机通知</h3>
                  {toggle(
                    "order_bark_enabled",
                    "启用 Bark 通知",
                    "请同时开启店主推送。可售库存降至零、顾客提交或回复工单、登记换卡、升级或退款售后单时均会提醒。",
                  )}
                  {input(
                    "order_bark_server",
                    "Bark 服务器地址",
                    "留空使用 https://api.day.app；自建服务器填写根地址，不包含设备 Key。",
                    "url",
                    2048,
                  )}
                  {input(
                    "order_bark_key",
                    "Bark 设备 Key",
                    "例如链接 https://api.day.app/YourKey/测试 中，只填写 YourKey。保存后加密并显示为 ********；留空沿用。",
                    "password",
                  )}
                  {input(
                    "order_bark_group",
                    "Bark 消息分组",
                    "留空时按站点名称生成成交订单分组，最多 60 个字。",
                    "text",
                    60,
                  )}
                  <p className="a-inline-note">
                    成交通知列出商品、订单号、实收、成本与销售利润。售后通知可凭订单号和工单号或售后单号在后台查看详情。
                  </p>
                  <button
                    type="button"
                    className="a-button"
                    disabled={
                      barkTesting || busy || dirty(barkKeys) || !saved.order_bark_key
                    }
                    onClick={testBark}
                  >
                    <Send size={15} aria-hidden="true" />
                    {barkTesting ? "正在发送测试…" : "发送 Bark 测试通知"}
                  </button>
                  <p className="a-inline-note">
                    请先保存配置。测试仅使用已保存的地址和 Key，不发送真实订单。
                  </p>
                  {barkResult && (
                    <Banner success={barkResult.success}>
                      {barkResult.message}
                    </Banner>
                  )}
                </div>
              </section>
              <section className="a-panel a-settings-panel">
                <div className="a-settings-intro">
                  <i className="a-icon-blue">
                    <Mail size={22} />
                  </i>
                  <h2>Resend 邮件</h2>
                  <p>付款发货后，为顾客发送卡密与兑换入口。</p>
                  <a
                    href="https://resend.com/domains"
                    target="_blank"
                    rel="noreferrer"
                  >
                    管理已验证域名 <ExternalLink size={13} />
                  </a>
                </div>
                <div>
                  {toggle(
                    "resend_enabled",
                    "启用邮件通知",
                    "需要 Resend API Key 和已验证发件域名。",
                  )}
                  {input(
                    "resend_api_key",
                    "Resend API Key",
                    "已保存密钥显示为 ********；留空沿用。",
                    "password",
                  )}
                  {input(
                    "resend_from",
                    "发件邮箱",
                    "例如：泡泡铺 <orders@example.com>",
                  )}
                  <hr className="a-divider" />
                  {toggle(
                    "abandoned_reminder_enabled",
                    "未支付订单自动邮件挽回",
                    "顾客提交含邮箱的订单后超时未付款（且距关闭仍有余量），系统自动发送一封带续付链接的温和提醒邮件。",
                  )}
                  {v.abandoned_reminder_enabled === "true" && (
                    <Field
                      label="未支付挽回延迟（分钟）"
                      hint="建议 8–15 分钟（允许范围 3–60 分钟）。"
                    >
                      <input
                        type="number"
                        min={3}
                        max={60}
                        value={v.abandoned_reminder_delay_minutes || "10"}
                        onChange={(e) =>
                          set("abandoned_reminder_delay_minutes", e.target.value)
                        }
                      />
                    </Field>
                  )}
                  {toggle(
                    "renewal_reminder_enabled",
                    "订阅到期前自动续费提醒邮件",
                    "针对月付/季付/年付等周期型商品，在预计到期前自动给尚未复购的顾客发一封续费提醒邮件（已复购的顾客自动跳过，绝不打扰）。",
                  )}
                  {v.renewal_reminder_enabled === "true" && (
                    <>
                      <Field
                        label="提前提醒天数"
                        hint="默认到期前 3 天触发（允许范围 1–15 天）。"
                      >
                        <input
                          type="number"
                          min={1}
                          max={15}
                          value={v.renewal_reminder_lead_days || "3"}
                          onChange={(e) =>
                            set("renewal_reminder_lead_days", e.target.value)
                          }
                        />
                      </Field>
                      {input(
                        "renewal_coupon_code",
                        "老客续费专属优惠码（选填）",
                        "需先在「优惠与营销」创建对应优惠码；填写后将醒目展示在续费邮件中。",
                        "text",
                        32,
                      )}
                    </>
                  )}
                </div>
              </section>
              <section className="a-panel a-settings-panel">
                <div className="a-settings-intro">
                  <i className="a-icon-blue">
                    <Send size={22} />
                  </i>
                  <h2>Telegram 上新与补货频道</h2>
                  <p>
                    绑定你的官方通知频道后，上架新品可自动或一键播报给全部关注客户；填写公开频道链接后前台会自动展示关注入口。
                  </p>
                </div>
                <div>
                  {toggle(
                    "tg_channel_enabled",
                    "启用 Telegram 频道播报",
                    "将 Bot 添加为频道管理员并授予发送消息权限。",
                  )}
                  {toggle(
                    "tg_auto_broadcast_new",
                    "新增上架商品时自动播报",
                    "开启后，每次在「商品与定价」新增已定价的上架商品时自动推送一条上新通知到频道。",
                  )}
                  {input(
                    "tg_channel_bot_token",
                    "Telegram Bot Token",
                    "通过 @BotFather 创建 Bot 后获取的 Token。保存后加密并显示为 ********；留空沿用。",
                    "password",
                  )}
                  {input(
                    "tg_channel_chat_id",
                    "频道用户名或 ID",
                    "公开频道填 @频道用户名（如 @popopu_news），私有频道填 -100 开头的数字 ID。",
                    "text",
                    128,
                  )}
                  {input(
                    "tg_channel_url",
                    "公开频道订阅链接（前台展示）",
                    "例如 https://t.me/popopu_news；填写后将在首页、查单弹窗和新品邮件底部展示「加入 TG 通知频道」入口。",
                    "url",
                  )}
                  <button
                    type="button"
                    className="a-button"
                    disabled={
                      tgTesting ||
                      busy ||
                      dirty(tgKeys) ||
                      saved.tg_channel_enabled !== "true" ||
                      !saved.tg_channel_bot_token ||
                      !saved.tg_channel_chat_id
                    }
                    onClick={() => void testTelegram()}
                  >
                    <Send size={15} aria-hidden="true" />
                    {tgTesting ? "正在发送频道测试…" : "发送 Telegram 频道测试消息"}
                  </button>
                  <p className="a-inline-note">
                    请先保存配置后再测试；测试消息会直接发到上方频道，方便确认 Bot 权限。
                  </p>
                  {tgResult && (
                    <Banner success={tgResult.success}>{tgResult.message}</Banner>
                  )}
                </div>
              </section>
              <section className="a-panel a-settings-panel">
                <div className="a-settings-intro">
                  <i className="a-icon-violet">
                    <Webhook size={22} />
                  </i>
                  <h2>其他成交推送</h2>
                  <p>开启店主推送后，也可通过邮件和 Webhook 接收成交订单。</p>
                </div>
                <div>
                  {input(
                    "order_notify_email",
                    "店主接收邮箱",
                    "店主邮件需要同时启用 Resend。",
                  )}
                  {input(
                    "order_webhook_url",
                    "Webhook 地址",
                    "留空则不发送 Webhook。",
                    "url",
                  )}
                  {input(
                    "order_webhook_secret",
                    "Webhook 签名密钥",
                    "留空沿用已有密钥；接收端须校验 X-Wybo-Signature。",
                    "password",
                  )}
                  {input(
                    "tg_alert_chat_id",
                    "店主私密告警 Telegram Chat ID（选填）",
                    "填你自己的私聊数字 ID 或私密管理群 ID（复用上方 Bot Token）。仅用于上游直充余额/卡池受限等内部异常告警，绝不会发到公开客户频道。",
                    "text",
                    128,
                  )}
                </div>
              </section>
            </>
          )}
          {active.id === "payment" && (
            <section className="a-panel a-settings-panel">
              <div className="a-settings-intro">
                <i className="a-icon-green">
                  <CreditCard size={22} />
                </i>
                <h2>支付地址</h2>
                <p>支付平台回调与顾客付款后返回小铺的地址。</p>
              </div>
              <div>
                {input(
                  "pay_notify_base",
                  "公网回调基础地址",
                  "例如 https://shop.example.com/api/v1/pay/notify，不含渠道代码。",
                  "url",
                )}
                {input(
                  "pay_return_url",
                  "付款返回地址",
                  "例如 https://shop.example.com/orders。",
                  "url",
                )}
              </div>
            </section>
          )}
          {active.id === "redemption" && (
            <>
              <section className="a-panel a-settings-panel">
                <div className="a-settings-intro">
                  <i className="a-icon-blue">
                    <Zap size={22} />
                  </i>
                  <h2>自建代充服务接入</h2>
                  <p>
                    开启后，勾选「启用站内直接兑换」的商品会在付款出卡后直接引导顾客在订单页内完成验码、安全预检与实时充值。
                  </p>
                </div>
                <div>
                  <Field
                    label="接入模式"
                    hint="自托管 CDK 站默认对接 /api/v1/public/cdk/* 与 /api/v1/lookup/cdk；ZovoCard 直连对接官方 /api/v1/cdk/*。"
                  >
                    <select
                      value={v.cdk_redeem_mode || "self_hosted"}
                      onChange={(e) => set("cdk_redeem_mode", e.target.value)}
                    >
                      <option value="self_hosted">
                        自托管 CDK 兑换站（推荐，如 cdk.popopu.cc）
                      </option>
                      <option value="zovocard">ZovoCard 官方直连</option>
                    </select>
                  </Field>
                  {input(
                    "cdk_redeem_base_url",
                    "代充服务根地址",
                    "默认 https://cdk.popopu.cc；不含末尾斜杠，仅由服务端代为请求，顾客浏览器无需跨域直连。",
                    "url",
                  )}
                  {input(
                    "zovocard_api_key",
                    "ZovoCard OpenAPI Key（可选）",
                    "仅在需要调用 ZovoCard 官方 OpenAPI 同步订单详情时填写；自托管 CDK 站可留空。保存后加密并显示为 ********。",
                    "password",
                  )}
                </div>
              </section>
              <section className="a-panel a-settings-panel">
                <div className="a-settings-intro">
                  <i className="a-icon-violet">
                    <Mail size={22} />
                  </i>
                  <h2>未兑换自动提醒</h2>
                  <p>
                    顾客购买站内直充商品后若忘记继续兑换，系统将自动发送一封带订单直达按钮的提醒邮件（每单仅发一次）。
                  </p>
                </div>
                <div>
                  {toggle(
                    "cdk_reminder_enabled",
                    "启用未兑换邮件提醒",
                    "需同时在「邮件与推送」中开启 Resend 邮件通知。",
                  )}
                  <Field
                    label="提醒延迟时间（分钟）"
                    hint="付款完成超过设定分钟数且仍有未兑换卡密时发送，范围 5–1440 分钟（默认 15 分钟）。"
                  >
                    <input
                      type="number"
                      min="5"
                      max="1440"
                      value={v.cdk_reminder_delay_minutes || "15"}
                      onChange={(e) =>
                        set("cdk_reminder_delay_minutes", e.target.value)
                      }
                    />
                  </Field>
                </div>
              </section>
            </>
          )}
        </fieldset>
        <div className="a-site-save">
          <span role="status">
            {uploading
              ? "图片上传中，请稍候…"
              : dirty(active.keys)
                ? "当前分类有未保存的修改"
                : "设置已同步"}
          </span>
          <button className="a-button primary" disabled={busy || !!uploading || barkTesting}>
            <Save size={16} />
            {busy ? "保存中…" : "保存" + active.title}
          </button>
        </div>
      </form>
    </>
  );
}
