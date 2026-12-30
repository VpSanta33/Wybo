import {
  useEffect,
  useMemo,
  useRef,
  useState,
  type FormEvent,
  type KeyboardEvent,
} from "react";
import { createPortal } from "react-dom";
import { Link, useNavigate } from "react-router-dom";
import {
  ArrowLeft,
  ArrowRight,
  ArrowUpRight,
  BellRing,
  BookOpen,
  Check,
  CheckCircle2,
  ChevronDown,
  CreditCard,
  Gamepad2,
  Headphones,
  LoaderCircle,
  LockKeyhole,
  Mail,
  Minus,
  PackageCheck,
  Plus,
  Search,
  Send,
  ShieldCheck,
  ShoppingBag,
  Sparkles,
  Ticket,
  WandSparkles,
  Waves,
  X,
  Zap,
} from "lucide-react";
import {
  agentCode,
  api,
  createOrder,
  fetchRecentSales,
  subscribeProductAlert,
  track,
  type Catalog,
  type PaymentGateway,
  type RecentSale,
  type ShopOrder,
} from "./api";
import { money, type Category, type Product } from "./data";
import { SiteLogo, useSite } from "./Site";
import { SupportContacts } from "./SupportContacts";
import ProductInformation from "./ProductInformation";
import {
  brandAura,
  pricePending,
  productBrand,
  productTier,
} from "./productBrands";
import {
  CashierFeeNotice,
  ErrorMessage,
  Modal,
  OrderSummary,
  PaymentAction,
  PaymentChoices,
  PaymentLimitNotice,
  payableGateway,
} from "./components";
import { matchGuideSlugForProduct, usePublicGuides } from "./GuideArticle";
import { cashierEstimate, findPaymentChoice, paymentChoiceKey } from "./payments";
import CheckoutVerification, {
  type VerificationState,
} from "./CheckoutVerification";

function formatRelativeSaleTime(iso: string): {
  label: string;
  isLive: boolean;
} {
  const ms = Date.parse(iso);
  if (Number.isNaN(ms)) return { label: "刚刚", isLive: true };
  const diffSec = Math.max(0, Math.floor((Date.now() - ms) / 1000));
  if (diffSec < 60) return { label: "刚刚", isLive: true };
  const mins = Math.floor(diffSec / 60);
  if (mins < 60) return { label: `${mins} 分钟前`, isLive: true };
  const hours = Math.floor(mins / 60);
  if (hours < 24) return { label: `${hours} 小时前`, isLive: true };
  return { label: "已交付", isLive: false };
}

function splitPlanTitleAndTag(
  rawName: string,
  explicitRegion?: string,
): {
  title: string;
  tag: string;
} {
  const name = compactPlanName(rawName);
  const region = (explicitRegion || "").trim();
  const match = name.match(/^(.*?)\s*[（(]([^（）()]{1,12})[）)]\s*$/);
  if (region) {
    if (match && match[1].trim()) {
      const paren = match[2].trim();
      if (paren === region || paren.includes(region) || region.includes(paren)) {
        return { title: match[1].trim(), tag: region };
      }
    }
    return { title: name, tag: region };
  }
  if (match && match[1].trim()) {
    return { title: match[1].trim(), tag: match[2].trim() };
  }
  return { title: name, tag: "" };
}

const REGION_MATCHERS: { label: string; re: RegExp }[] = [
  { label: "美区", re: /美区|美国|\bUS\b/i },
  { label: "土耳其", re: /土耳其|土区|\bTR\b/i },
  { label: "菲区", re: /菲区|菲律宾|\bPH\b/i },
  { label: "日区", re: /日区|日本|\bJP\b/i },
  { label: "尼区", re: /尼日利亚|尼区|\bNG\b/i },
  { label: "印区", re: /印度|印区|\bIN\b/i },
  { label: "港区", re: /香港|港区|\bHK\b/i },
  { label: "英区", re: /英国|英区|\bUK\b/i },
  { label: "欧区", re: /欧洲|欧区|\bEU\b/i },
  { label: "智利", re: /智利/i },
  { label: "埃及", re: /埃及/i },
  { label: "全球", re: /全球/i },
];

const KIND_MATCHERS: { label: string; re: RegExp }[] = [
  { label: "额度包", re: /额度|codex|credit|点数/i },
  { label: "成品号", re: /成品号|独享号|账号/i },
  { label: "续费", re: /续费|绑卡/i },
  { label: "年付", re: /年付|年度|1年|一年/i },
  { label: "月付", re: /月付|月度|1个月|一个月/i },
];

function buildTierGrouping(products: Product[]): {
  groups: { key: string; label: string; count: number }[];
  getGroup: (p: Product) => string;
} {
  // Priority 1: explicit admin-configured product.region (exact, never misclassifies)
  const explicitCounts = new Map<string, number>();
  const explicitOrder: string[] = [];
  const explicitMap = new Map<number, string>();
  let hasAnyExplicit = false;
  for (const p of products) {
    const r = (p.region || "").trim();
    if (r) {
      hasAnyExplicit = true;
      explicitMap.set(p.id, r);
      if (!explicitCounts.has(r)) explicitOrder.push(r);
      explicitCounts.set(r, (explicitCounts.get(r) ?? 0) + 1);
    }
  }
  if (hasAnyExplicit) {
    for (const p of products) {
      if (explicitMap.has(p.id)) continue;
      const hit = REGION_MATCHERS.find((m) => m.re.test(p.name));
      const key = hit ? hit.label : "其他";
      explicitMap.set(p.id, key);
      if (!explicitCounts.has(key)) explicitOrder.push(key);
      explicitCounts.set(key, (explicitCounts.get(key) ?? 0) + 1);
    }
    const namedCount = explicitOrder.filter((k) => k !== "其他").length;
    if (namedCount >= 2) {
      const ordered: { key: string; label: string; count: number }[] = [
        { key: "all", label: "全部", count: products.length },
      ];
      for (const k of explicitOrder) {
        if (k === "其他") continue;
        ordered.push({ key: k, label: k, count: explicitCounts.get(k) ?? 0 });
      }
      if (explicitCounts.has("其他")) {
        ordered.push({
          key: "其他",
          label: "其他",
          count: explicitCounts.get("其他") ?? 0,
        });
      }
      return {
        groups: ordered,
        getGroup: (p: Product) => explicitMap.get(p.id) || "其他",
      };
    }
  }

  // Priority 2: fallback name-based grouping only when >= 5 products lack explicit regions
  if (products.length < 5) {
    return { groups: [], getGroup: () => "" };
  }
  const tryMatchers = (matchers: { label: string; re: RegExp }[]) => {
    const counts = new Map<string, number>();
    const map = new Map<number, string>();
    for (const p of products) {
      const hit = matchers.find((m) => m.re.test(p.name));
      const key = hit ? hit.label : "其他";
      map.set(p.id, key);
      counts.set(key, (counts.get(key) ?? 0) + 1);
    }
    const namedCount = [...counts.keys()].filter((k) => k !== "其他").length;
    if (namedCount < 2) return null;
    const ordered: { key: string; label: string; count: number }[] = [
      { key: "all", label: "全部", count: products.length },
    ];
    for (const m of matchers) {
      const c = counts.get(m.label);
      if (c) ordered.push({ key: m.label, label: m.label, count: c });
    }
    const otherCount = counts.get("其他");
    if (otherCount) {
      ordered.push({ key: "其他", label: "其他", count: otherCount });
    }
    return {
      groups: ordered,
      getGroup: (p: Product) => map.get(p.id) || "其他",
    };
  };

  return (
    tryMatchers(REGION_MATCHERS) ??
    tryMatchers(KIND_MATCHERS) ?? { groups: [], getGroup: () => "" }
  );
}

const MONO_BRAND_IDS = new Set([
  "chatgpt",
  "grok",
  "cursor",
  "kimi",
  "openrouter",
  "windsurf",
  "github-copilot",
  "elevenlabs",
  "suno",
  "runway",
  "trae",
  "mimo",
  "manus",
]);

const SEVEN_DAYS_MS = 7 * 24 * 60 * 60 * 1000;
const DISMISSED_NEW_KEY = "popo-dismissed-new-v1";

function safeHttpUrl(url?: string) {
  const clean = (url || "").trim();
  return /^https?:\/\//i.test(clean) ? clean : "";
}

function isProductFresh(
  p: Product,
  demo: boolean,
  hasOlderCatalog: boolean,
): boolean {
  if (p.is_new) return true;
  if (demo || !hasOlderCatalog || !p.created_at) return false;
  const ts = Date.parse(p.created_at);
  return (
    Number.isFinite(ts) && ts <= Date.now() && Date.now() - ts <= SEVEN_DAYS_MS
  );
}

function categoryIcon(name: string) {
  if (/影音|音乐|video|spotify|youtube/i.test(name)) return Headphones;
  if (/工具|效率|tool|claude|cursor|codex/i.test(name)) return WandSparkles;
  if (/游戏|game/i.test(name)) return Gamepad2;
  if (/grok/i.test(name)) return Zap;
  return Sparkles;
}

function compactPlanName(name: string) {
  const brand = productBrand(name);
  const label =
    brand && name.toLowerCase().startsWith(brand.name.toLowerCase())
      ? name.slice(brand.name.length).trim()
      : name;
  return label.replace(/\s*会员\s*·\s*/, " · ").replace(/^[·\s]+/, "") || name;
}

function pickBestProduct(list: Product[]): Product | undefined {
  const availablePriced = list.filter(
    (p) => !pricePending(p) && (p.delivery_mode === "manual" || p.stock > 0),
  );
  if (availablePriced.length > 0) {
    return availablePriced.reduce((best, cur) =>
      cur.price_cents < best.price_cents ? cur : best,
    );
  }
  return (
    list.find((p) => p.delivery_mode === "manual" || p.stock > 0) ??
    list[0]
  );
}

function getCategoryStats(list: Product[]) {
  const best = pickBestProduct(list);
  const priced = list.filter((p) => !pricePending(p));
  const minPrice = priced.length
    ? Math.min(...priced.map((p) => p.price_cents))
    : 0;
  const totalStock = list.reduce(
    (sum, p) => sum + (p.delivery_mode === "manual" ? 0 : Math.max(0, p.stock)),
    0,
  );
  const hasManual = list.some((p) => p.delivery_mode === "manual");
  const allPending = list.length > 0 && priced.length === 0;
  const allSoldOut = !allPending && !hasManual && totalStock <= 0;
  const totalPaid = list.reduce((sum, p) => sum + (p.paid_order_count || 0), 0);
  return {
    best,
    priced,
    minPrice,
    totalStock,
    hasManual,
    allPending,
    allSoldOut,
    totalPaid,
  };
}

