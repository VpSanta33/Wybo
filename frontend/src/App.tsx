import { lazy, Suspense, useEffect, useRef, useState, type FormEvent } from "react";
import { createPortal } from "react-dom";
import {
  Link,
  NavLink,
  Route,
  Routes,
  useLocation,
  useNavigate,
} from "react-router-dom";
import {
  ArrowDown,
  ArrowLeft,
  ArrowRight,
  CheckCircle2,
  ChevronRight,
  Clock3,
  Gift,
  Headphones,
  LoaderCircle,
  Mail,
  PackageCheck,
  Plus,
  Search,
  ShieldCheck,
  ShoppingBag,
  Sparkles,
  X,
} from "lucide-react";
import {
  api,
  demoMode,
  loadCatalog,
  queryOrder,
  checkOrderPayment,
  readCachedCatalog,
  recentOrders,
  type Catalog,
  type ShopOrder,
} from "./api";
import { faqs } from "./data";
import { ErrorMessage, Modal } from "./components";
import Storefront from "./Storefront";
import GuideArticle, { usePublicGuides } from "./GuideArticle";
const OrderResult = lazy(() => import("./OrderResult"));
const StandaloneRedeem = lazy(() => import("./StandaloneRedeem"));
import { isProductPath } from "./metadata";
import { SiteBrand, SiteLogo, useSite } from "./Site";
import { ContactButton, SupportContacts } from "./SupportContacts";
import {
  paymentSession,
  closeCashierWindow,
  hasCashierWindow,
} from "./paymentSession";

