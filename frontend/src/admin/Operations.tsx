import { useEffect, useState, type ClipboardEvent, type FormEvent, type ReactNode } from "react";
import {
  Plus,
  Download,
  RefreshCw,
  ShieldCheck,
  Database,
  Receipt,
  MessageCircle,
  PackageCheck,
  Cloud,
  Copy,
  Eye,
  EyeOff,
  KeyRound,
  Lock,
  Send,
  Zap,
  Clock,
  RotateCcw,
  XCircle,
} from "lucide-react";
import { useAccess } from "./access";
import { Modal } from "../components";
import {
  MAX_TICKET_IMAGES,
  TicketImageGallery,
  TicketImageUploader,
  extractClipboardImages,
  prepareTicketImageFile,
} from "../ticketImages";
import {
  adminApi,
  useAdminQuery,
  useAllProducts,
  yuan,
  toCents,
  exportCSV,
  type AdminProduct,
  type AgentRow,
  adminFetch,
} from "./api";
import {
  Banner,
  Busy,
  Empty,
  Field,
  PageHeading,
  QueryError,
  Status,
  shortDate,
} from "./ui";

type Props = { notify: (m: string) => void };
export function QueryPanel({
  loading,
  error,
  reload,
  children,
}: {
  loading: boolean;
  error: string;
  reload: () => void;
  children: ReactNode;
}) {
  return loading ? (
    <Busy />
  ) : error ? (
    <QueryError error={error} reload={reload} />
  ) : (
    <>{children}</>
  );
}
export function Metric({
  label,
  value,
  note,
}: {
  label: string;
  value: string;
  note?: string;
}) {
  return (
    <article className="a-metric">
      <div>
        <span>{label}</span>
      </div>
      <strong>{value}</strong>
      {note && <small>{note}</small>}
    </article>
  );
}
export function ActionDialog({
  title,
  description,
  fields,
  submit,
  onClose,
  label = "确认保存",
}: {
  title: string;
  description: string;
  fields: ReactNode;
  submit: () => Promise<void>;
  onClose: () => void;
  label?: string;
}) {
  const [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  async function save(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await submit();
      onClose();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <Modal
      title={title}
      onClose={() => {
        if (!busy) onClose();
      }}
    >
      <form className="a-editor" onSubmit={save}>
        <h2>{title}</h2>
        <p>{description}</p>
        {error && <Banner>{error}</Banner>}
        {fields}
        <div className="a-form-actions">
          <button
            type="button"
            className="a-button"
            disabled={busy}
            onClick={onClose}
          >
            取消
          </button>
          <button className="a-button primary" disabled={busy}>
            {busy ? "正在处理…" : label}
          </button>
        </div>
      </form>
    </Modal>
  );
}

type ReportOrder = {
  order_no: string;
  status: string;
  revenue_cents: number;
  cost_cents: number | null;
  fee_cents: number | null;
  commission_cents: number;
  refund_cents: number;
  net_profit_cents: number | null;
  fee_source: string;
  cost_source: string;
};
type Report = {
  month: string;
  revenue_cents: number;
  cost_cents: number;
  fee_cents: number;
  commission_cents: number;
  refund_cents: number;
  net_profit_cents: number;
  unknown_orders: number;
  estimated_orders: number;
  orders: ReportOrder[];
  basis: string;
};
export function Reports() {
  const [month, setMonth] = useState(() =>
    new Intl.DateTimeFormat("sv-SE", {
      timeZone: "Asia/Shanghai",
      year: "numeric",
      month: "2-digit",
    }).format(new Date()),
  );
  const q = useAdminQuery<Report>(`/reports?month=${month}`);
  const d = q.data;
  return (
    <>
      <PageHeading
        title="利润与月报"
        description="每一笔收入、成本和支出，都有清楚的来处。"
      >
        <input
          type="month"
          aria-label="报表月份"
          value={month}
          onChange={(e) => {
            if (e.target.value) setMonth(e.target.value);
          }}
        />
        <button
          className="a-button"
          disabled={!d || q.loading}
          onClick={() =>
            d &&
            exportCSV(`财务报表-${month}.csv`, [
              [
                "订单",
                "状态",
                "实收（分）",
                "成本（分）",
                "手续费（分）",
                "佣金（分）",
                "退款（分）",
                "经营净利润（分）",
                "成本依据",
                "手续费依据",
              ],
              ...d.orders.map((o) => [
                o.order_no,
                o.status,
                o.revenue_cents,
                o.cost_cents ?? "未知",
                o.fee_cents ?? "未知",
                o.commission_cents,
                o.refund_cents,
                o.net_profit_cents ?? "待补全",
                o.cost_source,
                o.fee_source,
              ]),
            ])
          }
        >
          <Download size={15} />
          导出月报
        </button>
      </PageHeading>
      <QueryPanel {...q}>
        {d && (
          <>
            {(d.unknown_orders > 0 || d.estimated_orders > 0) && (
              <Banner>
                {d.unknown_orders} 笔订单资料待补全，未计入净利润；
                {d.estimated_orders}{" "}
                笔使用商品成本或配置费率估算，可在订单详情补录实际手续费。
              </Banner>
            )}
            <div className="a-metrics">
              <Metric
                label="经营净利润"
                value={yuan(d.net_profit_cents)}
                note="已扣成本、手续费及佣金"
              />
              <Metric
                label="成交实收"
                value={yuan(d.revenue_cents)}
                note={`退款 ${yuan(d.refund_cents)}`}
              />
              <Metric label="商品成本" value={yuan(d.cost_cents)} />
              <Metric
                label="手续费 / 佣金"
                value={yuan(d.fee_cents)}
                note={`代理佣金 ${yuan(d.commission_cents)}`}
              />
            </div>
            <section className="a-panel">
              <div className="a-panel-heading">
                <div>
                  <h2>月度订单明细</h2>
                  <p>{d.basis}</p>
                </div>
              </div>
              {d.orders.length ? (
                <div className="a-table-wrap">
                  <table>
                    <thead>
                      <tr>
                        <th>订单</th>
                        <th>实收 / 退款</th>
                        <th>成本</th>
                        <th>手续费</th>
                        <th>佣金</th>
                        <th>净利润</th>
                      </tr>
                    </thead>
                    <tbody>
                      {d.orders.map((o) => (
                        <tr key={o.order_no}>
                          <td>
                            <strong>{o.order_no}</strong>
                            <Status value={o.status} />
                          </td>
                          <td>
                            {yuan(o.revenue_cents)}
                            <small>退款 {yuan(o.refund_cents)}</small>
                          </td>
                          <td>
                            {o.cost_cents == null
                              ? "待补全"
                              : yuan(o.cost_cents)}
                            <small>
                              {o.cost_source === "batch"
                                ? "批次成本"
                                : o.cost_source === "not_delivered"
                                  ? "未发货退款，无商品成本"
                                  : "商品成本快照"}
                            </small>
                          </td>
                          <td>
                            {o.fee_cents == null ? "待补全" : yuan(o.fee_cents)}
                            <small>
                              {o.fee_source === "actual"
                                ? "已核对"
                                : "按费率估算"}
                            </small>
                          </td>
                          <td>{yuan(o.commission_cents)}</td>
                          <td className="a-profit">
                            {o.net_profit_cents == null
                              ? "待补全"
                              : yuan(o.net_profit_cents)}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              ) : (
                <Empty title="本月还没有成交" />
              )}
            </section>
            <p className="a-hint">
              经营净利润尚未扣除税费、服务器及人工等经营费用。退款回溯原订单支付月份；手续费以渠道账单为准。
            </p>
          </>
        )}
      </QueryPanel>
    </>
  );
}

type Attempt = {
  id: number;
  order_no: string;
  gateway: string;
  provider_id: string;
  status: string;
  message: string;
  last_checked_at: string | null;
  created_at: string;
};
type Issue = {
  id: number;
  order_no: string;
  gateway: string;
  kind: string;
  status: string;
  message: string;
  reference: string;
};
type Refund = {
  id: number;
  order_no: string;
  status: string;
  amount_cents: number;
  reference: string;
  message: string;
  mode: string;
};
export function Reconciliation({ notify }: Props) {
  const q = useAdminQuery<{
    attempts: Attempt[];
    issues: Issue[];
    refunds: Refund[];
  }>("/payment-operations");
  const [busy, setBusy] = useState(0),
    [error, setError] = useState(""),
    [tab, setTab] = useState("attempts"),
    [issue, setIssue] = useState<Issue | null>(null),
    [note, setNote] = useState("");
  async function check(id: number) {
    setBusy(id);
    setError("");
    try {
      const msg = await adminApi<string>(`/reconcile/${id}`, {
        method: "POST",
      });
      notify(msg);
      q.reload();
    } catch (e) {
      setError((e as Error).message);
      q.reload();
    } finally {
      setBusy(0);
    }
  }
  const d = q.data;
  return (
    <>
      <PageHeading
        title="支付对账"
        description="核对渠道到账，及时发现漏单与重复付款。"
      >
        <button className="a-button" onClick={q.reload}>
          <RefreshCw size={15} />
          刷新记录
        </button>
      </PageHeading>
      {error && <Banner>{error}</Banner>}
      <div className="a-inline-note">
        <ShieldCheck size={19} />
        <p>
          Stripe、易支付、DujiaoPay 支持主动查询与漏单补发。BEpusdt
          使用已验签回调，异常时请核对渠道账单。未发货退款在订单详情处理；已发货退款请在售后处理页登记。
        </p>
      </div>
      <div className="a-tabs" role="group" aria-label="对账记录类型">
        {[
          ["attempts", "支付申请"],
          ["issues", "异常记录"],
          ["refunds", "退款记录"],
        ].map(([k, v]) => (
          <button
            key={k}
            aria-pressed={tab === k}
            className={tab === k ? "active" : ""}
            onClick={() => setTab(k)}
          >
            {v}
          </button>
        ))}
      </div>
      <section className="a-panel">
        <QueryPanel {...q}>
          {d &&
            (tab === "attempts" ? (
              d.attempts.length ? (
                <div className="a-table-wrap">
                  <table>
                    <thead>
                      <tr>
                        <th>订单 / 渠道</th>
                        <th>支付申请状态</th>
                        <th>最近核查</th>
                        <th>核查结果</th>
                        <th>操作</th>
                      </tr>
                    </thead>
                    <tbody>
                      {d.attempts.map((a) => (
                        <tr key={a.id}>
                          <td>
                            <strong>{a.order_no}</strong>
                            <small>
                              {a.gateway} · {shortDate(a.created_at)}
                            </small>
                          </td>
                          <td>
                            <Status value={a.status} />
                          </td>
                          <td>
                            {a.last_checked_at
                              ? shortDate(a.last_checked_at)
                              : "尚未核查"}
                          </td>
                          <td className="a-cell-wrap">
                            {a.message || "等待渠道确认"}
                          </td>
                          <td>
                            <button
                              className="a-table-button"
                              disabled={!!busy}
                              onClick={() => check(a.id)}
                            >
                              {busy === a.id ? "核查中…" : "核对渠道"}
                            </button>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              ) : (
                <Empty title="还没有支付申请" />
              )
            ) : tab === "issues" ? (
              d.issues.length ? (
                <div className="a-table-wrap">
                  <table>
                    <thead>
                      <tr>
                        <th>订单 / 渠道</th>
                        <th>异常类型</th>
                        <th>处理状态</th>
                        <th>说明</th>
                        <th>操作</th>
                      </tr>
                    </thead>
                    <tbody>
                      {d.issues.map((i) => (
                        <tr key={i.id}>
                          <td>
                            {i.order_no}
                            <small>{i.gateway}</small>
                          </td>
                          <td>
                            {{
                              duplicate: "重复收款",
                              mismatch: "金额不符",
                              callback_error: "回调异常",
                              recovered: "漏单已补",
                            }[i.kind] || i.kind}
                          </td>
                          <td>
                            <Status value={i.status} />
                          </td>
                          <td className="a-cell-wrap">{i.message}</td>
                          <td>
                            {i.status === "open" && (
                              <button
                                className="a-table-button"
                                onClick={() => {
                                  setIssue(i);
                                  setNote("");
                                }}
                              >
                                登记处理
                              </button>
                            )}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              ) : (
                <Empty title="暂时没有支付异常" />
              )
            ) : d.refunds.length ? (
              <div className="a-table-wrap">
                <table>
                  <thead>
                    <tr>
                      <th>订单</th>
                      <th>退款金额</th>
                      <th>状态</th>
                      <th>渠道凭证</th>
                      <th>说明</th>
                    </tr>
                  </thead>
                  <tbody>
                    {d.refunds.map((r) => (
                      <tr key={r.id}>
                        <td>
                          {r.order_no}
                          <small>
                            {r.mode === "manual"
                              ? "渠道退款登记"
                              : "Stripe API"}
                          </small>
                        </td>
                        <td>{yuan(r.amount_cents)}</td>
                        <td>
                          <Status value={r.status} />
                        </td>
                        <td>{r.reference || "等待渠道结果"}</td>
                        <td className="a-cell-wrap">{r.message}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : (
              <Empty title="还没有退款记录" />
            ))}
        </QueryPanel>
      </section>
      {issue && (
        <ActionDialog
          title="登记异常处理"
          description={`订单 ${issue.order_no}。请先核对渠道账单，处理说明会保存在异常记录中。`}
          onClose={() => setIssue(null)}
          fields={
            <Field label="处理说明">
              <textarea
                required
                minLength={4}
                maxLength={500}
                value={note}
                onChange={(e) => setNote(e.target.value)}
                rows={4}
              />
            </Field>
          }
          submit={async () => {
            await adminApi(`/payment-issues/${issue.id}/resolve`, {
              method: "POST",
              body: JSON.stringify({ note }),
            });
            q.reload();
            notify("处理记录已保存");
          }}
        />
      )}
    </>
  );
}

export function OrderFinance({
  order,
  reload,
}: {
  order: {
    order_no: string;
    status: string;
    fee_cents: number | null;
    fee_source: string;
    commission_cents: number;
    total_cents: number;
    pay_method: string;
    paid_at: string | null;
  };
  reload: () => void;
}) {
  const [fee, setFee] = useState(""),
    [refundNotice, setRefundNotice] = useState(""),
    [mode, setMode] = useState(""),
    [reason, setReason] = useState(""),
    [reference, setReference] = useState(""),
    [confirm, setConfirm] = useState(false),
    [editing, setEditing] = useState(false);
  if (!order.paid_at) return null;
  return (
    <>
      <h3>手续费与佣金</h3>
      {refundNotice && (
        <p className="a-inline-note" role="status">
          {refundNotice}
        </p>
      )}
      <div className="a-detail-line">
        <span>
          手续费 {order.fee_cents == null ? "待补全" : yuan(order.fee_cents)} ·{" "}
          {order.fee_source === "actual" ? "已核对" : "费率估算"}
        </span>
        <button
          className="a-table-button"
          onClick={() => {
            setFee(
              order.fee_cents == null ? "" : String(order.fee_cents / 100),
            );
            setEditing(true);
          }}
        >
          补录实际费用
        </button>
      </div>
      <div className="a-detail-line">
        <span>代理佣金</span>
        <strong>{yuan(order.commission_cents || 0)}</strong>
      </div>
      {["paid", "refunding"].includes(order.status) && (
        <div className="a-inline-note">
          <Receipt size={19} />
          <div>
            <p>未发货订单可全额退款 {yuan(order.total_cents)}。</p>
            <button
              className="a-table-button"
              onClick={() => {
                setMode(
                  ["stripe", "epay", "niuniupay", "cyberpay"].includes(order.pay_method)
                    ? order.pay_method
                    : "manual",
                );
                setConfirm(false);
                setReason("");
                setReference("");
              }}
            >
              {order.status === "refunding" ? "查询或继续退款" : "处理退款"}
            </button>
          </div>
        </div>
      )}
      {editing && (
        <ActionDialog
          title="补录实际手续费"
          description="请以渠道账单为准，费用为 0 时请明确填写 0。"
          onClose={() => setEditing(false)}
          fields={
            <Field label="实际手续费（元）">
              <input
                required
                type="number"
                min="0"
                step="0.01"
                value={fee}
                onChange={(e) => setFee(e.target.value)}
              />
            </Field>
          }
          submit={async () => {
            await adminApi(`/orders/${order.order_no}/fee`, {
              method: "PUT",
              body: JSON.stringify({ fee_cents: toCents(fee) }),
            });
            reload();
          }}
        />
      )}
      {!!mode && (
        <ActionDialog
          title="订单全额退款"
          description={`订单 ${order.order_no} · ${yuan(order.total_cents)}。退款期间会暂停发货。`}
          label={
            mode === "stripe"
              ? "确认提交 / 查询退款"
              : ["epay", "niuniupay", "cyberpay"].includes(mode)
                ? "确认提交原路退款"
                : "确认登记已退款"
          }
          onClose={() => setMode("")}
          fields={
            <>
              <Field label="退款方式">
                <select
                  value={mode}
                  onChange={(e) => {
                    setMode(e.target.value);
                    setConfirm(false);
                  }}
                >
                  {order.pay_method === "stripe" && (
                    <option value="stripe">Stripe 原路全额退款</option>
                  )}
                  {order.pay_method === "epay" && (
                    <option value="epay">易支付原路全额退款</option>
                  )}
                  {order.pay_method === "niuniupay" && <option value="niuniupay">牛牛支付原路全额退款</option>}
                  {order.pay_method === "cyberpay" && <option value="cyberpay">赛博支付原路全额退款</option>}
                  <option value="manual">已在渠道退款，登记凭证</option>
                </select>
              </Field>
              {["epay", "niuniupay", "cyberpay"].includes(mode) && (
                <p className="a-note">
                  仅支持未发货订单。渠道返回未确认时会暂停发货，请到商户后台核实后登记凭证，勿重复申请。
                </p>
              )}
              <Field label="退款原因">
                <textarea
                  required
                  minLength={2}
                  maxLength={500}
                  value={reason}
                  onChange={(e) => setReason(e.target.value)}
                  rows={3}
                />
              </Field>
              {mode === "manual" && (
                <Field label="渠道退款流水 / 凭证">
                  <input
                    required
                    minLength={4}
                    maxLength={200}
                    value={reference}
                    onChange={(e) => setReference(e.target.value)}
                  />
                </Field>
              )}
              <label className="a-check">
                <input
                  required
                  type="checkbox"
                  checked={confirm}
                  onChange={(e) => setConfirm(e.target.checked)}
                />
                {mode === "stripe"
                  ? "我确认提交全额退款；已有申请将查询或继续原申请"
                  : ["epay", "niuniupay", "cyberpay"].includes(mode)
                    ? `我确认向${mode === "niuniupay" ? "牛牛支付" : mode === "cyberpay" ? "赛博支付" : "易支付"}提交一次全额原路退款`
                    : "我确认已在渠道完成全额退款，并核对上述凭证"}
              </label>
            </>
          }
          submit={async () => {
            const result = await adminApi<{ message: string }>(
              `/orders/${order.order_no}/refund`,
              {
                method: "POST",
                body: JSON.stringify({ mode, reason, reference, confirm }),
              },
            );
            setRefundNotice(result.message);
            reload();
          }}
        />
      )}
    </>
  );
}

type Coupon = {
  id: number;
  code: string;
  type: string;
  value: number;
  min_amount_cents: number;
  start_at: string | null;
  end_at: string | null;
  total: number;
  used: number;
  enabled: boolean;
  product_ids: number[] | null;
};
export function Coupons({ notify }: Props) {
  const q = useAdminQuery<Coupon[]>("/coupons"),
    p = useAllProducts();
  const [edit, setEdit] = useState<Coupon | null | undefined>();
  return (
    <>
      <PageHeading
        title="优惠与营销"
        description="为顾客准备一点小惊喜，也让每次优惠有据可查。"
      >
        <button className="a-button primary" onClick={() => setEdit(null)}>
          <Plus size={16} />
          创建优惠券
        </button>
      </PageHeading>
      <section className="a-panel">
        <QueryPanel {...q}>
          {q.data?.length ? (
            <div className="a-table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>优惠码</th>
                    <th>优惠内容</th>
                    <th>适用商品</th>
                    <th>有效期</th>
                    <th>使用次数</th>
                    <th>状态</th>
                    <th>操作</th>
                  </tr>
                </thead>
                <tbody>
                  {q.data.map((c) => (
                    <tr key={c.id}>
                      <td>
                        <strong>{c.code}</strong>
                      </td>
                      <td>
                        {c.type === "fixed"
                          ? `减 ${yuan(c.value)}`
                          : `支付 ${c.value}%`}
                        <small>满 {yuan(c.min_amount_cents)} 可用</small>
                      </td>
                      <td>
                        {c.product_ids?.length
                          ? `${c.product_ids.length} 件指定商品`
                          : "全部商品"}
                      </td>
                      <td>
                        {c.start_at ? shortDate(c.start_at) : "即刻生效"}
                        <small>
                          至 {c.end_at ? shortDate(c.end_at) : "长期有效"}
                        </small>
                      </td>
                      <td>
                        {c.used} / {c.total || "不限"}
                      </td>
                      <td>
                        <Status
                          value={c.enabled ? "available" : "disabled"}
                          label={c.enabled ? "启用" : "停用"}
                        />
                      </td>
                      <td>
                        <button
                          className="a-table-button"
                          onClick={() => setEdit(c)}
                        >
                          编辑
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <Empty
              title="准备第一份优惠"
              text="支持满减、折扣、限时与指定商品，也可以批量生成不同优惠码。"
            />
          )}
        </QueryPanel>
      </section>
      {edit !== undefined && (
        <CouponEditor
          row={edit}
          products={p.data?.list || []}
          onClose={() => setEdit(undefined)}
          onSaved={() => {
            q.reload();
            notify("优惠券已保存");
          }}
        />
      )}
    </>
  );
}
function localDate(v: string | null | undefined) {
  if (!v) return "";
  const d = new Date(v);
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 16);
}
function CouponEditor({
  row,
  products,
  onClose,
  onSaved,
}: {
  row: Coupon | null;
  products: AdminProduct[];
  onClose: () => void;
  onSaved: () => void;
}) {
  const [code, setCode] = useState(row?.code || ""),
    [type, setType] = useState(row?.type || "fixed"),
    [value, setValue] = useState(
      row ? String(row.type === "fixed" ? row.value / 100 : row.value) : "",
    ),
    [min, setMin] = useState(String((row?.min_amount_cents || 0) / 100)),
    [start, setStart] = useState(localDate(row?.start_at)),
    [end, setEnd] = useState(localDate(row?.end_at)),
    [total, setTotal] = useState(row?.total || 0),
    [enabled, setEnabled] = useState(row?.enabled ?? true),
    [ids, setIds] = useState<number[]>(row?.product_ids || []),
    [count, setCount] = useState(1),
    [prefix, setPrefix] = useState("SHOP");
  const choices = [
    ...products,
    ...(row?.product_ids || [])
      .filter((id) => !products.some((p) => p.id === id))
      .map((id) => ({ id, name: `商品 #${id}` })),
  ];
  return (
    <ActionDialog
      title={row ? "编辑优惠券" : "创建优惠券"}
      description="折扣填写实际支付百分比，例如 90 代表九折。次数在创建订单时占用。"
      onClose={onClose}
      fields={
        <>
          {!row && (
            <div className="a-form-grid">
              <Field label="生成数量">
                <input
                  type="number"
                  min="1"
                  max="200"
                  required
                  value={count}
                  onChange={(e) => setCount(Number(e.target.value))}
                />
              </Field>
              {count > 1 ? (
                <Field label="优惠码前缀">
                  <input
                    maxLength={10}
                    pattern="[A-Za-z0-9_-]*"
                    value={prefix}
                    onChange={(e) => setPrefix(e.target.value)}
                  />
                </Field>
              ) : (
                <Field label="优惠码">
                  <input
                    required
                    minLength={3}
                    maxLength={32}
                    pattern="[A-Za-z0-9_-]{3,32}"
                    value={code}
                    onChange={(e) => setCode(e.target.value)}
                  />
                </Field>
              )}
            </div>
          )}
          <div className="a-form-grid">
            <Field label="优惠类型">
              <select
                value={type}
                onChange={(e) => {
                  setType(e.target.value);
                  setValue("");
                }}
              >
                <option value="fixed">固定减免（元）</option>
                <option value="percent">折扣（支付百分比）</option>
              </select>
            </Field>
            <Field
              label={type === "fixed" ? "减免金额（元）" : "支付百分比（1–99）"}
            >
              <input
                required
                type="number"
                min={type === "fixed" ? "0.01" : "1"}
                max={type === "percent" ? "99" : undefined}
                step={type === "fixed" ? "0.01" : "1"}
                value={value}
                onChange={(e) => setValue(e.target.value)}
              />
            </Field>
            <Field label="最低订单金额（元）">
              <input
                type="number"
                required
                min="0"
                step="0.01"
                value={min}
                onChange={(e) => setMin(e.target.value)}
              />
            </Field>
            <Field label="每个优惠码可用次数" hint="0 表示不限次数">
              <input
                type="number"
                required
                min="0"
                step="1"
                value={total}
                onChange={(e) => setTotal(Number(e.target.value))}
              />
            </Field>
            <Field label="开始时间（本地时间）">
              <input
                type="datetime-local"
                value={start}
                onChange={(e) => setStart(e.target.value)}
              />
            </Field>
            <Field label="结束时间（本地时间）">
              <input
                type="datetime-local"
                value={end}
                onChange={(e) => setEnd(e.target.value)}
              />
            </Field>
          </div>
          <fieldset className="a-choice-list">
            <legend>
              适用商品 <small>不勾选则全部可用</small>
            </legend>
            {choices.map((p) => (
              <label className="a-check" key={p.id}>
                <input
                  type="checkbox"
                  checked={ids.includes(p.id)}
                  onChange={(e) =>
                    setIds(
                      e.target.checked
                        ? [...ids, p.id]
                        : ids.filter((id) => id !== p.id),
                    )
                  }
                />
                {p.name}
              </label>
            ))}
          </fieldset>
          <label className="a-check">
            <input
              type="checkbox"
              checked={enabled}
              onChange={(e) => setEnabled(e.target.checked)}
            />
            启用优惠券
          </label>
        </>
      }
      submit={async () => {
        const template = {
          code,
          type,
          value: type === "fixed" ? toCents(value) : Number(value),
          min_amount_cents: toCents(min),
          start_at: start ? new Date(start).toISOString() : null,
          end_at: end ? new Date(end).toISOString() : null,
          total,
          enabled,
          product_ids: ids,
        };
        if (!row && count > 1) {
          const coupons = await adminApi<Coupon[]>("/coupons/batch", {
            method: "POST",
            body: JSON.stringify({ template, count, prefix }),
          });
          exportCSV("批量优惠码.csv", [
            ["优惠码"],
            ...coupons.map((c) => [c.code]),
          ]);
        } else {
          await adminApi(row ? `/coupons/${row.id}` : "/coupons", {
            method: row ? "PUT" : "POST",
            body: JSON.stringify(template),
          });
        }
        onSaved();
      }}
    />
  );
}

type Settlement = {
  id: number;
  agent_id: number;
  amount_cents: number;
  order_count: number;
  status: string;
  reference: string;
  paid_at: string | null;
  created_at: string;
};
export function Settlements({ notify }: Props) {
  const { can } = useAccess();
  const [cancelTarget, setCancelTarget] = useState<Settlement | null>(null);
  const q = useAdminQuery<Settlement[]>("/settlements"),
    a = useAdminQuery<AgentRow[]>("/agents");
  const [target, setTarget] = useState<Settlement | null>(null),
    [reference, setReference] = useState(""),
    [confirm, setConfirm] = useState(false),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(0),
    [passwordAgent, setPasswordAgent] = useState<AgentRow | null>(null),
    [password, setPassword] = useState("");
  async function create(id: number) {
    setBusy(id);
    setError("");
    try {
      await adminApi(`/agents/${id}/settlements`, { method: "POST" });
      notify("结算单已创建，佣金已锁定");
      q.reload();
      a.reload();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(0);
    }
  }
  return (
    <>
      <PageHeading
        title="代理结算"
        description="按等待期结算佣金，记录每一次伙伴收益。"
      >
        <a className="a-button" href="/agent" target="_blank" rel="noreferrer">
          打开代理工作台
        </a>
      </PageHeading>
      {error && <Banner>{error}</Banner>}
      <div className="a-inline-note">
        <Receipt size={20} />
        <p>
          仅已发货且超过结算等待期的订单可生成结算单。同一佣金只结算一次。请在外部实际转账后，登记真实打款流水。
        </p>
      </div>
      <section className="a-panel">
        <div className="a-panel-heading">
          <h2>伙伴佣金账户</h2>
        </div>
        <QueryPanel {...a}>
          {a.data?.length ? (
            <div className="a-table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>代理</th>
                    <th>佣金 / 等待期</th>
                    <th>可结算</th>
                    <th>等待期内</th>
                    <th>待打款 / 已打款</th>
                    <th>操作</th>
                  </tr>
                </thead>
                <tbody>
                  {a.data.map((r) => (
                    <tr key={r.agent.id}>
                      <td>
                        <strong>{r.agent.name}</strong>
                        <small>
                          {r.portal_enabled
                            ? "代理工作台已开启"
                            : "尚未设置代理密码"}
                        </small>
                      </td>
                      <td>
                        {r.agent.commission_bps / 100}%
                        <small>{r.agent.settlement_days} 天</small>
                      </td>
                      <td>{yuan(r.balance?.available_cents || 0)}</td>
                      <td>{yuan(r.balance?.pending_cents || 0)}</td>
                      <td>
                        {yuan(r.balance?.reserved_cents || 0)}
                        <small>已付 {yuan(r.balance?.paid_cents || 0)}</small>
                      </td>
                      <td>
                        <button
                          className="a-table-button"
                          disabled={!!busy || !r.balance?.available_cents}
                          onClick={() => create(r.agent.id)}
                        >
                          {busy === r.agent.id ? "生成中…" : "生成结算单"}
                        </button>
                        {can("agents.write") && (
                          <button
                            className="a-table-button"
                            onClick={() => {
                              setPasswordAgent(r);
                              setPassword("");
                            }}
                          >
                            设置代理密码
                          </button>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <Empty
              title="还没有合作代理"
              text="先在分销代理中添加伙伴、配置佣金比例。"
            />
          )}
        </QueryPanel>
      </section>
      <section className="a-panel a-section-gap">
        <div className="a-panel-heading">
          <h2>结算与打款记录</h2>
        </div>
        <QueryPanel {...q}>
          {q.data?.length ? (
            <div className="a-table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>结算单 / 代理</th>
                    <th>佣金金额</th>
                    <th>订单数</th>
                    <th>状态</th>
                    <th>打款凭证</th>
                    <th>操作</th>
                  </tr>
                </thead>
                <tbody>
                  {q.data.map((s) => (
                    <tr key={s.id}>
                      <td>
                        #{s.id} ·{" "}
                        {a.data?.find((r) => r.agent.id === s.agent_id)?.agent
                          .name || `代理 #${s.agent_id}`}
                        <small>{shortDate(s.created_at)}</small>
                      </td>
                      <td>{yuan(s.amount_cents)}</td>
                      <td>{s.order_count} 笔</td>
                      <td>
                        <Status
                          value={s.status}
                          label={
                            s.status === "paid"
                              ? "已打款"
                              : s.status === "canceled"
                                ? "已取消"
                                : "待打款"
                          }
                        />
                      </td>
                      <td>{s.reference || "尚未打款"}</td>
                      <td>
                        {s.status === "pending" && (
                          <>
                            <button
                              className="a-table-button"
                              onClick={() => {
                                setTarget(s);
                                setReference("");
                                setConfirm(false);
                              }}
                            >
                              登记打款
                            </button>
                            <button
                              className="a-table-button"
                              onClick={() => setCancelTarget(s)}
                            >
                              取消结算
                            </button>
                          </>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <Empty title="暂无结算记录" />
          )}
        </QueryPanel>
      </section>
      {cancelTarget && (
        <ActionDialog
          title="取消待打款结算"
          description="仅在尚未向代理打款时取消；取消后订单佣金会释放，可在处理售后后重新结算。"
          onClose={() => setCancelTarget(null)}
          fields={
            <p>
              结算单 #{cancelTarget.id} · {yuan(cancelTarget.amount_cents)}
            </p>
          }
          submit={async () => {
            await adminApi(`/settlements/${cancelTarget.id}/cancel`, {
              method: "POST",
            });
            q.reload();
            a.reload();
            notify("待打款结算已取消");
          }}
        />
      )}
      {target && (
        <ActionDialog
          title="登记已打款"
          description={`结算单 #${target.id}，金额 ${yuan(target.amount_cents)}。此操作登记支付结果，不会从网站自动转账。`}
          onClose={() => setTarget(null)}
          fields={
            <>
              <Field label="实际转账流水 / 凭证">
                <input
                  required
                  minLength={4}
                  maxLength={200}
                  value={reference}
                  onChange={(e) => setReference(e.target.value)}
                />
              </Field>
              <label className="a-check">
                <input
                  type="checkbox"
                  required
                  checked={confirm}
                  onChange={(e) => setConfirm(e.target.checked)}
                />
                我已完成转账，并核对收款方与金额
              </label>
            </>
          }
          submit={async () => {
            await adminApi(`/settlements/${target.id}/paid`, {
              method: "POST",
              body: JSON.stringify({ reference, confirm }),
            });
            q.reload();
            a.reload();
            notify("打款凭证已登记");
          }}
        />
      )}
      {passwordAgent && (
        <ActionDialog
          title="设置代理工作台密码"
          description={`代理 ${passwordAgent.agent.name} 使用代理码 ${passwordAgent.agent.code} 登录 /agent。改密会使旧登录失效。`}
          onClose={() => setPasswordAgent(null)}
          fields={
            <Field
              label="新的代理密码"
              hint="10–72 字节，请通过可信方式交给代理"
            >
              <input
                type="password"
                required
                minLength={10}
                maxLength={72}
                autoComplete="new-password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
            </Field>
          }
          submit={async () => {
            await adminApi(`/agents/${passwordAgent.agent.id}/password`, {
              method: "PUT",
              body: JSON.stringify({ password }),
            });
            a.reload();
            notify("代理密码已更新");
          }}
        />
      )}
    </>
  );
}

type StockAlert = {
  id: number;
  product_name: string;
  product_id: number;
  stock: number;
  threshold: number;
  status: string;
  notified: boolean;
  last_error: string;
};
type Batch = {
  id: number;
  batch_no: string;
  product_id: number;
  quantity: number;
  unit_cost_cents: number | null;
  note: string;
  created_at: string;
};
export function StockOperations({ notify }: Props) {
  const q = useAdminQuery<StockAlert[]>("/stock-alerts"),
    b = useAdminQuery<Batch[]>("/batches"),
    p = useAllProducts();
  const [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  return (
    <>
      <PageHeading
        title="库存预警与批次"
        description="成本随批次记录，补货后自动照顾等待中的订单。"
      >
        <button
          className="a-button"
          disabled={busy}
          onClick={async () => {
            setBusy(true);
            setError("");
            try {
              const r = await adminApi<{ delivered: number }>("/auto-deliver", {
                method: "POST",
              });
              notify(`本次完成 ${r.delivered} 笔补发`);
              q.reload();
            } catch (e) {
              setError((e as Error).message);
            } finally {
              setBusy(false);
            }
          }}
        >
          <PackageCheck size={16} />
          {busy ? "检查中…" : "检查待补发订单"}
        </button>
      </PageHeading>
      {error && <Banner>{error}</Banner>}
      <section className="a-panel">
        <div className="a-panel-heading">
          <h2>库存预警</h2>
          <p>每分钟检查；补货恢复后自动解除，下次不足时重新提醒。</p>
        </div>
        <QueryPanel {...q}>
          {q.data?.length ? (
            <div className="a-table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>商品</th>
                    <th>可售库存 / 预警线</th>
                    <th>状态</th>
                    <th>邮件提醒</th>
                  </tr>
                </thead>
                <tbody>
                  {q.data.map((a) => (
                    <tr key={a.id}>
                      <td>{a.product_name}</td>
                      <td>
                        {a.stock} / {a.threshold}
                      </td>
                      <td>
                        <Status
                          value={a.status}
                          label={a.status === "open" ? "库存偏低" : "已恢复"}
                        />
                      </td>
                      <td className="a-cell-wrap">
                        {a.notified
                          ? "已通知"
                          : a.last_error || "未发送（请在运维设置启用）"}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <Empty title="库存状态良好" />
          )}
        </QueryPanel>
      </section>
      <section className="a-panel a-section-gap">
        <div className="a-panel-heading">
          <h2>采购批次</h2>
          <p>
            在「卡密库存 →
            批量导入」中填写批次单张成本。历史未记录成本的批次不会凭空估算。
          </p>
        </div>
        <QueryPanel {...b}>
          {b.data?.length ? (
            <div className="a-table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>批次 / 时间</th>
                    <th>商品</th>
                    <th>数量</th>
                    <th>单张成本</th>
                    <th>备注</th>
                  </tr>
                </thead>
                <tbody>
                  {b.data.map((x) => (
                    <tr key={x.id}>
                      <td>
                        {x.batch_no}
                        <small>{shortDate(x.created_at)}</small>
                      </td>
                      <td>
                        {p.data?.list.find((p) => p.id === x.product_id)
                          ?.name || `商品 #${x.product_id}`}
                      </td>
                      <td>{x.quantity}</td>
                      <td>
                        {x.unit_cost_cents == null
                          ? "未记录"
                          : yuan(x.unit_cost_cents)}
                      </td>
                      <td className="a-cell-wrap">{x.note || "—"}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <Empty
              title="还没有采购批次"
              text="下一次导入卡密时可同时记录成本。"
            />
          )}
        </QueryPanel>
      </section>
    </>
  );
}

type Backup = {
  id: number;
  filename: string;
  sha256: string;
  size: number;
  kind: string;
  offsite_status?: string;
  offsite_detail?: string;
  created_at: string;
};

function generatePassphrase(): string {
  const alphabet =
    "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%^&*-_";
  const bytes = new Uint8Array(28);
  crypto.getRandomValues(bytes);
  return Array.from(bytes, (b) => alphabet[b % alphabet.length]).join("");
}

function OffsiteBackupPanel({
  saved,
  onSaved,
  notify,
}: {
  saved: Record<string, string>;
  onSaved: () => void;
  notify: (m: string) => void;
}) {
  const [passphrase, setPassphrase] = useState("");
  const [showPass, setShowPass] = useState(false);

  const [s3Enabled, setS3Enabled] = useState(
    saved.backup_s3_enabled === "true",
  );
  const [s3Endpoint, setS3Endpoint] = useState(saved.backup_s3_endpoint || "");
  const [s3Region, setS3Region] = useState(saved.backup_s3_region || "auto");
  const [s3Bucket, setS3Bucket] = useState(saved.backup_s3_bucket || "");
  const [s3Prefix, setS3Prefix] = useState(saved.backup_s3_prefix || "");
  const [s3AccessID, setS3AccessID] = useState(saved.backup_s3_access_id || "");
  const [s3SecretKey, setS3SecretKey] = useState("");

  const [tgEnabled, setTgEnabled] = useState(
    saved.backup_tg_enabled === "true",
  );
  const [tgBotToken, setTgBotToken] = useState("");
  const [tgChatID, setTgChatID] = useState(saved.backup_tg_chat_id || "");

  const [saving, setSaving] = useState(false);
  const [saveErr, setSaveErr] = useState("");
  const [s3Testing, setS3Testing] = useState(false);
  const [s3Result, setS3Result] = useState<{
    ok: boolean;
    message: string;
  } | null>(null);
  const [tgTesting, setTgTesting] = useState(false);
  const [tgResult, setTgResult] = useState<{
    ok: boolean;
    message: string;
  } | null>(null);

  useEffect(() => {
    setS3Enabled(saved.backup_s3_enabled === "true");
    setS3Endpoint(saved.backup_s3_endpoint || "");
    setS3Region(saved.backup_s3_region || "auto");
    setS3Bucket(saved.backup_s3_bucket || "");
    setS3Prefix(saved.backup_s3_prefix || "");
    setS3AccessID(saved.backup_s3_access_id || "");
    setTgEnabled(saved.backup_tg_enabled === "true");
    setTgChatID(saved.backup_tg_chat_id || "");
  }, [saved]);

  const hasSavedPass = Boolean(saved.backup_passphrase);
  const hasSavedS3Secret = Boolean(saved.backup_s3_secret_key);
  const hasSavedTgToken = Boolean(
    saved.backup_tg_bot_token || saved.tg_channel_bot_token,
  );

  async function saveOffsite(e: FormEvent) {
    e.preventDefault();
    if (saving) return;
    setSaving(true);
    setSaveErr("");
    try {
      const payload: Record<string, string> = {
        backup_s3_enabled: String(s3Enabled),
        backup_s3_endpoint: s3Endpoint.trim(),
        backup_s3_region: (s3Region.trim() || "auto").toLowerCase(),
        backup_s3_bucket: s3Bucket.trim(),
        backup_s3_prefix: s3Prefix.trim(),
        backup_s3_access_id: s3AccessID.trim(),
        backup_tg_enabled: String(tgEnabled),
        backup_tg_chat_id: tgChatID.trim(),
      };
      if (passphrase.trim()) {
        payload.backup_passphrase = passphrase.trim();
      }
      if (s3SecretKey.trim()) {
        payload.backup_s3_secret_key = s3SecretKey.trim();
      }
      if (tgBotToken.trim()) {
        payload.backup_tg_bot_token = tgBotToken.trim();
      }
      await adminApi("/settings", {
        method: "PUT",
        body: JSON.stringify(payload),
      });
      setPassphrase("");
      setS3SecretKey("");
      setTgBotToken("");
      onSaved();
      notify("异地加密备份配置已保存");
    } catch (err) {
      setSaveErr((err as Error).message);
    } finally {
      setSaving(false);
    }
  }

  async function testS3() {
    if (s3Testing) return;
    setS3Testing(true);
    setS3Result(null);
    try {
      const res = await adminApi<{ message: string }>("/backups/test-s3", {
        method: "POST",
        body: JSON.stringify({
          backup_s3_endpoint: s3Endpoint.trim(),
          backup_s3_region: (s3Region.trim() || "auto").toLowerCase(),
          backup_s3_bucket: s3Bucket.trim(),
          backup_s3_prefix: s3Prefix.trim(),
          backup_s3_access_id: s3AccessID.trim(),
          backup_s3_secret_key: s3SecretKey.trim(),
        }),
      });
      setS3Result({ ok: true, message: res.message });
    } catch (err) {
      setS3Result({ ok: false, message: (err as Error).message });
    } finally {
      setS3Testing(false);
    }
  }

  async function testTelegram() {
    if (tgTesting) return;
    setTgTesting(true);
    setTgResult(null);
    try {
      const res = await adminApi<{ message: string }>(
        "/backups/test-telegram",
        {
          method: "POST",
          body: JSON.stringify({
            backup_tg_bot_token: tgBotToken.trim(),
            backup_tg_chat_id: tgChatID.trim(),
          }),
        },
      );
      setTgResult({ ok: true, message: res.message });
    } catch (err) {
      setTgResult({ ok: false, message: (err as Error).message });
    } finally {
      setTgTesting(false);
    }
  }

  async function copyText(text: string, label: string) {
    try {
      await navigator.clipboard.writeText(text);
      notify(`已复制${label}`);
    } catch {
      notify("复制失败，请手动选中复制");
    }
  }

  return (
    <section className="a-panel a-offsite-panel">
      <div className="a-panel-heading">
        <div>
          <h2>异地加密容灾备份（Cloudflare R2 / S3 / 私密 Telegram）</h2>
          <p>
            开启后，每次点击「立即备份」或触发自动定时备份，都会在本地使用
            AES-256-PBKDF2 加密并通过自检后再上传至异地，绝不外发明文数据库。
          </p>
        </div>
      </div>

      <form className="a-offsite-form" onSubmit={saveOffsite}>
        {saveErr && <Banner>{saveErr}</Banner>}

        {/* 1. Encryption Passphrase */}
        <div className="a-offsite-card">
          <div className="a-offsite-card-head">
            <div className="a-offsite-card-title">
              <Lock size={16} />
              <strong>第一步：设置 AES-256 备份加密口令（必填）</strong>
              {hasSavedPass ? (
                <span className="a-redeem-badge is-ok">已保存加密口令</span>
              ) : (
                <span className="a-redeem-badge is-warn">尚未设置</span>
              )}
            </div>
            <div className="a-offsite-card-actions">
              <button
                type="button"
                className="a-table-button"
                onClick={() => {
                  const next = generatePassphrase();
                  setPassphrase(next);
                  setShowPass(true);
                  notify("已生成 28 位随机强口令，请务必先复制离线保管再保存");
                }}
              >
                <KeyRound size={13} />
                生成强口令
              </button>
              {passphrase && (
                <button
                  type="button"
                  className="a-table-button"
                  onClick={() => void copyText(passphrase, "加密口令")}
                >
                  <Copy size={13} />
                  复制口令
                </button>
              )}
            </div>
          </div>
          <Field
            label="备份加密口令"
            hint={
              hasSavedPass
                ? "数据库已加密保存当前口令；留空则沿用原口令，输入新值可更换。请务必离线妥善保管，遗失将无法解密异地归档！"
                : "至少 8 位字符（建议点击右上角生成强口令并离线抄录/存入密码管理器）。"
            }
          >
            <div className="a-pass-input-wrap">
              <input
                type={showPass ? "text" : "password"}
                maxLength={256}
                autoComplete="new-password"
                placeholder={
                  hasSavedPass
                    ? "已保存（********），留空沿用当前口令"
                    : "请输入至少 8 位的强加密口令"
                }
                value={passphrase}
                onChange={(e) => setPassphrase(e.target.value)}
              />
              <button
                type="button"
                className="a-icon-toggle"
                aria-label={showPass ? "隐藏口令" : "显示口令"}
                onClick={() => setShowPass((v) => !v)}
              >
                {showPass ? <EyeOff size={16} /> : <Eye size={16} />}
              </button>
            </div>
          </Field>
        </div>

        {/* 2. Cloudflare R2 / S3 */}
        <div className="a-offsite-card">
          <div className="a-offsite-card-head">
            <div className="a-offsite-card-title">
              <Cloud size={16} />
              <strong>方式一：Cloudflare R2 / S3 兼容对象存储（推荐）</strong>
            </div>
            <label className="a-check">
              <input
                type="checkbox"
                checked={s3Enabled}
                onChange={(e) => setS3Enabled(e.target.checked)}
              />
              启用 R2 / S3 自动上传
            </label>
          </div>
          <div className="a-form-grid">
            <Field
              label="Endpoint 地址"
              hint="Cloudflare R2 填 https://<AccountID>.r2.cloudflarestorage.com"
            >
              <input
                type="url"
                placeholder="https://xxxx.r2.cloudflarestorage.com"
                value={s3Endpoint}
                onChange={(e) => setS3Endpoint(e.target.value)}
              />
            </Field>
            <Field
              label="Region"
              hint="Cloudflare R2 填 auto；AWS S3 填如 us-east-1"
            >
              <input
                placeholder="auto"
                value={s3Region}
                onChange={(e) => setS3Region(e.target.value)}
              />
            </Field>
            <Field
              label="Bucket 名称"
              hint="仅支持小写字母、数字、点或短横线"
            >
              <input
                placeholder="wybo-backups"
                value={s3Bucket}
                onChange={(e) => setS3Bucket(e.target.value)}
              />
            </Field>
            <Field label="目录前缀（选填）" hint="例如 prod/popopu">
              <input
                maxLength={128}
                placeholder="prod"
                value={s3Prefix}
                onChange={(e) => setS3Prefix(e.target.value)}
              />
            </Field>
            <Field label="Access Key ID">
              <input
                autoComplete="off"
                placeholder="R2 / S3 Access Key ID"
                value={s3AccessID}
                onChange={(e) => setS3AccessID(e.target.value)}
              />
            </Field>
            <Field
              label="Secret Access Key"
              hint={
                hasSavedS3Secret
                  ? "已加密保存（********）；留空沿用当前密钥"
                  : "填写后将加密存储，界面不再明文回显"
              }
            >
              <input
                type="password"
                autoComplete="new-password"
                placeholder={
                  hasSavedS3Secret
                    ? "已保存（********），留空沿用"
                    : "R2 / S3 Secret Access Key"
                }
                value={s3SecretKey}
                onChange={(e) => setS3SecretKey(e.target.value)}
              />
            </Field>
          </div>
          <div className="a-offsite-test-row">
            <button
              type="button"
              className="a-button"
              disabled={s3Testing || saving}
              onClick={() => void testS3()}
            >
              <Zap size={14} />
              {s3Testing ? "正在测试签名写入与清理…" : "测试 R2 / S3 连接"}
            </button>
            <span className="a-muted-small">
              直接按当前输入测试真实签名写入并自动清理测试对象，无需先保存即可验证。
            </span>
          </div>
          {s3Result && (
            <Banner success={s3Result.ok}>{s3Result.message}</Banner>
          )}
        </div>

        {/* 3. Private Telegram Channel */}
        <div className="a-offsite-card">
          <div className="a-offsite-card-head">
            <div className="a-offsite-card-title">
              <Send size={16} />
              <strong>方式二：私密 Telegram 频道 / 对话加密推送</strong>
            </div>
            <label className="a-check">
              <input
                type="checkbox"
                checked={tgEnabled}
                onChange={(e) => setTgEnabled(e.target.checked)}
              />
              启用私密 Telegram 推送
            </label>
          </div>
          <div className="a-form-grid">
            <Field
              label="备份专用 Bot Token（选填）"
              hint={
                hasSavedTgToken
                  ? "已保存或可留空自动复用「站点设置」中的上新频道 Bot Token"
                  : "通过 @BotFather 获取；保存后加密隐藏"
              }
            >
              <input
                type="password"
                autoComplete="new-password"
                placeholder={
                  saved.backup_tg_bot_token
                    ? "已保存（********），留空沿用"
                    : saved.tg_channel_bot_token
                      ? "留空将自动复用上新频道 Bot Token"
                      : "123456:ABC..."
                }
                value={tgBotToken}
                onChange={(e) => setTgBotToken(e.target.value)}
              />
            </Field>
            <Field
              label="私密存档频道 / 私聊 Chat ID"
              hint="仅填个人私聊数字 ID 或私有存档频道 ID（-100 开头）；系统会自动拦截公开客户频道 ID。单文件上限 48 MB。"
            >
              <input
                maxLength={128}
                placeholder="-1001234567890"
                value={tgChatID}
                onChange={(e) => setTgChatID(e.target.value)}
              />
            </Field>
          </div>
          <div className="a-offsite-test-row">
            <button
              type="button"
              className="a-button"
              disabled={tgTesting || saving}
              onClick={() => void testTelegram()}
            >
              <Send size={14} />
              {tgTesting ? "正在发送连通测试…" : "测试 Telegram 备份连接"}
            </button>
            <span className="a-muted-small">
              向目标私密频道发送一条连通测试消息以确认 Bot 权限。
            </span>
          </div>
          {tgResult && (
            <Banner success={tgResult.ok}>{tgResult.message}</Banner>
          )}
        </div>

        <div className="a-offsite-footer-bar">
          <div className="a-offsite-decrypt-hint">
            <span>异地文件解密命令：</span>
            <code>
              openssl enc -d -aes-256-cbc -pbkdf2 -iter 200000 -in 备份名.gz.enc | gunzip &gt; wybo.dump
            </code>
          </div>
          <button
            type="submit"
            className="a-button primary"
            disabled={saving}
          >
            <ShieldCheck size={15} />
            {saving ? "保存中…" : "保存异地备份配置"}
          </button>
        </div>
      </form>
    </section>
  );
}
type Audit = {
  id: number;
  actor_id: number;
  action: string;
  target: string;
  result: number;
  created_at: string;
};
export function Maintenance({ notify }: Props) {
  const [tab, setTab] = useState("backup"),
    [page, setPage] = useState(1),
    [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [restore, setRestore] = useState<{
      command: string;
      instruction: string;
      sha256: string;
    } | null>(null);
  const b = useAdminQuery<Backup[]>("/backups"),
    a = useAdminQuery<{ list: Audit[]; total: number }>(
      `/audit-logs?page=${page}`,
    ),
    s = useAdminQuery<Record<string, string>>("/settings");
  const [hours, setHours] = useState<string | null>(null),
    [threshold, setThreshold] = useState<string | null>(null),
    [email, setEmail] = useState<boolean | null>(null),
    [reconcile, setReconcile] = useState<boolean | null>(null);
  async function run(fn: () => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      await fn();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function download(id: number) {
    const res = await adminFetch(`/backups/${id}/download`);
    if (!res.ok || res.headers.get("Content-Type")?.includes("json"))
      throw new Error("备份下载失败，请重新登录或核查备份");
    const blob = await res.blob(),
      url = URL.createObjectURL(blob),
      link = document.createElement("a");
    link.href = url;
    link.download = b.data?.find((x) => x.id === id)?.filename || "wybo.db";
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
  return (
    <>
      <PageHeading
        title="日志与运维"
        description="记录关键操作，给小铺的数据留一份安心。"
      />
      <div className="a-tabs" role="group" aria-label="运维功能">
        {[
          ["backup", "数据备份"],
          ["audit", "操作日志"],
          ["settings", "自动任务设置"],
        ].map(([k, v]) => (
          <button
            key={k}
            aria-pressed={tab === k}
            className={tab === k ? "active" : ""}
            onClick={() => setTab(k)}
          >
            {v}
          </button>
        ))}
      </div>
      {error && <Banner>{error}</Banner>}
      {tab === "backup" && (
        <>
          <div className="a-inline-note">
            <Database size={19} />
            <p>
              支持 PostgreSQL（<code>pg_dump</code>）与 SQLite 一致性快照。开启下方异地加密配置后，每次手动或定时备份都会自动经
              AES-256 加密并同步至 Cloudflare R2 / S3 或私密 Telegram 存档频道。
            </p>
          </div>
          <section className="a-panel">
            <div className="a-panel-heading">
              <h2>数据库快照</h2>
              <button
                className="a-button primary"
                disabled={busy}
                onClick={() =>
                  run(async () => {
                    const created = await adminApi<Backup>("/backups", {
                      method: "POST",
                      signal: AbortSignal.timeout(120000),
                    });
                    b.reload();
                    notify(
                      created.offsite_status === "synced"
                        ? `备份已创建并同步异地：${created.offsite_detail}`
                        : created.offsite_status === "partial" ||
                            created.offsite_status === "failed"
                          ? `本地备份已创建，异地同步异常：${created.offsite_detail}`
                          : "一致性备份已创建",
                    );
                  })
                }
              >
                <Plus size={15} />
                {busy ? "备份与加密同步中…" : "立即备份"}
              </button>
            </div>
            <QueryPanel {...b}>
              {b.data?.length ? (
                <div className="a-table-wrap">
                  <table>
                    <thead>
                      <tr>
                        <th>备份 / 时间</th>
                        <th>大小</th>
                        <th>来源</th>
                        <th>异地加密同步</th>
                        <th>操作</th>
                      </tr>
                    </thead>
                    <tbody>
                      {b.data.map((x) => (
                        <tr key={x.id}>
                          <td className="a-cell-wrap">
                            <strong>{x.filename}</strong>
                            <small>{shortDate(x.created_at)}</small>
                          </td>
                          <td>{(x.size / 1024 / 1024).toFixed(2)} MB</td>
                          <td>
                            {x.kind === "scheduled" ? "自动备份" : "手动备份"}
                          </td>
                          <td className="a-cell-wrap">
                            {x.offsite_status === "synced" ? (
                              <span className="a-redeem-badge is-ok">已同步</span>
                            ) : x.offsite_status === "partial" ? (
                              <span className="a-redeem-badge is-warn">部分成功</span>
                            ) : x.offsite_status === "failed" ? (
                              <span className="a-redeem-badge is-danger">同步失败</span>
                            ) : (
                              <span className="a-redeem-badge is-neutral">仅本地</span>
                            )}
                            {x.offsite_detail && (
                              <div className="a-muted-small">{x.offsite_detail}</div>
                            )}
                          </td>
                          <td>
                            <button
                              className="a-table-button"
                              disabled={busy}
                              onClick={() => run(() => download(x.id))}
                            >
                              下载
                            </button>
                            <button
                              className="a-table-button"
                              disabled={busy}
                              onClick={() =>
                                run(async () =>
                                  setRestore(
                                    await adminApi(
                                      `/backups/${x.id}/prepare-restore`,
                                      { method: "POST" },
                                    ),
                                  ),
                                )
                              }
                            >
                              恢复指引
                            </button>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              ) : (
                <Empty
                  title="创建第一份备份"
                  text="也可以在自动任务设置中启用定时备份。"
                />
              )}
            </QueryPanel>
          </section>
          <QueryPanel {...s}>
            {s.data && (
              <OffsiteBackupPanel
                saved={s.data}
                onSaved={s.reload}
                notify={notify}
              />
            )}
          </QueryPanel>
        </>
      )}
      {tab === "audit" && (
        <section className="a-panel">
          <div className="a-panel-heading">
            <h2>操作日志</h2>
            <p>记录操作人、接口、对象与结果，不记录密码、卡密或请求正文。</p>
          </div>
          <QueryPanel {...a}>
            {a.data?.list.length ? (
              <div className="a-table-wrap">
                <table>
                  <thead>
                    <tr>
                      <th>时间</th>
                      <th>操作人</th>
                      <th>操作</th>
                      <th>对象</th>
                      <th>HTTP 结果</th>
                    </tr>
                  </thead>
                  <tbody>
                    {a.data.list.map((x) => (
                      <tr key={x.id}>
                        <td>{shortDate(x.created_at)}</td>
                        <td>
                          {x.actor_id ? `管理员 #${x.actor_id}` : "系统任务"}
                        </td>
                        <td>
                          <code>{x.action}</code>
                        </td>
                        <td className="a-cell-wrap">{x.target || "—"}</td>
                        <td>{x.result}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : (
              <Empty title="还没有操作日志" />
            )}
          </QueryPanel>
          <div className="a-table-footer">
            <span>共 {a.data?.total || 0} 条</span>
            <div className="a-pagination">
              <button
                className="a-button"
                disabled={page <= 1}
                onClick={() => setPage(page - 1)}
              >
                上一页
              </button>
              <button
                className="a-button"
                disabled={page * 30 >= (a.data?.total || 0)}
                onClick={() => setPage(page + 1)}
              >
                下一页
              </button>
            </div>
          </div>
        </section>
      )}
      {tab === "settings" && (
        <section className="a-panel a-ops-form">
          <QueryPanel {...s}>
            {s.data && (
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  run(async () => {
                    await adminApi("/settings", {
                      method: "PUT",
                      body: JSON.stringify({
                        backup_interval_hours:
                          hours ?? s.data!.backup_interval_hours ?? "0",
                        stock_threshold:
                          threshold ?? s.data!.stock_threshold ?? "5",
                        stock_alert_email: String(
                          email ?? s.data!.stock_alert_email === "true",
                        ),
                        reconcile_enabled: String(
                          reconcile ?? s.data!.reconcile_enabled === "true",
                        ),
                      }),
                    });
                    s.reload();
                    notify("自动任务设置已保存");
                  });
                }}
              >
                <h2>自动任务设置</h2>
                <div className="a-form-grid">
                  <Field
                    label="自动备份间隔（小时）"
                    hint="0 关闭；1–720 小时。服务运行时生效，备份保存在服务器。"
                  >
                    <input
                      required
                      type="number"
                      min="0"
                      max="720"
                      value={hours ?? s.data.backup_interval_hours ?? "0"}
                      onChange={(e) => setHours(e.target.value)}
                    />
                  </Field>
                  <Field label="库存预警线（张）">
                    <input
                      required
                      type="number"
                      min="0"
                      max="10000"
                      value={threshold ?? s.data.stock_threshold ?? "5"}
                      onChange={(e) => setThreshold(e.target.value)}
                    />
                  </Field>
                </div>
                <label className="a-check">
                  <input
                    type="checkbox"
                    checked={email ?? s.data.stock_alert_email === "true"}
                    onChange={(e) => setEmail(e.target.checked)}
                  />
                  低库存邮件提醒（需配置 Resend 与商家接收邮箱）
                </label>
                <label className="a-check">
                  <input
                    type="checkbox"
                    checked={reconcile ?? s.data.reconcile_enabled === "true"}
                    onChange={(e) => setReconcile(e.target.checked)}
                  />
                  自动核对近 72 小时的支付申请（每 5 分钟重查）
                </label>
                <div className="a-form-actions">
                  <button className="a-button primary" disabled={busy}>
                    {busy ? "保存中…" : "保存自动任务"}
                  </button>
                </div>
              </form>
            )}
          </QueryPanel>
        </section>
      )}
      {restore && (
        <Modal title="数据库恢复指引" onClose={() => setRestore(null)}>
          <div className="a-editor">
            <h2>恢复数据库</h2>
            <p>{restore.instruction}</p>
            <h3>在 backend 目录运行</h3>
            <pre className="a-secret">{restore.command}</pre>
            <h3>校验值 SHA256</h3>
            <code className="a-break">{restore.sha256}</code>
            <Banner>
              请同时保留当前
              JWT_SECRET。恢复会回退订单、卡密和后台设置，请在维护期间操作。
            </Banner>
            <button className="a-button" onClick={() => setRestore(null)}>
              知道了
            </button>
          </div>
        </Modal>
      )}
    </>
  );
}

type Ticket = {
  id: number;
  number: string;
  order_no: string;
  subject: string;
  status: string;
  created_at: string;
  updated_at: string;
};
type Message = {
  id: number;
  author: string;
  content: string;
  images?: string[];
  internal: boolean;
  created_at: string;
};
type TicketAutoCloseSettings = {
  auto_close_hours: number;
  auto_close_scope: "waiting" | "waiting_resolved" | "all_active" | string;
};
const ticketScopeLabels: Record<string, string> = {
  waiting: "等待顾客回复",
  waiting_resolved: "等待回复 / 已解决",
  all_active: "全部未关闭工单",
};
export function Tickets({ notify }: Props) {
  const q = useAdminQuery<Ticket[]>("/tickets");
  const cfg = useAdminQuery<TicketAutoCloseSettings>("/tickets/settings");
  const [number, setNumber] = useState("");
  const [filter, setFilter] = useState<string>("all");
  const [showSettings, setShowSettings] = useState(false);
  const [cleaning, setCleaning] = useState(false);
  const [actionBusy, setActionBusy] = useState("");
  const [actionError, setActionError] = useState("");
  useEffect(() => {
    window.addEventListener("wybo-ticket-activity", q.reload);
    return () => window.removeEventListener("wybo-ticket-activity", q.reload);
  }, [q.reload]);

  const rows = q.data || [];
  const counts = {
    all: rows.length,
    open: rows.filter((t) => t.status === "open").length,
    waiting: rows.filter((t) => t.status === "waiting").length,
    resolved: rows.filter((t) => t.status === "resolved").length,
    closed: rows.filter((t) => t.status === "closed").length,
  };
  const filtered =
    filter === "all" ? rows : rows.filter((t) => t.status === filter);

  async function quickStatus(ticket: Ticket, nextStatus: "closed" | "open") {
    if (actionBusy) return;
    setActionBusy(ticket.number);
    setActionError("");
    try {
      await adminApi(`/tickets/${encodeURIComponent(ticket.number)}/status`, {
        method: "PUT",
        body: JSON.stringify({ status: nextStatus }),
      });
      q.reload();
      notify(nextStatus === "closed" ? "工单已手动关闭" : "工单已重新开启");
    } catch (e) {
      setActionError((e as Error).message);
    } finally {
      setActionBusy("");
    }
  }

  async function runCloseExpired() {
    if (cleaning) return;
    setCleaning(true);
    setActionError("");
    try {
      const res = await adminApi<{ closed: number }>("/tickets/close-expired", {
        method: "POST",
      });
      q.reload();
      notify(
        res.closed > 0
          ? `已自动关闭 ${res.closed} 条超时工单`
          : "当前没有超过设定时长的工单",
      );
    } catch (e) {
      setActionError((e as Error).message);
    } finally {
      setCleaning(false);
    }
  }

  const autoHours = cfg.data?.auto_close_hours ?? 72;
  const autoScope = cfg.data?.auto_close_scope || "waiting";

  return (
    <>
      <PageHeading
        title="售后工单"
        description="把每一次求助接住，支持手动关闭、重开与超时自动关闭。"
      >
        <button
          className="a-button"
          onClick={() => setShowSettings(true)}
        >
          <Clock size={15} />
          超时关闭设置
        </button>
        <button
          className="a-button"
          disabled={cleaning || autoHours <= 0}
          onClick={() => void runCloseExpired()}
        >
          <XCircle size={15} />
          {cleaning ? "清理中…" : "立即清理超时"}
        </button>
        <button className="a-button" onClick={q.reload}>
          <RefreshCw size={15} />
          刷新工单
        </button>
      </PageHeading>
      <section className="a-panel">
        <div className="a-ticket-toolbar">
          <div className="a-ticket-filters" role="tablist" aria-label="工单状态筛选">
            {(
              [
                ["all", "全部"],
                ["open", "待处理"],
                ["waiting", "等待回复"],
                ["resolved", "已解决"],
                ["closed", "已关闭"],
              ] as const
            ).map(([key, label]) => (
              <button
                key={key}
                type="button"
                role="tab"
                aria-selected={filter === key}
                className={`a-ticket-filter-pill ${filter === key ? "is-active" : ""}`}
                onClick={() => setFilter(key)}
              >
                {label}
                <span>{counts[key]}</span>
              </button>
            ))}
          </div>
          <div className="a-ticket-policy-bar">
            <Clock size={14} aria-hidden="true" />
            {autoHours > 0 ? (
              <span>
                自动超时关闭：
                <strong>{ticketScopeLabels[autoScope] || autoScope}</strong> 超{" "}
                <strong>{autoHours} 小时</strong>无回复自动关闭
              </span>
            ) : (
              <span>自动超时关闭：已停用（仅手动关闭）</span>
            )}
            <button
              type="button"
              className="a-text-button"
              onClick={() => setShowSettings(true)}
            >
              调整
            </button>
          </div>
        </div>
        {actionError && <Banner>{actionError}</Banner>}
        <QueryPanel {...q}>
          {filtered.length ? (
            <div className="a-table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>工单 / 主题</th>
                    <th>关联订单</th>
                    <th>状态</th>
                    <th>最近更新</th>
                    <th>操作</th>
                  </tr>
                </thead>
                <tbody>
                  {filtered.map((t) => (
                    <tr key={t.id}>
                      <td>
                        <strong>{t.subject}</strong>
                        <small>{t.number}</small>
                      </td>
                      <td>{t.order_no}</td>
                      <td>
                        <Status value={t.status} />
                      </td>
                      <td>{shortDate(t.updated_at)}</td>
                      <td>
                        <div className="a-table-actions">
                          <button
                            className="a-table-button"
                            onClick={() => setNumber(t.number)}
                          >
                            <MessageCircle size={14} />
                            处理
                          </button>
                          {t.status !== "closed" ? (
                            <button
                              className="a-table-button"
                              disabled={actionBusy === t.number}
                              onClick={() => void quickStatus(t, "closed")}
                            >
                              <XCircle size={14} />
                              关闭
                            </button>
                          ) : (
                            <button
                              className="a-table-button"
                              disabled={actionBusy === t.number}
                              onClick={() => void quickStatus(t, "open")}
                            >
                              <RotateCcw size={14} />
                              重开
                            </button>
                          )}
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <Empty
              title={rows.length ? "当前筛选下没有工单" : "暂时没有售后工单"}
              text={
                rows.length
                  ? "可切换上方状态标签查看其他工单。"
                  : "顾客凭订单号和查询凭证，在「我的订单」中提交问题。"
              }
            />
          )}
        </QueryPanel>
      </section>
      {number && (
        <TicketDialog
          number={number}
          onClose={() => setNumber("")}
          onSaved={(msg) => {
            q.reload();
            notify(msg || "工单回复已保存");
          }}
        />
      )}
      {showSettings && (
        <TicketAutoCloseDialog
          initialHours={autoHours}
          initialScope={autoScope}
          onClose={() => setShowSettings(false)}
          onSaved={() => {
            setShowSettings(false);
            cfg.reload();
            notify("工单超时关闭规则已保存");
          }}
        />
      )}
    </>
  );
}
function TicketAutoCloseDialog({
  initialHours,
  initialScope,
  onClose,
  onSaved,
}: {
  initialHours: number;
  initialScope: string;
  onClose: () => void;
  onSaved: () => void;
}) {
  const [hours, setHours] = useState(String(initialHours));
  const [scope, setScope] = useState(initialScope || "waiting");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    const parsed = Number(hours);
    if (!Number.isInteger(parsed) || parsed < 0 || parsed > 720) {
      setError("请输入 0–720 之间的整数小时（0 表示关闭自动超时）");
      return;
    }
    setBusy(true);
    setError("");
    try {
      await adminApi("/tickets/settings", {
        method: "PUT",
        body: JSON.stringify({
          auto_close_hours: parsed,
          auto_close_scope: scope,
        }),
      });
      onSaved();
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <Modal
      title="工单超时自动关闭设置"
      onClose={() => {
        if (!busy) onClose();
      }}
    >
      <form className="a-editor" onSubmit={submit}>
        <h2>工单超时自动关闭设置</h2>
        <p>
          后台定时任务每分钟巡检一次，超过设定时长未有新回复的工单会自动关闭并写入系统记录。
        </p>
        {error && <Banner>{error}</Banner>}
        <Field
          label="超时关闭时长（小时）"
          hint="填 0 表示停用自动关闭，范围 0–720 小时（最长 30 天）"
        >
          <input
            type="number"
            min={0}
            max={720}
            step={1}
            required
            value={hours}
            onChange={(e) => setHours(e.target.value)}
          />
        </Field>
        <div className="a-ticket-presets">
          {[
            [0, "停用"],
            [24, "24 小时"],
            [48, "48 小时"],
            [72, "72 小时（推荐）"],
            [168, "7 天"],
          ].map(([val, label]) => (
            <button
              key={val}
              type="button"
              className={`a-ticket-filter-pill ${String(val) === hours ? "is-active" : ""}`}
              onClick={() => setHours(String(val))}
            >
              {label}
            </button>
          ))}
        </div>
        <Field
          label="适用工单范围"
          hint="推荐使用「仅等待顾客回复」，避免误关顾客尚未得到回复的待处理工单。"
        >
          <select value={scope} onChange={(e) => setScope(e.target.value)}>
            <option value="waiting">仅「等待顾客回复」超时自动关闭（推荐）</option>
            <option value="waiting_resolved">
              「等待顾客回复」及「已解决」超时自动关闭
            </option>
            <option value="all_active">
              全部未关闭工单（含待处理）超时自动关闭
            </option>
          </select>
        </Field>
        <div className="a-form-actions">
          <button
            type="button"
            className="a-button"
            disabled={busy}
            onClick={onClose}
          >
            取消
          </button>
          <button className="a-button primary" disabled={busy}>
            {busy ? "保存中…" : "保存规则"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
function TicketDialog({
  number,
  onClose,
  onSaved,
}: {
  number: string;
  onClose: () => void;
  onSaved: (message?: string) => void;
}) {
  const q = useAdminQuery<{ ticket: Ticket; messages: Message[] }>(
      `/tickets/${number}`,
    ),
    [content, setContent] = useState(""),
    [images, setImages] = useState<string[]>([]),
    [uploading, setUploading] = useState(false),
    [status, setStatus] = useState("waiting"),
    [internal, setInternal] = useState(false),
    [closePrompt, setClosePrompt] = useState(false),
    [closeReason, setCloseReason] = useState(""),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  useEffect(() => {
    window.addEventListener("wybo-ticket-activity", q.reload);
    return () => window.removeEventListener("wybo-ticket-activity", q.reload);
  }, [q.reload]);

  async function uploadFiles(files: File[]) {
    const remaining = MAX_TICKET_IMAGES - images.length;
    if (remaining <= 0) {
      setError(`单条回复最多上传 ${MAX_TICKET_IMAGES} 张截图`);
      return;
    }
    setUploading(true);
    setError("");
    try {
      for (const raw of files.slice(0, remaining)) {
        const file = await prepareTicketImageFile(raw);
        const body = new FormData();
        body.append("file", file);
        const res = await adminApi<{ url: string }>("/tickets/upload", {
          method: "POST",
          body,
        });
        setImages((prev) =>
          prev.includes(res.url) || prev.length >= MAX_TICKET_IMAGES
            ? prev
            : [...prev, res.url],
        );
      }
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setUploading(false);
    }
  }

  function handlePaste(e: ClipboardEvent) {
    const pasted = extractClipboardImages(e);
    if (pasted.length > 0) {
      e.preventDefault();
      void uploadFiles(pasted);
    }
  }

  async function updateTicketStatus(nextStatus: "closed" | "open", reason = "") {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await adminApi(`/tickets/${encodeURIComponent(number)}/status`, {
        method: "PUT",
        body: JSON.stringify({ status: nextStatus, reason }),
      });
      setClosePrompt(false);
      setCloseReason("");
      q.reload();
      onSaved(nextStatus === "closed" ? "工单已手动关闭" : "工单已重新开启");
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  const isClosed = q.data?.ticket.status === "closed";

  return (
    <Modal
      wide
      title="处理售后工单"
      onClose={() => {
        if (!busy && !uploading) onClose();
      }}
    >
      <div className="a-editor">
        <div className="a-ticket-dialog-head">
          <div>
            <h2>{q.data?.ticket.subject || "售后工单"}</h2>
            <p>
              {number} · 订单 {q.data?.ticket.order_no}
            </p>
          </div>
          {q.data && (
            <div className="a-ticket-dialog-actions">
              <Status value={q.data.ticket.status} />
              {!isClosed ? (
                <button
                  type="button"
                  className="a-button"
                  disabled={busy}
                  onClick={() => setClosePrompt((v) => !v)}
                >
                  <XCircle size={15} />
                  手动关闭
                </button>
              ) : (
                <button
                  type="button"
                  className="a-button"
                  disabled={busy}
                  onClick={() => void updateTicketStatus("open")}
                >
                  <RotateCcw size={15} />
                  重新开启
                </button>
              )}
            </div>
          )}
        </div>
        {closePrompt && !isClosed && (
          <div className="a-ticket-close-bar">
            <input
              maxLength={120}
              value={closeReason}
              onChange={(e) => setCloseReason(e.target.value)}
              placeholder="可选：填写关闭说明（顾客可见），留空直接关闭"
            />
            <button
              type="button"
              className="a-button primary"
              disabled={busy}
              onClick={() => void updateTicketStatus("closed", closeReason)}
            >
              确认关闭
            </button>
            <button
              type="button"
              className="a-button"
              disabled={busy}
              onClick={() => {
                setClosePrompt(false);
                setCloseReason("");
              }}
            >
              取消
            </button>
          </div>
        )}
        <QueryPanel {...q}>
          {q.data && (
            <>
              <div className="a-ticket-thread">
                {q.data.messages.map((m) => (
                  <article
                    className={`a-ticket-message ${m.internal ? "is-internal" : ""} ${m.author === "system" ? "is-system" : ""}`}
                    key={m.id}
                  >
                    <div>
                      <strong>
                        {m.author === "customer"
                          ? "顾客"
                          : m.author === "system"
                            ? "系统记录"
                            : "商家"}
                        {m.internal ? " · 内部备注" : ""}
                      </strong>
                      <small>{shortDate(m.created_at)}</small>
                    </div>
                    {m.content && <p>{m.content}</p>}
                    <TicketImageGallery images={m.images} />
                  </article>
                ))}
              </div>
              {isClosed && (
                <p className="a-ticket-closed-hint">
                  该工单当前已关闭，顾客无法继续回复。如需继续处理，可点击上方「重新开启」或在下方直接回复并切换状态。
                </p>
              )}
              <form
                onSubmit={async (e) => {
                  e.preventDefault();
                  if (busy || uploading) return;
                  if (content.trim().length < 2 && images.length === 0) {
                    setError("请输入回复内容或上传截图");
                    return;
                  }
                  setBusy(true);
                  setError("");
                  try {
                    await adminApi(`/tickets/${number}/replies`, {
                      method: "POST",
                      body: JSON.stringify({ content, status, internal, images }),
                    });
                    setContent("");
                    setImages([]);
                    q.reload();
                    onSaved("工单回复已保存");
                  } catch (e) {
                    setError((e as Error).message);
                  } finally {
                    setBusy(false);
                  }
                }}
              >
                {error && <Banner>{error}</Banner>}
                <Field label={internal ? "内部备注（顾客不可见）" : "回复顾客"}>
                  <textarea
                    required={images.length === 0}
                    minLength={images.length === 0 ? 2 : 0}
                    maxLength={4000}
                    rows={4}
                    value={content}
                    onChange={(e) => setContent(e.target.value)}
                    onPaste={handlePaste}
                    placeholder="输入回复说明，支持 Ctrl+V / ⌘V 直接粘贴截图…"
                  />
                </Field>
                <TicketImageUploader
                  images={images}
                  disabled={busy}
                  uploading={uploading}
                  onFiles={(files) => void uploadFiles(files)}
                  onRemove={(url) =>
                    setImages((prev) => prev.filter((x) => x !== url))
                  }
                />
                <div className="a-form-grid">
                  <Field label="回复后状态">
                    <select
                      value={status}
                      onChange={(e) => setStatus(e.target.value)}
                    >
                      <option value="waiting">等待顾客回复</option>
                      <option value="open">处理中</option>
                      <option value="resolved">已解决</option>
                      <option value="closed">已关闭</option>
                    </select>
                  </Field>
                  <label className="a-check">
                    <input
                      type="checkbox"
                      checked={internal}
                      onChange={(e) => setInternal(e.target.checked)}
                    />
                    仅内部可见
                  </label>
                </div>
                <div className="a-form-actions">
                  <button
                    className="a-button primary"
                    disabled={busy || uploading}
                  >
                    {busy ? "保存中…" : "保存回复"}
                  </button>
                </div>
              </form>
            </>
          )}
        </QueryPanel>
      </div>
    </Modal>
  );
}
