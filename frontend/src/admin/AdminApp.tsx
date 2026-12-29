import {
  lazy,
  Suspense,
  useEffect,
  useId,
  useRef,
  useState,
  type FormEvent,
} from "react";
import {
  NavLink,
  Navigate,
  Route,
  Routes,
  Link,
  useLocation,
} from "react-router-dom";
import {
  ArrowLeft,
  ArrowUpRight,
  Bell,
  CheckCircle2,
  ChevronRight,
  CreditCard,
  LayoutDashboard,
  LogOut,
  Mail,
  Menu,
  Package,
  ShieldCheck,
  ShoppingBag,
  Ticket,
  Users,
  X,
  BarChart3,
  ListChecks,
  HandCoins,
  MessagesSquare,
  Database,
  Boxes,
  Send,
  Store,
  Waves,
  Zap,
} from "lucide-react";
import {
  adminApi,
  adminBase,
  checkEntry,
  token,
  TOKEN_KEY,
  type AdminUser,
} from "./api";
import { Banner, Busy } from "./ui";
const Stations = lazy(() => import("./Stations"));
const Dashboard = lazy(() => import("./Dashboard"));
const Redemptions = lazy(() => import("./Redemptions"));
import Products from "./Products";
import Broadcasts from "./Broadcasts";
import { Orders, Inventory, Agents } from "./Commerce";
import { Payments, Notifications, Security } from "./Settings";
import "./admin.css";
import { SiteLogo, useSite } from "../Site";
import { Settings } from "./SiteSettings";
import { AccessContext, StepUp } from "./access";
import AfterSalesVoice from "./AfterSalesVoice";
const Peers = lazy(() => import("./Peers"));
import {
  Team,
  Readiness,
  Runtime,
  Procurement,
  AfterSales,
  Conversion,
} from "./Growth";
import {
  Reports,
  Reconciliation,
  Coupons,
  Settlements,
  StockOperations,
  Maintenance,
  Tickets,
} from "./Operations";
const navigation = [
  {
    label: "站点互联",
    path: "/peers",
    icon: Store,
    permission: "peers.manage",
  },
  {
    label: "代理分站",
    path: "/stations",
    icon: Store,
    permission: "stations.manage",
  },
  {
    label: "经营概览",
    path: "",
    icon: LayoutDashboard,
    permission: "analytics",
  },
  {
    label: "转化分析",
    path: "/conversion",
    icon: BarChart3,
    permission: "analytics",
  },
  {
    label: "利润与月报",
    path: "/reports",
    icon: BarChart3,
    permission: "finance",
  },
  {
    label: "商品与定价",
    path: "/products",
    icon: Package,
    permission: "catalog.read",
  },
  {
    label: "订单管理",
    path: "/orders",
    icon: ShoppingBag,
    permission: "orders.read",
  },
  {
    label: "直充监控",
    path: "/redemptions",
    icon: Zap,
    permission: "orders.read",
  },
  {
    label: "售后处理",
    path: "/after-sales",
    icon: MessagesSquare,
    permission: "aftersales.read",
  },
  {
    label: "售后工单",
    path: "/tickets",
    icon: MessagesSquare,
    permission: "tickets",
  },
  {
    label: "卡密库存",
    path: "/inventory",
    icon: Ticket,
    permission: "inventory",
  },
  {
    label: "库存预警与批次",
    path: "/stock",
    icon: Boxes,
    permission: "inventory",
  },
  {
    label: "供应商与采购",
    path: "/procurement",
    icon: Boxes,
    permission: "purchases.read",
  },
  {
    label: "分销代理",
    path: "/agents",
    icon: Users,
    permission: "agents.read",
  },
  {
    label: "代理结算",
    path: "/settlements",
    icon: HandCoins,
    permission: "settlements",
  },
  {
    label: "优惠与营销",
    path: "/coupons",
    icon: Ticket,
    permission: "marketing",
  },
  {
    label: "上新与触达",
    path: "/broadcasts",
    icon: Send,
    permission: "marketing",
  },
  {
    label: "支付渠道",
    path: "/payments",
    icon: CreditCard,
    permission: "payments.read",
  },
  {
    label: "支付对账",
    path: "/reconciliation",
    icon: ListChecks,
    permission: "reconcile",
  },
  {
    label: "站点设置",
    path: "/settings",
    icon: Mail,
    permission: "settings",
  },
  {
    label: "推送记录",
    path: "/notifications",
    icon: Bell,
    permission: "notifications",
  },
  {
    label: "上线检查",
    path: "/readiness",
    icon: ListChecks,
    permission: "diagnostics.read",
  },
  { label: "运行监控", path: "/runtime", icon: Bell, permission: "monitor" },
  {
    label: "日志与运维",
    path: "/maintenance",
    icon: Database,
    permission: "backups",
  },
  { label: "团队与权限", path: "/team", icon: Users, permission: "staff" },
  {
    label: "安全设置",
    path: "/security",
    icon: ShieldCheck,
    permission: "self",
  },
];