function App() {
  const { site } = useSite();
  const [listing, setListing] = useState<{
    path: string;
    catalog: Catalog;
  } | null>(() => {
    if (typeof window !== "undefined" && window.location.pathname === "/") {
      const cached = readCachedCatalog();
      if (cached) return { path: "/", catalog: cached };
    }
    return null;
  });
  const [info, setInfo] = useState<"help" | "terms" | "privacy" | null>(null);
  const [searchOpen, setSearchOpen] = useState(false);
  const [quickOrderOpen, setQuickOrderOpen] = useState(false);
  const [toast, setToast] = useState("");
  const location = useLocation();
  const navigate = useNavigate();
  const detail = isProductPath(location.pathname);
  const isShop = location.pathname === "/" || detail;
  const shopPath = isShop ? location.pathname : null;
  const catalog = listing && listing.path === shopPath ? listing.catalog : null;
  const mainRef = useRef<HTMLElement>(null);
  const firstRoute = useRef(true);
  const visitPath = useRef("");

  useEffect(() => {
    const agent = new URLSearchParams(location.search).get("agent");
    if (agent) sessionStorage.setItem("wybo-agent", agent);
  }, [location.search]);

  useEffect(() => {
    if (demoMode || visitPath.current === location.pathname) return;
    visitPath.current = location.pathname;
    void api("/visits", {
      method: "POST",
      body: JSON.stringify({
        path: location.pathname,
        source: document.referrer,
      }),
    }).catch(() => {});
  }, [location.pathname]);

  useEffect(() => {
    if (shopPath === null) return;
    const controller = new AbortController();
    loadCatalog(
      controller.signal,
      shopPath === "/" ? undefined : shopPath.slice(3),
    )
      .then((result) => {
        if (!controller.signal.aborted)
          setListing({ path: shopPath, catalog: result });
      })
      .catch(() => {});
    return () => controller.abort();
  }, [shopPath]);

  useEffect(() => {
    if (firstRoute.current) {
      firstRoute.current = false;
      return;
    }
    window.scrollTo({ top: 0 });
    mainRef.current?.focus({ preventScroll: true });
  }, [location.pathname]);

  useEffect(() => {
    if (!toast) return;
    const timer = window.setTimeout(() => setToast(""), 3200);
    return () => clearTimeout(timer);
  }, [toast]);

  function openQuickSearch() {
    if (location.pathname !== "/") {
      navigate("/");
    }
    setSearchOpen(true);
  }

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        openQuickSearch();
      } else if (
        event.key === "/" &&
        !event.metaKey &&
        !event.ctrlKey &&
        !event.altKey &&
        !(
          document.activeElement instanceof HTMLInputElement ||
          document.activeElement instanceof HTMLTextAreaElement ||
          document.activeElement instanceof HTMLSelectElement
        )
      ) {
        event.preventDefault();
        openQuickSearch();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [location.pathname]);

  async function copy(value: string) {
    try {
      await navigator.clipboard.writeText(value);
      setToast("已复制到剪贴板");
    } catch {
      setToast("暂时无法自动复制，请选中文字手动复制。");
    }
  }

  const shop = (
    <Storefront
      key={location.pathname}
      detail={detail}
      catalog={catalog}
      searchOpen={searchOpen && location.pathname === "/"}
      onCloseSearch={() => setSearchOpen(false)}
      onQuickOrder={() => setQuickOrderOpen(true)}
      onTerms={() => setInfo("terms")}
      onCopy={copy}
    />
  );

  return (
    <div className="app-shell">
      <a className="skip-link" href="#main-content">
        跳到主要内容
      </a>
      <header className="b-header">
        <div className="container">
          <div className="b-header-bar">
            <SiteBrand />
            <nav className="b-nav" aria-label="主导航">
              <NavLink to="/" end>
                精选商店
              </NavLink>
              <NavLink to="/orders">我的订单</NavLink>
              <NavLink to="/redeem">卡密兑换</NavLink>
              <NavLink to="/guide">购买指南</NavLink>
            </nav>
            <div className="b-header-right">
              <button
                type="button"
                className="b-pill-icon"
                onClick={openQuickSearch}
                aria-label="搜索商品 (/ 或 Command+K)"
              >
                <Search size={14} aria-hidden="true" />
                <span>搜索</span>
                <span className="b-kbd" aria-hidden="true">
                  /
                </span>
              </button>
              <ContactButton onClick={() => setInfo("help")} />
              <button
                type="button"
                className="popo-nav-order-btn"
                onClick={() => setQuickOrderOpen(true)}
              >
                查单直充
              </button>
            </div>
          </div>
          <nav className="b-mobile-nav" aria-label="移动端主导航">
            <NavLink to="/" end>
              精选商店
            </NavLink>
            <NavLink to="/orders">我的订单</NavLink>
            <NavLink to="/redeem">卡密兑换</NavLink>
            <NavLink to="/guide">购买指南</NavLink>
          </nav>
        </div>
      </header>

      <main id="main-content" ref={mainRef} tabIndex={-1}>
        {site.is_station === "true" && site.station_status !== "active" && (
          <p className="container store-paused-banner" role="status">
            店铺暂停营业，已有订单仍可查询及申请售后。
          </p>
        )}
        <Routes>
          <Route path="/" element={shop} />
          <Route path="/p/*" element={shop} />
          <Route path="/orders" element={<Orders onCopy={copy} />} />
          <Route
            path="/redeem"
            element={
              <Suspense
                fallback={
                  <div className="container empty-page" role="status">
                    正在加载自助兑换中心…
                  </div>
                }
              >
                <StandaloneRedeem />
              </Suspense>
            }
          />
          <Route
            path="/guide"
            element={<Guide onHelp={() => setInfo("help")} demo={demoMode} />}
          />
          <Route
            path="/guides/:slug"
            element={<GuideArticle onHelp={() => setInfo("help")} />}
          />
          <Route
            path="*"
            element={
              <div className="empty-page container">
                <SiteLogo url={site.site_logo} />
                <h1>这个页面还没有开放</h1>
                <p>返回首页，继续浏览当前在售的数字商品。</p>
                <Link className="button button-primary" to="/">
                  返回首页
                  <ArrowRight size={17} />
                </Link>
              </div>
            }
          />
        </Routes>
      </main>

      <footer className="store-footer container">
        <span>
          © {new Date().getFullYear()} {site.site_name}
          {site.site_footer && (
            <span className="footer-tagline">{site.site_footer}</span>
          )}
        </span>
        <div>
          {site.tg_channel_url && /^https?:\/\//i.test(site.tg_channel_url) && (
            <a
              href={site.tg_channel_url}
              target="_blank"
              rel="noopener noreferrer"
            >
              TG 上新频道
            </a>
          )}
          {site.station_apply_enabled === "true" &&
            site.is_station !== "true" && <Link to="/apply">申请代理分站</Link>}
          <Link to="/redeem">卡密兑换</Link>
          <Link to="/guide">购买指南</Link>
          <button onClick={() => setInfo("privacy")}>隐私说明</button>
          <button
            className="footer-contact"
            onClick={() => setInfo("help")}
            aria-haspopup="dialog"
          >
            <Headphones size={16} aria-hidden="true" />
            <span>联系客服</span>
          </button>
        </div>
      </footer>

      {quickOrderOpen && (
        <QuickOrderModal
          onCopy={copy}
          onClose={() => setQuickOrderOpen(false)}
        />
      )}

      {info && (
        <Modal
          title={
            info === "help"
              ? "联系客服"
              : info === "terms"
                ? "购买条款"
                : "隐私说明"
          }
          onClose={() => setInfo(null)}
        >
          <div className={info === "help" ? "support-dialog-heading" : undefined}>
            <div className="info-icon">
              <SiteLogo url={site.site_logo} />
            </div>
            <h2>
              {info === "help"
                ? "联系客服"
                : info === "terms"
                  ? "购买前，请先阅读"
                  : "隐私与凭证保护"}
            </h2>
          </div>
          {info === "help" ? (
            <>
              <SupportContacts placement="dialog" />
              <div className="help-links">
                <Link to="/orders" onClick={() => setInfo(null)}>
                  <PackageCheck size={20} />
                  <span>
                    <strong>订单与卡密</strong>
                    <small>查询订单、继续支付与领取卡密</small>
                  </span>
                  <ChevronRight size={17} />
                </Link>
                <Link to="/guide" onClick={() => setInfo(null)}>
                  <ShoppingBag size={20} />
                  <span>
                    <strong>购买指南</strong>
                    <small>从选购到收卡，一步一步来</small>
                  </span>
                  <ChevronRight size={17} />
                </Link>
              </div>
              {demoMode && (
                <p className="soft-note">
                  当前为演示预览，订单不会扣款，也不会发放真实卡密。
                </p>
              )}
            </>
          ) : (
            <div className="legal-copy">
              {info === "terms" ? (
                <>
                  <p>
                    下单前请确认商品说明、适用地区、发货方式与有效期。自动发卡与站内直充商品付款后
                    24 小时即时交付；手工发货商品由店主按序处理。
                  </p>
                  <p>
                    支付完成后，可直接在当前页面完成站内一键直充或领取卡密，亦可随时在「我的订单」凭订单号与接收邮箱查询订单、自助兑换或发起售后工单。
                  </p>
                  <p>
                    质保期内如遇使用异常或订阅问题，请通过订单页「订单售后」或店铺客服联系处理，具体保障与退赔细则以对应商品页面说明为准。
                  </p>
                  {demoMode && (
                    <p>
                      当前为演示预览模式，下单仅用于体验前端流程，不会产生真实扣款或卡密。
                    </p>
                  )}
                  <p>
                    本站为独立第三方数字服务店铺，与展示的产品品牌无官方隶属关系，品牌名称仅用于说明对应商品。
                  </p>
                </>
              ) : (
                <>
                  <p>
                    订单号与下单邮箱是免登录查询与售后凭证，请妥善保管，切勿将卡密或订单凭证分享给他人。
                  </p>
                  <p>
                    站内直充所需的账号凭据仅用于当次实时提交至上游兑换通道，全程不落库、不留存，充值完成后即刻释放。
                  </p>
                  <p>
                    浏览器本地仅记录最近十笔订单的订单号、商品名与时间，不会保存你的接收邮箱或卡密内容。
                  </p>
                  {demoMode && (
                    <p>
                      演示订单与联系方式仅保存在当前标签页内存中，刷新页面后即清除。
                    </p>
                  )}
                  {site.turnstile_enabled === "true" && (
                    <p>
                      下单时使用 Cloudflare Turnstile 验证访问者，验证数据与访问
                      IP 会发送至 Cloudflare，用于防止机器人恶意占库刷单。
                    </p>
                  )}
                </>
              )}
            </div>
          )}
        </Modal>
      )}

      <div
        className={`toast ${toast ? "toast-visible" : ""}`}
        role="status"
        aria-live="polite"
      >
        {toast && (
          <>
            <CheckCircle2 size={17} />
            {toast}
          </>
        )}
      </div>
    </div>
  );
}

