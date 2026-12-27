import type { Category, Product } from "./data";
import { demoCategories, demoProducts } from "./data";
import { pricePending } from "./productBrands";

const env = (import.meta as ImportMeta & { env: Record<string, string> }).env;
const API_BASE = env.VITE_API_BASE_URL || "/api/v1";
export const demoMode = env.VITE_DEMO_MODE === "true";

class ApiError extends Error {
  constructor(
    readonly code: number,
    message: string,
    readonly errorCode = "",
  ) {
    super(message);
  }
}

function withTimeoutSignal(
  ms: number,
  external?: AbortSignal | null,
): { signal: AbortSignal; cleanup: () => void } {
  if (external) {
    return { signal: external, cleanup: () => {} };
  }
  if (typeof AbortSignal !== "undefined" && typeof AbortSignal.timeout === "function") {
    return { signal: AbortSignal.timeout(ms), cleanup: () => {} };
  }
  const ctrl = new AbortController();
  const timer = window.setTimeout(() => ctrl.abort(), ms);
  return {
    signal: ctrl.signal,
    cleanup: () => window.clearTimeout(timer),
  };
}

async function redeemApi<T>(
  path: string,
  options: RequestInit = {},
): Promise<T> {
  const { signal, cleanup } = withTimeoutSignal(40000, options.signal);
  try {
    const response = await fetch(`${API_BASE}${path}`, {
      ...options,
      headers: { "Content-Type": "application/json", ...options.headers },
      signal,
    });
    let body: { code?: number; message?: string; error_code?: string; data?: T } | null = null;
    try {
      body = await response.json();
    } catch {
      body = null;
    }
    if (!response.ok || !body || body.code !== 0) {
      throw new ApiError(
        body?.code ?? response.status,
        body?.message ||
          (response.status >= 500
            ? "代充服务暂时繁忙，请稍后重试。"
            : "兑换请求未能完成，请核对填写信息。"),
        body?.error_code || "",
      );
    }
    return body.data as T;
  } finally {
    cleanup();
  }
}

export async function api<T>(
  path: string,
  options: RequestInit = {},
): Promise<T> {
  const { signal, cleanup } = withTimeoutSignal(10000, options.signal);
  try {
    const response = await fetch(`${API_BASE}${path}`, {
      ...options,
      headers: { "Content-Type": "application/json", ...options.headers },
      signal,
    });
    if (!response.ok)
      throw new Error(
        response.status >= 500
          ? "小铺暂时连接不上，请稍后再试。"
          : "请求未能完成，请检查填写的信息。",
      );
    const body = await response.json();
    if (body.code !== 0)
      throw new ApiError(body.code, body.message || "请求失败，请稍后重试。");
    return body.data as T;
  } finally {
    cleanup();
  }
}

export interface Catalog {
  products: Product[];
  categories: Category[];
  demo: boolean;
  notice: string;
  site?: Record<string, string>;
  gateways?: PaymentGateway[];
  recent_sales?: RecentSale[];
}

type CatalogProduct = Omit<Product, "kind" | "art" | "subtitle" | "tags">;

interface BootstrapPayload {
  site: Record<string, string>;
  categories: Category[];
  products: CatalogProduct[];
  announcements: { title: string; content: string }[];
  gateways: PaymentGateway[];
  recent_sales: RecentSale[];
}

const BOOTSTRAP_CACHE_KEY = "wybo-bootstrap-v1";
const BOOTSTRAP_CACHE_TTL_MS = 2 * 60_000;

