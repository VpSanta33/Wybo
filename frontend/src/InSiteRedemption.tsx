import { useCallback, useEffect, useMemo, useRef, useState, type ChangeEvent } from "react";
import { createPortal } from "react-dom";
import {
  AlertTriangle,
  ArrowLeft,
  ArrowRight,
  CheckCircle2,
  Download,
  ExternalLink,
  KeyRound,
  LoaderCircle,
  Lock,
  Puzzle,
  RefreshCw,
  ShieldAlert,
  ShieldCheck,
  Sparkles,
  Upload,
  X,
  Zap,
} from "lucide-react";
import {
  redeemCaptchaComplete,
  redeemCaptchaParams,
  redeemPreflight,
  redeemPreview,
  redeemRecoverSubscription,
  redeemStatus,
  redeemSubmit,
  type CardRedemptionView,
  type RedeemCaptchaCompleteResult,
  type RedeemCaptchaParamsResult,
  type RedeemPreflightResult,
  type RedeemRecoverResult,
  type ShopOrder,
} from "./api";

type ProductGuide = {
  title: string;
  inputLabel: string;
  placeholder: string;
  helpLink?: string;
  helpLinkLabel?: string;
  pluginDownloadUrl?: string;
  pluginFilename?: string;
  pluginName?: string;
  pluginVersion?: string;
  steps: string[];
};

const PRODUCT_GUIDES: Record<string, ProductGuide> = {
  gpt: {
    title: "ChatGPT",
    inputLabel: "ChatGPT 完整 Session JSON",
    placeholder: '{"user":{"email":"..."},"sessionToken":"...","accessToken":"...","statsigContext":{...}}',
    helpLink: "https://chatgpt.com/api/auth/session",
    helpLinkLabel: "获取 Session JSON",
    steps: [
      "在浏览器先登录需要充值的 ChatGPT 账号。",
      "点击右上角按钮打开 chatgpt.com/api/auth/session，全选并复制整段完整 JSON（须含 sessionToken 与 statsigContext，仅贴 eyJ 开头的 Access Token 会被拒绝）。",
      "粘贴到下方输入框，点击安全检查即可核验账号套餐、到期时间、续费状态与半价资格。",
    ],
  },
  claude: {
    title: "Claude",
    inputLabel: "Claude sessionKey",
    placeholder: "sk-ant-sid01-...",
    helpLink: "https://claude.ai",
    helpLinkLabel: "打开 Claude 官网",
    steps: [
      "在浏览器登录需要充值的 Claude 账号。",
      "按 F12 打开开发者工具 → Application → Cookies → https://claude.ai。",
      "复制名称为 sessionKey 的值（以 sk-ant- 开头）并粘贴到下方。",
    ],
  },
  grok: {
    title: "Grok / SuperGrok",
    inputLabel: "Grok SSO Cookie",
    placeholder: "粘贴 grok.com 的 sso Cookie 值",
    helpLink: "https://grok.com",
    helpLinkLabel: "打开 Grok 官网",
    steps: [
      "在浏览器登录目标 Grok 账号。",
      "按 F12 打开开发者工具 → Application → Cookies → https://grok.com。",
      "复制名称为 sso 的值并粘贴到下方。",
    ],
  },
  x: {
    title: "X Premium",
    inputLabel: "X 账号 auth_token",
    placeholder: '粘贴 x.com 的 auth_token（可填裸值、含 auth_token= 的 Cookie 串或 {"auth_token":"..."}）',
    helpLink: "https://x.com",
    helpLinkLabel: "打开 X 官网",
    steps: [
      "在浏览器登录目标 X 账号。",
      "按 F12 打开开发者工具 → Application → Cookies → https://x.com，复制 auth_token 的值（无需 ct0）。",
      "粘贴到下方输入框，点击执行安全检查。",
    ],
  },
  gemini: {
    title: "Gemini / Google One AI",
    inputLabel: "Google 登录 Cookie JSON",
    placeholder:
      '粘贴插件一键复制的 Google Cookie JSON（{"format":"google-cookie-export/v1","email":"...","cookies":[...]}），或点击右侧导入 .json 文件',
    helpLink: "https://myaccount.google.com/",
    helpLinkLabel: "打开 Google 账号页",
    pluginDownloadUrl: "/downloads/popo-gemini-cookie-helper.zip",
    pluginFilename: "popo-gemini-cookie-helper.zip",
    pluginName: "泡泡铺 Gemini Cookie 助手",
    pluginVersion: "v1.0.0",
    steps: [
      "点击上方「下载浏览器插件」下载 popo-gemini-cookie-helper.zip 并解压到本地文件夹。",
      "在 Chrome / Edge 地址栏打开 chrome://extensions，开启右上角「开发者模式」，点击「加载已解压的扩展程序」选择解压后的文件夹。",
      "在浏览器登录目标 Google 账号后，点击右上角插件图标，核对邮箱后点「一键复制 Gemini Cookie」，再粘贴到下方（或点「导入 .json 文件」）。",
    ],
  },
  nous: {
    title: "Nous Hermes",
    inputLabel: "Nous Portal nas-session",
    placeholder: "粘贴 portal.nousresearch.com 的 nas-session 值",
    helpLink: "https://portal.nousresearch.com",
    helpLinkLabel: "打开 Nous Portal",
    steps: [
      "登录 portal.nousresearch.com。",
      "在开发者工具 Cookies 中复制 nas-session 的值粘贴到下方。",
    ],
  },
  devin: {
    title: "Devin",
    inputLabel: "Devin 账号凭据",
    placeholder: "粘贴 Devin 登录会话凭据",
    helpLink: "https://app.devin.ai",
    helpLinkLabel: "打开 Devin 官网",
    steps: ["在浏览器登录目标 Devin 账号后，按商品说明复制登录会话凭据粘贴到下方。"],
  },
  opencode: {
    title: "opencode",
    inputLabel: "opencode 登录 Cookie（__Host-console_session）",
    placeholder: "粘贴 __Host-console_session=st_... 或 st_... 令牌",
    helpLink: "https://opencode.ai",
    helpLinkLabel: "打开 opencode 官网",
    steps: [
      "在浏览器登录目标 opencode.ai 账号。",
      "在开发者工具 Cookies 中复制 __Host-console_session 的值（以 st_ 开头）粘贴到下方。",
    ],
  },
};

const STAGE_LABELS: Record<string, string> = {
  submitting: "正在提交充值请求",
  cdk_accepted: "卡密已受理，排队处理中",
  queued: "任务排队中",
  awaiting_card: "正在分配支付通道",
  funding_pending: "正在准备支付通道",
  dispatching: "正在连接目标账号执行充值",
  processing: "正在自动处理充值任务",
  running: "正在完成会员开通",
  plus_paid: "付款已完成，正在确认会员权益",
  native_captcha: "需要您完成 3DS 安全验证",
  syncing: "正在同步最新进度",
  completed: "充值已完成",
  done: "充值已完成",
};

const RENEWAL_LABELS: Record<string, string> = {
  cancelled: "自动续费已取消",
  canceled: "自动续费已取消",
  off: "自动续费已关闭",
  disabled: "自动续费已关闭",
  active: "自动续费开启中",
  pending: "正在关闭自动续费",
};

type StripeJSInstance = {
  retrievePaymentIntent: (
    clientSecret: string,
  ) => Promise<{ paymentIntent?: { status?: string }; error?: { message?: string } }>;
  handleNextAction: (params: {
    clientSecret: string;
  }) => Promise<{ paymentIntent?: { status?: string }; error?: { message?: string } }>;
};

declare global {
  interface Window {
    Stripe?: (publishableKey: string) => StripeJSInstance;
  }
}