function Orders({ onCopy }: { onCopy: (value: string) => void }) {
  const { site } = useSite();
  const location = useLocation();
  const [orderNo, setOrderNo] = useState(
    new URLSearchParams(location.search).get("order_no") || "",
  );
  const [contact, setContact] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [order, setOrder] = useState<ShopOrder | null>(null);
  const [history] = useState(recentOrders);
  const [cancelBusy, setCancelBusy] = useState(false);
  const resultRef = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    const number = new URLSearchParams(location.search).get("order_no") || "";
    const stateContact: unknown = location.state?.paymentContact;
    const proof =
      typeof stateContact === "string"
        ? stateContact
        : paymentSession(number)?.contact;
    if (!number || !proof) return;
    const controller = new AbortController();
    setOrderNo(number);
    setContact(proof);
    setBusy(true);
    queryOrder(number, proof, controller.signal)
      .then((next) => {
        if (!controller.signal.aborted) setOrder(next);
      })
      .catch((e) => {
        if (!controller.signal.aborted) setError(e.message);
      })
      .finally(() => {
        if (!controller.signal.aborted) setBusy(false);
      });
    return () => controller.abort();
  }, [location.search, location.state]);

  useEffect(() => {
    if (
      order &&
      ["paid", "completed", "refunded"].includes(order.status) &&
      closeCashierWindow(order.order_no)
    ) {
      window.focus();
    }
  }, [order?.order_no, order?.status]);

  useEffect(() => {
    if (order?.order_no) resultRef.current?.focus({ preventScroll: true });
  }, [order?.order_no]);

  useEffect(() => {
    if (
      !order ||
      busy ||
      cancelBusy ||
      (!["pending", "paid"].includes(order.status) &&
        !(order.status === "closed" && hasCashierWindow(order.order_no)))
    )
      return;
    const ctrl = new AbortController();
    let fetching = false;
    const refresh = async () => {
      if (
        order.status === "closed" &&
        (!paymentSession(order.order_no) ||
          Date.now() - Date.parse(order.expired_at || order.created_at) >
            30 * 60 * 1000)
      )
        return;
      if (
        (document.visibilityState !== "visible" &&
          !hasCashierWindow(order.order_no)) ||
        fetching
      )
        return;
      fetching = true;
      try {
        if (["pending", "closed"].includes(order.status)) {
          await checkOrderPayment(
            order.order_no,
            order.contact || "",
            ctrl.signal,
          ).catch(() => {});
        }
        const current = await queryOrder(
          order.order_no,
          order.contact || "",
          ctrl.signal,
        );
        if (!ctrl.signal.aborted)
          setOrder((previous) =>
            previous?.order_no === current.order_no ? current : previous,
          );
      } catch {
        /* Keep the last known state and retry; never infer payment success locally. */
      } finally {
        fetching = false;
      }
    };
    const timer = window.setInterval(refresh, 6000);
    window.addEventListener("focus", refresh);
    document.addEventListener("visibilitychange", refresh);
    void refresh();
    return () => {
      ctrl.abort();
      window.clearInterval(timer);
      window.removeEventListener("focus", refresh);
      document.removeEventListener("visibilitychange", refresh);
    };
  }, [order?.order_no, order?.status, order?.contact, busy, cancelBusy]);

  async function lookup(event?: FormEvent, number = orderNo) {
    event?.preventDefault();
    if (!number.trim() || !contact.trim() || busy) return;
    setBusy(true);
    setError("");
    try {
      const next = await queryOrder(number.trim(), contact.trim());
      setOrder(next);
      setOrderNo(next.order_no);
    } catch (e) {
      setError(e instanceof Error ? e.message : "查询失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function cancel() {
    if (!order || !window.confirm("确认取消这笔待支付订单吗？")) return;
    setCancelBusy(true);
    setError("");
    try {
      await api(`/orders/${encodeURIComponent(order.order_no)}/cancel`, {
        method: "POST",
        body: JSON.stringify({ contact: order.contact || contact }),
      });
      closeCashierWindow(order.order_no);
      setOrder({ ...order, status: "closed" });
    } catch (e) {
      setError(e instanceof Error ? e.message : "取消失败，请重试。");
    } finally {
      setCancelBusy(false);
    }
  }

  const [lookupOpen, setLookupOpen] = useState(false);

  return (
    <section className="container inner-page orders-shell">
      <div className="orders-topbar">
        <div className="orders-topbar-left">
          <h1>我的订单</h1>
          {!order && <p>凭订单号与下单联系方式免登录查询与站内直充</p>}
        </div>
        <div className="orders-topbar-actions">
          {order && (
            <button
              type="button"
              className="orders-top-pill"
              onClick={() => setLookupOpen((v) => !v)}
            >
              <Search size={14} aria-hidden="true" />
              {lookupOpen ? "收起查询" : "查询其他订单"}
            </button>
          )}
          <Link to="/" className="orders-top-pill is-ghost">
            <ArrowLeft size={14} aria-hidden="true" />
            返回精选
          </Link>
        </div>
      </div>

      {(!order || lookupOpen) && (
        <div className="orders-lookup-bar">
          <form
            className="orders-inline-form"
            onSubmit={async (e) => {
              await lookup(e);
              setLookupOpen(false);
            }}
          >
            <div className="orders-inline-field">
              <label htmlFor="query-order" className="sr-only">
                订单号
              </label>
              <input
                id="query-order"
                value={orderNo}
                onChange={(e) => {
                  setOrderNo(e.target.value);
                  setError("");
                }}
                required
                maxLength={64}
                placeholder="输入订单号"
                autoComplete="off"
              />
            </div>
            <div className="orders-inline-field">
              <label htmlFor="query-contact" className="sr-only">
                下单时的联系方式
              </label>
              <input
                id="query-contact"
                value={contact}
                onChange={(e) => {
                  setContact(e.target.value);
                  setError("");
                }}
                required
                maxLength={128}
                placeholder="下单时的邮箱或联系方式"
                autoComplete="email"
              />
            </div>
            <button
              className="button button-primary orders-inline-submit"
              disabled={busy || cancelBusy}
            >
              {busy ? (
                <LoaderCircle className="spin" size={16} />
              ) : (
                <Search size={16} />
              )}
              {busy ? "查询中…" : "查询订单"}
            </button>
          </form>

          {error && <ErrorMessage>{error}</ErrorMessage>}

          {history.length > 0 && (
            <div className="orders-history-strip" aria-label="最近订单">
              <span className="orders-history-label">
                <Clock3 size={13} aria-hidden="true" />
                最近：
              </span>
              <div className="orders-history-chips">
                {history.slice(0, 6).map((item) => (
                  <button
                    key={item.order_no}
                    type="button"
                    className={`orders-history-chip ${
                      orderNo === item.order_no ? "is-active" : ""
                    }`}
                    disabled={busy || cancelBusy}
                    onClick={() => {
                      setOrderNo(item.order_no);
                      setError("");
                      document.getElementById("query-contact")?.focus();
                    }}
                  >
                    <strong>{item.name}</strong>
                    <span>#{item.order_no.slice(-6)}</span>
                  </button>
                ))}
              </div>
            </div>
          )}

          {!order && (
            <p className="orders-lookup-hint">
              <ShieldCheck size={14} aria-hidden="true" />
              无需登录，仅本浏览器暂存最近订单号，绝不保存您的联系方式。
            </p>
          )}
        </div>
      )}

      {order ? (
        <section
          className="orders-receipt-card"
          aria-label="订单详情"
          aria-busy={busy}
        >
          <span ref={resultRef} tabIndex={-1} className="sr-only">
            订单 {order.order_no} 详情
          </span>
          <Suspense
            fallback={
              <div className="empty-page" role="status">
                正在加载订单详情…
              </div>
            }
          >
            <OrderResult
              order={order}
              onCopy={onCopy}
              busy={busy}
              cancelBusy={cancelBusy}
              onRefresh={() => lookup()}
              onCancel={cancel}
              onViewOrder={(number) => {
                setLookupOpen(false);
                void lookup(undefined, number);
              }}
            />
          </Suspense>
        </section>
      ) : (
        <div className="orders-empty-compact">
          <SiteLogo url={site.site_logo} />
          <div>
            <strong>等待查询订单</strong>
            <p>输入上方订单号与下单联系方式后，将在此直接展示卡密与站内直充入口。</p>
          </div>
        </div>
      )}
    </section>
  );
}

function Faq({ items }: { items: typeof faqs }) {
  return (
    <div className="faq-list">
      {items.map((item, i) => (
        <details key={item.q}>
          <summary>
            <span className="faq-number">0{i + 1}</span>
            {item.q}
            <Plus size={17} aria-hidden="true" />
          </summary>
          <p>{item.a}</p>
        </details>
      ))}
    </div>
  );
}

function Guide({ onHelp, demo }: { onHelp: () => void; demo: boolean }) {
  const topicGuides = usePublicGuides(!demo);
  const steps = [
    {
      icon: ShoppingBag,
      title: "挑选心仪商品",
      text: "在橱窗点击任意品牌卡片，在抽屉中对比套餐规格、适用范围与兑换说明。",
    },
    {
      icon: Mail,
      title: "填写接收邮箱",
      text: "填写准确的接收邮箱与购买数量，核对订单并保存订单号。",
    },
    {
      icon: ShieldCheck,
      title: "完成在线支付",
      text: "正式订单会跳转收银台或展示收款码。请在订单有效期内完成付款。",
    },
    {
      icon: Gift,
      title: "领取卡密与兑换",
      text: "自动发货商品付款后即刻发卡；手工发货商品由店主处理。前往我的订单领取使用。",
    },
  ];
  return (
    <section className="container inner-page guide-page">
      <Link to="/" className="back-link">
        <ArrowLeft size={16} />
        返回探索精选
      </Link>
      <div className="page-intro">
        <h1>四步完成选购与收货</h1>
        <p>从选择套餐到领取卡密，流程清晰透明，随时可查。</p>
      </div>
      <div className="guide-steps">
        {steps.map((step, i) => (
          <article key={step.title}>
            <span className="step-number">0{i + 1}</span>
            <div className="step-icon">
              <step.icon size={28} strokeWidth={1.6} />
            </div>
            <h2>{step.title}</h2>
            <p>{step.text}</p>
          </article>
        ))}
      </div>
      <div className="guide-preview-note">
        <Sparkles size={19} />
        <p>
          <strong>{demo ? "演示预览说明" : "请妥善保管订单凭证"}</strong>
          {demo
            ? "当前样例商品可创建演示订单，不会产生真实付款。演示订单只在当前标签页内有效，刷新后可以重新体验。"
            : "订单号和下单时填写的联系方式是找回卡密的凭证。付款完成后，请返回订单查询页刷新状态，卡密以实际到账结果为准。"}
        </p>
      </div>
      {topicGuides.length > 0 && (
        <section className="guide-topics-section" aria-label="热门套餐选购指南">
          <div className="guide-faq-heading">
            <h2>热门套餐选购与对比指南</h2>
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
      <div className="guide-faq-heading">
        <h2>常见问题解答</h2>
      </div>
      <Faq items={faqs} />
      <div className="guide-bottom">
        <Headphones size={26} aria-hidden="true" />
        <div>
          <h2>还有其他疑问？</h2>
          <p>联系店铺客服，或进入订单查询页申请售后。</p>
        </div>
        <button onClick={onHelp} className="button button-secondary">
          联系客服
          <Headphones size={17} />
        </button>
      </div>
      <Link className="button button-primary guide-cta" to="/">
        前往选购商品
        <ArrowDown size={17} />
      </Link>
    </section>
  );
}

function QuickOrderModal({
  onCopy,
  onClose,
}: {
  onCopy: (value: string) => void;
  onClose: () => void;
}) {
  const [orderNo, setOrderNo] = useState("");
  const [contact, setContact] = useState("");
  const [busy, setBusy] = useState(false);
  const [cancelBusy, setCancelBusy] = useState(false);
  const [error, setError] = useState("");
  const [order, setOrder] = useState<ShopOrder | null>(null);
  const [history] = useState(recentOrders);

  useEffect(() => {
    const prev = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !busy && !cancelBusy) onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => {
      document.body.style.overflow = prev;
      window.removeEventListener("keydown", onKey);
    };
  }, [busy, cancelBusy, onClose]);

  async function lookup(event?: FormEvent, targetNo = orderNo) {
    event?.preventDefault();
    if (!targetNo.trim() || !contact.trim() || busy) return;
    setBusy(true);
    setError("");
    try {
      const next = await queryOrder(targetNo.trim(), contact.trim());
      setOrder(next);
      setOrderNo(next.order_no);
    } catch (e) {
      setError(e instanceof Error ? e.message : "查询失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function cancel() {
    if (!order || !window.confirm("确认取消这笔待支付订单吗？")) return;
    setCancelBusy(true);
    setError("");
    try {
      await api(`/orders/${encodeURIComponent(order.order_no)}/cancel`, {
        method: "POST",
        body: JSON.stringify({ contact: order.contact || contact }),
      });
      closeCashierWindow(order.order_no);
      setOrder({ ...order, status: "closed" });
    } catch (e) {
      setError(e instanceof Error ? e.message : "取消失败，请重试。");
    } finally {
      setCancelBusy(false);
    }
  }

  const node = (
    <div
      className="popo-modal-backdrop"
      role="presentation"
      onClick={(e) => {
        if (e.target === e.currentTarget && !busy && !cancelBusy) onClose();
      }}
    >
      <div
        className="popo-single-modal"
        role="dialog"
        aria-modal="true"
        aria-label="订单查询与站内直充"
      >
        <header className="popo-m-head">
          <div>
            <h3>{order ? "订单详情" : "查询我的订单"}</h3>
            <p>
              {order
                ? `单号 ${order.order_no} · 随时可在弹窗内完成站内直充`
                : "输入订单号与下单联系方式，免登录查看卡密或一键直充"}
            </p>
          </div>
          <button
            type="button"
            className="popo-m-close"
            onClick={onClose}
            disabled={busy || cancelBusy}
            aria-label="关闭查单弹窗"
          >
            <X size={17} />
          </button>
        </header>

        <div className="popo-m-body">
          {!order ? (
            <>
              <form
                id="quick-order-lookup-form"
                className="popo-lookup-form"
                onSubmit={(e) => void lookup(e)}
              >
                <div>
                  <label className="popo-field-lbl" htmlFor="qo-number">
                    订单号
                  </label>
                  <input
                    id="qo-number"
                    className="popo-m-input"
                    value={orderNo}
                    onChange={(e) => {
                      setOrderNo(e.target.value);
                      setError("");
                    }}
                    required
                    maxLength={64}
                    placeholder="输入购买时的订单号"
                    autoComplete="off"
                    autoFocus
                  />
                </div>
                <div>
                  <label className="popo-field-lbl" htmlFor="qo-contact">
                    下单时的联系方式
                  </label>
                  <input
                    id="qo-contact"
                    className="popo-m-input"
                    value={contact}
                    onChange={(e) => {
                      setContact(e.target.value);
                      setError("");
                    }}
                    required
                    maxLength={128}
                    placeholder="下单时填写的邮箱或联系方式"
                    autoComplete="email"
                  />
                </div>
                {error && <ErrorMessage>{error}</ErrorMessage>}
              </form>

              {history.length > 0 && (
                <div className="orders-history-strip" style={{ marginTop: 4 }}>
                  <span className="orders-history-label">
                    <Clock3 size={13} aria-hidden="true" />
                    最近：
                  </span>
                  <div className="orders-history-chips">
                    {history.slice(0, 5).map((item) => (
                      <button
                        key={item.order_no}
                        type="button"
                        className={`orders-history-chip ${
                          orderNo === item.order_no ? "is-active" : ""
                        }`}
                        onClick={() => {
                          setOrderNo(item.order_no);
                          setError("");
                          document.getElementById("qo-contact")?.focus();
                        }}
                      >
                        <strong>{item.name}</strong>
                        <span>#{item.order_no.slice(-6)}</span>
                      </button>
                    ))}
                  </div>
                </div>
              )}
            </>
          ) : (
            <Suspense
              fallback={
                <div className="empty-page" role="status">
                  正在加载订单详情…
                </div>
              }
            >
              <OrderResult
                order={order}
                onCopy={onCopy}
                busy={busy}
                cancelBusy={cancelBusy}
                onRefresh={() => void lookup()}
                onCancel={() => void cancel()}
                onViewOrder={(number) => void lookup(undefined, number)}
              />
            </Suspense>
          )}
        </div>

        <footer className="popo-m-foot">
          {!order ? (
            <>
              <Link
                to="/orders"
                className="popo-foot-link"
                onClick={onClose}
              >
                打开完整订单页 ↗
              </Link>
              <button
                type="submit"
                form="quick-order-lookup-form"
                className="popo-btn-primary"
                disabled={busy}
              >
                {busy ? (
                  <>
                    <LoaderCircle size={15} className="spin" />
                    查询中…
                  </>
                ) : (
                  <>
                    查询订单
                    <ArrowRight size={15} />
                  </>
                )}
              </button>
            </>
          ) : (
            <>
              <button
                type="button"
                className="popo-btn-stone"
                onClick={() => {
                  setOrder(null);
                  setError("");
                }}
              >
                查询其他订单
              </button>
              <button
                type="button"
                className="popo-btn-stone"
                onClick={onClose}
              >
                关闭
              </button>
            </>
          )}
        </footer>
      </div>
    </div>
  );

  return typeof document !== "undefined"
    ? createPortal(node, document.body)
    : node;
}

export default App;