const navigationGroups = [
  { id: "analytics", label: "经营分析", icon: LayoutDashboard, paths: ["", "/conversion", "/reports"] },
  { id: "catalog", label: "商品库存", icon: Package, paths: ["/products", "/inventory", "/stock", "/procurement"] },
  { id: "orders", label: "订单售后", icon: ShoppingBag, paths: ["/orders", "/after-sales", "/tickets"] },
  { id: "channels", label: "渠道与营销", icon: Store, paths: ["/peers", "/stations", "/agents", "/settlements", "/coupons", "/broadcasts"] },
  { id: "payments", label: "支付管理", icon: CreditCard, paths: ["/payments", "/reconciliation"] },
  { id: "system", label: "系统设置", icon: ShieldCheck, paths: ["/settings", "/notifications", "/readiness", "/runtime", "/maintenance", "/team", "/security"] },
];

function matchesNavigation(pathname: string, base: string, path: string) {
  const current = pathname.replace(/\/$/, "");
  return current === base + path || (!!path && current.startsWith(base + path + "/"));
}

function AdminNavigation({ base, pathname, user, onNavigate }: {
  base: string;
  pathname: string;
  user: AdminUser;
  onNavigate: () => void;
}) {
  const prefix = useId();
  const can = (permission: string) => permission === "self" || user.permissions.includes("*") || user.permissions.includes(permission);
  const groups = navigationGroups.map((group) => ({
    ...group,
    children: group.paths.flatMap((path) => navigation.filter((item) => item.path === path && can(item.permission))),
  })).filter((group) => group.children.length > 0);
  const activeGroup = groups.find((group) => group.children.some((item) => matchesNavigation(pathname, base, item.path)))?.id;
  const storageKey = `wybo-admin-navigation-v1-${user.id}`;
  const [expanded, setExpanded] = useState<Record<string, boolean>>(() => {
    try {
      const saved: unknown = JSON.parse(localStorage.getItem(storageKey) || "{}");
      if (saved && typeof saved === "object" && !Array.isArray(saved)) {
        return { ...Object.fromEntries(Object.entries(saved).filter(([key, value]) => navigationGroups.some((g) => g.id === key) && typeof value === "boolean")), ...(activeGroup ? { [activeGroup]: true } : {}) };
      }
    } catch { /* A blocked storage must not prevent navigation. */ }
    return activeGroup ? { [activeGroup]: true } : {};
  });
  useEffect(() => {
    if (activeGroup) setExpanded((previous) => ({ ...previous, [activeGroup]: true }));
  }, [activeGroup, pathname]);
  useEffect(() => {
    try { localStorage.setItem(storageKey, JSON.stringify(expanded)); } catch { /* Optional preference. */ }
  }, [expanded, storageKey]);
  return (
    <nav aria-label="后台导航">
      {groups.map((group) => {
        const isOpen = !!expanded[group.id];
        const selected = group.id === activeGroup;
        const id = `${prefix}-${group.id}`;
        return (
          <section className="a-nav-group" key={group.id}>
            <button
              type="button"
              className={`a-nav-group-toggle ${selected ? "has-current" : ""}`}
              aria-expanded={isOpen}
              aria-controls={id}
              onClick={() => setExpanded((previous) => ({ ...previous, [group.id]: !previous[group.id] }))}
            >
              <group.icon size={18} aria-hidden="true" />
              <span>{group.label}</span>
              {selected && !isOpen && <i className="a-nav-dot" aria-hidden="true" />}
              <ChevronRight size={15} className="a-nav-chevron" aria-hidden="true" />
            </button>
            <ul className="a-nav-children" id={id} hidden={!isOpen}>
              {group.children.map((item) => (
                <li key={item.path}>
                  <NavLink to={base + item.path} end={!item.path} onClick={onNavigate}>
                    <item.icon size={16} aria-hidden="true" />
                    <span>{item.label}</span>
                  </NavLink>
                </li>
              ))}
            </ul>
          </section>
        );
      })}
    </nav>
  );
}