let stripeScriptPromise: Promise<void> | null = null;
function loadStripeJS(): Promise<void> {
  if (typeof window !== "undefined" && typeof window.Stripe === "function") {
    return Promise.resolve();
  }
  if (!stripeScriptPromise) {
    stripeScriptPromise = new Promise<void>((resolve, reject) => {
      const existing = document.querySelector<HTMLScriptElement>(
        'script[src="https://js.stripe.com/v3/"]',
      );
      if (existing) {
        existing.addEventListener("load", () => resolve(), { once: true });
        existing.addEventListener("error", () => reject(new Error("无法加载 Stripe 验证组件")), {
          once: true,
        });
        return;
      }
      const script = document.createElement("script");
      script.src = "https://js.stripe.com/v3/";
      script.async = true;
      script.onload = () => resolve();
      script.onerror = () => {
        stripeScriptPromise = null;
        reject(new Error("无法加载安全验证组件，请检查网络后重试"));
      };
      document.head.appendChild(script);
    });
  }
  return stripeScriptPromise;
}

// Per ZovoCard §6.21: Stripe clientSecret does not expire at expiresAt;
// actively tear down Stripe challenge iframes as soon as expiresAt passes.
function cleanupStripeChallengeIframes() {
  if (typeof document === "undefined") return;
  const iframes = document.querySelectorAll<HTMLIFrameElement>(
    'iframe[name^="__privateStripe"]',
  );
  iframes.forEach((frame) => {
    const host = frame.parentElement;
    if (host && host !== document.body && host.childElementCount <= 2) {
      host.remove();
    } else {
      frame.remove();
    }
  });
}

function inspectLocalCredential(productType: string, raw: string): {
  valid: boolean;
  email?: string;
  info?: string;
  warning?: string;
  error?: string;
} {
  const value = raw.trim();
  if (!value) return { valid: false };
  if (productType === "gemini") {
    const byteLen = new TextEncoder().encode(value).length;
    if (byteLen > 262144) {
      return {
        valid: false,
        error: "Google Cookie 内容超过 256KB 上限，请使用上方「泡泡铺 Gemini Cookie 助手」重新导出",
      };
    }
    const coreNames = new Set([
      "SID",
      "SAPISID",
      "APISID",
      "__Secure-1PSID",
      "__Secure-3PSID",
      "__Secure-1PAPISID",
    ]);
    if (value.startsWith("{") || value.startsWith("[")) {
      try {
        const parsed: unknown = JSON.parse(value);
        if (Array.isArray(parsed)) {
          const hasCore = parsed.some(
            (c) =>
              c &&
              typeof c === "object" &&
              typeof (c as { name?: unknown }).name === "string" &&
              coreNames.has((c as { name: string }).name),
          );
          if (!parsed.length || !hasCore) {
            return {
              valid: false,
              error:
                "该 Cookie 数组缺少 Google 核心登录态（SID / SAPISID / __Secure-1PSID 等），请确认已在浏览器登录目标 Google 账号后使用插件重新复制",
            };
          }
          return {
            valid: true,
            info: `已识别有效 Google 登录 Cookie（共 ${parsed.length} 条），可以进入下一步确认充值。`,
          };
        }
        if (parsed && typeof parsed === "object") {
          const obj = parsed as Record<string, unknown>;
          const email = typeof obj.email === "string" ? obj.email : undefined;
          if (Array.isArray(obj.cookies)) {
            const hasCore = obj.cookies.some(
              (c) =>
                c &&
                typeof c === "object" &&
                typeof (c as { name?: unknown }).name === "string" &&
                coreNames.has((c as { name: string }).name),
            );
            if (!obj.cookies.length || !hasCore) {
              return {
                valid: false,
                email,
                error:
                  "Cookie JSON 缺少 Google 核心登录态（SID / SAPISID / __Secure-1PSID 等），请先登录目标 Google 账号后再用插件一键复制",
              };
            }
            return {
              valid: true,
              email,
              info: `已识别完整 Google 登录 Cookie（共 ${obj.cookies.length} 条），可以进入下一步确认充值。`,
            };
          }
          if (typeof obj.email === "string" && typeof obj.password === "string") {
            return {
              valid: true,
              email,
              warning: "已识别账号密码 JSON，建议优先使用上方浏览器插件复制 Google Cookie 以提高成功率。",
            };
          }
        }
        return {
          valid: false,
          error:
            "JSON 中未找到 cookies 列表，请使用上方「泡泡铺 Gemini Cookie 助手」点击一键复制后粘贴",
        };
      } catch {
        return {
          valid: false,
          error:
            "Google Cookie JSON 格式不完整，请确认完整复制了插件输出的全部内容或直接导入 .json 文件",
        };
      }
    }
    if (/(?:__Secure-1PSID|SAPISID|SID)=/.test(value)) {
      return {
        valid: true,
        info: "已识别 Google 原始 Cookie 串，可以进入下一步确认充值。",
      };
    }
    if (value.startsWith("1//") || value.includes("----")) {
      return {
        valid: true,
        email: value.includes("----") ? value.split("----")[0]?.trim() : undefined,
        warning: "已识别备用凭据格式，建议优先使用上方浏览器插件复制 Google Cookie。",
      };
    }
    return {
      valid: false,
      error:
        "未识别到有效的 Google Cookie，请先下载并安装上方「泡泡铺 Gemini Cookie 助手」，一键复制后再粘贴",
    };
  }
  if (productType === "gpt") {
    if (/^eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+/.test(value)) {
      return {
        valid: false,
        error:
          "仅贴 eyJ 开头的 Access Token 会被拒绝，请打开 chatgpt.com/api/auth/session 复制整段完整 JSON（需含 sessionToken）",
      };
    }
    try {
      const parsed = JSON.parse(value) as Record<string, unknown>;
      if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
        return { valid: false, error: "请粘贴完整的 JSON 对象（以 { 开头、} 结尾）" };
      }
      const userObj = parsed.user as Record<string, unknown> | undefined;
      const email = typeof userObj?.email === "string" ? userObj.email : undefined;
      const sessionToken = typeof parsed.sessionToken === "string" ? parsed.sessionToken : "";
      if (!sessionToken) {
        return {
          valid: false,
          email,
          error: "JSON 中缺少 sessionToken，请确认是在已登录状态下打开 chatgpt.com/api/auth/session 并完整复制",
        };
      }
      if (typeof parsed.expires === "string") {
        const expMs = Date.parse(parsed.expires);
        if (!Number.isNaN(expMs) && expMs < Date.now()) {
          return {
            valid: false,
            email,
            error: "该 Session 已过期，请重新登录 ChatGPT 后刷新获取最新 Session JSON",
          };
        }
      }
      const recommended = [
        "accessToken",
        "account",
        "authProvider",
        "expires",
        "sessionToken",
        "user",
        "statsigContext",
      ];
      const missing = recommended.filter((k) => !(k in parsed));
      if (missing.length > 0) {
        return {
          valid: true,
          email,
          warning: `已识别到 sessionToken，但缺少建议字段（${missing.join("、")}），如预检提示不完整请重新完整复制页面全部内容`,
        };
      }
      return { valid: true, email };
    } catch {
      return {
        valid: false,
        error: "Session JSON 格式不正确，请确保完整复制了 chatgpt.com/api/auth/session 页面上的全部内容",
      };
    }
  }
  if (productType === "claude") {
    if (!value.startsWith("sk-ant-")) {
      return {
        valid: true,
        warning: "Claude sessionKey 通常以 sk-ant- 开头，请确认复制的是 sessionKey Cookie 值",
      };
    }
    return { valid: true };
  }
  if (productType === "x") {
    if (value.startsWith("{")) {
      try {
        const parsed = JSON.parse(value) as Record<string, unknown>;
        if (!parsed.auth_token) {
          return { valid: false, error: "X 凭据 JSON 须包含 auth_token 字段" };
        }
        return { valid: true };
      } catch {
        return { valid: false, error: 'X 凭据 JSON 格式不正确，可直接粘贴 auth_token 裸值或 {"auth_token":"..."}' };
      }
    }
    return { valid: true };
  }
  return { valid: true };
}