function BoutiqueEmblem({
  name,
  cover,
  size = 40,
}: {
  name: string;
  cover?: string;
  size?: number;
}) {
  const [failed, setFailed] = useState(false);
  const brand = productBrand(name);
  if (cover && !failed) {
    const isBrandSvg = cover.startsWith("/brands/");
    return (
      <img
        className={isBrandSvg ? "brand-glyph" : "cover-thumb"}
        src={cover}
        alt=""
        aria-hidden="true"
        width={isBrandSvg ? size : undefined}
        height={isBrandSvg ? size : undefined}
        onError={() => setFailed(true)}
      />
    );
  }
  if (brand) {
    return (
      <img
        className="brand-glyph"
        src={brand.image}
        alt=""
        aria-hidden="true"
        width={size}
        height={size}
      />
    );
  }
  const Icon = categoryIcon(name);
  return <Icon size={Math.round(size * 0.72)} strokeWidth={1.7} aria-hidden="true" />;
}

export default function Storefront({
  catalog,
  detail,
  searchOpen,
  onCloseSearch,
  onQuickOrder,
  onTerms,
  onCopy,
}: {
  catalog: Catalog | null;
  detail: boolean;
  searchOpen: boolean;
  onCloseSearch: () => void;
  onQuickOrder: () => void;
  onTerms: () => void;
  onCopy: (value: string) => void;
}) {
  const { site } = useSite();
  const navigate = useNavigate();
  const [filterCatId, setFilterCatId] = useState<number | "all">("all");
  const [onlyInStock, setOnlyInStock] = useState(false);
  const [deckIdx, setDeckIdx] = useState(0);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [activeCategoryId, setActiveCategoryId] = useState<number | null>(null);
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const [tierGroupFilter, setTierGroupFilter] = useState<string>("all");
  const [checkoutStep, setCheckoutStep] = useState<
    "form" | "review" | "result"
  >("form");
  const [quantity, setQuantity] = useState(1);
  const [email, setEmail] = useState("");
  const [emailError, setEmailError] = useState("");
  const [coupon, setCoupon] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [order, setOrder] = useState<ShopOrder | null>(null);
  const [gateways, setGateways] = useState<PaymentGateway[] | null>(null);
  const [gateway, setGateway] = useState("");
  const [gatewayError, setGatewayError] = useState("");
  const [gatewayRevision, setGatewayRevision] = useState(0);
  const [verification, setVerification] = useState<VerificationState>({
    ready: false,
    token: "",
  });
  const [verificationRevision, setVerificationRevision] = useState(0);
  const [related, setRelated] = useState<
    { id: number; name: string; price_cents: number }[]
  >([]);
  const [searchQuery, setSearchQuery] = useState("");
  const [dismissedNewId, setDismissedNewId] = useState<number>(() => {
    try {
      return Number(sessionStorage.getItem(DISMISSED_NEW_KEY) || "0") || 0;
    } catch {
      return 0;
    }
  });
  const [restockEmail, setRestockEmail] = useState("");
  const [restockBusy, setRestockBusy] = useState(false);
  const [restockError, setRestockError] = useState("");
  const [restockSavedId, setRestockSavedId] = useState<number | null>(null);
  const [restockSavedMsg, setRestockSavedMsg] = useState("");
  const [subEmail, setSubEmail] = useState("");
  const [subBusy, setSubBusy] = useState(false);
  const [subError, setSubError] = useState("");
  const [subDoneMsg, setSubDoneMsg] = useState("");
  const [recentSales, setRecentSales] = useState<RecentSale[]>([]);
  const [saleIdx, setSaleIdx] = useState(0);
  const [salePaused, setSalePaused] = useState(false);
  const resultRef = useRef<HTMLHeadingElement>(null);
  const searchInputRef = useRef<HTMLInputElement>(null);

  const demo = catalog?.demo ?? true;
  const tgChannelUrl = safeHttpUrl(
    catalog?.site?.tg_channel_url || site.tg_channel_url,
  );
  const hasOlderCatalog = useMemo(() => {
    const now = Date.now();
    return (catalog?.products ?? []).some((p) => {
      if (!p.created_at) return false;
      const ts = Date.parse(p.created_at);
      return Number.isFinite(ts) && now - ts > SEVEN_DAYS_MS;
    });
  }, [catalog]);
  const topicGuides = usePublicGuides(detail && !demo);
  const catalogError =
    catalog && !catalog.demo && !catalog.site ? catalog.notice : "";

  useEffect(() => {
    if (demo) {
      setGateways([]);
      setGateway("");
      setGatewayError("");
      return;
    }
    if (gatewayRevision === 0 && catalog?.gateways) {
      const rows = catalog.gateways;
      setGateways(rows);
      setGatewayError("");
      setGateway((current) => {
        const matched = findPaymentChoice(rows, current);
        return matched
          ? paymentChoiceKey(matched)
          : rows[0]
            ? paymentChoiceKey(rows[0])
            : "";
      });
      return;
    }
    const controller = new AbortController();
    setGateways(null);
    setGatewayError("");
    api<PaymentGateway[]>("/gateways", { signal: controller.signal })
      .then((rows) => {
        if (controller.signal.aborted) return;
        setGateways(rows);
        setGateway((current) => {
          const matched = findPaymentChoice(rows, current);
          return matched
            ? paymentChoiceKey(matched)
            : rows[0]
              ? paymentChoiceKey(rows[0])
              : "";
        });
      })
      .catch((e) => {
        if (!controller.signal.aborted) setGatewayError((e as Error).message);
      });
    return () => controller.abort();
  }, [demo, gatewayRevision, catalog?.gateways]);

  const categories = useMemo(() => {
    const list: Category[] =
      catalog?.categories.filter((c) =>
        catalog.products.some((p) => p.category_id === c.id),
      ) ?? [];
    for (const p of catalog?.products ?? []) {
      if (!list.some((c) => c.id === p.category_id)) {
        list.push({ id: p.category_id, name: "精选商品" });
      }
    }
    return list;
  }, [catalog]);

  const productsByCategory = useMemo(() => {
    const map = new Map<number, Product[]>();
    for (const p of catalog?.products ?? []) {
      const bucket = map.get(p.category_id);
      if (bucket) bucket.push(p);
      else map.set(p.category_id, [p]);
    }
    return map;
  }, [catalog]);

  const activeCategory =
    categories.find((c) => c.id === activeCategoryId) ?? categories[0];
  const activeCategoryProducts = activeCategory
    ? (productsByCategory.get(activeCategory.id) ?? [])
    : [];
  const product = detail
    ? catalog?.products[0]
    : (activeCategoryProducts.find((p) => p.id === selectedId) ??
      pickBestProduct(activeCategoryProducts));

  const selectedGateway = gateways
    ? findPaymentChoice(gateways, gateway)
    : undefined;
  const paymentUnavailable =
    !demo && (!selectedGateway || !!gatewayError || !gateways);

  const paused =
    catalog?.site?.is_station === "true" &&
    catalog?.site?.station_status !== "active";
  const pendingPrice = product ? pricePending(product) : false;
  const soldOut =
    !!product &&
    !pendingPrice &&
    product.delivery_mode !== "manual" &&
    product.stock <= 0;
  const maxQuantity = product
    ? Math.max(
        1,
        Math.min(product.delivery_mode === "manual" ? 99 : product.stock, 99),
      )
    : 1;
  const actualQuantity = Math.min(quantity, maxQuantity);
  const total = (product?.price_cents ?? 0) * actualQuantity;
  const estimate = cashierEstimate(total, selectedGateway);
  const beforeDiscount = Boolean(coupon.trim());
  const totalLabel = beforeDiscount
    ? "优惠前预计支付"
    : estimate.rateBps
      ? "预计支付"
      : "实付合计";

  useEffect(() => {
    if (product && !demo && (detail || drawerOpen)) {
      track("visit");
    }
  }, [product?.id, demo, detail, drawerOpen]);

  useEffect(() => {
    if (!detail || !product || demo) {
      setRelated([]);
      return;
    }
    const controller = new AbortController();
    api<{ list: { id: number; name: string; price_cents: number }[] }>(
      `/products?category_id=${product.category_id}&size=13&agent=${encodeURIComponent(agentCode())}`,
      { signal: controller.signal },
    )
      .then((res) => {
        if (!controller.signal.aborted) {
          setRelated(
            (res.list || [])
              .filter((item) => item.id !== product.id)
              .slice(0, 12),
          );
        }
      })
      .catch(() => {
        if (!controller.signal.aborted) setRelated([]);
      });
    return () => controller.abort();
  }, [detail, product?.id, product?.category_id, demo]);

  useEffect(() => {
    if (gateways) {
      setGateway((current) => payableGateway(gateways, total, current));
    }
  }, [gateways, total]);

  useEffect(() => {
    if (order) resultRef.current?.focus();
  }, [order]);

  useEffect(() => {
    if (!drawerOpen) return;
    const prevOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    const onKey = (event: globalThis.KeyboardEvent) => {
      if (event.key === "Escape" && !busy) {
        closeDrawer();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => {
      document.body.style.overflow = prevOverflow;
      window.removeEventListener("keydown", onKey);
    };
  }, [drawerOpen, busy]);

  useEffect(() => {
    if (searchOpen) {
      setSearchQuery("");
      window.setTimeout(() => searchInputRef.current?.focus(), 40);
    }
  }, [searchOpen]);

  useEffect(() => {
    if (paused) return;
    let alive = true;
    const loadSales = () => {
      void fetchRecentSales()
        .then((list) => {
          if (alive) setRecentSales(list);
        })
        .catch(() => {});
    };
    if (catalog?.recent_sales) {
      setRecentSales(catalog.recent_sales);
    } else {
      loadSales();
    }
    const refreshId = window.setInterval(loadSales, 45_000);
    return () => {
      alive = false;
      window.clearInterval(refreshId);
    };
  }, [paused, catalog?.recent_sales]);

  useEffect(() => {
    if (recentSales.length <= 1 || salePaused || drawerOpen || searchOpen)
      return;
    const id = window.setInterval(() => {
      setSaleIdx((i) => (i + 1) % recentSales.length);
    }, 5000);
    return () => window.clearInterval(id);
  }, [recentSales.length, salePaused, drawerOpen, searchOpen]);

  function openDrawerFor(categoryId: number, productId?: number) {
    const list = productsByCategory.get(categoryId) ?? [];
    const target =
      (productId ? list.find((p) => p.id === productId) : undefined) ??
      pickBestProduct(list);
    setActiveCategoryId(categoryId);
    setSelectedId(target?.id ?? null);
    setTierGroupFilter("all");
    setQuantity(1);
    setError("");
    setOrder(null);
    setCheckoutStep("form");
    setDrawerOpen(true);
    if (target && !demo) track("select", target.id);
  }

  function closeDrawer() {
    if (busy) return;
    setDrawerOpen(false);
    setCheckoutStep("form");
    setError("");
    setOrder(null);
  }

  async function submitRestockAlert(event: FormEvent) {
    event.preventDefault();
    if (!product || restockBusy) return;
    const addr = restockEmail.trim();
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(addr)) {
      setRestockError("请填写完整的邮箱地址，例如 you@example.com");
      return;
    }
    setRestockBusy(true);
    setRestockError("");
    try {
      const res = await subscribeProductAlert(addr, "restock", product.id);
      setRestockEmail(addr);
      setRestockSavedId(product.id);
      setRestockSavedMsg(res.message || "已登记到货提醒，补货后第一时间邮件通知你。");
    } catch (e) {
      setRestockError(
        e instanceof Error ? e.message : "提交失败，请稍后重试。",
      );
    } finally {
      setRestockBusy(false);
    }
  }

  async function submitGlobalSubscription(event: FormEvent) {
    event.preventDefault();
    if (subBusy) return;
    const addr = subEmail.trim();
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(addr)) {
      setSubError("请填写完整的邮箱地址，例如 you@example.com");
      return;
    }
    setSubBusy(true);
    setSubError("");
    try {
      const res = await subscribeProductAlert(addr, "all");
      setSubDoneMsg(res.message || "订阅成功！上新与热门补货将第一时间通知你。");
      setSubEmail("");
    } catch (e) {
      setSubError(e instanceof Error ? e.message : "订阅失败，请稍后重试。");
    } finally {
      setSubBusy(false);
    }
  }

  function dismissNewBar(productId: number) {
    setDismissedNewId(productId);
    try {
      sessionStorage.setItem(DISMISSED_NEW_KEY, String(productId));
    } catch {
      /* Storage may be restricted in private browsing. */
    }
  }

  function chooseProduct(p: Product) {
    if (
      busy ||
      (p.delivery_mode !== "manual" && p.stock <= 0 && !pricePending(p))
    )
      return;
    if (!demo) track("select", p.id);
    setSelectedId(p.id);
    setQuantity(1);
    setError("");
  }

  function validateEmail() {
    const invalid = !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim());
    setEmailError(invalid ? "请填写完整的邮箱地址，例如 you@example.com" : "");
    return !invalid;
  }

  const turnstileEnabled =
    (catalog?.site?.turnstile_enabled || site.turnstile_enabled) === "true";
  const hasZeroFeeGateway = (gateways ?? []).some(
    (g) => (g.cashier_fee_bps ?? 0) === 0,
  );

  function reviewOrder(event: FormEvent) {
    event.preventDefault();
    if (
      !product ||
      paused ||
      pendingPrice ||
      soldOut ||
      paymentUnavailable ||
      busy
    )
      return;
    if (!validateEmail()) {
      const el = document.getElementById("delivery-email");
      el?.scrollIntoView({ behavior: "smooth", block: "center" });
      el?.focus();
      return;
    }
    setError("");
    if (!demo) track("select", product.id);
    if (!demo && turnstileEnabled) {
      setVerification({ ready: false, token: "" });
      setCheckoutStep("review");
      return;
    }
    void placeOrder("");
  }

  async function placeOrder(directToken?: string) {
    if (
      !product ||
      paused ||
      pendingPrice ||
      soldOut ||
      paymentUnavailable ||
      busy
    )
      return;
    const isDirect = directToken !== undefined;
    if (!demo && !isDirect && !verification.ready) return;
    setBusy(true);
    setError("");
    try {
      const created = await createOrder(
        product,
        actualQuantity,
        email.trim(),
        coupon.trim(),
        demo,
        isDirect ? directToken : verification.token,
      );
      setOrder(created);
      setCheckoutStep("result");
    } catch (e) {
      const msg = e instanceof Error ? e.message : "订单创建失败，请稍后重试。";
      if (isDirect && !demo && /人机|验证|turnstile/i.test(msg)) {
        setVerification({ ready: false, token: "" });
        setVerificationRevision((v) => v + 1);
        setCheckoutStep("review");
        return;
      }
      setError(msg);
      setVerification({ ready: false, token: "" });
      setVerificationRevision((v) => v + 1);
    } finally {
      setBusy(false);
    }
  }

  function filterKey(event: KeyboardEvent<HTMLButtonElement>, index: number) {
    const allTabs: (number | "all")[] = ["all", ...categories.map((c) => c.id)];
    let next = index;
    if (event.key === "ArrowRight") next = (index + 1) % allTabs.length;
    else if (event.key === "ArrowLeft")
      next = (index - 1 + allTabs.length) % allTabs.length;
    else if (event.key === "Home") next = 0;
    else if (event.key === "End") next = allTabs.length - 1;
    else return;
    event.preventDefault();
    setFilterCatId(allTabs[next]);
    document
      .getElementById(`filter-tab-${allTabs[next]}`)
      ?.focus({ preventScroll: true });
  }

  const searchMatches = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    const all = catalog?.products ?? [];
    if (!q) return all.slice(0, 12);
    return all
      .filter((p) => {
        const catName =
          categories.find((c) => c.id === p.category_id)?.name || "";
        return (
          p.name.toLowerCase().includes(q) ||
          catName.toLowerCase().includes(q) ||
          (p.subtitle || "").toLowerCase().includes(q)
        );
      })
      .slice(0, 18);
  }, [catalog, categories, searchQuery]);

  const hasManyTiers = activeCategoryProducts.length >= 5;
  const tierGrouping = useMemo(
    () => buildTierGrouping(activeCategoryProducts),
    [activeCategoryProducts],
  );
  const displayedTierProducts = useMemo(() => {
    const base =
      tierGroupFilter === "all" || tierGrouping.groups.length === 0
        ? activeCategoryProducts
        : activeCategoryProducts.filter(
            (p) => tierGrouping.getGroup(p) === tierGroupFilter,
          );
    if (!hasManyTiers) return base;
    // For multi-tier categories, present a clean low-to-high price ladder (pending items last)
    return [...base].sort((a, b) => {
      const aPend = pricePending(a) ? 1 : 0;
      const bPend = pricePending(b) ? 1 : 0;
      if (aPend !== bPend) return aPend - bPend;
      if (a.price_cents !== b.price_cents) return a.price_cents - b.price_cents;
      return a.id - b.id;
    });
  }, [activeCategoryProducts, hasManyTiers, tierGroupFilter, tierGrouping]);

  // Shared checkout body (used in Slide-Over Drawer on "/" and in Checkout Card on "/p/:id")
  function renderCheckoutContent(inDrawer: boolean) {
    if (!product) return null;

    if (checkoutStep === "result" && order) {
      return (
        <div className="checkout-result">
          <div className="result-icon">
            <CheckCircle2 size={28} />
          </div>
          <h2 ref={resultRef} tabIndex={-1}>
            {demo ? "演示订单已创建" : "订单已创建，等待支付"}
          </h2>
          <p className="muted">
            {demo
              ? "本次体验不会扣款，也不会发放真实卡密。"
              : "请保存订单号，在有效期内完成支付。"}
          </p>
          <OrderSummary order={order} onCopy={onCopy} />
          {!demo && <PaymentAction order={order} initialGateway={gateway} />}
          <Link
            className={`button ${demo ? "button-primary" : "button-secondary"} full-width`}
            to={`/orders?order_no=${encodeURIComponent(order.order_no)}`}
            state={{ paymentContact: order.contact }}
            onClick={() => {
              if (inDrawer) setDrawerOpen(false);
            }}
          >
            查看我的订单
            <ArrowRight size={17} />
          </Link>
          {demo && (
            <p className="result-footnote">
              演示订单在本标签页内有效，刷新后失效。
            </p>
          )}
        </div>
      );
    }

    if (checkoutStep === "review") {
      return (
        <div className="order-review">
          <span className="review-icon">
            <ShoppingBag size={24} />
          </span>
          <div>
            <h2>确认你的订单</h2>
            <p className="muted">请核对商品、数量与接收邮箱后提交订单。</p>
          </div>
          <div className="review-summary">
            <div>
              <span>商品</span>
              <strong>{product.name}</strong>
            </div>
            <div>
              <span>数量</span>
              <strong>{actualQuantity} 份</strong>
            </div>
            <div>
              <span>接收邮箱</span>
              <strong>{email.trim()}</strong>
            </div>
            {!demo && selectedGateway && (
              <div>
                <span>支付方式</span>
                <strong>{selectedGateway.label || selectedGateway.name}</strong>
              </div>
            )}
            {estimate.rateBps === 0 && (
              <div className="review-summary-total">
                <span>{totalLabel}</span>
                <strong>¥{money(total)}</strong>
              </div>
            )}
          </div>
          <CashierFeeNotice
            estimate={estimate}
            beforeDiscount={beforeDiscount}
            hasZeroFeeOption={hasZeroFeeGateway}
          />
          {demo && (
            <p className="soft-note">
              <Sparkles size={16} />
              这是一笔演示订单，不会产生真实付款。
            </p>
          )}
          {error && <ErrorMessage>{error}</ErrorMessage>}
          {!demo && (
            <CheckoutVerification
              key={verificationRevision}
              onChange={setVerification}
            />
          )}
          <button
            type="button"
            className="button button-primary full-width"
            disabled={
              busy || paymentUnavailable || (!demo && !verification.ready)
            }
            onClick={() => void placeOrder()}
          >
            {busy ? (
              <>
                <LoaderCircle className="spin" size={17} />
                正在创建订单…
              </>
            ) : (
              <>
                {demo ? "创建演示订单" : "提交订单"}
                <ArrowRight size={17} />
              </>
            )}
          </button>
          <button
            className="review-back"
            type="button"
            disabled={busy}
            onClick={() => {
              setCheckoutStep("form");
              setError("");
            }}
          >
            <ArrowLeft size={14} />
            返回修改
          </button>
        </div>
      );
    }

    const submitButtonLabel = busy
      ? "正在创建订单…"
      : paused
        ? "店铺暂停营业"
        : pendingPrice
          ? "套餐待上架"
          : soldOut
            ? "暂时售罄"
            : `立即下单 · ¥${money(estimate.totalCents)}`;

    return (
      <>
        {soldOut && (
          <form
            className="popo-restock-box"
            onSubmit={submitRestockAlert}
            noValidate
          >
            <div className="popo-restock-head">
              <span className="popo-restock-ico" aria-hidden="true">
                <BellRing size={16} />
              </span>
              <div>
                <strong>暂时售罄 · 补货第一时间通知你</strong>
                <small>
                  留下邮箱，{product.name} 现货补齐后立即发邮件提醒你。
                </small>
              </div>
            </div>
            {restockSavedId === product.id ? (
              <p className="popo-restock-ok" role="status">
                <CheckCircle2 size={15} aria-hidden="true" />
                <span>{restockSavedMsg}</span>
              </p>
            ) : (
              <>
                <div className="popo-restock-row">
                  <label className="sr-only" htmlFor="restock-alert-email">
                    接收补货提醒的邮箱
                  </label>
                  <input
                    id="restock-alert-email"
                    type="email"
                    autoComplete="email"
                    maxLength={128}
                    placeholder="输入邮箱接收补货提醒"
                    value={restockEmail}
                    disabled={restockBusy}
                    onChange={(e) => {
                      setRestockEmail(e.target.value);
                      setRestockError("");
                    }}
                  />
                  <button
                    type="submit"
                    className="popo-restock-btn"
                    disabled={restockBusy}
                  >
                    {restockBusy ? (
                      <LoaderCircle size={14} className="spin" />
                    ) : (
                      <BellRing size={14} />
                    )}
                    <span>{restockBusy ? "登记中…" : "到货通知我"}</span>
                  </button>
                </div>
                {restockError && (
                  <p className="popo-restock-err" role="alert">
                    {restockError}
                  </p>
                )}
              </>
            )}
            {tgChannelUrl && (
              <a
                className="popo-restock-tg"
                href={tgChannelUrl}
                target="_blank"
                rel="noopener noreferrer"
              >
                <Send size={12} aria-hidden="true" />
                <span>或加入 Telegram 通知频道获取即时补货播报</span>
                <ArrowUpRight size={12} aria-hidden="true" />
              </a>
            )}
          </form>
        )}

        <form
          id="store-order-form"
          onSubmit={reviewOrder}
          style={{ display: "flex", flexDirection: "column", gap: 16 }}
        >
        {inDrawer && activeCategoryProducts.length > 1 && (
          <fieldset
            className={`b-tier-fieldset${hasManyTiers ? " is-mobile-only" : ""}`}
          >
            <legend>
              <span>选择档位</span>
              <small>
                {tierGroupFilter !== "all" && tierGrouping.groups.length > 0
                  ? `${displayedTierProducts.length} / ${activeCategoryProducts.length} 个规格`
                  : `${activeCategoryProducts.length} 个规格`}
              </small>
            </legend>
            {tierGrouping.groups.length > 0 && (
              <div
                className="popo-tier-filters"
                role="tablist"
                aria-label="按地区或类型筛选规格"
              >
                {tierGrouping.groups.map((g) => (
                  <button
                    key={g.key}
                    type="button"
                    role="tab"
                    aria-selected={tierGroupFilter === g.key}
                    className={`popo-tier-pill${tierGroupFilter === g.key ? " is-active" : ""}`}
                    onClick={() => setTierGroupFilter(g.key)}
                  >
                    <span>{g.label}</span>
                    <em>{g.count}</em>
                  </button>
                ))}
              </div>
            )}
            <div
              className={`b-tier-list${hasManyTiers ? " is-compact-scroll" : ""}`}
            >
              {displayedTierProducts.map((p) => {
                const isSel = p.id === product.id;
                const isPend = pricePending(p);
                const isOut =
                  !isPend && p.delivery_mode !== "manual" && p.stock <= 0;
                const { title: cleanTitle, tag: planTag } =
                  splitPlanTitleAndTag(p.name, p.region);
                return (
                  <label
                    className={`b-tier-opt ${isSel ? "is-selected" : ""} ${isOut ? "is-unavailable" : ""} ${isPend ? "is-pending" : ""}`}
                    key={p.id}
                  >
                    <input
                      type="radio"
                      name="product-plan"
                      value={p.id}
                      checked={isSel}
                      disabled={isOut || busy}
                      onChange={() => chooseProduct(p)}
                    />
                    <div className="b-tier-top">
                      <span className="b-tier-name" title={p.name}>
                        <span>{cleanTitle}</span>
                        {planTag && (
                          <span className="popo-tier-tag">{planTag}</span>
                        )}
                      </span>
                      <span className="b-tier-check" aria-hidden="true">
                        {isSel && <Check size={11} strokeWidth={3} />}
                      </span>
                    </div>
                    <div className="b-tier-bottom">
                      <span className="b-tier-sub">
                        {isPend
                          ? "即将上架"
                          : isOut
                            ? "暂时售罄"
                            : p.delivery_mode === "manual"
                              ? "手工发货"
                              : `库存 ${p.stock}`}
                      </span>
                      <span
                        className={`b-tier-price ${isPend || isOut ? "is-muted" : ""}`}
                      >
                        {isPend
                          ? "待定价"
                          : isOut
                            ? "补货中"
                            : `¥${money(p.price_cents)}`}
                      </span>
                    </div>
                  </label>
                );
              })}
            </div>
          </fieldset>
        )}

        {pendingPrice && (
          <p className="pending-plan-note" role="status">
            套餐即将上架，定价后开放购买。
          </p>
        )}

        {inDrawer &&
          (product.description ||
            product.tags.length > 0 ||
            product.redeem_guide) && (
            <ProductInformation key={product.id} product={product} />
          )}

        <ol className="popo-checkout-steps" aria-label="购买与交付流程">
          <li>
            <em>1</em>
            <span>填邮箱下单</span>
          </li>
          <li>
            <em>2</em>
            <span>
              {product.delivery_mode === "manual"
                ? "人工按序交付"
                : product.direct_redeem
                  ? "本页一键直充"
                  : "24h 自动秒发"}
            </span>
          </li>
          <li>
            <em>3</em>
            <span>
              {product.direct_redeem ? "免密码 · 质保可查" : "订单页售后可查"}
            </span>
          </li>
        </ol>

        <div>
          <label className="b-field-label" htmlFor="delivery-email">
            <span>接收邮箱</span>
            <small>免登录查单凭证</small>
          </label>
          <div className={`email-input ${emailError ? "has-error" : ""}`}>
            <Mail size={16} aria-hidden="true" />
            <input
              id="delivery-email"
              name="email"
              type="email"
              required
              autoComplete="email"
              placeholder={
                product.delivery_mode === "manual"
                  ? "输入接收发货通知的邮箱地址"
                  : product.direct_redeem
                    ? "输入接收订单与直充通知的邮箱"
                    : "输入接收卡密与订单通知的邮箱"
              }
              value={email}
              maxLength={128}
              aria-invalid={!!emailError}
              aria-describedby="delivery-email-hint"
              disabled={busy}
              onChange={(e) => {
                setEmail(e.target.value);
                setEmailError("");
              }}
              onBlur={() => {
                if (email) validateEmail();
              }}
            />
          </div>
          <small
            id="delivery-email-hint"
            className={`purchase-input-hint ${emailError ? "field-error" : ""}`}
            role={emailError ? "alert" : undefined}
          >
            {emailError ||
              (product.delivery_mode === "manual"
                ? "无需注册，付款后店主按序交付并通过订单页与邮箱通知。"
                : product.direct_redeem
                  ? "无需注册，付款后直接在本页自助直充，订单凭证同步发至邮箱。"
                  : "无需注册，付款后自动秒发至本页与邮箱，随时免登录查单。")}
          </small>
        </div>

        <div className="quantity-row">
          <label htmlFor="purchase-quantity">购买数量</label>
          <div className="store-stepper">
            <button
              type="button"
              aria-label="减少数量"
              onClick={() => setQuantity((q) => Math.max(1, q - 1))}
              disabled={
                actualQuantity <= 1 || busy || paused || pendingPrice || soldOut
              }
            >
              <Minus size={15} />
            </button>
            <input
              id="purchase-quantity"
              type="number"
              min={1}
              max={maxQuantity}
              value={actualQuantity}
              disabled={busy || paused || pendingPrice || soldOut}
              onChange={(e) =>
                setQuantity(
                  Math.min(
                    maxQuantity,
                    Math.max(1, Math.floor(Number(e.target.value) || 1)),
                  ),
                )
              }
            />
            <button
              type="button"
              aria-label="增加数量"
              onClick={() => setQuantity((q) => Math.min(maxQuantity, q + 1))}
              disabled={
                actualQuantity >= maxQuantity ||
                busy ||
                paused ||
                pendingPrice ||
                soldOut
              }
            >
              <Plus size={15} />
            </button>
          </div>
        </div>

        {!demo && (
          <div className="checkout-payment-section">
            {gateways === null && !gatewayError && (
              <p className="payment-loading" role="status">
                <LoaderCircle size={14} className="spin" aria-hidden="true" />
                正在读取支付方式…
              </p>
            )}
            {!!gateways?.length && (
              <PaymentChoices
                gateways={gateways}
                value={gateway}
                onChange={setGateway}
                disabled={busy || paused || pendingPrice}
                amountCents={total}
                name="checkout-payment"
                checkout
              />
            )}
            {!!gateways?.length && !pendingPrice && (
              <PaymentLimitNotice gateways={gateways} amountCents={total} />
            )}
            {!pendingPrice && (
              <CashierFeeNotice
                estimate={estimate}
                beforeDiscount={beforeDiscount}
                hasZeroFeeOption={hasZeroFeeGateway}
              />
            )}
            {gatewayError && (
              <ErrorMessage>
                {gatewayError}
                <button
                  type="button"
                  className="payment-reload"
                  onClick={() => setGatewayRevision((v) => v + 1)}
                >
                  重新读取支付方式
                </button>
              </ErrorMessage>
            )}
            {gateways?.length === 0 && !gatewayError && (
              <p className="soft-note" role="status">
                商店暂未启用支付方式，请稍后再试或联系店主。
              </p>
            )}
          </div>
        )}

        <div className="checkout-service-note">
          <span>
            <CreditCard size={14} aria-hidden="true" />
            在线安全支付
          </span>
          <span>
            <PackageCheck size={14} aria-hidden="true" />
            {product.delivery_mode === "manual"
              ? "付款后人工对接发货"
              : product.direct_redeem
                ? "付款后自动发卡 · 站内一键直充"
                : "付款后 24h 自动发卡"}
          </span>
        </div>

        {!demo && !pendingPrice && catalog?.site?.is_station !== "true" && (
          <details className="coupon-disclosure">
            <summary>
              <Ticket size={14} aria-hidden="true" />
              使用优惠码
              <ChevronDown size={14} aria-hidden="true" />
            </summary>
            <label className="sr-only" htmlFor="purchase-coupon">
              优惠码
            </label>
            <input
              id="purchase-coupon"
              placeholder="输入优惠码"
              value={coupon}
              disabled={busy}
              maxLength={32}
              onChange={(e) => setCoupon(e.target.value)}
            />
            <small>优惠以最终订单金额为准。</small>
          </details>
        )}

        <div className="purchase-agreement purchase-agreement-inline">
          <span>点击「立即下单」即表示已阅读并同意</span>
          <button type="button" onClick={onTerms}>
            购买条款
          </button>
        </div>

        {error && <ErrorMessage>{error}</ErrorMessage>}

        {!inDrawer && (
          <>
            <div className="b-drawer-total-row" style={{ marginTop: 4 }}>
              <span>{totalLabel}</span>
              <strong aria-live="polite">
                {pendingPrice ? (
                  "待定价"
                ) : (
                  <>
                    <small>CNY</small>
                    {money(estimate.totalCents)}
                  </>
                )}
              </strong>
            </div>
            <button
              className="review-button"
              type="submit"
              disabled={
                busy || paused || pendingPrice || paymentUnavailable || soldOut
              }
            >
              <span>{submitButtonLabel}</span>
              <ArrowRight size={17} aria-hidden="true" />
            </button>
            <p className="purchase-secure">
              <LockKeyhole size={12} aria-hidden="true" />
              {demo
                ? "当前为演示预览，可完整体验下单流程"
                : "安全下单 · 订单随时可查"}
            </p>
          </>
        )}
        </form>
      </>
    );
  }

  // ============ DIRECT PRODUCT DETAIL ROUTE (/p/:id) ============
  if (detail) {
    const aura = product ? brandAura(product.name, 0, product.cover) : brandAura("", 0);
    const matchedSlug = product ? matchGuideSlugForProduct(product.name) : "";
    const matchedGuide = matchedSlug
      ? topicGuides.find((g) => g.slug === matchedSlug)
      : undefined;

    return (
      <>
        <nav className="container product-back" aria-label="商品导航">
          <Link className="back-link" to="/">
            <ArrowLeft size={16} />
            返回探索精选
          </Link>
        </nav>

        {!catalog ? (
          <section className="container store-loading" role="status">
            <LoaderCircle className="spin" size={26} />
            <h2>正在加载商品详情</h2>
            <p>马上就好，请稍等片刻。</p>
          </section>
        ) : !product ? (
          <section className="container empty-page">
            <SiteLogo url={site.site_logo} />
            <h1>{catalogError ? "商店暂时无法加载" : "商品不存在或已下架"}</h1>
            <p>{catalogError || "返回商店查看当前上架的数字商品。"}</p>
            <Link className="button button-primary" to="/">
              返回探索精选
              <ArrowRight size={17} />
            </Link>
          </section>
        ) : (
          <>
            <section className="container b-detail-stage">
              <article className="b-detail-card">
                <div
                  className="b-detail-cover"
                  style={{ background: aura.coverBg }}
                >
                  <span className="b-cover-ring outer" aria-hidden="true" />
                  <span className="b-cover-ring" aria-hidden="true" />
                  <div className="b-detail-identity">
                    <div className="popo-detail-kicker-row">
                      <span
                        className="b-glass-kicker"
                        style={{ color: aura.kickerColor }}
                      >
                        <PackageCheck size={14} aria-hidden="true" />
                        {product.direct_redeem
                          ? "站内直充"
                          : product.delivery_mode === "manual"
                            ? "手工发货"
                            : "自动发卡"}
                        {" · "}
                        {productTier(product.name)}
                      </span>
                      {isProductFresh(product, demo, hasOlderCatalog) && (
                        <span className="popo-new-tag">NEW 上新</span>
                      )}
                    </div>
                    <h1>{product.name}</h1>
                    <div className="b-detail-price">
                      {pendingPrice ? "待定价" : `¥${money(product.price_cents)}`}
                    </div>
                    <div className="b-detail-facts">
                      {product.paid_order_count != null &&
                        product.paid_order_count > 0 && (
                          <span>{product.paid_order_count} 笔付款</span>
                        )}
                      {product.delivery_mode !== "manual" && !pendingPrice && (
                        <span>
                          {product.stock ? `库存 ${product.stock} 份` : "暂时售罄"}
                        </span>
                      )}
                    </div>
                  </div>
                  <div className="b-hero-medallion">
                    <BoutiqueEmblem
                      name={product.name}
                      cover={product.cover}
                      size={56}
                    />
                  </div>
                </div>

                <div className="b-detail-body">
                  {(product.description ||
                    product.tags.length > 0 ||
                    product.redeem_guide) && (
                    <ProductInformation key={product.id} product={product} />
                  )}
                </div>
              </article>

              <aside className="b-detail-checkout" aria-label="订单结算">
                <div className="b-detail-checkout-head">
                  <div>
                    <h2>订单结算</h2>
                    <p>{product.name}</p>
                  </div>
                  {demo && <span className="b-cover-chip">演示预览</span>}
                </div>
                {catalog.notice && (
                  <p className="b-notice-bar" style={{ marginBottom: 16 }}>
                    <Waves size={15} aria-hidden="true" />
                    <span>{catalog.notice}</span>
                  </p>
                )}
                {renderCheckoutContent(false)}
              </aside>
            </section>

            {(matchedGuide || related.length > 0) && (
              <section
                className="container related-products"
                aria-label="相关套餐与指南"
              >
                {matchedGuide && (
                  <div className="related-guide-banner">
                    <BookOpen size={16} aria-hidden="true" />
                    <span>拿不准选哪个档位？</span>
                    <Link to={`/guides/${matchedGuide.slug}`}>
                      阅读《{matchedGuide.short_title}》
                      <ArrowRight size={14} aria-hidden="true" />
                    </Link>
                  </div>
                )}
                {related.length > 0 && (
                  <>
                    <h2>同分类其他套餐</h2>
                    <ul>
                      {related.map((item) => (
                        <li key={item.id}>
                          <Link to={`/p/${item.id}`}>
                            {item.name}
                            {item.price_cents > 0 && (
                              <small>¥{money(item.price_cents)}</small>
                            )}
                          </Link>
                        </li>
                      ))}
                    </ul>
                  </>
                )}
              </section>
            )}
          </>
        )}
      </>
    );
  }

  // ============ HOMEPAGE POPO SIGNATURE SHOWCASE (/) ============
  const showByCategory = filterCatId === "all" && categories.length >= 4;
  const filteredCategories = useMemo(() => {
    if (!onlyInStock) return categories;
    return categories.filter((c) => {
      const list = productsByCategory.get(c.id) ?? [];
      const st = getCategoryStats(list);
      return !st.allSoldOut && !st.allPending;
    });
  }, [categories, productsByCategory, onlyInStock]);

  const visibleProducts = useMemo(() => {
    const base =
      filterCatId === "all"
        ? (catalog?.products ?? [])
        : (productsByCategory.get(filterCatId) ?? []);
    if (!onlyInStock) return base;
    return base.filter(
      (p) => !pricePending(p) && (p.delivery_mode === "manual" || p.stock > 0),
    );
  }, [catalog, filterCatId, productsByCategory, onlyInStock]);

  const newArrivalSpotlight = useMemo(() => {
    const candidates = (catalog?.products ?? []).filter(
      (p) =>
        !pricePending(p) &&
        (p.delivery_mode === "manual" || p.stock > 0) &&
        (isProductFresh(p, demo, hasOlderCatalog) || p.featured),
    );
    if (!candidates.length) return null;
    candidates.sort((a, b) => {
      const aNew = isProductFresh(a, demo, hasOlderCatalog) ? 1 : 0;
      const bNew = isProductFresh(b, demo, hasOlderCatalog) ? 1 : 0;
      const aFeat = a.featured ? 1 : 0;
      const bFeat = b.featured ? 1 : 0;
      if (aNew !== bNew) return bNew - aNew;
      if (aFeat !== bFeat) return bFeat - aFeat;
      return b.id - a.id;
    });
    return candidates[0];
  }, [catalog, demo, hasOlderCatalog]);

  const deckEntries = useMemo(() => {
    if (categories.length >= 2) {
      const ranked = [...categories].sort((a, b) => {
        const listA = productsByCategory.get(a.id) ?? [];
        const listB = productsByCategory.get(b.id) ?? [];
        const sa = getCategoryStats(listA);
        const sb = getCategoryStats(listB);
        const aAvail = !sa.allSoldOut && !sa.allPending ? 1 : 0;
        const bAvail = !sb.allSoldOut && !sb.allPending ? 1 : 0;
        if (aAvail !== bAvail) return bAvail - aAvail;
        const aFeat = listA.some((p) => p.featured) ? 1 : 0;
        const bFeat = listB.some((p) => p.featured) ? 1 : 0;
        if (aFeat !== bFeat) return bFeat - aFeat;
        const aNew = listA.some((p) =>
          isProductFresh(p, demo, hasOlderCatalog),
        )
          ? 1
          : 0;
        const bNew = listB.some((p) =>
          isProductFresh(p, demo, hasOlderCatalog),
        )
          ? 1
          : 0;
        if (aNew !== bNew) return bNew - aNew;
        const aDirect = sa.best?.direct_redeem ? 1 : 0;
        const bDirect = sb.best?.direct_redeem ? 1 : 0;
        return bDirect - aDirect;
      });
      return ranked.slice(0, 3).map((cat, idx) => {
        const list = productsByCategory.get(cat.id) ?? [];
        const stats = getCategoryStats(list);
        const highlighted = list.find(
          (p) =>
            !pricePending(p) &&
            (p.delivery_mode === "manual" || p.stock > 0) &&
            (p.featured || isProductFresh(p, demo, hasOlderCatalog)),
        );
        const best = highlighted ?? stats.best;
        const aura = brandAura(best?.name || cat.name, idx, best?.cover);
        const catIsNew = list.some((p) =>
          isProductFresh(p, demo, hasOlderCatalog),
        );
        return {
          key: `cat-${cat.id}`,
          categoryId: cat.id,
          productId: best?.id,
          edition: `EDITION · 0${idx + 1}`,
          title: list.length > 1 ? cat.name : best?.name || cat.name,
          shortLabel: productBrand(best?.name || cat.name)?.name || cat.name,
          subtitle:
            best?.subtitle ||
            best?.description?.split("\n")[0] ||
            "官方渠道直发 · 订单随时可查",
          priceCents: stats.minPrice,
          allPending: stats.allPending,
          multiTier: list.length > 1,
          isNew: catIsNew,
          deliveryBadge: best?.direct_redeem
            ? "站内直充"
            : stats.hasManual && stats.totalStock === 0
              ? "手工发货"
              : "自动发卡",
          brandName: best?.name || cat.name,
          cover: best?.cover,
          aura,
        };
      });
    }
    const sorted = [...(catalog?.products ?? [])].sort((a, b) => {
      const aFeat = a.featured ? 1 : 0;
      const bFeat = b.featured ? 1 : 0;
      if (aFeat !== bFeat) return bFeat - aFeat;
      const aNew = isProductFresh(a, demo, hasOlderCatalog) ? 1 : 0;
      const bNew = isProductFresh(b, demo, hasOlderCatalog) ? 1 : 0;
      if (aNew !== bNew) return bNew - aNew;
      return 0;
    });
    return sorted.slice(0, 3).map((p, idx) => {
      const aura = brandAura(p.name, idx, p.cover);
      return {
        key: `prod-${p.id}`,
        categoryId: p.category_id,
        productId: p.id,
        edition: `EDITION · 0${idx + 1}`,
        title: p.name,
        shortLabel: productBrand(p.name)?.name || compactPlanName(p.name),
        subtitle:
          p.subtitle || p.description?.split("\n")[0] || "在线结算 · 安全直达",
        priceCents: p.price_cents,
        allPending: pricePending(p),
        multiTier: false,
        isNew: isProductFresh(p, demo, hasOlderCatalog),
        deliveryBadge: p.direct_redeem
          ? "站内直充"
          : p.delivery_mode === "manual"
            ? "手工发货"
            : "自动发卡",
        brandName: p.name,
        cover: p.cover,
        aura,
      };
    });
  }, [categories, productsByCategory, catalog, demo, hasOlderCatalog]);

  const safeDeckIdx = deckEntries.length
    ? deckIdx % deckEntries.length
    : 0;

  return (
    <div className="container popo-main">
      {/* Dismissible New-Arrival Capsule Bar */}
      {newArrivalSpotlight && dismissedNewId !== newArrivalSpotlight.id && (
        <div className="popo-new-bar" role="region" aria-label="新品上架提醒">
          <button
            type="button"
            className="popo-new-bar-main"
            onClick={() =>
              openDrawerFor(
                newArrivalSpotlight.category_id,
                newArrivalSpotlight.id,
              )
            }
          >
            <span className="popo-new-pill">
              <Sparkles size={11} aria-hidden="true" />
              NEW 上新
            </span>
            <strong className="popo-new-bar-name">
              {newArrivalSpotlight.name}
            </strong>
            <span className="popo-new-bar-meta">
              ¥{money(newArrivalSpotlight.price_cents)} ·{" "}
              {newArrivalSpotlight.direct_redeem
                ? "站内直充"
                : newArrivalSpotlight.delivery_mode === "manual"
                  ? "手工发货"
                  : "自动发卡"}
            </span>
            <span className="popo-new-bar-cta">
              立即查看
              <ArrowRight size={13} aria-hidden="true" />
            </span>
          </button>
          <button
            type="button"
            className="popo-new-bar-close"
            onClick={() => dismissNewBar(newArrivalSpotlight.id)}
            aria-label="关闭上新提示条"
          >
            <X size={14} aria-hidden="true" />
          </button>
        </div>
      )}

      {/* Signature Split Hero: Editorial Copy + Interactive Fanned Wallet Deck */}
      <section className="popo-hero" aria-labelledby="market-name">
        <div className="popo-hero-copy">
          <div className="popo-hero-kicker">
            <span className="popo-pulse-dot" aria-hidden="true" />
            <span>
              {paused
                ? "店铺暂停营业 · 支持老订单查询"
                : `${site.site_brand || "POPO"} 数字精品 · 自动出卡 & 站内直充`}
            </span>
          </div>
          <h1 id="market-name">
            {site.site_name}，
            <br />
            为创作点亮一格<em>好算力。</em>
          </h1>
          <p className="popo-hero-desc">
            {site.site_desc ||
              "精选 AI 会员直充与数字商品，付款自动发卡，支持弹窗内安全预检直充与免登录查单。"}
          </p>
          <div className="popo-hero-cta">
            <button
              type="button"
              className="popo-btn-primary"
              onClick={() =>
                document
                  .getElementById("store-catalog")
                  ?.scrollIntoView({ behavior: "smooth" })
              }
            >
              浏览全部套餐
              <ArrowRight size={15} aria-hidden="true" />
            </button>
            <button
              type="button"
              className="popo-btn-stone"
              onClick={onQuickOrder}
            >
              已有订单 · 查单直充
              <ArrowUpRight size={15} aria-hidden="true" />
            </button>
          </div>
          <div className="popo-hero-assurances">
            <span>
              <Zap size={13} aria-hidden="true" />
              付款自动发卡
            </span>
            <span>
              <ShieldCheck size={13} aria-hidden="true" />
              凭据零落库
            </span>
            <span>
              <PackageCheck size={13} aria-hidden="true" />
              免登录凭邮箱查单
            </span>
          </div>
        </div>

        {/* Interactive Fanned Optical Pass Deck */}
        {deckEntries.length > 0 && (
          <div className="popo-deck-stage" aria-label="主推通行证切换橱窗">
            <div className="popo-deck-halo" aria-hidden="true" />
            <div className="popo-wallet-stack">
              {deckEntries.map((entry, idx) => {
                const rel =
                  (idx - safeDeckIdx + deckEntries.length) %
                  deckEntries.length;
                const brand = productBrand(entry.brandName);
                const isFront = rel === 0;
                return (
                  <button
                    type="button"
                    key={entry.key}
                    className={`popo-wallet-pass pos-${rel}`}
                    style={{ background: entry.aura.passBg }}
                    onClick={() => {
                      if (isFront) {
                        openDrawerFor(entry.categoryId, entry.productId);
                      } else {
                        setDeckIdx(idx);
                      }
                    }}
                  >
                    {brand && !entry.cover && (
                      <img
                        className="wp-watermark"
                        src={brand.image}
                        alt=""
                        aria-hidden="true"
                      />
                    )}
                    <div className="wp-top">
                      <span>{entry.edition}</span>
                      <span className="wp-top-badges">
                        {entry.isNew && <span className="wp-new-pill">NEW</span>}
                        <span className="wp-badge">{entry.deliveryBadge}</span>
                      </span>
                    </div>
                    <div className="wp-mid">
                      <div className="wp-brand-row">
                        <span className="wp-logo-badge">
                          <BoutiqueEmblem
                            name={entry.brandName}
                            cover={entry.cover}
                            size={22}
                          />
                        </span>
                        <div className="wp-brand-copy">
                          <strong>{entry.title}</strong>
                          <small>{entry.subtitle}</small>
                        </div>
                      </div>
                    </div>
                    <div className="wp-bot">
                      <span className="wp-price">
                        {entry.allPending
                          ? "待定价"
                          : `¥${money(entry.priceCents)}`}
                        {!entry.allPending && entry.multiTier && (
                          <small>起</small>
                        )}
                      </span>
                      <span className="wp-go">
                        {isFront ? "立即选购 →" : "切到正面"}
                      </span>
                    </div>
                  </button>
                );
              })}
            </div>
            {deckEntries.length > 1 && (
              <div className="popo-deck-switcher" role="group" aria-label="切换正面展示卡">
                {deckEntries.map((entry, idx) => {
                  const brand = productBrand(entry.brandName);
                  return (
                    <button
                      type="button"
                      key={entry.key}
                      className={`popo-deck-dot ${idx === safeDeckIdx ? "is-active" : ""}`}
                      onClick={() => setDeckIdx(idx)}
                    >
                      {brand && (
                        <img
                          src={brand.image}
                          alt=""
                          aria-hidden="true"
                          loading="lazy"
                          decoding="async"
                        />
                      )}
                      <span>{entry.shortLabel}</span>
                    </button>
                  );
                })}
              </div>
            )}
          </div>
        )}
      </section>

      {catalog?.notice && (
        <div className="b-notice-bar" role="status">
          <Waves size={16} aria-hidden="true" />
          <span>{catalog.notice}</span>
        </div>
      )}

      <SupportContacts
        placement="storefront"
        middleSlot={
          !paused && recentSales.length > 0
            ? (() => {
                const currentSale = recentSales[saleIdx % recentSales.length];
                if (!currentSale) return null;
                const matchedProd = catalog?.products.find(
                  (p) => p.id === currentSale.product_id,
                );
                const aura = brandAura(
                  currentSale.product_name,
                  saleIdx,
                  matchedProd?.cover,
                );
                const saleTime = formatRelativeSaleTime(currentSale.paid_at);
                return (
                  <button
                    type="button"
                    className="popo-inline-sale"
                    aria-label="近期成交动态"
                    aria-live="polite"
                    onMouseEnter={() => setSalePaused(true)}
                    onMouseLeave={() => setSalePaused(false)}
                    onFocus={() => setSalePaused(true)}
                    onBlur={() => setSalePaused(false)}
                    onClick={() => {
                      if (matchedProd) {
                        openDrawerFor(matchedProd.category_id, matchedProd.id);
                      } else {
                        navigate(`/p/${currentSale.product_id}`);
                      }
                    }}
                  >
                    <span className="popo-inline-sale-tag">
                      <i aria-hidden="true" />
                      {saleTime.isLive ? "实时成交" : "近期成交"}
                    </span>
                    <span
                      className="popo-inline-sale-track"
                      key={`${currentSale.buyer}-${currentSale.product_id}-${currentSale.paid_at}`}
                    >
                      <span
                        className="popo-inline-sale-ico"
                        style={{ background: aura.coverBg }}
                      >
                        <BoutiqueEmblem
                          name={currentSale.product_name}
                          cover={matchedProd?.cover}
                          size={15}
                        />
                      </span>
                      <span className="popo-inline-sale-text">
                        <span className="popo-inline-sale-buyer">
                          {currentSale.buyer}
                        </span>
                        <span className="popo-inline-sale-verb">购买了</span>
                        <strong>
                          {currentSale.product_name}
                          {currentSale.quantity > 1
                            ? ` ×${currentSale.quantity}`
                            : ""}
                        </strong>
                      </span>
                      <span className="popo-inline-sale-time">
                        {saleTime.label}
                      </span>
                    </span>
                  </button>
                );
              })()
            : undefined
        }
      />

      {!catalog ? (
        <section className="store-loading" role="status">
          <LoaderCircle className="spin" size={28} />
          <h2>正在加载精选商品</h2>
          <p>马上就好，请稍等片刻。</p>
        </section>
      ) : catalog.products.length === 0 ? (
        <section className="empty-page">
          <SiteLogo url={site.site_logo} />
          <h2>{catalogError ? "商店暂时无法加载" : "新品即将上架"}</h2>
          <p>
            {catalogError ||
              catalog.notice ||
              "商品正在整理上架中，请稍后再来看看。"}
          </p>
          {catalogError && (
            <button
              type="button"
              className="button button-secondary"
              onClick={() => window.location.reload()}
            >
              重新加载
            </button>
          )}
        </section>
      ) : (
        <>
          {/* Filter Bar with Category Pills & iOS Stock Toggle */}
          <section
            id="store-catalog"
            className="popo-catalog-bar"
            aria-label="商品分类筛选"
          >
            <div
              className="popo-cat-pills"
              role="tablist"
              aria-label="按品牌筛选商品"
            >
              <button
                type="button"
                id="filter-tab-all"
                role="tab"
                aria-selected={filterCatId === "all"}
                tabIndex={filterCatId === "all" ? 0 : -1}
                className={`popo-cat-pill ${filterCatId === "all" ? "is-active" : ""}`}
                onClick={() => setFilterCatId("all")}
                onKeyDown={(e) => filterKey(e, 0)}
              >
                <span>全部商品</span>
                <small>{catalog.products.length}</small>
              </button>
              {categories.length > 1 &&
                categories.map((cat, idx) => {
                  const brand = productBrand(cat.name);
                  const active = filterCatId === cat.id;
                  const count = (productsByCategory.get(cat.id) ?? []).length;
                  return (
                    <button
                      type="button"
                      key={cat.id}
                      id={`filter-tab-${cat.id}`}
                      role="tab"
                      aria-selected={active}
                      tabIndex={active ? 0 : -1}
                      className={`popo-cat-pill ${active ? "is-active" : ""}`}
                      onClick={() => setFilterCatId(cat.id)}
                      onKeyDown={(e) => filterKey(e, idx + 1)}
                    >
                      {brand && (
                        <img
                          src={brand.image}
                          alt=""
                          aria-hidden="true"
                          className={
                            MONO_BRAND_IDS.has(brand.id)
                              ? "is-mono-invert"
                              : undefined
                          }
                        />
                      )}
                      <span>{cat.name}</span>
                      <small>{count}</small>
                    </button>
                  );
                })}
            </div>

            <label className="popo-stock-switch">
              <input
                type="checkbox"
                checked={onlyInStock}
                onChange={(e) => setOnlyInStock(e.target.checked)}
              />
              <span className="popo-sw-track" aria-hidden="true" />
              <span>仅看有货</span>
            </label>
          </section>

          {/* Signature Foil-Ticket Product Grid */}
          <section className="popo-pass-grid" aria-label="商品橱窗">
            {showByCategory ? (
              filteredCategories.length > 0 ? (
                filteredCategories.map((cat, index) => {
                  const list = productsByCategory.get(cat.id) ?? [];
                  const stats = getCategoryStats(list);
                  const best = stats.best;
                  const aura = brandAura(best?.name || cat.name, index, best?.cover);
                  const hasDirect = list.some((p) => p.direct_redeem);
                  const catIsNew = list.some((p) =>
                    isProductFresh(p, demo, hasOlderCatalog),
                  );
                  const modeLabel = stats.allSoldOut
                    ? "补货中"
                    : hasDirect
                      ? "站内直充"
                      : best?.badge ||
                        (stats.hasManual && stats.totalStock === 0
                          ? "手工发货"
                          : "自动发卡");
                  const stockText = stats.allPending
                    ? "即将上架"
                    : stats.allSoldOut
                      ? "暂时售罄"
                      : stats.hasManual && stats.totalStock === 0
                        ? "人工排期处理"
                        : `● 现货 ${stats.totalStock} 份`;
                  return (
                    <article
                      key={cat.id}
                      className={`popo-ticket-card ${stats.allSoldOut ? "is-out" : ""}`}
                      style={
                        {
                          "--t-accent": aura.kickerColor,
                          "--t-wash": aura.washBg,
                        } as React.CSSProperties
                      }
                      onClick={() => openDrawerFor(cat.id, best?.id)}
                      role="button"
                      tabIndex={0}
                      onKeyDown={(e) => {
                        if (e.key === "Enter" || e.key === " ") {
                          e.preventDefault();
                          openDrawerFor(cat.id, best?.id);
                        }
                      }}
                    >
                      <div className="popo-ticket-head">
                        <div className="popo-ticket-meta">
                          <span>
                            {aura.maker} · {String(index + 1).padStart(2, "0")}
                          </span>
                          <span className="popo-ticket-meta-right">
                            {catIsNew && (
                              <span className="popo-new-tag">NEW</span>
                            )}
                            <span className="popo-ticket-mode">
                              {modeLabel}
                            </span>
                          </span>
                        </div>
                        <div className="popo-ticket-title-row">
                          <span className="popo-ticket-monogram">
                            <BoutiqueEmblem
                              name={best?.name || cat.name}
                              cover={best?.cover}
                              size={26}
                            />
                          </span>
                          <div className="popo-ticket-title-copy">
                            <h3>
                              {list.length > 1
                                ? cat.name
                                : best?.name || cat.name}
                            </h3>
                            <small>
                              {list.length > 1
                                ? `${list.length} 个档位可选`
                                : best
                                  ? productTier(best.name)
                                  : "数字商品"}
                            </small>
                          </div>
                          {best && (
                            <Link
                              to={`/p/${best.id}`}
                              className="popo-ticket-permalink"
                              onClick={(e) => e.stopPropagation()}
                              title="打开商品独立详情页"
                              aria-label={`打开 ${best.name} 详情页`}
                            >
                              <ArrowUpRight size={14} aria-hidden="true" />
                            </Link>
                          )}
                        </div>
                      </div>
                      <div className="popo-ticket-body">
                        <p className="popo-ticket-desc">
                          {best?.subtitle ||
                            best?.description ||
                            "支持在线结算与免登录订单查询。"}
                        </p>
                        {best && best.tags.length > 0 && (
                          <div className="popo-spec-tags">
                            {best.tags.slice(0, 3).map((t) => (
                              <span className="popo-spec-tag" key={t}>
                                {t}
                              </span>
                            ))}
                          </div>
                        )}
                        <div className="popo-ticket-foot">
                          <div className="popo-t-price">
                            <strong>
                              {stats.allPending
                                ? "待定价"
                                : `¥${money(stats.minPrice)}`}
                              {!stats.allPending && list.length > 1 && (
                                <span>起</span>
                              )}
                            </strong>
                            <small
                              className={
                                stats.allSoldOut || stats.allPending
                                  ? "is-out"
                                  : ""
                              }
                            >
                              {stockText}
                            </small>
                          </div>
                          <span className="popo-ticket-btn">
                            {stats.allSoldOut ? "查看详情" : "选购"}
                            <ArrowRight size={13} aria-hidden="true" />
                          </span>
                        </div>
                      </div>
                    </article>
                  );
                })
              ) : (
                <div className="popo-empty-filter">
                  当前筛选下暂无现货商品，关闭「仅看有货」可查看全部商品。
                </div>
              )
            ) : visibleProducts.length > 0 ? (
              visibleProducts.map((p, index) => {
                const isPend = pricePending(p);
                const isOut =
                  !isPend && p.delivery_mode !== "manual" && p.stock <= 0;
                const aura = brandAura(p.name, index, p.cover);
                const prodIsNew = isProductFresh(p, demo, hasOlderCatalog);
                const modeLabel = isOut
                  ? "补货中"
                  : p.direct_redeem
                    ? "站内直充"
                    : p.badge ||
                      (p.delivery_mode === "manual" ? "手工发货" : "自动发卡");
                const stockText = isPend
                  ? "即将上架"
                  : isOut
                    ? "暂时售罄"
                    : p.delivery_mode === "manual"
                      ? "人工排期处理"
                      : `● 现货 ${p.stock} 份`;
                return (
                  <article
                    key={p.id}
                    className={`popo-ticket-card ${isOut ? "is-out" : ""}`}
                    style={
                      {
                        "--t-accent": aura.kickerColor,
                        "--t-wash": aura.washBg,
                      } as React.CSSProperties
                    }
                    onClick={() => openDrawerFor(p.category_id, p.id)}
                    role="button"
                    tabIndex={0}
                    onKeyDown={(e) => {
                      if (e.key === "Enter" || e.key === " ") {
                        e.preventDefault();
                        openDrawerFor(p.category_id, p.id);
                      }
                    }}
                  >
                    <div className="popo-ticket-head">
                      <div className="popo-ticket-meta">
                        <span>
                          {aura.maker} · {productTier(p.name)}
                        </span>
                        <span className="popo-ticket-meta-right">
                          {prodIsNew && (
                            <span className="popo-new-tag">NEW</span>
                          )}
                          <span className="popo-ticket-mode">{modeLabel}</span>
                        </span>
                      </div>
                      <div className="popo-ticket-title-row">
                        <span className="popo-ticket-monogram">
                          <BoutiqueEmblem
                            name={p.name}
                            cover={p.cover}
                            size={26}
                          />
                        </span>
                        <div className="popo-ticket-title-copy">
                          <h3>{p.name}</h3>
                          <small>
                            {p.paid_order_count
                              ? `${p.paid_order_count} 笔已交付`
                              : p.delivery_mode === "manual"
                                ? "人工对接 · 售后有保障"
                                : p.direct_redeem
                                  ? "支持站内一键直充"
                                  : "24h 自动秒发"}
                          </small>
                        </div>
                        <Link
                          to={`/p/${p.id}`}
                          className="popo-ticket-permalink"
                          onClick={(e) => e.stopPropagation()}
                          title="打开商品独立详情页"
                          aria-label={`打开 ${p.name} 详情页`}
                        >
                          <ArrowUpRight size={14} aria-hidden="true" />
                        </Link>
                      </div>
                    </div>
                    <div className="popo-ticket-body">
                      <p className="popo-ticket-desc">
                        {p.subtitle || p.description || "在线结算，安全直达。"}
                      </p>
                      {p.tags.length > 0 && (
                        <div className="popo-spec-tags">
                          {p.tags.slice(0, 3).map((t) => (
                            <span className="popo-spec-tag" key={t}>
                              {t}
                            </span>
                          ))}
                        </div>
                      )}
                      <div className="popo-ticket-foot">
                        <div className="popo-t-price">
                          <strong>
                            {isPend ? "待定价" : `¥${money(p.price_cents)}`}
                          </strong>
                          <small className={isOut || isPend ? "is-out" : ""}>
                            {stockText}
                          </small>
                        </div>
                        <span className="popo-ticket-btn">
                          {isOut || isPend ? "查看" : "选购"}
                          <ArrowRight size={13} aria-hidden="true" />
                        </span>
                      </div>
                    </div>
                  </article>
                );
              })
            ) : (
              <div className="popo-empty-filter">
                当前筛选下暂无现货商品，关闭「仅看有货」可查看全部商品。
              </div>
            )}
          </section>

          {/* Homepage SEO Topic Guides Strip (live mode) */}
          {topicGuides.length > 0 && (
            <section className="b-home-guides" aria-label="热门套餐选购指南">
              <div className="b-home-guides-head">
                <h2>选购与对比指南</h2>
                <Link to="/guide">
                  查看全部指南
                  <ArrowRight size={14} aria-hidden="true" />
                </Link>
              </div>
              <div className="guide-topic-grid">
                {topicGuides.map((g) => (
                  <Link
                    className="guide-topic-card"
                    key={g.slug}
                    to={`/guides/${g.slug}`}
                  >
                    <strong>{g.short_title}</strong>
                    <p>{g.description}</p>
                    <span>
                      查看实时对比（{g.count} 个套餐）
                      <ArrowRight size={14} aria-hidden="true" />
                    </span>
                  </Link>
                ))}
              </div>
            </section>
          )}
          {/* Homepage New-Arrival & Restock Notify Strip */}
          <section
            className="popo-notify-strip"
            aria-labelledby="notify-strip-title"
          >
            <div className="popo-notify-copy">
              <span className="popo-notify-eyebrow">
                <BellRing size={12} aria-hidden="true" />
                NEW ARRIVALS & RESTOCK
              </span>
              <h2 id="notify-strip-title">不错过新品上架与限量补货</h2>
              <p>
                新的 AI 会员直充上架或热门套餐现货补齐时发邮件通知你，随时一键退订，不发垃圾信息。
              </p>
            </div>
            <div className="popo-notify-actions">
              {subDoneMsg ? (
                <div className="popo-notify-done" role="status">
                  <CheckCircle2 size={18} aria-hidden="true" />
                  <span>{subDoneMsg}</span>
                </div>
              ) : (
                <form
                  className="popo-notify-form"
                  onSubmit={submitGlobalSubscription}
                  noValidate
                >
                  <label className="sr-only" htmlFor="notify-strip-email">
                    接收新品与补货通知的邮箱
                  </label>
                  <div className="popo-notify-input-wrap">
                    <Mail size={15} aria-hidden="true" />
                    <input
                      id="notify-strip-email"
                      type="email"
                      autoComplete="email"
                      maxLength={128}
                      placeholder="输入邮箱，新品上架第一时间通知"
                      value={subEmail}
                      disabled={subBusy}
                      onChange={(e) => {
                        setSubEmail(e.target.value);
                        setSubError("");
                      }}
                    />
                  </div>
                  <button
                    type="submit"
                    className="popo-btn-primary popo-notify-submit"
                    disabled={subBusy}
                  >
                    {subBusy ? (
                      <>
                        <LoaderCircle size={14} className="spin" />
                        <span>订阅中…</span>
                      </>
                    ) : (
                      <>
                        <BellRing size={14} aria-hidden="true" />
                        <span>订阅通知</span>
                      </>
                    )}
                  </button>
                </form>
              )}
              {subError && (
                <p className="popo-notify-err" role="alert">
                  {subError}
                </p>
              )}
              {tgChannelUrl && (
                <div className="popo-notify-tg-row">
                  <span>偏好即时推送？</span>
                  <a
                    className="popo-tg-pill"
                    href={tgChannelUrl}
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    <Send size={13} aria-hidden="true" />
                    <span>加入 Telegram 通知频道</span>
                    <ArrowUpRight size={13} aria-hidden="true" />
                  </a>
                </div>
              )}
            </div>
          </section>
        </>
      )}

      {/* ============ SIGNATURE 2-COLUMN LIVE-PASS CHECKOUT MODAL ============ */}
      {drawerOpen &&
        product &&
        (() => {
          const aura = brandAura(product.name, 0, product.cover);
          const brand = productBrand(product.name);
          const modalNode = (
            <div
              className="popo-modal-backdrop"
              role="presentation"
              onClick={(e) => {
                if (e.target === e.currentTarget) closeDrawer();
              }}
            >
              <div
                className={`popo-split-modal${hasManyTiers ? " is-multi-tier" : ""}`}
                role="dialog"
                aria-modal="true"
                aria-label={`${product.name} 快捷选购与结算`}
              >
                {/* Left Live Physical Pass Preview Rail (+ Variant Selector when >= 5 tiers) */}
                <aside
                  className={`popo-modal-rail${hasManyTiers ? " is-multi-tier" : ""}`}
                >
                  <div className="popo-rail-top">
                    {!hasManyTiers && (
                      <div className="popo-rail-eyebrow">
                        LIVE EDITION PREVIEW
                      </div>
                    )}
                    <div
                      className={`popo-rail-pass${hasManyTiers ? " is-compact" : ""}`}
                      style={{ background: aura.passBg }}
                    >
                      {brand && !product.cover && (
                        <img
                          className="wp-watermark"
                          src={brand.image}
                          alt=""
                          aria-hidden="true"
                        />
                      )}
                      <div className="rail-pass-top">
                        <span>{aura.maker}</span>
                        <span>
                          {product.direct_redeem
                            ? "站内直充"
                            : product.delivery_mode === "manual"
                              ? "手工发货"
                              : "自动发卡"}
                        </span>
                      </div>
                      <div className="rail-pass-mid">
                        <span className="rail-pass-logo">
                          <BoutiqueEmblem
                            name={product.name}
                            cover={product.cover}
                            size={20}
                          />
                        </span>
                        <div style={{ minWidth: 0 }}>
                          <strong>{product.name}</strong>
                          <small>{productTier(product.name)}</small>
                        </div>
                      </div>
                      <div className="rail-pass-bot">
                        <span>QTY ×{actualQuantity}</span>
                        <strong>
                          {pendingPrice
                            ? "待定价"
                            : `¥${money(estimate.totalCents)}`}
                        </strong>
                      </div>
                    </div>
                  </div>

                  {hasManyTiers && (
                    <div
                      className="popo-rail-tiers"
                      aria-label="选择商品档位"
                    >
                      <div className="popo-rail-tiers-head">
                        <span>选择档位</span>
                        <small>
                          {tierGroupFilter !== "all" &&
                          tierGrouping.groups.length > 0
                            ? `${displayedTierProducts.length} / ${activeCategoryProducts.length} 个规格`
                            : `${activeCategoryProducts.length} 个规格`}
                        </small>
                      </div>
                      {tierGrouping.groups.length > 0 && (
                        <div
                          className="popo-tier-filters"
                          role="tablist"
                          aria-label="按地区或类型筛选规格"
                        >
                          {tierGrouping.groups.map((g) => (
                            <button
                              key={g.key}
                              type="button"
                              role="tab"
                              aria-selected={tierGroupFilter === g.key}
                              className={`popo-tier-pill${tierGroupFilter === g.key ? " is-active" : ""}`}
                              onClick={() => setTierGroupFilter(g.key)}
                            >
                              <span>{g.label}</span>
                              <em>{g.count}</em>
                            </button>
                          ))}
                        </div>
                      )}
                      <div className="popo-rail-tier-list" role="radiogroup">
                        {displayedTierProducts.map((p) => {
                          const isSel = p.id === product.id;
                          const isPend = pricePending(p);
                          const isOut =
                            !isPend &&
                            p.delivery_mode !== "manual" &&
                            p.stock <= 0;
                          const { title: cleanTitle, tag: planTag } =
                            splitPlanTitleAndTag(p.name, p.region);
                          return (
                            <button
                              type="button"
                              role="radio"
                              aria-checked={isSel}
                              key={p.id}
                              disabled={isOut || busy}
                              className={`popo-rail-tier-item${isSel ? " is-selected" : ""}${isOut ? " is-unavailable" : ""}${isPend ? " is-pending" : ""}`}
                              onClick={() => {
                                chooseProduct(p);
                                if (checkoutStep !== "form") {
                                  setCheckoutStep("form");
                                  setOrder(null);
                                  setError("");
                                }
                              }}
                              title={p.name}
                            >
                              <div className="popo-rail-tier-row">
                                <span className="popo-rail-tier-name">
                                  <span>{cleanTitle}</span>
                                  {planTag && (
                                    <span className="popo-tier-tag">
                                      {planTag}
                                    </span>
                                  )}
                                </span>
                                <span
                                  className="b-tier-check"
                                  aria-hidden="true"
                                >
                                  {isSel && (
                                    <Check size={11} strokeWidth={3} />
                                  )}
                                </span>
                              </div>
                              <div className="popo-rail-tier-foot">
                                <span className="popo-rail-tier-stock">
                                  {isPend
                                    ? "即将上架"
                                    : isOut
                                      ? "暂时售罄"
                                      : p.delivery_mode === "manual"
                                        ? "手工发货"
                                        : `库存 ${p.stock}`}
                                </span>
                                <strong
                                  className={`popo-rail-tier-price${isPend || isOut ? " is-muted" : ""}`}
                                >
                                  {isPend
                                    ? "待定价"
                                    : isOut
                                      ? "补货中"
                                      : `¥${money(p.price_cents)}`}
                                </strong>
                              </div>
                            </button>
                          );
                        })}
                      </div>
                    </div>
                  )}

                  <div className="popo-rail-bottom">
                    {!hasManyTiers && (
                      <ul className="popo-rail-checks">
                        <li>
                          <i>✓</i>
                          {product.delivery_mode === "manual"
                            ? "付款后店主按序人工交付"
                            : "付款成功自动秒发卡密"}
                        </li>
                        <li>
                          <i>✓</i>
                          {product.direct_redeem
                            ? /gemini/i.test(product.name)
                              ? "付款后附配套插件，一键取 Cookie 直充"
                              : "弹窗内 4 步直充，免复制卡密"
                            : "免登录凭邮箱随时查单"}
                        </li>
                        <li>
                          <i>✓</i>
                          {product.direct_redeem
                            ? "凭据零落库，安全可控"
                            : "附清晰兑换指引与订单售后"}
                        </li>
                      </ul>
                    )}
                    <Link
                      to={`/p/${product.id}`}
                      className="popo-rail-permalink"
                      onClick={() => setDrawerOpen(false)}
                    >
                      查看完整商品详情页
                      <ArrowUpRight size={13} aria-hidden="true" />
                    </Link>
                  </div>
                </aside>

                {/* Right Checkout Panel */}
                <div className="popo-modal-right">
                  <header className="popo-m-head">
                    <div className="popo-m-head-title">
                      <span className="popo-m-mobile-ico">
                        <BoutiqueEmblem
                          name={product.name}
                          cover={product.cover}
                          size={20}
                        />
                      </span>
                      <div style={{ minWidth: 0 }}>
                        <h3>
                          {product.name}
                          {demo && <span className="b-cover-chip">演示预览</span>}
                        </h3>
                        <p>
                          {product.delivery_mode !== "manual" && !pendingPrice
                            ? product.stock
                              ? `现货 ${product.stock} 份`
                              : "暂时售罄"
                            : product.delivery_mode === "manual"
                              ? "手工排期发货"
                              : "套餐即将上架"}
                          {product.paid_order_count != null &&
                            product.paid_order_count > 0 &&
                            ` · ${product.paid_order_count} 笔已交付`}
                        </p>
                      </div>
                    </div>
                    <button
                      type="button"
                      className="popo-m-close"
                      onClick={closeDrawer}
                      disabled={busy}
                      aria-label="关闭弹窗"
                    >
                      <X size={17} />
                    </button>
                  </header>

                  <div className="popo-m-body">
                    {renderCheckoutContent(true)}
                  </div>

                  {checkoutStep === "form" && (
                    <footer className="popo-m-foot">
                      <div className="popo-foot-total">
                        <small>
                          {!pendingPrice && estimate.feeCents > 0
                            ? `商品 ¥${money(estimate.amountCents)} + 通道费 ¥${money(estimate.feeCents)}`
                            : totalLabel}
                        </small>
                        <strong aria-live="polite">
                          {pendingPrice
                            ? "待定价"
                            : `¥${money(estimate.totalCents)}`}
                        </strong>
                      </div>
                      <button
                        className="popo-btn-primary"
                        type="submit"
                        form="store-order-form"
                        disabled={
                          busy ||
                          paused ||
                          pendingPrice ||
                          paymentUnavailable ||
                          soldOut
                        }
                      >
                        {busy && (
                          <LoaderCircle
                            size={15}
                            className="spin"
                            aria-hidden="true"
                          />
                        )}
                        <span>
                          {busy
                            ? "正在创建订单…"
                            : paused
                              ? "店铺暂停营业"
                              : pendingPrice
                                ? "套餐待上架"
                                : soldOut
                                  ? "暂时售罄"
                                  : "立即下单"}
                        </span>
                        {!busy && <ArrowRight size={16} aria-hidden="true" />}
                      </button>
                    </footer>
                  )}
                </div>
              </div>
            </div>
          );
          return typeof document !== "undefined"
            ? createPortal(modalNode, document.body)
            : modalNode;
        })()}

      {/* ============ COMMAND-K SEARCH MODAL ============ */}
      {searchOpen && (
        <Modal title="搜索商品" onClose={onCloseSearch} wide>
          <div className="b-search-head">
            <Search size={17} aria-hidden="true" />
            <input
              ref={searchInputRef}
              type="text"
              placeholder="搜索品牌或套餐，如 ChatGPT、Claude、Pro…"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
            />
          </div>
          <div className="b-search-list">
            {searchMatches.length ? (
              searchMatches.map((item, idx) => {
                const aura = brandAura(item.name, idx, item.cover);
                return (
                  <button
                    type="button"
                    key={item.id}
                    className="b-search-item"
                    onClick={() => {
                      onCloseSearch();
                      if (detail) navigate(`/p/${item.id}`);
                      else openDrawerFor(item.category_id, item.id);
                    }}
                  >
                    <span className="b-search-item-left">
                      <span
                        className="b-search-ico"
                        style={{ background: aura.coverBg }}
                      >
                        <BoutiqueEmblem
                          name={item.name}
                          cover={item.cover}
                          size={20}
                        />
                      </span>
                      <span style={{ minWidth: 0 }}>
                        <strong>{item.name}</strong>
                        <small>
                          {categories.find((c) => c.id === item.category_id)
                            ?.name || aura.maker}
                        </small>
                      </span>
                    </span>
                    <span className="b-search-price">
                      {pricePending(item)
                        ? "待定价"
                        : `¥${money(item.price_cents)}`}
                    </span>
                  </button>
                );
              })
            ) : (
              <p className="muted" style={{ textAlign: "center", padding: 24 }}>
                没有找到匹配「{searchQuery}」的商品
              </p>
            )}
          </div>
        </Modal>
      )}
    </div>
  );
}