function Login({ onLogin }: { onLogin: () => void }) {
  const { site } = useSite();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [need2FA, setNeed2FA] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      const d = await adminApi<{ token?: string; requires_2fa?: boolean }>(
        "/login",
        {
          method: "POST",
          body: JSON.stringify({
            username,
            password,
            code: need2FA ? code.trim() : "",
          }),
        },
      );
      if (d.requires_2fa) {
        setNeed2FA(true);
        setCode("");
        return;
      }
      if (!d.token) {
        throw new Error("登录响应异常，请重试");
      }
      sessionStorage.setItem(TOKEN_KEY, d.token);
      onLogin();
    } catch (e) {
      setError((e as Error).message);
      if (need2FA) setCode("");
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="a-login">
      <Link className="a-login-back" to="/">
        <ArrowLeft size={16} />
        返回商店
      </Link>
      <div className="a-login-art">
        <div className="a-login-caption">
          <span className="a-login-kicker">
            <Store size={14} aria-hidden="true" />
            {site.site_brand || "WORKBENCH"} · 商家工作台
          </span>
          <h1>{site.site_name}</h1>
          <p>商品定价、自动发卡库存、收银对账与实时经营洞察，集中于同一处清透工作台。</p>
        </div>
        <div className="a-login-hero-stage" aria-hidden="true">
          <span className="a-login-ring outer" />
          <span className="a-login-ring" />
          <div className="a-login-medallion">
            <SiteLogo url={site.site_logo} />
          </div>
        </div>
        <ul className="a-login-pillars">
          <li>
            <BarChart3 size={16} aria-hidden="true" />
            实时收入、净利润与访客转化趋势
          </li>
          <li>
            <CreditCard size={16} aria-hidden="true" />
            多渠道支付管理、自动发卡与售后工单
          </li>
          <li>
            <ShieldCheck size={16} aria-hidden="true" />
            细粒度团队权限、两步验证与操作审计
          </li>
        </ul>
      </div>
      <section className="a-login-card">
        <span className="a-login-mark">
          <SiteLogo url={site.site_logo} /> {site.site_brand || site.site_name}
        </span>
        <h2>{need2FA ? "两步安全验证" : "商家登录"}</h2>
        <p>
          {need2FA
            ? "账号密码已通过验证，请输入验证器中的 6 位动态码。"
            : "使用管理员账号登录。"}
        </p>
        <form onSubmit={submit}>
          {error && <Banner>{error}</Banner>}
          {!need2FA ? (
            <>
              <label>
                管理员账号
                <input
                  required
                  autoComplete="username"
                  autoFocus
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  placeholder="请输入管理员账号"
                />
              </label>
              <label>
                登录密码
                <input
                  required
                  type="password"
                  autoComplete="current-password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="请输入登录密码"
                />
              </label>
            </>
          ) : (
            <>
              <div className="a-login-2fa-account">
                <span>
                  <ShieldCheck size={15} />
                  当前账号：<strong>{username}</strong>
                </span>
                <button
                  type="button"
                  className="a-text-button"
                  disabled={busy}
                  onClick={() => {
                    setNeed2FA(false);
                    setCode("");
                    setError("");
                  }}
                >
                  切换账号
                </button>
              </div>
              <label>
                6 位两步验证码
                <input
                  required
                  autoFocus
                  className="a-login-2fa-input"
                  inputMode="numeric"
                  pattern="[0-9]{6}"
                  maxLength={6}
                  autoComplete="one-time-code"
                  value={code}
                  onChange={(e) =>
                    setCode(e.target.value.replace(/\D/g, "").slice(0, 6))
                  }
                  placeholder="000000"
                />
              </label>
            </>
          )}
          <button
            className="a-button primary"
            disabled={busy || (need2FA && code.length < 6)}
          >
            {busy
              ? "正在验证…"
              : need2FA
                ? "验证并进入工作台"
                : "进入商家工作台"}
            <ChevronRight size={17} />
          </button>
        </form>
        <div className="a-login-note">
          <ShieldCheck size={15} />
          连接验证后，安全管理你的店铺
        </div>
      </section>
    </div>
  );
}
export default function AdminApp() {
  const base = adminBase();
  const { site } = useSite();
  const [entry, setEntry] = useState<boolean | null>(null);
  const [error, setError] = useState("");
  const [logged, setLogged] = useState(!!token());
  const [user, setUser] = useState<AdminUser | null>(null);
  const [toast, setToast] = useState("");
  const [open, setOpen] = useState(false);
  const [mobile, setMobile] = useState(
    () => window.matchMedia("(max-width:760px)").matches,
  );
  const sidebar = useRef<HTMLElement>(null);
  const workspace = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const media = window.matchMedia("(max-width:760px)");
    const changed = () => setMobile(media.matches);
    media.addEventListener("change", changed);
    return () => media.removeEventListener("change", changed);
  }, []);
  useEffect(() => {
    if (sidebar.current) sidebar.current.inert = mobile && !open;
    if (workspace.current) workspace.current.inert = mobile && open;
    if (!mobile || !open) return;
    const previous =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null;
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    const controls = () =>
      Array.from(
        sidebar.current?.querySelectorAll<HTMLElement>(
          "a[href],button:not([disabled])",
        ) || [],
      ).filter((element) => element.getClientRects().length > 0);
    controls()[0]?.focus();
    const key = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setOpen(false);
        return;
      }
      if (e.key !== "Tab") return;
      const items = controls(),
        first = items[0],
        last = items[items.length - 1];
      if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last?.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first?.focus();
      }
    };
    document.addEventListener("keydown", key);
    return () => {
      document.removeEventListener("keydown", key);
      document.body.style.overflow = previousOverflow;
      if (workspace.current) workspace.current.inert = false;
      previous?.focus();
    };
  }, [mobile, open]);
  const location = useLocation();
  function logout() {
    sessionStorage.removeItem(TOKEN_KEY);
    setLogged(false);
    setUser(null);
  }
  useEffect(() => {
    checkEntry(base)
      .then(setEntry)
      .catch((e) => setError(e.message));
  }, [base]);
  useEffect(() => {
    const expired = () => {
      logout();
      setToast("登录已过期，请重新登录");
    };
    window.addEventListener("wybo-admin-expired", expired);
    return () => window.removeEventListener("wybo-admin-expired", expired);
  }, []);
  useEffect(() => {
    if (logged && entry)
      adminApi<AdminUser>("/me")
        .then(setUser)
        .catch((e) => {
          if (token()) setError(e.message);
        });
  }, [logged, entry]);
  useEffect(() => {
    setOpen(false);
    window.scrollTo(0, 0);
  }, [location.pathname]);
  useEffect(() => {
    if (!toast) return;
    const t = setTimeout(() => setToast(""), 4000);
    return () => clearTimeout(t);
  }, [toast]);
  if (error && !entry)
    return (
      <div className="a-root">
        <div className="a-entry-error">
          <Banner>{error}</Banner>
          <button className="a-button" onClick={() => window.location.reload()}>
            重新连接
          </button>
        </div>
      </div>
    );
  if (entry === null)
    return (
      <div className="a-root">
        <Busy />
      </div>
    );
  if (!entry)
    return (
      <div className="a-root a-not-found">
        <Store size={38} />
        <h1>页面未找到</h1>
        <p>页面不存在，或后台入口已修改。</p>
        <Link className="a-button primary" to="/">
          返回{site.site_name}
        </Link>
      </div>
    );
  if (!logged)
    return (
      <div className="a-root">
        <Login
          onLogin={() => {
            setError("");
            setLogged(true);
          }}
        />
      </div>
    );
  if (!user)
    return (
      <div className="a-root">
        {error ? <Banner>{error}</Banner> : <Busy />}
      </div>
    );
  const can = (p: string) =>
    p === "self" ||
    user.permissions.includes("*") ||
    user.permissions.includes(p);
  const visible = navigation.filter((n) => can(n.permission));
  const current = navigation.find((n) =>
    n.path
      ? location.pathname.replace(/\/$/, "") === base + n.path
      : location.pathname === base || location.pathname === base + "/",
  );
  if (current && !can(current.permission))
    return (
      <Navigate
        replace
        to={
          base +
          (visible.find((n) => n.path !== "/security")?.path || "/security")
        }
      />
    );
  return (
    <AccessContext.Provider value={user}>
      <div className="a-root a-shell">
        <StepUp />
        <a href="#admin-main" className="skip-link">
          跳到主要内容
        </a>
        {open && (
          <button
            className="a-sidebar-overlay"
            aria-label="关闭导航"
            onClick={() => setOpen(false)}
          />
        )}
        <aside
          ref={sidebar}
          aria-hidden={mobile && !open}
          className={`a-sidebar ${open ? "is-open" : ""}`}
        >
          {mobile && (
            <button
              className="a-icon-button a-drawer-close"
              aria-label="关闭菜单"
              onClick={() => setOpen(false)}
            >
              <X size={19} />
            </button>
          )}
          <Link to={base} className="a-brand">
            <span className="a-brand-badge">
              <SiteLogo url={site.site_logo} />
            </span>
            <span>
              {site.site_name}
              <small>{site.site_brand} · 商家后台</small>
            </span>
          </Link>
          <span className="a-nav-label">工作台导航</span>
          <AdminNavigation key={user.id} base={base} pathname={location.pathname} user={user} onNavigate={() => setOpen(false)} />
          <div className="a-sidebar-bottom">
            <a href="/" target="_blank" rel="noreferrer">
              查看商店 <ArrowUpRight size={16} />
            </a>
          </div>
        </aside>
        <div ref={workspace} className="a-workspace">
          <header className="a-topbar">
            <div>
              <button
                className="a-icon-button a-mobile-menu"
                aria-expanded={open}
                aria-label={open ? "关闭导航" : "打开导航"}
                onClick={() => setOpen(!open)}
              >
                {open ? <X size={21} /> : <Menu size={21} />}
              </button>
              <span>商家工作台</span>
              <ChevronRight size={13} />
              <strong>
                {navigation.find((n) =>
                  n.path
                    ? location.pathname.startsWith(base + n.path)
                    : location.pathname === base ||
                      location.pathname === base + "/",
                )?.label || "管理页面"}
              </strong>
            </div>
            <div>
              {can("tickets") && (
                <AfterSalesVoice
                  key={user.id}
                  userId={user.id}
                  base={base}
                  notify={setToast}
                />
              )}

              <span className="a-user-avatar">
                {user?.username.slice(0, 1).toUpperCase() || "W"}
              </span>
              <span className="a-user-name">{user?.username || "管理员"}</span>
              <button
                className="a-icon-button"
                aria-label="退出登录"
                title="退出登录"
                onClick={logout}
              >
                <LogOut size={17} />
              </button>
            </div>
          </header>
          <main id="admin-main" className="a-main" tabIndex={-1}>
            {error && <Banner>{error}</Banner>}
            <Suspense fallback={<Busy />}>
              <Routes>
                <Route path={base + "/peers"} element={<Peers notify={setToast} />} />
                <Route
                  path={base + "/stations"}
                  element={<Stations notify={setToast} />}
                />
                <Route
                  path={base + "/readiness"}
                  element={<Readiness notify={setToast} />}
                />
                <Route path={base + "/conversion"} element={<Conversion />} />
                <Route
                  path={base + "/procurement"}
                  element={<Procurement notify={setToast} />}
                />
                <Route
                  path={base + "/after-sales"}
                  element={<AfterSales notify={setToast} />}
                />
                <Route
                  path={base + "/team"}
                  element={<Team notify={setToast} />}
                />
                <Route
                  path={base + "/runtime"}
                  element={<Runtime notify={setToast} />}
                />
                <Route path={base + "/reports"} element={<Reports />} />
                <Route
                  path={base + "/reconciliation"}
                  element={<Reconciliation notify={setToast} />}
                />
                <Route
                  path={base + "/coupons"}
                  element={<Coupons notify={setToast} />}
                />
                <Route
                  path={base + "/broadcasts"}
                  element={<Broadcasts base={base} notify={setToast} />}
                />
                <Route
                  path={base + "/settlements"}
                  element={<Settlements notify={setToast} />}
                />
                <Route
                  path={base + "/stock"}
                  element={<StockOperations notify={setToast} />}
                />
                <Route
                  path={base + "/maintenance"}
                  element={<Maintenance notify={setToast} />}
                />
                <Route
                  path={base + "/tickets"}
                  element={<Tickets notify={setToast} />}
                />
                <Route path={base} element={<Dashboard base={base} />} />
                <Route
                  path={base + "/products"}
                  element={<Products base={base} notify={setToast} />}
                />
                <Route
                  path={base + "/orders"}
                  element={<Orders notify={setToast} />}
                />
                <Route
                  path={base + "/redemptions"}
                  element={<Redemptions base={base} notify={setToast} />}
                />
                <Route
                  path={base + "/inventory"}
                  element={<Inventory notify={setToast} />}
                />
                <Route
                  path={base + "/agents"}
                  element={<Agents notify={setToast} />}
                />
                <Route
                  path={base + "/payments"}
                  element={<Payments notify={setToast} />}
                />
                <Route
                  path={base + "/settings"}
                  element={<Settings notify={setToast} />}
                />
                <Route
                  path={base + "/notifications"}
                  element={<Notifications notify={setToast} />}
                />
                <Route
                  path={base + "/security"}
                  element={
                    user ? (
                      <Security user={user} logout={logout} notify={setToast} />
                    ) : (
                      <Busy />
                    )
                  }
                />
                <Route
                  path="*"
                  element={
                    <div className="a-not-found">
                      <h1>页面未找到</h1>
                      <Link to={base}>返回经营概览</Link>
                    </div>
                  }
                />
              </Routes>
            </Suspense>
            <footer className="a-footer">
              <span>
                {site.site_brand}
                <span className="a-muted"> · {site.site_name}</span>
              </span>
              <span>
                安全运营 · 数据实时同步 <Waves size={13} aria-hidden="true" />
              </span>
            </footer>
          </main>
        </div>
        {toast && (
          <div className="a-toast" role="status">
            <CheckCircle2 size={18} />
            {toast}
          </div>
        )}
      </div>
    </AccessContext.Provider>
  );
}