function enrichProducts(products: CatalogProduct[]): Product[] {
  return products.map((p) => {
    const name = p.name.toLowerCase();
    const art: Product["art"] = name.includes("claude")
      ? "sun"
      : name.includes("gemini")
        ? "orbit"
        : name.includes("youtube")
          ? "play"
          : name.includes("spotify")
            ? "music"
            : name.includes("notion")
              ? "book"
              : "spark";
    return {
      ...p,
      art,
      kind: "ai" as const,
      subtitle: p.description?.split("\n")[0] || "精选数字商品与实用工具",
      tags: /chatgpt\s*pro\s*(5|20|50)\s*x/i.test(p.name)
        ? [
            "Pro 系列",
            `${p.name.match(/(5|20|50)\s*x/i)?.[0]} 套餐`,
            ...(p.direct_redeem ? ["站内直充"] : []),
          ]
        : [
            p.direct_redeem
              ? "站内直充"
              : p.delivery_mode === "manual"
                ? "手工发货"
                : "自动发货",
            "数字商品",
          ],
    };
  });
}

function bootstrapToCatalog(data: BootstrapPayload): Catalog {
  return {
    products: enrichProducts(data.products ?? []),
    categories: data.categories ?? [],
    demo: false,
    notice: data.site?.announcement || data.announcements?.[0]?.title || "",
    site: data.site ?? {},
    gateways: data.gateways ?? [],
    recent_sales: data.recent_sales ?? [],
  };
}