function formatPlanLabel(plan?: string): string {
  const raw = (plan || "").trim();
  if (!raw) return "未识别";
  const lower = raw.toLowerCase();
  const map: Record<string, string> = {
    free: "Free（免费版）",
    go: "Go",
    plus: "Plus",
    chatgptplusplan: "Plus",
    plus_half: "Plus 半价",
    pro: "Pro",
    pro_5x: "Pro 5x",
    pro_20x: "Pro 20x",
    pro_50x: "Pro 50x",
    promax: "Pro 50x",
    chatgptpromax: "Pro 50x",
    team: "Team",
    max_5x: "Max 5x",
    max_20x: "Max 20x",
  };
  return map[lower] || raw;
}

function formatSubStatusLabel(pf: RedeemPreflightResult): {
  label: string;
  tone: "ok" | "warn" | "muted";
} {
  if (pf.is_delinquent) return { label: "欠费 / 宽限期", tone: "warn" };
  const s = (pf.subscription_status || "").toLowerCase().trim();
  if (s === "active" || s === "trialing" || pf.has_active_subscription === true) {
    return { label: "有效", tone: "ok" };
  }
  if (s === "past_due" || s === "unpaid" || s === "grace_period") {
    return { label: "宽限期 / 待处理", tone: "warn" };
  }
  if (
    s === "inactive" ||
    s === "canceled" ||
    s === "cancelled" ||
    s === "none" ||
    pf.has_active_subscription === false ||
    (pf.current_plan || "").toLowerCase() === "free"
  ) {
    return { label: "未订阅", tone: "muted" };
  }
  return { label: pf.subscription_status || "上游未提供", tone: "muted" };
}

