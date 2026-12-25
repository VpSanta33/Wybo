import {
  useEffect,
  useMemo,
  useRef,
  useState,
  type FormEvent,
  type KeyboardEvent,
} from "react";
import { Link, useNavigate } from "react-router-dom";
import {
  ArrowLeft,
  ArrowRight,
  ArrowUpRight,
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
  track,
  type Catalog,
  type PaymentGateway,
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

const MONO_BRAND_IDS = new Set([
  "chatgpt",
  "grok",
  "cursor",
  "kimi",
  "openrouter",
  "windsurf",
  "copilot",
  "elevenlabs",
  "suno",
  "runway",
  "trae",
  "mimo",
  "manus",
]);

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
  return (
    list.find(
      (p) => !pricePending(p) && (p.delivery_mode === "manual" || p.stock > 0),
    ) ??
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
    return (
      <img
        className="cover-thumb"
        src={cover}
        alt=""
        aria-hidden="true"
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
  onTerms,
  onCopy,
}: {
  catalog: Catalog | null;
  detail: boolean;
  searchOpen: boolean;
  onCloseSearch: () => void;
  onTerms: () => void;
  onCopy: (value: string) => void;
}) {
  const { site } = useSite();
  const navigate = useNavigate();
  const [filterCatId, setFilterCatId] = useState<number | "all">("all");
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [activeCategoryId, setActiveCategoryId] = useState<number | null>(null);
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const [checkoutStep, setCheckoutStep] = useState<
    "form" | "review" | "result"
  >("form");
  const [quantity, setQuantity] = useState(1);
  const [email, setEmail] = useState("");
  const [emailError, setEmailError] = useState("");
  const [coupon, setCoupon] = useState("");
  const [agreed, setAgreed] = useState(false);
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
  const resultRef = useRef<HTMLHeadingElement>(null);
  const searchInputRef = useRef<HTMLInputElement>(null);

  const demo = catalog?.demo ?? true;
  const topicGuides = usePublicGuides(!demo);
  const catalogError =
    catalog && !catalog.demo && !catalog.site ? catalog.notice : "";

  useEffect(() => {
    if (demo) {
      setGateways([]);
      setGateway("");
      setGatewayError("");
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
  }, [demo, gatewayRevision]);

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

  function openDrawerFor(categoryId: number, productId?: number) {
    const list = productsByCategory.get(categoryId) ?? [];
    const target =
      (productId ? list.find((p) => p.id === productId) : undefined) ??
      pickBestProduct(list);
    setActiveCategoryId(categoryId);
    setSelectedId(target?.id ?? null);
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
      document.getElementById("delivery-email")?.focus();
      return;
    }
    if (!agreed) {
      setError("请先阅读并同意购买条款。");
      return;
    }
    setError("");
    if (!demo) track("select", product.id);
    setVerification({ ready: false, token: "" });
    setCheckoutStep("review");
  }

  async function placeOrder() {
    if (
      !product ||
      paused ||
      pendingPrice ||
      soldOut ||
      paymentUnavailable ||
      busy
    )
      return;
    if (!demo && !verification.ready) return;
    setBusy(true);
    setError("");
    try {
      const created = await createOrder(
        product,
        actualQuantity,
        email.trim(),
        coupon.trim(),
        demo,
        verification.token,
      );
      setOrder(created);
      setCheckoutStep("result");
    } catch (e) {
      setError(e instanceof Error ? e.message : "订单创建失败，请稍后重试。");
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
            onClick={placeOrder}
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

    const submitButtonLabel = paused
      ? "店铺暂停营业"
      : pendingPrice
        ? "套餐待上架"
        : soldOut
          ? "暂时售罄"
          : `确认订单 · ¥${money(estimate.totalCents)}`;

    return (
      <form
        id="store-order-form"
        onSubmit={reviewOrder}
        style={{ display: "flex", flexDirection: "column", gap: 16 }}
      >
        {inDrawer && activeCategoryProducts.length > 1 && (
          <fieldset className="b-tier-fieldset">
            <legend>
              <span>选择档位</span>
              <small>{activeCategoryProducts.length} 个规格</small>
            </legend>
            <div className="b-tier-list">
              {activeCategoryProducts.map((p) => {
                const isSel = p.id === product.id;
                const isPend = pricePending(p);
                const isOut =
                  !isPend && p.delivery_mode !== "manual" && p.stock <= 0;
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
                        {compactPlanName(p.name)}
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
              placeholder="输入接收卡密的邮箱地址"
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
            {emailError || "邮箱用于接收商品和查询订单，请准确填写。"}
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
            在线支付
          </span>
          <span>
            <PackageCheck size={14} aria-hidden="true" />
            {product.delivery_mode === "manual"
              ? "付款后手工发货"
              : "付款后自动发卡"}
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

        <div className="purchase-agreement">
          <label>
            <input
              type="checkbox"
              required
              checked={agreed}
              disabled={busy}
              onChange={(e) => setAgreed(e.target.checked)}
            />
            <span>我已阅读并同意</span>
          </label>
          <button type="button" onClick={onTerms}>
            购买条款
          </button>
        </div>

        {error && <ErrorMessage>{error}</ErrorMessage>}

        {!pendingPrice && (
          <CashierFeeNotice
            estimate={estimate}
            beforeDiscount={beforeDiscount}
          />
        )}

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
    );
  }

  // ============ DIRECT PRODUCT DETAIL ROUTE (/p/:id) ============
  if (detail) {
    const aura = product ? brandAura(product.name, 0) : brandAura("", 0);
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
                    <span
                      className="b-glass-kicker"
                      style={{ color: aura.kickerColor }}
                    >
                      <PackageCheck size={14} aria-hidden="true" />
                      {product.delivery_mode === "manual"
                        ? "手工发货"
                        : "自动发卡"}
                      {" · "}
                      {productTier(product.name)}
                    </span>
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

  // ============ HOMEPAGE BOUTIQUE SHOWCASE (/) ============
  const showByCategory = filterCatId === "all" && categories.length >= 4;
  const visibleProducts =
    filterCatId === "all"
      ? (catalog?.products ?? [])
      : (productsByCategory.get(filterCatId) ?? []);
  const bentoCategories = categories.slice(0, 3);
  const showBento = categories.length >= 2 && !!catalog?.products.length;

  return (
    <div className="container">
      {/* Editorial Intro */}
      <section className="b-intro" aria-labelledby="market-name">
        <div className="b-intro-copy">
          <div className="b-intro-eyebrow">
            <span className="b-live-dot" aria-hidden="true" />
            <span>
              {paused
                ? "店铺暂停营业 · 支持老订单查询"
                : `${site.site_brand || "CURATED DIGITAL"} · 在线自动发卡`}
            </span>
          </div>
          <h1 id="market-name">{site.site_name}</h1>
          {site.site_desc && <p className="b-intro-desc">{site.site_desc}</p>}
        </div>
        <div className="b-intro-right">
          <span className="b-intro-stat">
            <PackageCheck size={15} aria-hidden="true" />
            付款后自动发卡
          </span>
          <span className="b-intro-stat">
            <ShieldCheck size={15} aria-hidden="true" />
            免登录凭邮箱查单
          </span>
        </div>
      </section>

      {catalog?.notice && (
        <div className="b-notice-bar" role="status">
          <Waves size={16} aria-hidden="true" />
          <span>{catalog.notice}</span>
        </div>
      )}

      <SupportContacts placement="storefront" />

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
          {/* App Store "Today" Featured Bento */}
          {showBento && (
            <section
              className={`b-bento ${bentoCategories.length === 2 ? "is-two" : ""}`}
              aria-label="精选主推"
            >
              {(() => {
                const mainCat = bentoCategories[0];
                const mainList = productsByCategory.get(mainCat.id) ?? [];
                const stats = getCategoryStats(mainList);
                const mainProd = stats.best;
                const aura = brandAura(mainCat.name, 0);
                return (
                  <button
                    type="button"
                    className="b-bento-main"
                    style={{ background: aura.coverBg }}
                    onClick={() => openDrawerFor(mainCat.id, mainProd?.id)}
                  >
                    <div className="b-hero-art" aria-hidden="true">
                      <span
                        className="b-ring"
                        style={{ width: 168, height: 168 }}
                      />
                      <span
                        className="b-ring"
                        style={{ width: 232, height: 232, opacity: 0.6 }}
                      />
                      <div className="b-hero-medallion">
                        <BoutiqueEmblem
                          name={mainProd?.name || mainCat.name}
                          cover={mainProd?.cover}
                          size={56}
                        />
                      </div>
                    </div>
                    <div className="b-hero-top">
                      <span
                        className="b-glass-kicker"
                        style={{ color: aura.kickerColor }}
                      >
                        <Sparkles size={13} aria-hidden="true" />
                        {stats.totalPaid > 0
                          ? `今日主推 · ${stats.totalPaid.toLocaleString()} 笔已交付`
                          : `今日主推 · ${stats.hasManual && stats.totalStock === 0 ? "手工精充" : "自动发卡"}`}
                      </span>
                      <h2>
                        {mainList.length > 1
                          ? `${mainCat.name} 精选系列`
                          : mainProd?.name || mainCat.name}
                      </h2>
                      <p>
                        {mainProd?.subtitle ||
                          mainProd?.description ||
                          "点击挑选套餐档位，付款后自动发卡并附清晰兑换指引。"}
                      </p>
                    </div>
                    <div className="b-hero-foot">
                      <span className="b-btn-dark">
                        {mainList.length > 1 ? "挑选档位" : "立即选购"}
                        <ArrowRight size={15} aria-hidden="true" />
                      </span>
                      <span className="b-hero-price">
                        {stats.allPending
                          ? "即将上架"
                          : `¥${money(stats.minPrice)}`}
                        {!stats.allPending && (
                          <small>
                            {mainList.length > 1
                              ? `起 · ${mainList.length} 个规格`
                              : stats.allSoldOut
                                ? "暂时售罄"
                                : "现货直发"}
                          </small>
                        )}
                      </span>
                    </div>
                  </button>
                );
              })()}

              <div
                className={`b-bento-side ${bentoCategories.length === 2 ? "is-single" : ""}`}
              >
                {bentoCategories.slice(1).map((cat, idx) => {
                  const list = productsByCategory.get(cat.id) ?? [];
                  const stats = getCategoryStats(list);
                  const best = stats.best;
                  const aura = brandAura(cat.name, idx + 1);
                  return (
                    <button
                      type="button"
                      key={cat.id}
                      className="b-side-card"
                      style={{ background: aura.coverBg }}
                      onClick={() => openDrawerFor(cat.id, best?.id)}
                    >
                      <div className="b-side-copy">
                        <span
                          className="b-side-kicker"
                          style={{ color: aura.kickerColor }}
                        >
                          {aura.maker}
                          {stats.totalPaid > 0
                            ? ` · ${stats.totalPaid} 笔付款`
                            : " · 精选推荐"}
                        </span>
                        <h3>
                          {list.length > 1
                            ? `${cat.name} 系列`
                            : best?.name || cat.name}
                        </h3>
                        <p>
                          {best?.subtitle ||
                            best?.description ||
                            "在线结算，安全直达。"}
                        </p>
                        <span className="b-side-price">
                          {stats.allPending
                            ? "待定价"
                            : `¥${money(stats.minPrice)}${list.length > 1 ? " 起" : ""}`}
                          <ArrowRight size={14} aria-hidden="true" />
                        </span>
                      </div>
                      <div className="b-side-orb" aria-hidden="true">
                        <BoutiqueEmblem
                          name={best?.name || cat.name}
                          cover={best?.cover}
                          size={34}
                        />
                      </div>
                    </button>
                  );
                })}
              </div>
            </section>
          )}

          {/* Filter Bar */}
          <section
            id="store-catalog"
            className="b-section-bar"
            aria-label="商品分类筛选"
          >
            <h2>
              {filterCatId === "all"
                ? "全部精选"
                : categories.find((c) => c.id === filterCatId)?.name ||
                  "全部精选"}
            </h2>
            {categories.length > 1 && (
              <div
                className="b-filter-pills"
                role="tablist"
                aria-label="按品牌筛选商品"
              >
                <button
                  type="button"
                  id="filter-tab-all"
                  role="tab"
                  aria-selected={filterCatId === "all"}
                  tabIndex={filterCatId === "all" ? 0 : -1}
                  className={`b-filter-pill ${filterCatId === "all" ? "is-active" : ""}`}
                  onClick={() => setFilterCatId("all")}
                  onKeyDown={(e) => filterKey(e, 0)}
                >
                  全部商品
                </button>
                {categories.map((cat, idx) => {
                  const brand = productBrand(cat.name);
                  const active = filterCatId === cat.id;
                  return (
                    <button
                      type="button"
                      key={cat.id}
                      id={`filter-tab-${cat.id}`}
                      role="tab"
                      aria-selected={active}
                      tabIndex={active ? 0 : -1}
                      className={`b-filter-pill ${active ? "is-active" : ""}`}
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
                    </button>
                  );
                })}
              </div>
            )}
          </section>

          {/* Boutique Visual Cover Grid */}
          <section className="b-grid" aria-label="商品橱窗">
            {showByCategory
              ? categories.map((cat, index) => {
                  const list = productsByCategory.get(cat.id) ?? [];
                  const stats = getCategoryStats(list);
                  const best = stats.best;
                  const aura = brandAura(cat.name, index);
                  const chipRight = stats.allPending
                    ? "即将上架"
                    : stats.allSoldOut
                      ? "暂时售罄"
                      : stats.hasManual && stats.totalStock === 0
                        ? "手工精充"
                        : `库存 ${stats.totalStock}`;
                  return (
                    <article
                      key={cat.id}
                      className="b-card"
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
                      <div
                        className="b-card-cover"
                        style={{ background: aura.coverBg }}
                      >
                        {best?.cover ? (
                          <img
                            className="b-cover-photo"
                            src={best.cover}
                            alt=""
                            aria-hidden="true"
                          />
                        ) : (
                          <>
                            <span
                              className="b-cover-ring outer"
                              aria-hidden="true"
                            />
                            <span className="b-cover-ring" aria-hidden="true" />
                            <div className="b-cover-medallion">
                              <BoutiqueEmblem
                                name={best?.name || cat.name}
                                size={40}
                              />
                            </div>
                          </>
                        )}
                        <div className="b-cover-top">
                          <span
                            className={`b-cover-chip ${stats.allSoldOut ? "is-soldout" : ""}`}
                          >
                            {stats.allSoldOut
                              ? "补货中"
                              : best?.badge ||
                                (stats.hasManual && stats.totalStock === 0
                                  ? "手工发货"
                                  : "自动发卡")}
                          </span>
                          <span className="b-cover-chip is-mono">
                            {chipRight}
                          </span>
                        </div>
                      </div>
                      <div className="b-card-body">
                        <div className="b-card-maker-row">
                          <span className="b-card-maker">{aura.maker}</span>
                          {best && (
                            <Link
                              to={`/p/${best.id}`}
                              className="b-card-permalink"
                              onClick={(e) => e.stopPropagation()}
                              title="打开商品独立详情页"
                            >
                              详情
                              <ArrowUpRight size={13} aria-hidden="true" />
                            </Link>
                          )}
                        </div>
                        <h3 className="b-card-title">
                          {list.length > 1
                            ? cat.name
                            : best?.name || cat.name}
                        </h3>
                        <p className="b-card-desc">
                          {best?.subtitle ||
                            best?.description ||
                            "支持在线结算与免登录订单查询。"}
                        </p>
                        <div className="b-card-foot">
                          <div className="b-card-price">
                            <strong>
                              {stats.allPending ? (
                                "待定价"
                              ) : (
                                <>
                                  <small>¥</small>
                                  {money(stats.minPrice)}
                                </>
                              )}
                            </strong>
                            <span>
                              {list.length > 1
                                ? `${list.length} 个档位可选`
                                : stats.totalPaid > 0
                                  ? `${stats.totalPaid} 笔已付款`
                                  : "即时直发"}
                            </span>
                          </div>
                          <span className="b-card-cta">
                            {stats.allSoldOut ? "查看详情" : "选购"}
                            <ArrowRight size={14} aria-hidden="true" />
                          </span>
                        </div>
                      </div>
                    </article>
                  );
                })
              : visibleProducts.map((p, index) => {
                  const isPend = pricePending(p);
                  const isOut =
                    !isPend && p.delivery_mode !== "manual" && p.stock <= 0;
                  const aura = brandAura(p.name, index);
                  const chipRight = isPend
                    ? "即将上架"
                    : isOut
                      ? "暂时售罄"
                      : p.delivery_mode === "manual"
                        ? "手工发货"
                        : `库存 ${p.stock}`;
                  return (
                    <article
                      key={p.id}
                      className="b-card"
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
                      <div
                        className="b-card-cover"
                        style={{ background: aura.coverBg }}
                      >
                        {p.cover ? (
                          <img
                            className="b-cover-photo"
                            src={p.cover}
                            alt=""
                            aria-hidden="true"
                          />
                        ) : (
                          <>
                            <span
                              className="b-cover-ring outer"
                              aria-hidden="true"
                            />
                            <span className="b-cover-ring" aria-hidden="true" />
                            <div className="b-cover-medallion">
                              <BoutiqueEmblem name={p.name} size={40} />
                            </div>
                          </>
                        )}
                        <div className="b-cover-top">
                          <span
                            className={`b-cover-chip ${isOut ? "is-soldout" : ""}`}
                          >
                            {isOut
                              ? "补货中"
                              : p.badge ||
                                (p.delivery_mode === "manual"
                                  ? "手工发货"
                                  : "自动发卡")}
                          </span>
                          <span className="b-cover-chip is-mono">
                            {chipRight}
                          </span>
                        </div>
                      </div>
                      <div className="b-card-body">
                        <div className="b-card-maker-row">
                          <span className="b-card-maker">
                            {aura.maker} · {productTier(p.name)}
                          </span>
                          <Link
                            to={`/p/${p.id}`}
                            className="b-card-permalink"
                            onClick={(e) => e.stopPropagation()}
                            title="打开商品独立详情页"
                          >
                            详情
                            <ArrowUpRight size={13} aria-hidden="true" />
                          </Link>
                        </div>
                        <h3 className="b-card-title">{p.name}</h3>
                        <p className="b-card-desc">
                          {p.subtitle ||
                            p.description ||
                            "在线结算，安全直达。"}
                        </p>
                        <div className="b-card-foot">
                          <div className="b-card-price">
                            <strong>
                              {isPend ? (
                                "待定价"
                              ) : (
                                <>
                                  <small>¥</small>
                                  {money(p.price_cents)}
                                </>
                              )}
                            </strong>
                            <span>
                              {p.paid_order_count
                                ? `${p.paid_order_count} 笔已付款`
                                : p.delivery_mode === "manual"
                                  ? "人工排期处理"
                                  : "即时发卡"}
                            </span>
                          </div>
                          <span className="b-card-cta">
                            {isOut || isPend ? "查看" : "选购"}
                            <ArrowRight size={14} aria-hidden="true" />
                          </span>
                        </div>
                      </div>
                    </article>
                  );
                })}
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
        </>
      )}

      {/* ============ SILKY SLIDE-OVER CHECKOUT DRAWER ============ */}
      {drawerOpen && product && (
        <>
          <div
            className="b-drawer-backdrop"
            onClick={closeDrawer}
            aria-hidden="true"
          />
          <aside
            className="b-drawer"
            role="dialog"
            aria-modal="true"
            aria-label={`${product.name} 快捷选购与结算`}
          >
            <div className="b-drawer-handle" aria-hidden="true" />
            <div className="b-drawer-scroll">
              <div
                className="b-drawer-hero"
                style={{ background: brandAura(product.name, 0).coverBg }}
              >
                <button
                  type="button"
                  className="b-drawer-close"
                  onClick={closeDrawer}
                  disabled={busy}
                  aria-label="关闭抽屉"
                >
                  <X size={16} />
                </button>
                <div className="b-drawer-head-row">
                  <div className="b-drawer-icon">
                    <BoutiqueEmblem
                      name={product.name}
                      cover={product.cover}
                      size={32}
                    />
                  </div>
                  <div style={{ minWidth: 0 }}>
                    <div className="b-drawer-kicker">
                      <span>{brandAura(product.name, 0).maker}</span>
                      <span>·</span>
                      <span>
                        {product.delivery_mode === "manual"
                          ? "手工发货"
                          : "自动发卡"}
                      </span>
                      {demo && <span className="b-cover-chip">演示预览</span>}
                    </div>
                    <h2>{product.name}</h2>
                    <div className="b-drawer-facts">
                      {product.paid_order_count != null &&
                        product.paid_order_count > 0 && (
                          <span>{product.paid_order_count} 笔付款</span>
                        )}
                      {product.delivery_mode !== "manual" && !pendingPrice && (
                        <span>
                          {product.stock
                            ? `库存 ${product.stock} 份`
                            : "暂时售罄"}
                        </span>
                      )}
                      <Link
                        to={`/p/${product.id}`}
                        onClick={() => setDrawerOpen(false)}
                      >
                        详情页
                        <ArrowUpRight size={13} aria-hidden="true" />
                      </Link>
                    </div>
                  </div>
                </div>
              </div>

              <div className="b-drawer-body">{renderCheckoutContent(true)}</div>
            </div>

            {checkoutStep === "form" && (
              <div className="b-drawer-foot">
                <div className="b-drawer-total-row">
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
                  form="store-order-form"
                  disabled={
                    busy ||
                    paused ||
                    pendingPrice ||
                    paymentUnavailable ||
                    soldOut
                  }
                >
                  <span>
                    {paused
                      ? "店铺暂停营业"
                      : pendingPrice
                        ? "套餐待上架"
                        : soldOut
                          ? "暂时售罄"
                          : "确认订单"}
                  </span>
                  <ArrowRight size={17} aria-hidden="true" />
                </button>
                <p className="purchase-secure">
                  <LockKeyhole size={12} aria-hidden="true" />
                  {demo
                    ? "当前为演示预览，可完整体验下单流程"
                    : "安全下单 · 订单随时可查"}
                </p>
              </div>
            )}
          </aside>
        </>
      )}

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
                const aura = brandAura(item.name, idx);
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
