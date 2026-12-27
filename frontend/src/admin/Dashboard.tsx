import { useState } from "react";
import { Link } from "react-router-dom";
import {
  ArrowDownToLine,
  ArrowRight,
  Banknote,
  ChartNoAxesCombined,
  ChevronDown,
  ChevronUp,
  Coins,
  Eye,
  ShoppingBag,
  Wallet,
  Package,
  Clock3,
  Mail,
  CalendarDays,
  ListChecks,
} from "lucide-react";
import {
  ResponsiveContainer,
  AreaChart,
  Area,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  BarChart,
  Bar,
} from "recharts";
import {
  useAdminQuery,
  orderNet,
  yuan,
  number,
  exportCSV,
  type DashboardData,
  type AdminOrder,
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

export default function Dashboard({ base }: { base: string }) {
  const [days, setDays] = useState(7);
  const [chart, setChart] = useState<"sales" | "traffic">("sales");
  const [showAllDays, setShowAllDays] = useState(false);
  const q = useAdminQuery<DashboardData>(`/dashboard?days=${days}`);
  if (q.loading && !q.data) return <Busy />;
  if (q.error) return <QueryError error={q.error} reload={q.reload} />;
  const d = q.data!;
  const dailyDesc = [...d.daily].reverse();
  const yesterday = dailyDesc.length > 1 ? dailyDesc[1] : undefined;
  const avgDailyRevenueCents = d.daily.length
    ? Math.round(d.revenue_cents / d.daily.length)
    : 0;
  const peakDay = d.daily.reduce(
    (best, cur) => (cur.revenue_cents > best.revenue_cents ? cur : best),
    d.today,
  );
  const maxDailyRevenue = Math.max(
    ...d.daily.map((x) => x.revenue_cents),
    1,
  );
  const todayVsYesterdayDiff =
    yesterday != null ? d.today.revenue_cents - yesterday.revenue_cents : null;
  const visibleDaily = showAllDays ? dailyDesc : dailyDesc.slice(0, 7);

  const metrics = [
    {
      label: "今日营业额",
      value: yuan(d.today.revenue_cents),
      icon: Banknote,
      meta: `今日 ${d.today.paid_orders} 笔成交 · 昨日 ${yuan(yesterday?.revenue_cents ?? 0)}`,
      color: "blue",
      featured: true,
      badge: "今日实时",
      delta:
        todayVsYesterdayDiff != null && (yesterday?.revenue_cents ?? 0) > 0
          ? {
              positive: todayVsYesterdayDiff >= 0,
              text: `${todayVsYesterdayDiff >= 0 ? "+" : "−"}${yuan(Math.abs(todayVsYesterdayDiff))}`,
            }
          : null,
    },
    {
      label: `近 ${d.days} 天营业额`,
      value: yuan(d.revenue_cents),
      icon: Wallet,
      meta: `日均营业额 ${yuan(avgDailyRevenueCents)}`,
      color: "blue",
    },
    {
      label: "经营净利润",
      value: yuan(d.net_profit_cents),
      icon: Coins,
      meta: `今日净利 ${yuan(d.today.net_profit_cents)} · 手续费 ${yuan(d.fee_cents)}`,
      color: "green",
    },
    {
      label: "成交订单",
      value: number(d.paid_orders),
      icon: ShoppingBag,
      meta: `今日 ${d.today.paid_orders} 笔 · 昨日 ${yesterday?.paid_orders ?? 0} 笔`,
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
        description="按所选周期查看收入、订单和待处理事项。"
      >
        <span className="a-period">
          <CalendarDays size={15} />
          <select
            aria-label="统计周期"
            value={days}
            onChange={(e) => setDays(Number(e.target.value))}
          >
            <option value={7}>最近 7 天</option>
            <option value={30}>最近 30 天</option>
            <option value={90}>最近 90 天</option>
          </select>
        </span>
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
      <div className="a-metrics a-metrics-5">
        {metrics.map((m) => (
          <article
            className={`a-metric${m.featured ? " a-metric-today" : ""}`}
            key={m.label}
          >
            <div>
              <span className="a-metric-label">
                {m.label}
                {m.badge && <em className="a-today-pill">{m.badge}</em>}
              </span>
              <i className={`a-icon-${m.color}`}>
                <m.icon size={18} />
              </i>
            </div>
            <strong
              className={
                m.label === "经营净利润" && d.net_profit_cents < 0
                  ? "a-negative"
                  : ""
              }
            >
              {m.value}
            </strong>
            <small className="a-metric-meta">
              <span>{m.meta}</span>
              {m.delta && (
                <em
                  className={
                    m.delta.positive ? "a-delta is-up" : "a-delta is-down"
                  }
                >
                  较昨日 {m.delta.text}
                </em>
              )}
            </small>
          </article>
        ))}
      </div>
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
                  ? "实收与经营净利润，按成交时间统计"
                  : "真实页面访问，按北京时间每日汇总"}
              </p>
            </div>
            <div className="a-segment">
              <button
                className={chart === "sales" ? "active" : ""}
                onClick={() => setChart("sales")}
              >
                收入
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
                  成交收入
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
                      name === "revenue_cents" ? "成交收入" : "经营净利润",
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
              <p>查看库存、待付款订单和通知</p>
            </div>
            <ListChecks size={23} aria-hidden="true" />
          </div>
          <Link to={base + "/stock"}>
            <i className="a-icon-amber">
              <Package size={18} />
            </i>
            <div>
              <strong>库存提醒</strong>
              <span>库存不超过 {d.stock_threshold ?? 5} 份的商品</span>
            </div>
            <b>{d.low_stock_products}</b>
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
            <b>{d.failed_notifications}</b>
            <ArrowRight size={14} />
          </Link>
          <div className="a-profit-note">
            <Coins size={18} />
            <p>
              示例：售价 ¥115 − 成本 ¥105
              <br />
              <strong>零手续费、零佣金时赚 ¥10</strong>
            </p>
            <Link to={base + "/products"}>
              设置成本 <ArrowRight size={13} />
            </Link>
          </div>
        </section>
      </div>
      <section className="a-panel a-daily-panel">
        <div className="a-panel-heading">
          <div>
            <h2>
              <CalendarDays size={18} />
              每日营业额
            </h2>
            <p>按北京时间（UTC+8）逐日汇总营业额、净利润、成交笔数与访客</p>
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
                          day.paid_orders > 0 ? "a-daily-orders" : "a-daily-muted"
                        }
                      >
                        {number(day.paid_orders)} 笔
                      </span>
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
              <p>按统计周期内的成交金额排序</p>
            </div>
          </div>
          {d.top_products.length ? (
            <div className="a-ranking">
              {[...d.top_products]
                .sort((a, b) => b.revenue_cents - a.revenue_cents)
                .slice(0, 5)
                .map((p, i) => (
                  <div key={p.id}>
                    <b>{String(i + 1).padStart(2, "0")}</b>
                    <span>
                      <strong>{p.name}</strong>
                      <small>已售 {p.quantity} 份</small>
                    </span>
                    <strong>{yuan(p.revenue_cents)}</strong>
                  </div>
                ))}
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