function formatDateTime(iso?: string): string {
  if (!iso) return "";
  const ms = Date.parse(iso);
  if (Number.isNaN(ms)) return iso;
  const d = new Date(ms);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

function formatRemainingDuration(iso?: string): string {
  if (!iso) return "";
  const ms = Date.parse(iso);
  if (Number.isNaN(ms)) return "";
  const diff = ms - Date.now();
  if (diff <= 0) return "已到期";
  const totalMin = Math.floor(diff / 60000);
  const days = Math.floor(totalMin / (60 * 24));
  const hours = Math.floor((totalMin % (60 * 24)) / 60);
  const mins = totalMin % 60;
  if (days > 0) return `${days} 天 ${hours} 小时`;
  if (hours > 0) return `${hours} 小时 ${mins} 分钟`;
  return `${Math.max(1, mins)} 分钟`;
}

function formatSubscriptionSource(src?: string): string {
  const s = (src || "").toLowerCase().trim();
  if (!s) return "上游未提供";
  if (s.includes("web")) return "网页端";
  if (s.includes("apple") || s.includes("ios")) return "Apple App Store";
  if (s.includes("google") || s.includes("android") || s.includes("play")) return "Google Play";
  if (s.includes("mobile")) return "移动端";
  return src || "上游未提供";
}

function formatQuotePrice(minor?: number, currency?: string, exponent = 2): string {
  if (!minor || minor <= 0) return "";
  const val = (minor / Math.pow(10, exponent)).toFixed(exponent);
  return `${(currency || "USD").toUpperCase()} ${val}`;
}

function isCDKLockedForRetry(cdkStatus?: string): boolean {
  const s = (cdkStatus || "").toLowerCase().trim();
  return s === "used" || s === "consumed" || s === "disabled" || s === "expired";
}

function statusMeta(r: CardRedemptionView): {
  label: string;
  tone: "neutral" | "info" | "warn" | "success" | "danger";
} {
  if (r.succeeded) return { label: "充值成功", tone: "success" };
  if (r.needs_captcha) return { label: "需完成 3DS 验证", tone: "warn" };
  if (r.in_progress) return { label: "充值处理中", tone: "info" };
  if (r.status === "unredeemed" || !r.status) return { label: "待兑换", tone: "neutral" };
  return {
    label: isCDKLockedForRetry(r.cdk_status) ? "充值失败" : "未完成 · 可重试",
    tone: "danger",
  };
}

function formatClock(sec: number) {
  const s = Math.max(0, Math.floor(sec));
  const mm = String(Math.floor(s / 60)).padStart(2, "0");
  const ss = String(s % 60).padStart(2, "0");
  return `${mm}:${ss}`;
}

export interface RedeemApiAdapter {
  preview: () => Promise<{
    already_active: boolean;
    redemption: CardRedemptionView;
  }>;
  preflight: (session: string) => Promise<RedeemPreflightResult>;
  recover: (preflightToken: string) => Promise<RedeemRecoverResult>;
  submit: (payload: {
    preflightToken?: string;
    session?: string;
  }) => Promise<CardRedemptionView>;
  status: () => Promise<CardRedemptionView>;
  captchaParams: () => Promise<RedeemCaptchaParamsResult>;
  captchaComplete: () => Promise<RedeemCaptchaCompleteResult>;
}

export function RedemptionModal({
  orderNo,
  contact,
  rec,
  index,
  total,
  onUpdate,
  onSyncOrder,
  onClose,
  adapter,
  inline = false,
  closeLabel,
}: {
  orderNo: string;
  contact: string;
  rec: CardRedemptionView;
  index: number;
  total: number;
  onUpdate: (next: CardRedemptionView) => void;
  onSyncOrder: () => void;
  onClose: () => void;
  adapter?: RedeemApiAdapter;
  inline?: boolean;
  closeLabel?: string;
}) {
  const [step, setStep] = useState<1 | 2 | 3 | 4>(() => {
    if (rec.succeeded || rec.in_progress) return 4;
    if (rec.status && rec.status !== "unredeemed") return 1;
    if (rec.token_expires_at && Date.parse(rec.token_expires_at) > Date.now()) return 2;
    return 1;
  });
  const [sessionInput, setSessionInput] = useState("");
  const [preflight, setPreflight] = useState<RedeemPreflightResult | null>(null);
  const [recoverChecked, setRecoverChecked] = useState(false);
  const [authorized, setAuthorized] = useState(false);
  const [busy, setBusy] = useState<
    "" | "preview" | "preflight" | "recover" | "submit" | "sync" | "captcha"
  >("");
  const [error, setError] = useState("");
  const [captchaDeadline, setCaptchaDeadline] = useState<number>(0);
  const [captchaNow, setCaptchaNow] = useState<number>(() => Date.now());
  const [captchaNotice, setCaptchaNotice] = useState("");
  const captchaExpiredRef = useRef(false);
  const autoPreviewRanRef = useRef(false);
  const cookieFileInputRef = useRef<HTMLInputElement>(null);

  async function handleImportCookieFile(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    event.target.value = "";
    if (!file) return;
    if (file.size > 262144) {
      setError("所选文件超过 256KB 上限，请确认选择的是插件导出的 Google Cookie .json 文件");
      return;
    }
    try {
      const text = await file.text();
      setSessionInput(text.trim());
      setError("");
    } catch {
      setError("读取文件失败，请改为在插件中点击「一键复制」后粘贴");
    }
  }

  const guide = PRODUCT_GUIDES[rec.product_type] || PRODUCT_GUIDES.gpt;
  const localCheck = useMemo(
    () => inspectLocalCredential(rec.product_type, sessionInput),
    [rec.product_type, sessionInput],
  );
  const meta = statusMeta(rec);
  const isFailed =
    !rec.succeeded && !rec.in_progress && rec.status !== "unredeemed" && !!rec.status;
  const isRetryLocked = isCDKLockedForRetry(rec.cdk_status);
  const lockClose = busy === "submit" || busy === "captcha";

  const handleClose = useCallback(() => {
    if (lockClose) return;
    onClose();
  }, [lockClose, onClose]);

  // Body scroll lock + Escape key close (modal mode only)
  useEffect(() => {
    if (inline) return;
    const prev = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") handleClose();
    };
    window.addEventListener("keydown", onKey);
    return () => {
      document.body.style.overflow = prev;
      window.removeEventListener("keydown", onKey);
    };
  }, [handleClose, inline]);

  const pollStatus = useCallback(
    async (silent = true) => {
      if (!silent) {
        setBusy("sync");
        setError("");
      }
      try {
        const fresh = adapter
          ? await adapter.status()
          : await redeemStatus(orderNo, rec.card_id, contact);
        onUpdate(fresh);
        if (fresh.succeeded || fresh.in_progress) {
          setStep(4);
        }
        if (fresh.succeeded && !rec.succeeded) {
          onSyncOrder();
        }
      } catch (e) {
        if (!silent) setError((e as Error).message);
      } finally {
        if (!silent) setBusy("");
      }
    },
    [adapter, orderNo, rec.card_id, rec.succeeded, contact, onUpdate, onSyncOrder],
  );

  const runPreview = useCallback(async () => {
    setBusy("preview");
    setError("");
    try {
      const res = adapter
        ? await adapter.preview()
        : await redeemPreview(orderNo, rec.card_id, contact);
      onUpdate(res.redemption);
      setPreflight(null);
      setRecoverChecked(false);
      setAuthorized(false);
      if (res.already_active || res.redemption.succeeded || res.redemption.in_progress) {
        setStep(4);
      } else {
        setStep(2);
      }
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy("");
    }
  }, [adapter, orderNo, rec.card_id, contact, onUpdate]);

  // Auto-run Step 1 preview immediately when opening an unredeemed card modal
  useEffect(() => {
    if (autoPreviewRanRef.current) return;
    if (!rec.succeeded && !rec.in_progress && step === 1 && !isFailed) {
      autoPreviewRanRef.current = true;
      void runPreview();
    }
  }, [rec.succeeded, rec.in_progress, step, isFailed, runPreview]);

  // Automatic 3.5s polling while in-progress
  useEffect(() => {
    if (!rec.in_progress || rec.succeeded) return;
    const id = window.setInterval(() => {
      void pollStatus(true);
    }, 3500);
    return () => window.clearInterval(id);
  }, [rec.in_progress, rec.succeeded, pollStatus]);

  // Countdown + hard-stop Stripe 3DS teardown on expiresAt (§6.21)
  useEffect(() => {
    if (!captchaDeadline) return;
    const id = window.setInterval(() => {
      const now = Date.now();
      setCaptchaNow(now);
      if (now >= captchaDeadline) {
        captchaExpiredRef.current = true;
        cleanupStripeChallengeIframes();
        setCaptchaNotice(
          "本次 3DS 安全验证倒计时已结束，已自动关闭验证窗口以防超时扣款。正在等待系统更新状态。",
        );
        window.clearInterval(id);
      }
    }, 500);
    return () => window.clearInterval(id);
  }, [captchaDeadline]);

  async function handleRunPreflight() {
    if (busy || !sessionInput.trim()) return;
    if (localCheck.error) {
      setError(localCheck.error);
      return;
    }
    if (!rec.supports_preflight) {
      setPreflight({
        preflight_skipped: true,
        supports_preflight: false,
        requires_preflight_token: false,
        eligible: true,
        account_email_masked: "",
        current_plan: "",
        subscription_status: "",
        subscription_recovery_required: false,
        recovery_message: "",
        warnings: [],
        message: "该商品无需安全预检，请核对后确认充值。",
      });
      setStep(4);
      return;
    }
    setBusy("preflight");
    setError("");
    try {
      const res = adapter
        ? await adapter.preflight(sessionInput.trim())
        : await redeemPreflight(orderNo, rec.card_id, contact, sessionInput.trim());
      setPreflight(res);
      setRecoverChecked(false);
      if (res.preflight_skipped) {
        setStep(4);
      } else {
        setStep(3);
      }
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy("");
    }
  }

  async function handleRecoverSubscription() {
    if (busy || !preflight?.preflight_token || !recoverChecked) return;
    setBusy("recover");
    setError("");
    try {
      const res = adapter
        ? await adapter.recover(preflight.preflight_token)
        : await redeemRecoverSubscription(
            orderNo,
            rec.card_id,
            contact,
            preflight.preflight_token,
          );
      if (res.preflight) {
        setPreflight(res.preflight);
      } else if (res.status === "cleared") {
        setPreflight((prev) =>
          prev
            ? {
                ...prev,
                subscription_recovery_required: false,
                eligible: true,
                message: res.message || "已解除宽限期原订阅，可继续充值。",
              }
            : prev,
        );
      } else {
        setError(res.message || "原订阅解除仍在处理中，请稍候重新执行安全检查");
      }
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy("");
    }
  }

  async function handleSubmitRedeem() {
    if (busy || !authorized) return;
    setBusy("submit");
    setError("");
    try {
      const requiresToken =
        preflight?.requires_preflight_token ?? rec.requires_preflight_token;
      const fresh = adapter
        ? await adapter.submit({
            preflightToken: requiresToken ? preflight?.preflight_token : undefined,
            session: requiresToken ? undefined : sessionInput.trim(),
          })
        : await redeemSubmit(orderNo, rec.card_id, contact, {
            preflightToken: requiresToken ? preflight?.preflight_token : undefined,
            session: requiresToken ? undefined : sessionInput.trim(),
          });
      setSessionInput("");
      setPreflight(null);
      onUpdate(fresh);
      setStep(4);
      if (fresh.succeeded) {
        onSyncOrder();
      }
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy("");
    }
  }

  async function handleNativeCaptcha() {
    if (busy) return;
    setBusy("captcha");
    setError("");
    setCaptchaNotice("");
    captchaExpiredRef.current = false;
    try {
      const params = adapter
        ? await adapter.captchaParams()
        : await redeemCaptchaParams(orderNo, rec.card_id, contact);
      if (!params.publishable_key || !params.client_secret) {
        throw new Error("未获取到有效的 3DS 验证参数，请点击刷新状态后重试");
      }
      const deadline =
        params.expires_at_ms > 0 ? params.expires_at_ms : Date.now() + 180_000;
      if (Date.now() >= deadline - 3000) {
        throw new Error("本次安全验证已超时，请等待系统刷新状态，切勿继续验证");
      }
      setCaptchaDeadline(deadline);
      setCaptchaNow(Date.now());
      await loadStripeJS();
      if (captchaExpiredRef.current || Date.now() >= deadline - 2000) {
        cleanupStripeChallengeIframes();
        throw new Error("安全验证已超时，已中止本次验证以防风险");
      }
      const stripe = window.Stripe?.(params.publishable_key);
      if (!stripe) {
        throw new Error("Stripe 安全验证组件初始化失败");
      }
      const retrieved = await stripe.retrievePaymentIntent(params.client_secret);
      if (retrieved.error) {
        throw new Error(retrieved.error.message || "验证会话读取失败");
      }
      if (captchaExpiredRef.current || Date.now() >= deadline - 1500) {
        cleanupStripeChallengeIframes();
        throw new Error("验证已超时，已自动关闭验证窗口");
      }
      const actionResult = await stripe.handleNextAction({
        clientSecret: params.client_secret,
      });
      cleanupStripeChallengeIframes();
      if (captchaExpiredRef.current || Date.now() >= deadline) {
        setCaptchaDeadline(0);
        setCaptchaNotice("验证窗口已超过有效期，系统将同步最新结果。");
        await pollStatus(true);
        return;
      }
      if (actionResult.error) {
        setCaptchaNotice(actionResult.error.message || "安全验证未通过，正在回报结果…");
      }
      const completed = adapter
        ? await adapter.captchaComplete()
        : await redeemCaptchaComplete(orderNo, rec.card_id, contact);
      setCaptchaDeadline(0);
      onUpdate(completed.redemption);
      setCaptchaNotice(
        completed.user_message ||
          (completed.granted
            ? "安全验证已通过，充值将继续自动完成。"
            : completed.retry_allowed
              ? `验证尚未通过，剩余可尝试 ${completed.attempts_left} 次。`
              : "验证已完成上报，正在等待最终结果。"),
      );
    } catch (e) {
      cleanupStripeChallengeIframes();
      setCaptchaDeadline(0);
      setError((e as Error).message);
    } finally {
      setBusy("");
    }
  }

  const remainingCaptchaSec =
    captchaDeadline > 0
      ? Math.max(0, Math.ceil((captchaDeadline - captchaNow) / 1000))
      : rec.captcha_expires_at
        ? Math.max(0, Math.ceil((Date.parse(rec.captcha_expires_at) - Date.now()) / 1000))
        : 0;

  const stepLabels = rec.supports_preflight
    ? ["自动验码", "填写凭据", "安全检查", "完成充值"]
    : ["自动验码", "填写凭据", "完成充值"];
  const activeVisualStep = rec.supports_preflight ? step : step === 4 ? 3 : step;

  const sheetNode = (
      <div
        className={`insite-modal-sheet${inline ? " is-inline" : ""}`}
        role={inline ? "region" : "dialog"}
        aria-modal={inline ? undefined : true}
        aria-label={`站内兑换充值 · ${rec.product_name || guide.title}`}
      >
        {/* Header */}
        <header className="insite-modal-head">
          <div className="insite-modal-head-top">
            <div className="insite-modal-tags">
              <span className="insite-card-badge">
                <Zap size={13} aria-hidden="true" />
                {total > 1 ? `第 ${index + 1} / ${total} 份` : "站内一键直充"}
              </span>
              {rec.plan_key && <span className="insite-plan-tag">{rec.plan_key}</span>}
              <span className={`insite-status is-${meta.tone}`}>{meta.label}</span>
            </div>
            <button
              type="button"
              className={inline ? "insite-inline-switch" : "insite-modal-close"}
              onClick={handleClose}
              disabled={lockClose}
              aria-label={closeLabel || "关闭兑换弹窗"}
            >
              {inline ? (closeLabel || "更换卡密") : <X size={18} />}
            </button>
          </div>
          <h3 className="insite-modal-title">{rec.product_name || guide.title}</h3>

          {!rec.succeeded && (
            <ol className="insite-modal-stepper" aria-label="站内充值步骤">
              {stepLabels.map((label, idx) => {
                const num = idx + 1;
                const done = num < activeVisualStep;
                const current = num === activeVisualStep;
                return (
                  <li
                    key={label}
                    className={done ? "is-done" : current ? "is-active" : ""}
                  >
                    <span className="insite-step-dot">{done ? "✓" : num}</span>
                    <span className="insite-step-label">{label}</span>
                  </li>
                );
              })}
            </ol>
          )}
        </header>

        {/* Scrollable Body */}
        <div className="insite-modal-body">
          {error && (
            <div className="insite-alert is-danger" role="alert">
              <AlertTriangle size={16} aria-hidden="true" />
              <span>{error}</span>
            </div>
          )}

          {/* Completed Receipt */}
          {rec.succeeded && (
            <div className="insite-success-box">
              <div className="insite-success-head">
                <span className="insite-success-icon">
                  <CheckCircle2 size={24} aria-hidden="true" />
                </span>
                <div>
                  <h4>会员充值已完成</h4>
                  <p>会员权益已送达您的目标账号，刷新目标官网即可生效。</p>
                </div>
              </div>
              <dl className="insite-receipt-meta">
                {rec.account_email_masked && (
                  <div>
                    <dt>充值账号</dt>
                    <dd>{rec.account_email_masked}</dd>
                  </div>
                )}
                {rec.plan_key && (
                  <div>
                    <dt>开通套餐</dt>
                    <dd>{rec.plan_key}</dd>
                  </div>
                )}
                {rec.renewal_status && (
                  <div>
                    <dt>自动续费</dt>
                    <dd>
                      {RENEWAL_LABELS[rec.renewal_status.toLowerCase()] ||
                        rec.renewal_status}
                    </dd>
                  </div>
                )}
                {rec.completed_at && (
                  <div>
                    <dt>完成时间</dt>
                    <dd>{new Date(rec.completed_at).toLocaleString("zh-CN")}</dd>
                  </div>
                )}
              </dl>
            </div>
          )}

          {/* Step 1: Auto Previewing or Retry Entry */}
          {!rec.succeeded && !rec.in_progress && step === 1 && (
            <div className="insite-step-panel">
              {busy === "preview" ? (
                <div className="insite-preview-loading">
                  <span className="insite-loading-orb">
                    <LoaderCircle size={26} className="spin" />
                  </span>
                  <strong>正在自动核验您的卡密…</strong>
                  <p>系统已自动携带本单卡密建立加密兑换会话，马上进入下一步。</p>
                </div>
              ) : (
                <>
                  {isFailed && (
                    <div className="insite-alert is-warn">
                      <ShieldAlert size={16} aria-hidden="true" />
                      <div>
                        <strong>上次充值未成功</strong>
                        <p>
                          {rec.last_message ||
                            "请核对目标账号状态后重试，或刷新状态确认卡密是否已释放。"}
                        </p>
                      </div>
                    </div>
                  )}
                  <div className="insite-welcome-card">
                    <Sparkles size={20} aria-hidden="true" />
                    <div>
                      <strong>准备就绪 · 免复制卡密</strong>
                      <p>
                        点击下方「开始自动验码」，按引导填写您的{" "}
                        <strong>{guide.title}</strong> 账号凭据即可在站内完成充值。
                      </p>
                    </div>
                  </div>
                </>
              )}
            </div>
          )}

          {/* Step 2: Credential Input + Local Live Parser */}
          {!rec.succeeded && !rec.in_progress && step === 2 && (
            <div className="insite-step-panel">
              {guide.pluginDownloadUrl && (
                <div className="insite-plugin-card">
                  <div className="insite-plugin-main">
                    <span className="insite-plugin-icon" aria-hidden="true">
                      <Puzzle size={19} />
                    </span>
                    <div className="insite-plugin-copy">
                      <strong>
                        {guide.pluginName || "Gemini Cookie 浏览器插件"}
                        {guide.pluginVersion && (
                          <small>{guide.pluginVersion}</small>
                        )}
                      </strong>
                      <p>Chrome / Edge 通用 · 仅在本地读取 Google Cookie，不向第三方上传</p>
                    </div>
                  </div>
                  <a
                    href={guide.pluginDownloadUrl}
                    download={guide.pluginFilename || "popo-gemini-cookie-helper.zip"}
                    className="insite-plugin-dl"
                  >
                    <Download size={14} aria-hidden="true" />
                    下载插件 (.zip)
                  </a>
                </div>
              )}

              <div className="insite-guide-box">
                <div className="insite-guide-head">
                  <strong>
                    <KeyRound size={15} aria-hidden="true" /> 获取 {guide.title} 账号凭据
                  </strong>
                  {guide.helpLink && (
                    <a
                      href={guide.helpLink}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="insite-ext-pill"
                    >
                      {guide.helpLinkLabel || "打开官网"}
                      <ExternalLink size={12} aria-hidden="true" />
                    </a>
                  )}
                </div>
                <ol>
                  {guide.steps.map((s, i) => (
                    <li key={i}>{s}</li>
                  ))}
                </ol>
              </div>

              <div className="insite-field">
                <div className="insite-field-top">
                  <label htmlFor="insite-credential-textarea">{guide.inputLabel}</label>
                  {rec.product_type === "gemini" && (
                    <>
                      <input
                        ref={cookieFileInputRef}
                        type="file"
                        accept=".json,application/json,text/plain"
                        className="sr-only"
                        onChange={(e) => void handleImportCookieFile(e)}
                      />
                      <button
                        type="button"
                        className="insite-import-btn"
                        disabled={!!busy}
                        onClick={() => cookieFileInputRef.current?.click()}
                      >
                        <Upload size={12} aria-hidden="true" />
                        导入 .json 文件
                      </button>
                    </>
                  )}
                </div>
                <textarea
                  id="insite-credential-textarea"
                  rows={rec.product_type === "gpt" || rec.product_type === "gemini" ? 5 : 3}
                  autoComplete="off"
                  spellCheck={false}
                  autoFocus
                  value={sessionInput}
                  disabled={!!busy}
                  onChange={(e) => {
                    setSessionInput(e.target.value);
                    setError("");
                  }}
                  placeholder={guide.placeholder}
                />
              </div>

              {sessionInput.trim() && (
                <div
                  className={`insite-local-check ${
                    localCheck.error
                      ? "is-danger"
                      : localCheck.warning
                        ? "is-warn"
                        : "is-ok"
                  }`}
                >
                  {localCheck.email && (
                    <span className="insite-email-pill">
                      识别账号：{localCheck.email}
                    </span>
                  )}
                  {localCheck.error ? (
                    <p>{localCheck.error}</p>
                  ) : localCheck.warning ? (
                    <p>{localCheck.warning}</p>
                  ) : (
                    <p>
                      {localCheck.info ||
                        (rec.supports_preflight
                          ? "格式校验通过，可以进入下一步安全检查。"
                          : "格式校验通过，可以进入下一步确认充值。")}
                    </p>
                  )}
                </div>
              )}

              <p className="insite-privacy-note">
                <Lock size={13} aria-hidden="true" />
                账号凭据仅用于本次加密提交，不会被小铺数据库保存或写入浏览器缓存。
              </p>
            </div>
          )}

          {/* Step 3: Complete Account Preflight Inspection & Optional Grace-Period Recovery */}
          {!rec.succeeded && !rec.in_progress && step === 3 && preflight && (() => {
            const subMeta = formatSubStatusLabel(preflight);
            const displayEmail =
              preflight.account_email ||
              preflight.account_email_masked ||
              localCheck.email ||
              "已识别账号";
            const planExpiresStr = formatDateTime(preflight.plan_expires_at);
            const remainingStr = formatRemainingDuration(preflight.plan_expires_at);
            const lastPayTimeStr = formatDateTime(preflight.last_payment_at);
            const isGPT = rec.product_type === "gpt";
            const isGrok = rec.product_type === "grok";
            const blockingText = preflight.blocking_reason || preflight.quote_error;

            // Grok first-month discount summary if available
            const grokPromoEntries = isGrok && preflight.promotions
              ? Object.entries(preflight.promotions).filter(([, p]) => p.kind === "first_month_discount")
              : [];

            return (
              <div className="insite-step-panel">
                <div className={`insite-inspect-card ${preflight.eligible ? "is-eligible" : "is-blocked"}`}>
                  <div className="insite-inspect-head">
                    <div className="insite-inspect-identity">
                      <span className={`insite-inspect-badge ${preflight.eligible ? "is-ok" : "is-warn"}`}>
                        {preflight.eligible ? (
                          <ShieldCheck size={16} aria-hidden="true" />
                        ) : (
                          <ShieldAlert size={16} aria-hidden="true" />
                        )}
                      </span>
                      <div style={{ minWidth: 0 }}>
                        <strong className="insite-inspect-email" title={displayEmail}>
                          {displayEmail}
                        </strong>
                        <span className={`insite-inspect-verdict ${preflight.eligible ? "is-ok" : "is-warn"}`}>
                          {preflight.subscription_recovery_required
                            ? "需先解除宽限期原订阅"
                            : preflight.eligible
                              ? "账号安全检查通过 · 符合充值条件"
                              : "当前账号暂不满足充值条件"}
                        </span>
                      </div>
                    </div>
                    <button
                      type="button"
                      className="insite-recheck-btn"
                      disabled={!!busy}
                      onClick={() => void handleRunPreflight()}
                    >
                      <RefreshCw size={13} className={busy === "preflight" ? "spin" : ""} aria-hidden="true" />
                      重新检查
                    </button>
                  </div>

                  <dl className="insite-inspect-grid">
                    <div>
                      <dt>当前套餐</dt>
                      <dd>{formatPlanLabel(preflight.current_plan)}</dd>
                    </div>
                    <div>
                      <dt>订阅状态</dt>
                      <dd className={`is-tone-${subMeta.tone}`}>{subMeta.label}</dd>
                    </div>

                    {(isGPT || planExpiresStr) && (
                      <>
                        <div>
                          <dt>套餐到期</dt>
                          <dd className={!planExpiresStr ? "is-muted" : "is-mono"}>
                            {planExpiresStr ||
                              (subMeta.tone === "muted" ? "无有效订阅" : "上游未提供")}
                          </dd>
                        </div>
                        <div>
                          <dt>剩余</dt>
                          <dd className={!remainingStr ? "is-muted" : "is-mono"}>
                            {remainingStr || "—"}
                          </dd>
                        </div>
                      </>
                    )}

                    {(isGPT || preflight.will_renew !== undefined || preflight.subscription_source) && (
                      <>
                        <div>
                          <dt>自动续费</dt>
                          <dd
                            className={
                              preflight.will_renew === undefined
                                ? "is-muted"
                                : preflight.will_renew
                                  ? "is-tone-warn"
                                  : "is-tone-ok"
                            }
                          >
                            {preflight.will_renew === true
                              ? "到期后自动续费"
                              : preflight.will_renew === false
                                ? "已关闭自动续费"
                                : "上游未提供"}
                          </dd>
                        </div>
                        <div>
                          <dt>订阅来源</dt>
                          <dd className={!preflight.subscription_source ? "is-muted" : undefined}>
                            {formatSubscriptionSource(preflight.subscription_source)}
                          </dd>
                        </div>
                      </>
                    )}

                    {(isGPT || lastPayTimeStr || preflight.last_payment_amount) && (
                      <>
                        <div>
                          <dt>最近付款时间</dt>
                          <dd className={!lastPayTimeStr ? "is-muted" : "is-mono"}>
                            {lastPayTimeStr || "上游未提供"}
                          </dd>
                        </div>
                        <div>
                          <dt>最近付款</dt>
                          <dd className={!preflight.last_payment_amount ? "is-muted" : "is-mono"}>
                            <span>{preflight.last_payment_amount || "上游未提供"}</span>
                            {preflight.invoice_url && (
                              <a
                                href={preflight.invoice_url}
                                target="_blank"
                                rel="noopener noreferrer"
                                className="insite-invoice-link"
                              >
                                账单
                                <ExternalLink size={11} aria-hidden="true" />
                              </a>
                            )}
                          </dd>
                        </div>
                      </>
                    )}

                    {(isGPT || preflight.payment_method) && (
                      <div>
                        <dt>支付方式</dt>
                        <dd className={!preflight.payment_method ? "is-muted" : "is-mono"}>
                          {preflight.payment_method || "上游未提供"}
                        </dd>
                      </div>
                    )}

                    {isGPT && (
                      <div>
                        <dt>Plus 半价资格</dt>
                        <dd
                          className={
                            preflight.plus_half_eligible === true
                              ? "is-tone-ok"
                              : preflight.plus_half_eligible === false
                                ? "is-tone-danger"
                                : "is-muted"
                          }
                        >
                          {preflight.plus_half_note ||
                            (preflight.plus_half_eligible === true
                              ? "具备半价资格"
                              : preflight.plus_half_eligible === false
                                ? "该账号无半价资格"
                                : "上游未给出结论")}
                        </dd>
                      </div>
                    )}

                    {grokPromoEntries.length > 0 && (
                      <div className="is-span-2">
                        <dt>首月优惠资格</dt>
                        <dd>
                          {grokPromoEntries
                            .map(([k, p]) => {
                              const disc = formatQuotePrice(p.amount_minor, p.currency);
                              const orig = formatQuotePrice(p.list_amount_minor, p.currency);
                              return p.eligible
                                ? `${k}: 首月优惠${disc ? ` ${disc}` : ""}${orig && orig !== disc ? `（原价 ${orig}）` : ""}`
                                : `${k}: 按标准价`;
                            })
                            .join(" · ")}
                        </dd>
                      </div>
                    )}

                    {preflight.payment_country && (
                      <div className="is-span-2">
                        <dt>结算地区 / 币种</dt>
                        <dd className="is-mono">
                          {preflight.payment_country}
                          {preflight.payment_currency ? ` / ${preflight.payment_currency}` : ""}
                        </dd>
                      </div>
                    )}
                  </dl>

                  {blockingText && (
                    <div className="insite-block-banner" role="alert">
                      <AlertTriangle size={16} aria-hidden="true" />
                      <span>{blockingText}</span>
                    </div>
                  )}

                  {preflight.message && preflight.message !== blockingText && (
                    <p className="insite-preflight-msg">{preflight.message}</p>
                  )}

                  {preflight.warnings?.length > 0 && (
                    <ul className="insite-warning-list">
                      {preflight.warnings.map((w, i) => (
                        <li key={i}>{w}</li>
                      ))}
                    </ul>
                  )}
                </div>

                {preflight.subscription_recovery_required && (
                  <div className="insite-recovery-box">
                    <strong>
                      <AlertTriangle size={15} aria-hidden="true" /> 检测到宽限期原订阅
                    </strong>
                    <p>
                      {preflight.recovery_message ||
                        "该账号当前处于旧订阅宽限期，须先解除原订阅后才能绑定本次新会员。"}
                    </p>
                    <label className="insite-check-row">
                      <input
                        type="checkbox"
                        checked={recoverChecked}
                        disabled={!!busy}
                        onChange={(e) => setRecoverChecked(e.target.checked)}
                      />
                      我已了解风险，确认解除该账号的宽限期原订阅
                    </label>
                    <div>
                      <button
                        type="button"
                        className="button button-primary"
                        disabled={!!busy || !recoverChecked}
                        onClick={() => void handleRecoverSubscription()}
                      >
                        {busy === "recover" ? (
                          <>
                            <LoaderCircle size={15} className="spin" />
                            正在解除原订阅…
                          </>
                        ) : (
                          "确认解除原订阅"
                        )}
                      </button>
                    </div>
                  </div>
                )}
              </div>
            );
          })()}

          {/* Step 4a: Final Authorization before submitting */}
          {!rec.succeeded && !rec.in_progress && step === 4 && (
            <div className="insite-step-panel">
              {isFailed ? (
                <div className="insite-alert is-danger">
                  <AlertTriangle size={16} aria-hidden="true" />
                  <div>
                    <strong>本次充值未完成</strong>
                    <p>
                      {rec.last_message ||
                        "充值任务返回失败，请刷新状态确认卡密是否已释放可重试。"}
                    </p>
                  </div>
                </div>
              ) : (
                <>
                  <div className="insite-confirm-summary">
                    <strong>最后一步：确认充值信息</strong>
                    <dl className="insite-receipt-meta">
                      <div>
                        <dt>充值商品</dt>
                        <dd>{rec.product_name || guide.title}</dd>
                      </div>
                      {(preflight?.account_email || preflight?.account_email_masked || localCheck.email) && (
                        <div>
                          <dt>目标账号</dt>
                          <dd>{preflight?.account_email || preflight?.account_email_masked || localCheck.email}</dd>
                        </div>
                      )}
                    </dl>
                  </div>
                  <label className="insite-check-row insite-auth-card">
                    <input
                      type="checkbox"
                      checked={authorized}
                      disabled={!!busy}
                      onChange={(e) => setAuthorized(e.target.checked)}
                    />
                    <span>我已核对目标账号无误，授权系统立即提交并执行本次会员充值</span>
                  </label>
                </>
              )}
            </div>
          )}

          {/* Step 4b: Live Progress + Stripe 3DS Captcha */}
          {rec.in_progress && !rec.succeeded && (
            <div className="insite-progress-box">
              <div className="insite-progress-head">
                <LoaderCircle size={20} className="spin" aria-hidden="true" />
                <div>
                  <h4>
                    {STAGE_LABELS[rec.stage] ||
                      STAGE_LABELS[rec.status] ||
                      "正在自动处理充值任务"}
                  </h4>
                  <p>
                    {rec.last_message ||
                      "系统每 3 秒自动同步最新进度，您可以安心关闭弹窗稍后再查看。"}
                  </p>
                </div>
              </div>

              {rec.needs_captcha && (
                <div className="insite-captcha-box" role="region" aria-label="3DS 安全验证">
                  <div className="insite-captcha-head">
                    <strong>
                      <ShieldAlert size={16} aria-hidden="true" /> 需要完成银行卡 3DS 安全验证
                    </strong>
                    {remainingCaptchaSec > 0 && (
                      <span className="insite-countdown">
                        剩余 {formatClock(remainingCaptchaSec)}
                      </span>
                    )}
                  </div>
                  <p>
                    支付通道触发了 3DS 银行验证，请在倒计时结束前完成验证。若倒计时归零，请勿继续点击验证弹窗，等待系统自动刷新即可。
                  </p>
                  {captchaNotice && (
                    <p className="insite-captcha-note">{captchaNotice}</p>
                  )}
                  <div>
                    <button
                      type="button"
                      className="button button-primary"
                      disabled={
                        busy === "captcha" ||
                        (captchaDeadline > 0 && remainingCaptchaSec <= 0)
                      }
                      onClick={() => void handleNativeCaptcha()}
                    >
                      {busy === "captcha" ? (
                        <>
                          <LoaderCircle size={15} className="spin" />
                          正在拉起安全验证…
                        </>
                      ) : (
                        "立即完成 3DS 安全验证"
                      )}
                    </button>
                  </div>
                </div>
              )}

              {(rec.account_email_masked || rec.card_last_four || rec.renewal_status) && (
                <dl className="insite-receipt-meta">
                  {rec.account_email_masked && (
                    <div>
                      <dt>目标账号</dt>
                      <dd>{rec.account_email_masked}</dd>
                    </div>
                  )}
                  {rec.card_last_four && (
                    <div>
                      <dt>通道尾号</dt>
                      <dd>•••• {rec.card_last_four}</dd>
                    </div>
                  )}
                  {rec.renewal_status && (
                    <div>
                      <dt>续费状态</dt>
                      <dd>
                        {RENEWAL_LABELS[rec.renewal_status.toLowerCase()] ||
                          rec.renewal_status}
                      </dd>
                    </div>
                  )}
                </dl>
              )}

              {rec.events?.length > 0 && (
                <ol className="insite-timeline">
                  {rec.events.slice(-6).map((ev, i) => (
                    <li key={i}>
                      <span className="insite-tl-dot" />
                      <div>
                        <strong>
                          {STAGE_LABELS[ev.stage] ||
                            STAGE_LABELS[ev.status] ||
                            ev.stage ||
                            ev.status ||
                            "处理进度"}
                        </strong>
                        {ev.message && <p>{ev.message}</p>}
                        {ev.created_at && (
                          <time>
                            {new Date(ev.created_at).toLocaleTimeString("zh-CN")}
                          </time>
                        )}
                      </div>
                    </li>
                  ))}
                </ol>
              )}
            </div>
          )}
        </div>

        {/* Sticky Footer */}
        <footer className="insite-modal-foot">
          {rec.succeeded ? (
            <>
              <span className="insite-foot-hint">凭证已同步保存在本订单</span>
              <button
                type="button"
                className="button button-primary"
                onClick={handleClose}
              >
                完成并返回订单
              </button>
            </>
          ) : rec.in_progress ? (
            <>
              <button
                type="button"
                className="insite-ghost-btn"
                disabled={busy === "sync"}
                onClick={() => void pollStatus(false)}
              >
                <RefreshCw size={14} className={busy === "sync" ? "spin" : ""} />
                刷新进度
              </button>
              <button
                type="button"
                className="insite-ghost-btn"
                disabled={lockClose}
                onClick={handleClose}
              >
                后台处理，先关闭
              </button>
            </>
          ) : step === 1 ? (
            <>
              <button
                type="button"
                className="insite-ghost-btn"
                disabled={!!busy}
                onClick={() => void pollStatus(false)}
              >
                <RefreshCw size={14} className={busy === "sync" ? "spin" : ""} />
                刷新状态
              </button>
              <button
                type="button"
                className="button button-primary"
                disabled={!!busy || (isFailed && isRetryLocked)}
                onClick={() => void runPreview()}
              >
                {busy === "preview" ? (
                  <>
                    <LoaderCircle size={15} className="spin" />
                    自动验码中…
                  </>
                ) : (
                  <>
                    <Sparkles size={15} />
                    {isFailed ? "重新验码并重试" : "开始自动验码"}
                  </>
                )}
              </button>
            </>
          ) : step === 2 ? (
            <>
              <button
                type="button"
                className="insite-ghost-btn"
                disabled={!!busy}
                onClick={handleClose}
              >
                稍后再充
              </button>
              <button
                type="button"
                className="button button-primary"
                disabled={!!busy || !sessionInput.trim() || !!localCheck.error}
                onClick={() => void handleRunPreflight()}
              >
                {busy === "preflight" ? (
                  <>
                    <LoaderCircle size={15} className="spin" />
                    正在执行安全检查…
                  </>
                ) : rec.supports_preflight ? (
                  <>
                    <ShieldCheck size={15} />
                    下一步：安全检查
                  </>
                ) : (
                  <>
                    下一步：确认充值
                    <ArrowRight size={15} />
                  </>
                )}
              </button>
            </>
          ) : step === 3 && preflight ? (
            <>
              <button
                type="button"
                className="insite-ghost-btn"
                disabled={!!busy}
                onClick={() => {
                  setError("");
                  setStep(2);
                }}
              >
                <ArrowLeft size={14} />
                重新填写凭据
              </button>
              {preflight.eligible && !preflight.subscription_recovery_required ? (
                <button
                  type="button"
                  className="button button-primary"
                  disabled={!!busy}
                  onClick={() => setStep(4)}
                >
                  继续：确认充值
                  <ArrowRight size={15} />
                </button>
              ) : (
                <span className="insite-foot-hint">请先处理上方提示</span>
              )}
            </>
          ) : (
            <>
              <button
                type="button"
                className="insite-ghost-btn"
                disabled={!!busy}
                onClick={() => {
                  if (isFailed) {
                    void pollStatus(false);
                  } else {
                    setError("");
                    setStep(2);
                  }
                }}
              >
                {isFailed ? (
                  <>
                    <RefreshCw size={14} className={busy === "sync" ? "spin" : ""} />
                    刷新状态
                  </>
                ) : (
                  <>
                    <ArrowLeft size={14} />
                    修改凭据
                  </>
                )}
              </button>
              {!isFailed ? (
                <button
                  type="button"
                  className="button button-primary"
                  disabled={!!busy || !authorized}
                  onClick={() => void handleSubmitRedeem()}
                >
                  {busy === "submit" ? (
                    <>
                      <LoaderCircle size={15} className="spin" />
                      正在提交充值…
                    </>
                  ) : (
                    <>
                      <Zap size={15} />
                      确认并开始充值
                    </>
                  )}
                </button>
              ) : !isRetryLocked ? (
                <button
                  type="button"
                  className="button button-primary"
                  disabled={!!busy}
                  onClick={() => void runPreview()}
                >
                  {busy === "preview" ? (
                    <>
                      <LoaderCircle size={15} className="spin" />
                      重新验码中…
                    </>
                  ) : (
                    "重新验码并重试"
                  )}
                </button>
              ) : null}
            </>
          )}
        </footer>
      </div>
  );

  if (inline) {
    return sheetNode;
  }

  const modalNode = (
    <div
      className="insite-modal-backdrop"
      role="presentation"
      onClick={(e) => {
        if (e.target === e.currentTarget) handleClose();
      }}
    >
      {sheetNode}
    </div>
  );

  return typeof document !== "undefined"
    ? createPortal(modalNode, document.body)
    : modalNode;
}