function readCachedBootstrapRaw(): BootstrapPayload | null {
  if (demoMode || typeof window === "undefined") return null;
  try {
    const raw = sessionStorage.getItem(BOOTSTRAP_CACHE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as {
      ts: number;
      agent: string;
      data: BootstrapPayload;
    };
    if (
      !parsed?.data ||
      parsed.agent !== agentCode() ||
      Date.now() - parsed.ts > BOOTSTRAP_CACHE_TTL_MS
    ) {
      return null;
    }
    return parsed.data;
  } catch {
    return null;
  }
}

export function readCachedSite(): Record<string, string> | null {
  return readCachedBootstrapRaw()?.site ?? null;
}

export function readCachedCatalog(): Catalog | null {
  const cached = readCachedBootstrapRaw();
  return cached ? bootstrapToCatalog(cached) : null;
}

let inflightBootstrap: {
  agent: string;
  promise: Promise<BootstrapPayload>;
  startedAt: number;
} | null = null;

export function fetchBootstrap(): Promise<BootstrapPayload> {
  const ag = agentCode();
  const now = Date.now();
  if (
    inflightBootstrap &&
    inflightBootstrap.agent === ag &&
    now - inflightBootstrap.startedAt < 4000
  ) {
    return inflightBootstrap.promise;
  }
  const q = ag ? `?agent=${encodeURIComponent(ag)}` : "";
  const promise = api<BootstrapPayload>(`/bootstrap${q}`).then((data) => {
    try {
      sessionStorage.setItem(
        BOOTSTRAP_CACHE_KEY,
        JSON.stringify({ ts: Date.now(), agent: ag, data }),
      );
    } catch {
      /* ignore quota errors */
    }
    return data;
  });
  inflightBootstrap = { agent: ag, promise, startedAt: now };
  promise.catch(() => {
    if (inflightBootstrap?.promise === promise) inflightBootstrap = null;
  });
  return promise;
}

// Kick off bootstrap fetch immediately on homepage load before React even finishes mounting.
if (
  !demoMode &&
  typeof window !== "undefined" &&
  window.location.pathname === "/"
) {
  void fetchBootstrap().catch(() => {});
}

async function loadAllProducts(signal?: AbortSignal) {
  const products = new Map<number, CatalogProduct>();
  const agent = encodeURIComponent(agentCode());
  for (let page = 1; ; page += 1) {
    const result = await api<{ list: CatalogProduct[]; total: number }>(
      `/products?page=${page}&size=100&agent=${agent}`,
      { signal },
    );
    const previousSize = products.size;
    for (const product of result.list) products.set(product.id, product);
    if (products.size >= result.total || result.list.length === 0) break;
    if (products.size === previousSize)
      throw new Error("商品列表已更新，请刷新页面重新加载。");
  }
  return [...products.values()];
}

async function loadProduct(id: string, signal?: AbortSignal): Promise<CatalogProduct[]> {
  if (!/^[1-9]\d*$/.test(id)) return [];
  try {
    const product = await api<CatalogProduct>(`/products/${id}?agent=${encodeURIComponent(agentCode())}`, { signal });
    return [product];
  } catch (error) {
    if (error instanceof ApiError && error.code === 404) return [];
    throw error;
  }
}

export async function loadCatalog(signal?: AbortSignal, productId?: string): Promise<Catalog> {
  if (demoMode)
    return {
      products: productId === undefined ? demoProducts : demoProducts.filter((p) => String(p.id) === productId),
      categories: demoCategories,
      demo: true,
      notice: "",
    };
  if (productId === undefined) {
    try {
      const data = await fetchBootstrap();
      if (signal?.aborted) throw new DOMException("Aborted", "AbortError");
      return bootstrapToCatalog(data);
    } catch (error) {
      if (signal?.aborted) throw error;
      // Graceful fallback to legacy individual endpoints if /bootstrap is unavailable
    }
  }
  try {
    const [products, categories, announcements, site] = await Promise.all([
      productId === undefined ? loadAllProducts(signal) : loadProduct(productId, signal),
      api<Category[]>("/categories", { signal }),
      api<{ title: string; content: string }[]>("/announcements", {
        signal,
      }).catch(() => []),
      api<Record<string, string>>("/site", { signal }).catch(
        () => ({}) as Record<string, string>,
      ),
    ]);
    return {
      products: enrichProducts(products),
      categories: categories ?? [],
      demo: false,
      notice: site.announcement || announcements?.[0]?.title || "",
      site,
    };
  } catch (error) {
    if (signal?.aborted) throw error;
    return {
      products: [],
      categories: [],
      demo: false,
      notice:
        error instanceof Error
          ? error.message
          : "小铺暂时连接不上，请稍后再试。",
    };
  }
}

export function agentCode() {
  return (
    new URLSearchParams(window.location.search).get("agent") ||
    sessionStorage.getItem("wybo-agent") ||
    ""
  );
}
export interface CardRedemptionEvent {
  stage: string;
  status: string;
  message: string;
  created_at: string;
}

export interface CardRedemptionView {
  card_id: number;
  product_id: number;
  product_name: string;
  direct_redeem: boolean;
  product_type: string;
  plan_key: string;
  plan_flow: string;
  supports_preflight: boolean;
  requires_preflight_token: boolean;
  status: string;
  stage: string;
  cdk_status: string;
  can_resubmit: boolean;
  in_progress: boolean;
  succeeded: boolean;
  needs_captcha: boolean;
  account_email_masked: string;
  card_last_four: string;
  renewal_status: string;
  last_message: string;
  last_error_code: string;
  events: CardRedemptionEvent[];
  captcha_kind: string;
  captcha_state: string;
  captcha_expires_at?: string;
  token_expires_at?: string;
  remote_order_id?: number;
  attempt_no: number;
  completed_at?: string;
  last_synced_at?: string;
}

export interface RedeemPreviewResult {
  redemption: CardRedemptionView;
  funding_cap_minor?: number;
  already_active: boolean;
}

export interface RedeemPromotionView {
  kind: string;
  eligible: boolean | null;
  discount_percent?: number;
  amount_minor?: number;
  list_amount_minor?: number;
  currency?: string;
  amount_estimated?: boolean;
  note?: string;
}

export interface RedeemQuoteView {
  plan: string;
  country?: string;
  currency?: string;
  amount_minor?: number;
  amount_major?: number;
  list_amount_minor?: number;
  discounted?: boolean;
  minor_unit_exponent: number;
}

export interface RedeemPreflightResult {
  preflight_token?: string;
  preflight_expires_at?: string;
  preflight_skipped: boolean;
  supports_preflight: boolean;
  requires_preflight_token: boolean;
  eligible: boolean;
  account_email?: string;
  account_email_masked: string;
  current_plan: string;
  subscription_status: string;
  has_active_subscription?: boolean;
  is_delinquent?: boolean;
  plan_expires_at?: string;
  will_renew?: boolean;
  subscription_source?: string;
  billing_period?: string;
  billing_currency?: string;
  last_payment_at?: string;
  last_payment_amount?: string;
  payment_method?: string;
  invoice_url?: string;
  payment_country?: string;
  payment_currency?: string;
  blocking_reason?: string;
  quote_error?: string;
  plus_half_eligible?: boolean | null;
  plus_half_note?: string;
  promotions?: Record<string, RedeemPromotionView>;
  quotes?: Record<string, RedeemQuoteView>;
  subscription_recovery_required: boolean;
  recovery_message: string;
  warnings: string[];
  message: string;
}

export interface RedeemRecoverResult {
  status: string;
  message: string;
  preflight?: RedeemPreflightResult;
}

export interface RedeemCaptchaParamsResult {
  payment_intent_id: string;
  publishable_key: string;
  client_secret: string;
  last4: string;
  expires_at_ms: number;
}

export interface RedeemCaptchaCompleteResult {
  status: string;
  stage: string;
  granted: boolean;
  retry_allowed: boolean;
  attempts_left: number;
  exhausted: boolean;
  expired: boolean;
  user_message: string;
  redemption: CardRedemptionView;
}

export interface ShopOrder {
  contact?: string;
  order_no: string;
  total_cents: number;
  status: string;
  created_at: string;
  expired_at?: string;
  items?: {
    product_name: string;
    quantity: number;
    delivery_mode?: "auto" | "manual";
  }[];
  after_sales?: {
    kind: string;
    status: string;
    child_order_no: string;
    amount_cents: number;
  }[];
  cards?: { id?: number; product_id?: number; code: string; secret?: string }[];
  redemptions?: {
    product_id: number;
    product_name: string;
    redeem_url: string;
    redeem_guide: string;
    direct_redeem?: boolean;
    redeem_product_hint?: string;
  }[];
  card_redemptions?: CardRedemptionView[];
}

export interface PaymentGateway {
  code: string;
  payment_type?: string;
  name: string;
  label: string;
  description: string;
  logo_url: string;
  crypto: boolean;
  /** 渠道单笔限额（分），缺省表示不限制 */
  max_amount_cents?: number;
  /** 收银台向顾客加收的预计费率（基点） */
  cashier_fee_bps?: number;
}

interface RecentOrder {
  order_no: string;
  name: string;
  demo: boolean;
  created_at: string;
}
const RECENT_KEY = "wybo-recent-orders-v1";

export function recentOrders(): RecentOrder[] {
  try {
    return JSON.parse(localStorage.getItem(RECENT_KEY) || "[]");
  } catch {
    return [];
  }
}

export function rememberOrder(order: ShopOrder, name: string, demo: boolean) {
  try {
    const existing = recentOrders().filter(
      (o) => o.order_no !== order.order_no,
    );
    localStorage.setItem(
      RECENT_KEY,
      JSON.stringify(
        [
          {
            order_no: order.order_no,
            name,
            demo,
            created_at: order.created_at,
          },
          ...existing,
        ].slice(0, 10),
      ),
    );
  } catch {
    /* Browsers with storage disabled can still use manual order lookup. */
  }
}

// Preview records are stored only in this tab, never in the production API.
const previewOrders = new Map<string, { contact: string; order: ShopOrder }>();

export async function createOrder(
  product: Product,
  quantity: number,
  contact: string,
  coupon: string,
  demo: boolean,
  turnstileToken = "",
): Promise<ShopOrder> {
  if (pricePending(product))
    throw new Error("这份套餐尚未定价，暂时无法下单。");
  let order: ShopOrder;
  if (demo) {
    order = {
      order_no: `DEMO-${crypto.randomUUID().slice(0, 8).toUpperCase()}`,
      total_cents: product.price_cents * quantity,
      status: "preview",
      created_at: new Date().toISOString(),
      items: [
        {
          product_name: product.name,
          quantity,
          delivery_mode: product.delivery_mode || "auto",
        },
      ],
    };
    previewOrders.set(order.order_no, { contact, order });
  } else {
    const response = await api<{
      order_no: string;
      total_cents: number;
      expired_at: string;
    }>("/orders", {
      method: "POST",
      body: JSON.stringify({
        product_id: product.id,
        quantity,
        contact,
        email: contact.includes("@") ? contact : "",
        coupon_code: coupon,
        agent_code: agentCode(),
        turnstile_token: turnstileToken,
        ...attribution(),
      }),
    });
    order = {
      ...response,
      status: "pending",
      created_at: new Date().toISOString(),
      items: [
        {
          product_name: product.name,
          quantity,
          delivery_mode: product.delivery_mode || "auto",
        },
      ],
    };
  }
  order.contact = contact;
  rememberOrder(order, product.name, demo);
  return order;
}

export async function queryOrder(
  orderNo: string,
  contact: string,
  signal?: AbortSignal,
): Promise<ShopOrder> {
  if (orderNo.startsWith("DEMO-")) {
    const record = previewOrders.get(orderNo);
    if (!record)
      throw new Error("演示订单仅在当前标签页内有效，刷新后可重新创建体验。");
    if (record.contact !== contact)
      throw new Error("联系方式与下单时不一致，请核对后重试。");
    return record.order;
  }
  const order = await api<ShopOrder>(
    `/orders/${encodeURIComponent(orderNo)}?contact=${encodeURIComponent(contact)}`,
    { signal },
  );
  return { ...order, contact };
}

export async function checkOrderPayment(orderNo: string, contact: string, signal?: AbortSignal) {
  return api<{ checked: boolean }>(`/orders/${encodeURIComponent(orderNo)}/check-payment`, {
    method: "POST", body: JSON.stringify({ contact }), signal,
  });
}

export async function redeemPreview(orderNo: string, cardId: number, contact: string) {
  return redeemApi<RedeemPreviewResult>(
    `/orders/${encodeURIComponent(orderNo)}/cards/${cardId}/redeem/preview`,
    { method: "POST", body: JSON.stringify({ contact }) },
  );
}

export async function redeemPreflight(
  orderNo: string,
  cardId: number,
  contact: string,
  session: string,
) {
  return redeemApi<RedeemPreflightResult>(
    `/orders/${encodeURIComponent(orderNo)}/cards/${cardId}/redeem/preflight`,
    { method: "POST", body: JSON.stringify({ contact, session }) },
  );
}

export async function redeemRecoverSubscription(
  orderNo: string,
  cardId: number,
  contact: string,
  preflightToken: string,
) {
  return redeemApi<RedeemRecoverResult>(
    `/orders/${encodeURIComponent(orderNo)}/cards/${cardId}/redeem/recover`,
    {
      method: "POST",
      body: JSON.stringify({
        contact,
        preflight_token: preflightToken,
        confirmed: true,
      }),
    },
  );
}

export async function redeemSubmit(
  orderNo: string,
  cardId: number,
  contact: string,
  params: { preflightToken?: string; session?: string },
) {
  return redeemApi<CardRedemptionView>(
    `/orders/${encodeURIComponent(orderNo)}/cards/${cardId}/redeem/submit`,
    {
      method: "POST",
      body: JSON.stringify({
        contact,
        preflight_token: params.preflightToken || "",
        session: params.session || "",
        authorized: true,
      }),
    },
  );
}

export async function redeemStatus(
  orderNo: string,
  cardId: number,
  contact: string,
  signal?: AbortSignal,
) {
  return redeemApi<CardRedemptionView>(
    `/orders/${encodeURIComponent(orderNo)}/cards/${cardId}/redeem/status?contact=${encodeURIComponent(contact)}`,
    { signal },
  );
}

export async function redeemCaptchaParams(
  orderNo: string,
  cardId: number,
  contact: string,
) {
  return redeemApi<RedeemCaptchaParamsResult>(
    `/orders/${encodeURIComponent(orderNo)}/cards/${cardId}/redeem/captcha-params`,
    { method: "POST", body: JSON.stringify({ contact }) },
  );
}

export async function redeemCaptchaComplete(
  orderNo: string,
  cardId: number,
  contact: string,
) {
  return redeemApi<RedeemCaptchaCompleteResult>(
    `/orders/${encodeURIComponent(orderNo)}/cards/${cardId}/redeem/captcha-complete`,
    { method: "POST", body: JSON.stringify({ contact }) },
  );
}

export type PaymentCheckout = {
  pay_url: string;
  type: "url" | "form" | "qr";
  form?: Record<string, string>;
  qr?: string;
  qr_image?: string;
};

export async function startPayment(
  orderNo: string,
  gateway: string,
  contact: string,
  paymentType = "",
): Promise<PaymentCheckout> {
  const { signal, cleanup } = withTimeoutSignal(25000);
  let result: PaymentCheckout;
  try {
    result = await api<PaymentCheckout>(
      `/orders/${encodeURIComponent(orderNo)}/pay`,
      {
        method: "POST",
        body: JSON.stringify({
          gateway,
          contact,
          ...(paymentType ? { payment_type: paymentType } : {}),
        }),
        signal,
      },
    );
  } finally {
    cleanup();
  }
  if (
    result.type === "qr" &&
    (result.qr || /^https?:\/\//i.test(result.qr_image || ""))
  )
    return result;
  if (["niuniupay", "cyberpay"].includes(gateway) && result.type === "url" && result.pay_url) {
    try {
      const target = new URL(result.pay_url);
      if (target.protocol === "weixin:" && target.hostname === "dl" && target.pathname === "/business/" && !target.username && !target.password && !target.port && !target.hash && target.searchParams.get("ticket")) return result;
    } catch { /* Continue to the ordinary cashier URL validation. */ }
  }
  if (
    !result.pay_url ||
    !/^https?:\/\//i.test(result.pay_url) ||
    !["url", "form"].includes(result.type)
  )
    throw new Error("支付渠道暂未提供有效收银台地址，请稍后重试或联系店主。");
  if (
    result.type === "form" &&
    (!result.form ||
      !Object.keys(result.form).length ||
      Object.values(result.form).some((v) => typeof v !== "string"))
  )
    throw new Error("支付参数不完整，请稍后重试或联系店主。");
  return result;
}

export function attribution() {
  if (navigator.doNotTrack === "1")
    return { session_id: "", source: "direct", campaign: "" };
  try {
    let id = sessionStorage.getItem("wybo-visitor");
    if (!id) {
      id = crypto.randomUUID();
      sessionStorage.setItem("wybo-visitor", id);
    }
    let saved = sessionStorage.getItem("wybo-attribution");
    if (!saved) {
      const p = new URLSearchParams(window.location.search);
      saved = JSON.stringify({
        source:
          p.get("utm_source") ||
          (document.referrer ? new URL(document.referrer).hostname : "direct"),
        campaign: p.get("utm_campaign") || "",
      });
      sessionStorage.setItem("wybo-attribution", saved);
    }
    return { session_id: id, ...JSON.parse(saved) };
  } catch {
    return { session_id: "", source: "direct", campaign: "" };
  }
}
export function track(kind: "visit" | "select", product_id = 0) {
  const data = attribution();
  if (!data.session_id) return;
  void api("/events", {
    method: "POST",
    body: JSON.stringify({ ...data, kind, product_id }),
  }).catch(() => {});
}

export interface RecentSale {
  buyer: string;
  product_id: number;
  product_name: string;
  quantity: number;
  paid_at: string;
}

export async function fetchRecentSales(): Promise<RecentSale[]> {
  if (demoMode) {
    const now = Date.now();
    return [
      {
        buyer: "1233***@qq.com",
        product_id: 1,
        product_name: "ChatGPT Plus 一个月直充",
        quantity: 1,
        paid_at: new Date(now - 2 * 60_000).toISOString(),
      },
      {
        buyer: "yngo***@outlook.com",
        product_id: 2,
        product_name: "Claude Pro 一个月直充",
        quantity: 1,
        paid_at: new Date(now - 9 * 60_000).toISOString(),
      },
      {
        buyer: "8942***@163.com",
        product_id: 3,
        product_name: "Gemini AI Pro 美区月付",
        quantity: 1,
        paid_at: new Date(now - 21 * 60_000).toISOString(),
      },
    ];
  }
  const data = await api<RecentSale[]>("/sales/recent");
  return Array.isArray(data) ? data : [];
}

export async function subscribeProductAlert(
  email: string,
  kind: "all" | "restock",
  productId = 0,
): Promise<{ subscribed: boolean; kind: string; message: string }> {
  if (demoMode) {
    return {
      subscribed: true,
      kind,
      message:
        kind === "restock"
          ? "演示模式：已登记到货提醒（正式站点将在补货时发送邮件）。"
          : "演示模式：已登记上新提醒（正式站点将在上新时发送邮件）。",
    };
  }
  return api<{ subscribed: boolean; kind: string; message: string }>(
    "/subscriptions",
    {
      method: "POST",
      body: JSON.stringify({
        email: email.trim(),
        kind,
        product_id: kind === "restock" ? productId : 0,
      }),
    },
  );
}

export interface StandaloneRedeemSessionResult {
  session_token: string;
  already_active: boolean;
  expires_at?: string;
  redemption: CardRedemptionView;
}

export interface StandalonePreflightResult extends RedeemPreflightResult {
  session_token: string;
}

export interface StandaloneRecoverResult extends RedeemRecoverResult {
  session_token: string;
}

export interface StandaloneCaptchaCompleteResult
  extends RedeemCaptchaCompleteResult {
  session_token: string;
}

export async function standaloneRedeemPreview(
  code: string,
  sessionToken = "",
): Promise<StandaloneRedeemSessionResult> {
  return api<StandaloneRedeemSessionResult>("/redeem/preview", {
    method: "POST",
    body: JSON.stringify({ code: code.trim(), session_token: sessionToken }),
  });
}

export async function standaloneRedeemPreflight(
  sessionToken: string,
  session: string,
): Promise<StandalonePreflightResult> {
  return api<StandalonePreflightResult>("/redeem/preflight", {
    method: "POST",
    body: JSON.stringify({ session_token: sessionToken, session }),
  });
}

export async function standaloneRedeemRecover(
  sessionToken: string,
  preflightToken: string,
): Promise<StandaloneRecoverResult> {
  return api<StandaloneRecoverResult>("/redeem/recover", {
    method: "POST",
    body: JSON.stringify({
      session_token: sessionToken,
      preflight_token: preflightToken,
      confirmed: true,
    }),
  });
}

export async function standaloneRedeemSubmit(
  sessionToken: string,
  payload: { preflightToken?: string; session?: string },
): Promise<StandaloneRedeemSessionResult> {
  return api<StandaloneRedeemSessionResult>("/redeem/submit", {
    method: "POST",
    body: JSON.stringify({
      session_token: sessionToken,
      preflight_token: payload.preflightToken || "",
      session: payload.session || "",
      authorized: true,
    }),
  });
}

export async function standaloneRedeemStatus(
  sessionToken: string,
): Promise<StandaloneRedeemSessionResult> {
  return api<StandaloneRedeemSessionResult>("/redeem/status", {
    method: "POST",
    body: JSON.stringify({ session_token: sessionToken }),
  });
}

export async function standaloneRedeemCaptchaParams(
  sessionToken: string,
): Promise<RedeemCaptchaParamsResult> {
  return api<RedeemCaptchaParamsResult>("/redeem/captcha-params", {
    method: "POST",
    body: JSON.stringify({ session_token: sessionToken }),
  });
}

export async function standaloneRedeemCaptchaComplete(
  sessionToken: string,
): Promise<StandaloneCaptchaCompleteResult> {
  return api<StandaloneCaptchaCompleteResult>("/redeem/captcha-complete", {
    method: "POST",
    body: JSON.stringify({ session_token: sessionToken }),
  });
}
