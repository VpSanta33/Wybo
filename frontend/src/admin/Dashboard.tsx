import { useState } from "react";
import { Link } from "react-router-dom";
import {
  ArrowDownToLine,
  ArrowRight,
  ArrowUpRight,
  Banknote,
  CalendarDays,
  ChartNoAxesCombined,
  ChevronDown,
  ChevronUp,
  Clock3,
  Coins,
  Eye,
  ListChecks,
  Mail,
  Package,
  ShoppingBag,
  Sparkles,
  TrendingDown,
  TrendingUp,
  Wallet,
} from "lucide-react";
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import {
  exportCSV,
  number,
  orderNet,
  useAdminQuery,
  yuan,
  type AdminOrder,
  type DashboardData,
} from "./api";
import {
  Banner,
  Busy,
  Empty,
  PageHeading,
  QueryError,
  Status,
  shortDate,
} from "./ui";

export function RecentOrders({ orders }: { orders: AdminOrder[] }) {
  if (!orders.length)
    return (
      <Empty
        title="等待第一笔好生意"
        text="成交后，订单、收入与利润会自动汇总到这里。"
      />
    );
  return (
    <div className="a-table-wrap">
      <table>
        <thead>
          <tr>
            <th>订单 / 时间</th>
            <th>订单金额</th>
            <th>经营净利润</th>
            <th>状态</th>
          </tr>
        </thead>
        <tbody>
          {orders.map((o) => (
            <tr key={o.id}>
              <td>
                <strong>{o.order_no}</strong>
                <small>{shortDate(o.created_at)}</small>
              </td>
              <td>{yuan(o.total_cents)}</td>
              <td className="a-profit">
                {orderNet(o) == null
                  ? o.paid_at
                    ? "待补全"
                    : "—"
                  : yuan(orderNet(o)!)}
              </td>
              <td>
                <Status value={o.status} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

const WEEKDAYS = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"];

function formatDayWeekday(dateStr: string): string {
  const parts = dateStr.split("-").map(Number);
  if (parts.length !== 3 || parts.some((n) => Number.isNaN(n))) return "";
  const dt = new Date(Date.UTC(parts[0], parts[1] - 1, parts[2]));
  return WEEKDAYS[dt.getUTCDay()] ?? "";
}

function compactYuan(cents: number): string {
  if (cents <= 0) return "¥0";
  const val = cents / 100;
  if (val >= 10000) return `¥${(val / 10000).toFixed(1)}w`;
  if (Number.isInteger(val)) return `¥${val}`;
  return `¥${val.toFixed(0)}`;
}

export default function Dashboard({ base }: { base: string }) {
  const [days, setDays] = useState(7);
  const [chart, setChart] = useState<"sales" | "traffic">("sales");
  const [showAllDays, setShowAllDays] = useState(false);
  const [focusDate, setFocusDate] = useState<string>("");
  const q = useAdminQuery<DashboardData>(`/dashboard?days=${days}`);
  if (q.loading && !q.data) return <Busy />;
  if (q.error) return <QueryError error={q.error} reload={q.reload} />;

  const d = q.data!;
  const dailyDesc = [...d.daily].reverse();
  const yesterday = dailyDesc.length > 1 ? dailyDesc[1] : undefined;
  const recent7 = d.daily.slice(-7);
  const max7Rev = Math.max(...recent7.map((x) => x.revenue_cents), 1);
  const avgDailyRevenueCents = d.daily.length
    ? Math.round(d.revenue_cents / d.daily.length)
    : 0;
  const avgOrderCents =
    d.paid_orders > 0 ? Math.round(d.revenue_cents / d.paid_orders) : 0;
  const profitMarginPct =
    d.revenue_cents > 0
      ? ((d.net_profit_cents / d.revenue_cents) * 100).toFixed(1)
      : null;
  const peakDay = d.daily.reduce(
    (best, cur) => (cur.revenue_cents > best.revenue_cents ? cur : best),
    d.today,
  );
  const maxDailyRevenue = Math.max(...d.daily.map((x) => x.revenue_cents), 1);
  const todayDiff =
    yesterday != null ? d.today.revenue_cents - yesterday.revenue_cents : null;
  const todayDiffPct =
    todayDiff != null && yesterday && yesterday.revenue_cents > 0
      ? Math.round((todayDiff / yesterday.revenue_cents) * 100)
      : null;
  const visibleDaily = showAllDays ? dailyDesc : dailyDesc.slice(0, 7);
  const focusedDay =
    recent7.find((x) => x.date === focusDate) ??
    recent7[recent7.length - 1] ??
    d.today;

  const sortedTopProducts = [...d.top_products]
    .sort((a, b) => b.revenue_cents - a.revenue_cents)
    .slice(0, 5);
  const maxProductRev = Math.max(
    ...sortedTopProducts.map((p) => p.revenue_cents),
    1,
  );

  const periodMetrics = [
    {
      label: `近 ${d.days} 天营业额`,
      value: yuan(d.revenue_cents),
      icon: Wallet,
      meta: `日均 ${yuan(avgDailyRevenueCents)}${d.refund_cents > 0 ? ` · 退款 ${yuan(d.refund_cents)}` : ""}`,
      color: "blue",
    },
    {
      label: "经营净利润",
      value: yuan(d.net_profit_cents),
      icon: Coins,
      meta: `${profitMarginPct ? `净利率 ${profitMarginPct}% · ` : ""}手续费 ${yuan(d.fee_cents)}`,
      color: "green",
      negative: d.net_profit_cents < 0,
    },
    {
      label: "成交订单",
      value: number(d.paid_orders),
      icon: ShoppingBag,
      meta: `客单均价 ${yuan(avgOrderCents)} · 昨日 ${yesterday?.paid_orders ?? 0} 笔`,
      color: "violet",
    },
    {
      label: "日访客累计 · UV",
      value: number(d.uv),
      icon: Eye,
      meta: `今日 ${number(d.today.uv)} UV · 浏览 ${number(d.pv)} PV`,
      color: "amber",
    },
  ];

  return (
    <>
      <PageHeading
        title="经营概览"
        description="实时掌握今日营业额、每日营收走势与店铺核心经营指标。"
      >
        <div className="a-period-pills" role="group" aria-label="统计周期">
          {[7, 30, 90].map((v) => (
            <button
              key={v}
              type="button"
              className={days === v ? "is-active" : undefined}
              onClick={() => setDays(v)}
            >
              近 {v} 天
            </button>
          ))}
        </div>
        <button
          className="a-button"
          onClick={() =>
            exportCSV("经营报表.csv", [
              [
                "日期",
                "收入（分）",
                "成本（分）",
                "利润（分）",
                "成交数",
                "PV",
                "UV",
              ],
              ...d.daily.map((x) => [
                x.date,
                x.revenue_cents,
                x.cost_cents,
                x.net_profit_cents,
                x.paid_orders,
                x.pv,
                x.uv,
              ]),
            ])
          }
        >
          <ArrowDownToLine size={15} />
          导出报表
        </button>
      </PageHeading>

      {d.untracked_orders > 0 && (
        <Banner>
          有 {d.untracked_orders} 笔成交订单缺少历史成本，暂未计入利润。
        </Banner>
      )}
      {(d.unknown_net_orders > 0 || d.estimated_orders > 0) && (
        <Banner>
          {d.unknown_net_orders} 笔订单成本或手续费待补全，未计入净利润；
          {d.estimated_orders} 笔费用使用快照估算。
          <Link to={base + "/reports"}>查看财务月报</Link>
        </Banner>
      )}

      {/* Executive Hero Row: Today's Live Revenue Spotlight + 7-Day Visual Pulse */}
      <section className="a-dash-hero" aria-label="今日营业额与近七日速览">
        <article className="a-hero-revenue">
          <div className="a-hero-rev-top">
            <span className="a-hero-live-badge">
              <i aria-hidden="true" />
              今日实时营业额
            </span>
            <span className="a-hero-date-chip">
              {d.today.date} · {formatDayWeekday(d.today.date)}
            </span>
          </div>

          <div className="a-hero-rev-main">
            <strong>{yuan(d.today.revenue_cents)}</strong>
            {todayDiff != null && yesterday && yesterday.revenue_cents > 0 ? (
              <span
                className={`a-hero-delta ${todayDiff >= 0 ? "is-up" : "is-down"}`}
              >
                {todayDiff >= 0 ? (
                  <TrendingUp size={13} aria-hidden="true" />
                ) : (
                  <TrendingDown size={13} aria-hidden="true" />
                )}
                较昨日 {todayDiff >= 0 ? "+" : "−"}
                {yuan(Math.abs(todayDiff))}
                {todayDiffPct != null
                  ? ` (${todayDiffPct >= 0 ? "+" : ""}${todayDiffPct}%)`
                  : ""}
              </span>
            ) : (
              <span className="a-hero-delta is-neutral">
                <Sparkles size={13} aria-hidden="true" />
                北京时间今日累计实收
              </span>
            )}
          </div>

          <div className="a-hero-rev-stats">
            <div>
              <span>今日成交</span>
              <b>{number(d.today.paid_orders)} 笔</b>
            </div>
            <div>
              <span>今日净利润</span>
              <b>{yuan(d.today.net_profit_cents)}</b>
            </div>
            <div>
              <span>昨日营业额</span>
              <b>{yuan(yesterday?.revenue_cents ?? 0)}</b>
            </div>
          </div>
        </article>

        <article className="a-hero-pulse">
          <div className="a-hero-pulse-head">
            <div>
              <h2>
                <Banknote size={17} />
                近 7 日营业额速览
              </h2>
              <p>
                {focusedDay.date === d.today.date ? "今日" : focusedDay.date}
                （{formatDayWeekday(focusedDay.date)}）：
                <b>{yuan(focusedDay.revenue_cents)}</b> ·{" "}
                {number(focusedDay.paid_orders)} 笔 · 净利{" "}
                {yuan(focusedDay.net_profit_cents)}
              </p>
            </div>
            <div className="a-hero-pulse-pills">
              <span>
                日均 <b>{yuan(avgDailyRevenueCents)}</b>
              </span>
              {peakDay.revenue_cents > 0 && (
                <span>
                  峰值 <b>{yuan(peakDay.revenue_cents)}</b>
                </span>
              )}
            </div>
          </div>

          <div className="a-pulse-bars" role="list" aria-label="近 7 日营业额柱状速览">
            {recent7.map((day) => {
              const isToday = day.date === d.today.date;
              const isSelected = day.date === focusedDay.date;
              const heightPct =
                day.revenue_cents > 0
                  ? Math.max(12, Math.round((day.revenue_cents / max7Rev) * 100))
                  : 4;
              return (
                <button
                  type="button"
                  role="listitem"
                  key={day.date}
                  className={`a-pulse-col${isToday ? " is-today" : ""}${isSelected ? " is-selected" : ""}`}
                  onMouseEnter={() => setFocusDate(day.date)}
                  onFocus={() => setFocusDate(day.date)}
                  onClick={() => setFocusDate(day.date)}
                >
                  <span className="a-pulse-val">
                    {compactYuan(day.revenue_cents)}
                  </span>
                  <span className="a-pulse-track" aria-hidden="true">
                    <i style={{ height: `${heightPct}%` }} />
                  </span>
                  <span className="a-pulse-day">
                    {isToday ? "今日" : day.date.slice(5).replace("-", "/")}
                  </span>
                </button>
              );
            })}
          </div>
        </article>
      </section>

      {/* 4-Column Period KPI Strip */}
      <div className="a-metrics">
        {periodMetrics.map((m) => (
          <article className="a-metric" key={m.label}>
            <div>
              <span>{m.label}</span>
              <i className={`a-icon-${m.color}`}>
                <m.icon size={18} />
              </i>
            </div>
            <strong className={m.negative ? "a-negative" : ""}>
              {m.value}
            </strong>
            <small>{m.meta}</small>
          </article>
        ))}
      </div>

      {/* Main Analytics + Action Center */}
      <div className="a-analytics-grid">
        <section className="a-panel a-chart-panel">
          <div className="a-panel-heading">
            <div>
              <h2>
                <ChartNoAxesCombined size={18} />
                经营趋势
              </h2>
              <p>
                {chart === "sales"
                  ? "每日营业额与经营净利润，按成交时间统计"
                  : "真实页面访问，按北京时间每日汇总"}
              </p>
            </div>
            <div className="a-segment">
              <button
                className={chart === "sales" ? "active" : ""}
                onClick={() => setChart("sales")}
              >
                营收
              </button>
              <button
                className={chart === "traffic" ? "active" : ""}
                onClick={() => setChart("traffic")}
              >
                流量
              </button>
            </div>
          </div>
          <div className="a-chart-legend">
            {chart === "sales" ? (
              <>
                <span>
                  <i style={{ background: "var(--a-blue)" }} />
                  每日营业额
                </span>
                <span>
                  <i style={{ background: "var(--a-green)" }} />
                  经营净利润
                </span>
              </>
            ) : (
              <>
                <span>
                  <i style={{ background: "var(--a-blue)" }} />
                  浏览量 PV
                </span>
                <span>
                  <i style={{ background: "var(--a-mint)" }} />
                  访问人数 UV
                </span>
              </>
            )}
          </div>
          <div className="a-chart">
            <ResponsiveContainer width="100%" height="100%">
              {chart === "sales" ? (
                <AreaChart
                  data={d.daily}
                  margin={{ top: 14, right: 8, left: -15, bottom: 0 }}
                >
                  <defs>
                    <linearGradient id="incomeFill" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="0%" stopColor="#2563eb" stopOpacity={0.18} />
                      <stop offset="100%" stopColor="#2563eb" stopOpacity={0} />
                    </linearGradient>
                  </defs>
                  <CartesianGrid
                    vertical={false}
                    stroke="rgba(15, 23, 42, 0.07)"
                    strokeDasharray="4 4"
                  />
                  <XAxis
                    dataKey="date"
                    tickFormatter={(v) => String(v).slice(5).replace("-", "/")}
                    axisLine={false}
                    tickLine={false}
                    tick={{ fill: "#64748b", fontSize: 11 }}
                    minTickGap={24}
                  />
                  <YAxis
                    domain={["auto", (max: number) => Math.max(max, 10000)]}
                    tickFormatter={(v) => `¥${v / 100}`}
                    axisLine={false}
                    tickLine={false}
                    tick={{ fill: "#64748b", fontSize: 11 }}
                  />
                  <Tooltip
                    contentStyle={{
                      borderRadius: 14,
                      border: "1px solid rgba(15, 23, 42, 0.08)",
                      boxShadow: "0 12px 28px -8px rgba(15, 23, 42, 0.14)",
                    }}
                    formatter={(v, name) => [
                      yuan(Number(v)),
                      name === "revenue_cents" ? "每日营业额" : "经营净利润",
                    ]}
                    labelFormatter={(v) => String(v)}
                  />
                  <Area
                    type="monotone"
                    dataKey="revenue_cents"
                    stroke="#2563eb"
                    strokeWidth={2.4}
                    fill="url(#incomeFill)"
                    isAnimationActive={false}
                  />
                  <Area
                    type="monotone"
                    dataKey="net_profit_cents"
                    stroke="#059669"
                    strokeWidth={2.2}
                    fill="transparent"
                    isAnimationActive={false}
                  />
                </AreaChart>
              ) : (
                <BarChart
                  data={d.daily}
                  margin={{ top: 14, right: 8, left: -24, bottom: 0 }}
                >
                  <CartesianGrid
                    vertical={false}
                    stroke="rgba(15, 23, 42, 0.07)"
                    strokeDasharray="4 4"
                  />
                  <XAxis
                    dataKey="date"
                    tickFormatter={(v) => String(v).slice(5).replace("-", "/")}
                    axisLine={false}
                    tickLine={false}
                    tick={{ fill: "#64748b", fontSize: 11 }}
                    minTickGap={24}
                  />
                  <YAxis
                    allowDecimals={false}
                    axisLine={false}
                    tickLine={false}
                    tick={{ fill: "#64748b", fontSize: 11 }}
                  />
                  <Tooltip
                    contentStyle={{
                      borderRadius: 14,
                      border: "1px solid rgba(15, 23, 42, 0.08)",
                      boxShadow: "0 12px 28px -8px rgba(15, 23, 42, 0.14)",
                    }}
                    formatter={(v, name) => [
                      Number(v),
                      name === "pv" ? "浏览量 PV" : "访问人数 UV",
                    ]}
                  />
                  <Bar
                    dataKey="pv"
                    fill="#2563eb"
                    radius={[6, 6, 0, 0]}
                    maxBarSize={20}
                    isAnimationActive={false}
                  />
                  <Bar
                    dataKey="uv"
                    fill="#10b981"
                    radius={[6, 6, 0, 0]}
                    maxBarSize={20}
                    isAnimationActive={false}
                  />
                </BarChart>
              )}
            </ResponsiveContainer>
          </div>
          <div className="a-chart-footnote">
            {chart === "sales"
              ? "经营净利润 = 实收 − 退款 − 商品成本 − 手续费 − 佣金"
              : "UV 按每日访客去重，跨日累加；不统计后台请求"}
            <span>北京时间 · UTC+8</span>
          </div>
        </section>

        <section className="a-panel a-attention">
          <div className="a-panel-heading">
            <div>
              <h2>小铺待办</h2>
              <p>实时关注库存预警、待付款订单与通知队列</p>
            </div>
            <ListChecks size={22} aria-hidden="true" />
          </div>
          <Link to={base + "/stock"}>
            <i className="a-icon-amber">
              <Package size={18} />
            </i>
            <div>
              <strong>库存提醒</strong>
              <span>库存不超过 {d.stock_threshold ?? 5} 份的商品</span>
            </div>
            <b className={d.low_stock_products > 0 ? "is-alert" : undefined}>
              {d.low_stock_products}
            </b>
            <ArrowRight size={14} />
          </Link>
          <Link to={base + "/orders?status=pending"}>
            <i className="a-icon-blue">
              <Clock3 size={18} />
            </i>
            <div>
              <strong>待付款订单</strong>
              <span>等待顾客完成支付</span>
            </div>
            <b>{d.pending_orders}</b>
            <ArrowRight size={14} />
          </Link>
          <Link to={base + "/notifications"}>
            <i className="a-icon-violet">
              <Mail size={18} />
            </i>
            <div>
              <strong>推送待处理</strong>
              <span>重试后仍未发送成功</span>
            </div>
            <b className={d.failed_notifications > 0 ? "is-alert" : undefined}>
              {d.failed_notifications}
            </b>
            <ArrowRight size={14} />
          </Link>
          <div className="a-quick-links">
            <Link to={base + "/products"}>
              商品与成本 <ArrowUpRight size={13} />
            </Link>
            <Link to={base + "/reports"}>
              财务月报 <ArrowUpRight size={13} />
            </Link>
            <Link to={base + "/broadcasts"}>
              上新触达 <ArrowUpRight size={13} />
            </Link>
          </div>
        </section>
      </div>

      {/* Full-Width Daily Revenue Breakdown */}
      <section className="a-panel a-daily-panel">
        <div className="a-panel-heading">
          <div>
            <h2>
              <CalendarDays size={18} />
              每日营业额明细
            </h2>
            <p>按北京时间（UTC+8）逐日汇总营业额、净利润、成交笔数与客单均价</p>
          </div>
          <div className="a-daily-summary">
            <span className="is-today">
              今日 <b>{yuan(d.today.revenue_cents)}</b>
            </span>
            {yesterday && (
              <span>
                昨日 <b>{yuan(yesterday.revenue_cents)}</b>
              </span>
            )}
            <span>
              日均 <b>{yuan(avgDailyRevenueCents)}</b>
            </span>
            {peakDay.revenue_cents > 0 && (
              <span>
                峰值 <b>{yuan(peakDay.revenue_cents)}</b>
                <small>{peakDay.date.slice(5).replace("-", "/")}</small>
              </span>
            )}
          </div>
        </div>
        <div className="a-table-wrap">
          <table className="a-daily-table">
            <thead>
              <tr>
                <th>日期</th>
                <th>每日营业额</th>
                <th>经营净利润</th>
                <th>成交笔数</th>
                <th>客单均价</th>
                <th>访客 UV / 浏览 PV</th>
              </tr>
            </thead>
            <tbody>
              {visibleDaily.map((day, idx) => {
                const isToday = day.date === d.today.date;
                const isYesterday = yesterday && day.date === yesterday.date;
                const ratio =
                  day.revenue_cents > 0
                    ? Math.max(
                        4,
                        Math.round((day.revenue_cents / maxDailyRevenue) * 100),
                      )
                    : 0;
                const dayAvg =
                  day.paid_orders > 0
                    ? Math.round(day.revenue_cents / day.paid_orders)
                    : 0;
                return (
                  <tr
                    key={day.date}
                    className={isToday ? "is-today-row" : undefined}
                  >
                    <td>
                      <div className="a-daily-date">
                        <strong>{day.date}</strong>
                        <span className="a-daily-weekday">
                          {formatDayWeekday(day.date)}
                        </span>
                        {isToday && (
                          <span className="a-day-badge is-today">今日</span>
                        )}
                        {!isToday && isYesterday && idx === 1 && (
                          <span className="a-day-badge">昨日</span>
                        )}
                      </div>
                    </td>
                    <td>
                      <div className="a-daily-rev-cell">
                        <strong
                          className={
                            day.revenue_cents > 0
                              ? "a-daily-rev-val"
                              : "a-daily-rev-zero"
                          }
                        >
                          {yuan(day.revenue_cents)}
                        </strong>
                        <span className="a-daily-bar" aria-hidden="true">
                          <i style={{ width: `${ratio}%` }} />
                        </span>
                      </div>
                    </td>
                    <td
                      className={
                        day.net_profit_cents > 0
                          ? "a-profit"
                          : day.net_profit_cents < 0
                            ? "a-negative"
                            : "a-daily-muted"
                      }
                    >
                      {yuan(day.net_profit_cents)}
                    </td>
                    <td>
                      <span
                        className={
                          day.paid_orders > 0
                            ? "a-daily-orders"
                            : "a-daily-muted"
                        }
                      >
                        {number(day.paid_orders)} 笔
                      </span>
                    </td>
                    <td className="a-daily-muted">
                      {day.paid_orders > 0 ? yuan(dayAvg) : "—"}
                    </td>
                    <td className="a-daily-muted">
                      {number(day.uv)} / {number(day.pv)}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
        {dailyDesc.length > 7 && (
          <div className="a-daily-footer">
            <button
              type="button"
              className="a-daily-toggle"
              onClick={() => setShowAllDays((v) => !v)}
            >
              {showAllDays ? (
                <>
                  收起明细 <ChevronUp size={15} />
                </>
              ) : (
                <>
                  展开全部 {dailyDesc.length} 天每日营业额{" "}
                  <ChevronDown size={15} />
                </>
              )}
            </button>
          </div>
        )}
      </section>

      {/* Bottom Grid: Recent Orders + Top Products with visual share bars */}
      <div className="a-bottom-grid">
        <section className="a-panel">
          <div className="a-panel-heading">
            <div>
              <h2>最近订单</h2>
              <p>小铺最新的 5 笔订单</p>
            </div>
            <Link className="a-text-link" to={base + "/orders"}>
              全部订单 <ArrowRight size={14} />
            </Link>
          </div>
          <RecentOrders orders={d.recent_orders} />
        </section>

        <section className="a-panel">
          <div className="a-panel-heading">
            <div>
              <h2>商品表现</h2>
              <p>按近 {d.days} 天成交金额排行</p>
            </div>
            <Link className="a-text-link" to={base + "/products"}>
              管理商品 <ArrowRight size={14} />
            </Link>
          </div>
          {sortedTopProducts.length ? (
            <div className="a-ranking a-ranking-bars">
              {sortedTopProducts.map((p, i) => {
                const sharePct = Math.max(
                  6,
                  Math.round((p.revenue_cents / maxProductRev) * 100),
                );
                return (
                  <div key={p.id} className="a-rank-row">
                    <b className={i === 0 ? "is-top" : undefined}>
                      {String(i + 1).padStart(2, "0")}
                    </b>
                    <span className="a-rank-body">
                      <span className="a-rank-title-row">
                        <strong>{p.name}</strong>
                        <strong className="a-rank-rev">
                          {yuan(p.revenue_cents)}
                        </strong>
                      </span>
                      <span className="a-rank-sub-row">
                        <small>已售 {p.quantity} 份</small>
                        <span className="a-rank-track" aria-hidden="true">
                          <i style={{ width: `${sharePct}%` }} />
                        </span>
                      </span>
                    </span>
                  </div>
                );
              })}
            </div>
          ) : (
            <Empty
              title="好商品，等着被发现"
              text="有成交后，这里会显示商品收入排名。"
            />
          )}
        </section>
      </div>

      <p className="a-data-time">
        数据更新于{" "}
        {new Date(d.updated_at).toLocaleTimeString("zh-CN", { hour12: false })}{" "}
        · 按支付时间统计，退款回溯原订单 · 金额单位 CNY
      </p>
    </>
  );
}