export default function InSiteRedemption({
  order,
  onSyncOrder,
}: {
  order: ShopOrder;
  onSyncOrder: () => void;
}) {
  const initialList = useMemo(
    () => (order.card_redemptions || []).filter((r) => r.direct_redeem),
    [order.card_redemptions],
  );
  const [items, setItems] = useState<CardRedemptionView[]>(initialList);
  const [activeCardId, setActiveCardId] = useState<number | null>(null);

  useEffect(() => {
    setItems(initialList);
  }, [initialList]);

  const updateOne = useCallback((next: CardRedemptionView) => {
    setItems((prev) =>
      prev.map((item) => (item.card_id === next.card_id ? next : item)),
    );
  }, []);

  // Gentle background polling when modal is closed and at least one card is in-progress
  useEffect(() => {
    if (activeCardId !== null || !order.contact) return;
    const running = items.filter((r) => r.in_progress && !r.succeeded);
    if (!running.length) return;
    const id = window.setInterval(() => {
      running.forEach((r) => {
        void redeemStatus(order.order_no, r.card_id, order.contact!)
          .then((fresh) => {
            updateOne(fresh);
            if (fresh.succeeded) onSyncOrder();
          })
          .catch(() => {});
      });
    }, 5000);
    return () => window.clearInterval(id);
  }, [activeCardId, items, order.order_no, order.contact, updateOne, onSyncOrder]);

  if (!items.length || !order.contact) return null;

  const activeIndex = items.findIndex((r) => r.card_id === activeCardId);
  const activeItem = activeIndex >= 0 ? items[activeIndex] : null;
  const doneCount = items.filter((r) => r.succeeded).length;

  return (
    <>
      <div className="insite-strip-list" aria-label="站内一键兑换充值">
        {items.map((r, idx) => {
          const meta = statusMeta(r);
          const guide = PRODUCT_GUIDES[r.product_type] || PRODUCT_GUIDES.gpt;
          const subtitle = r.succeeded
            ? [
                r.account_email_masked || "已充值到账",
                r.renewal_status
                  ? RENEWAL_LABELS[r.renewal_status.toLowerCase()] || r.renewal_status
                  : "",
              ]
                .filter(Boolean)
                .join(" · ")
            : r.needs_captcha
              ? "需要完成银行卡 3DS 安全验证"
              : r.in_progress
                ? STAGE_LABELS[r.stage] || STAGE_LABELS[r.status] || "充值处理中…"
                : r.status !== "unredeemed" && r.last_message
                  ? r.last_message
                  : `已自动绑定卡密，弹窗填写 ${guide.title} 凭据即可直充`;

          return (
            <div
              key={r.card_id}
              className={`insite-strip ${r.succeeded ? "is-done" : ""}`}
            >
              <div className="insite-launcher-main">
                <span className={`insite-launcher-icon is-${meta.tone}`}>
                  {r.succeeded ? (
                    <CheckCircle2 size={18} />
                  ) : r.needs_captcha ? (
                    <ShieldAlert size={18} />
                  ) : r.in_progress ? (
                    <LoaderCircle size={18} className="spin" />
                  ) : (
                    <Zap size={18} />
                  )}
                </span>
                <div className="insite-launcher-copy">
                  <div className="insite-launcher-title">
                    <strong>
                      {items.length > 1
                        ? `第 ${idx + 1} / ${items.length} 份 · ${r.product_name || guide.title}`
                        : "站内一键兑换充值"}
                    </strong>
                    <span className={`insite-status is-${meta.tone}`}>
                      {meta.label}
                    </span>
                    {items.length > 1 && idx === 0 && (
                      <span className="insite-summary-pill">
                        已完成 {doneCount}/{items.length}
                      </span>
                    )}
                  </div>
                  <p>{subtitle}</p>
                </div>
              </div>
              <button
                type="button"
                className={
                  r.succeeded
                    ? "insite-launcher-cta is-subtle"
                    : r.needs_captcha
                      ? "insite-launcher-cta is-warn"
                      : "insite-launcher-cta is-primary"
                }
                onClick={() => setActiveCardId(r.card_id)}
              >
                {r.succeeded
                  ? "查看凭证"
                  : r.needs_captcha
                    ? "完成 3DS 验证"
                    : r.in_progress
                      ? "查看进度"
                      : r.status !== "unredeemed"
                        ? "重试充值"
                        : "立即兑换充值"}
                <ArrowRight size={14} aria-hidden="true" />
              </button>
            </div>
          );
        })}
      </div>

      {activeItem && (
        <RedemptionModal
          orderNo={order.order_no}
          contact={order.contact}
          rec={activeItem}
          index={activeIndex}
          total={items.length}
          onUpdate={updateOne}
          onSyncOrder={onSyncOrder}
          onClose={() => setActiveCardId(null)}
        />
      )}
    </>
  );
}
