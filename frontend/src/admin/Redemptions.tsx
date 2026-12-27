import { useState } from "react";
import { Link } from "react-router-dom";
import {
  AlertTriangle,
  CheckCircle2,
  Clock,
  ExternalLink,
  RefreshCw,
  Search,
  ShieldAlert,
  Zap,
} from "lucide-react";
import { adminApi, useAdminQuery } from "./api";
import { Busy, Empty, PageHeading, QueryError } from "./ui";

interface RedemptionSummary {
  attention: number;
  in_progress: number;
  needs_captcha: number;
  failed: number;
  unredeemed: number;
  succeeded: number;
  total: number;
}

interface RedemptionRow {
  order_id: number;
  order_no: string;
  order_email: string;
  paid_at?: string;
  card_id: number;
  product_id: number;
  product_name: string;
  product_type: string;
  plan_key: string;
  remote_order_id?: number;
  bucket:
    | "needs_captcha"
    | "failed"
    | "in_progress"
    | "unredeemed"
    | "succeeded";
  status: string;
  stage: string;
  cdk_status: string;
  attempt_no: number;
  account_email_masked: string;
  last_error_code: string;
  last_message: string;
  needs_captcha: boolean;
  stale_unredeemed: boolean;
  last_synced_at?: string;
  updated_at: string;
}

interface RedemptionListResp {
  summary: RedemptionSummary;
  list: RedemptionRow[];
  total: number;
  page: number;
  size: number;
}

const bucketMeta: Record<
  RedemptionRow["bucket"],
  { label: string; cls: string }
> = {
  needs_captcha: { label: "待 3DS 验证", cls: "warn" },
  failed: { label: "失败待重试", cls: "danger" },
  in_progress: { label: "充值进行中", cls: "info" },
  unredeemed: { label: "待客户兑换", cls: "neutral" },
  succeeded: { label: "充值成功", cls: "ok" },
};

const filterOptions: Array<{ key: string; label: string }> = [
  { key: "attention", label: "需关注异常" },
  { key: "all", label: "全部" },
  { key: "in_progress", label: "进行中" },
  { key: "needs_captcha", label: "待 3DS" },
  { key: "failed", label: "失败" },
  { key: "unredeemed", label: "待兑换" },
  { key: "succeeded", label: "已成功" },
];

function fmtTime(raw?: string) {
  if (!raw) return "—";
  const d = new Date(raw);
  if (Number.isNaN(d.getTime())) return raw;
  return d.toLocaleString("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export default function Redemptions({
  base,
  notify,
}: {
  base: string;
  notify: (m: string) => void;
}) {
  const [filter, setFilter] = useState("all");
  const [searchInput, setSearchInput] = useState("");
  const [queryText, setQueryText] = useState("");
  const [page, setPage] = useState(1);
  const [syncingOrder, setSyncingOrder] = useState<string | null>(null);

  const q = useAdminQuery<RedemptionListResp>(
    `/redemptions?filter=${encodeURIComponent(filter)}&q=${encodeURIComponent(queryText)}&page=${page}&size=20`,
  );

  async function syncOrder(orderNo: string) {
    if (syncingOrder) return;
    setSyncingOrder(orderNo);
    try {
      await adminApi(`/orders/${encodeURIComponent(orderNo)}/redemptions/sync`, {
        method: "POST",
      });
      notify(`已同步订单 ${orderNo} 的实时兑换状态`);
      q.reload();
    } catch (e) {
      notify((e as Error).message);
    } finally {
      setSyncingOrder(null);
    }
  }

  if (q.loading && !q.data) return <Busy />;
  if (q.error) return <QueryError error={q.error} reload={q.reload} />;

  const summary = q.data?.summary || {
    attention: 0,
    in_progress: 0,
    needs_captcha: 0,
    failed: 0,
    unredeemed: 0,
    succeeded: 0,
    total: 0,
  };
  const rows = q.data?.list || [];
  const total = q.data?.total || 0;
  const totalPages = Math.max(1, Math.ceil(total / 20));

  return (
    <>
      <PageHeading
        title="直充监控"
        description="集中追踪已发货直充订单的兑换进度、3DS 校验、失败重试与超时未兑换队列。"
      >
        <button className="a-button" onClick={q.reload} disabled={q.loading}>
          <RefreshCw size={15} />
          刷新队列
        </button>
      </PageHeading>

      <div className="a-redeem-kpi-grid" role="region" aria-label="直充状态统计">
        <button
          type="button"
          className={`a-redeem-kpi ${filter === "attention" ? "is-active" : ""} ${summary.attention > 0 ? "is-alert" : ""}`}
          onClick={() => {
            setFilter("attention");
            setPage(1);
          }}
        >
          <span>
            <AlertTriangle size={15} /> 需关注异常
          </span>
          <strong>{summary.attention}</strong>
          <small>失败 / 3DS / 超时未兑</small>
        </button>
        <button
          type="button"
          className={`a-redeem-kpi ${filter === "in_progress" ? "is-active" : ""}`}
          onClick={() => {
            setFilter("in_progress");
            setPage(1);
          }}
        >
          <span>
            <Zap size={15} /> 充值进行中
          </span>
          <strong>{summary.in_progress}</strong>
          <small>上游正在执行</small>
        </button>
        <button
          type="button"
          className={`a-redeem-kpi ${filter === "needs_captcha" ? "is-active" : ""}`}
          onClick={() => {
            setFilter("needs_captcha");
            setPage(1);
          }}
        >
          <span>
            <ShieldAlert size={15} /> 待 3DS 验证
          </span>
          <strong>{summary.needs_captcha}</strong>
          <small>需客户确认校验</small>
        </button>
        <button
          type="button"
          className={`a-redeem-kpi ${filter === "failed" ? "is-active" : ""}`}
          onClick={() => {
            setFilter("failed");
            setPage(1);
          }}
        >
          <span>
            <AlertTriangle size={15} /> 失败待重试
          </span>
          <strong>{summary.failed}</strong>
          <small>可同步核查或重试</small>
        </button>
        <button
          type="button"
          className={`a-redeem-kpi ${filter === "unredeemed" ? "is-active" : ""}`}
          onClick={() => {
            setFilter("unredeemed");
            setPage(1);
          }}
        >
          <span>
            <Clock size={15} /> 待客户兑换
          </span>
          <strong>{summary.unredeemed}</strong>
          <small>已发卡尚未开始</small>
        </button>
        <button
          type="button"
          className={`a-redeem-kpi ${filter === "succeeded" ? "is-active" : ""}`}
          onClick={() => {
            setFilter("succeeded");
            setPage(1);
          }}
        >
          <span>
            <CheckCircle2 size={15} /> 已完成充值
          </span>
          <strong>{summary.succeeded}</strong>
          <small>共 {summary.total} 张直充卡</small>
        </button>
      </div>

      <section className="a-panel">
        <div className="a-list-toolbar">
          <div className="a-seg-tabs" role="tablist" aria-label="直充状态筛选">
            {filterOptions.map((opt) => (
              <button
                key={opt.key}
                type="button"
                role="tab"
                aria-selected={filter === opt.key}
                className={filter === opt.key ? "is-active" : undefined}
                onClick={() => {
                  setFilter(opt.key);
                  setPage(1);
                }}
              >
                {opt.label}
              </button>
            ))}
          </div>
          <form
            className="a-order-search-form"
            onSubmit={(e) => {
              e.preventDefault();
              setPage(1);
              setQueryText(searchInput.trim());
            }}
          >
            <label className="a-search">
              <Search size={16} />
              <input
                aria-label="搜索直充记录"
                placeholder="搜订单号、邮箱、商品名或远程单号…"
                value={searchInput}
                onChange={(e) => {
                  const v = e.target.value;
                  setSearchInput(v);
                  if (!v.trim() && queryText) {
                    setPage(1);
                    setQueryText("");
                  }
                }}
              />
            </label>
            <button type="submit" className="a-button">
              搜索
            </button>
          </form>
        </div>

        {rows.length ? (
          <div className="a-table-wrap">
            <table>
              <thead>
                <tr>
                  <th>订单与时间</th>
                  <th>商品与通道</th>
                  <th>兑换状态</th>
                  <th>目标账号 / 尝试</th>
                  <th>最新说明 / 错误码</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((r) => {
                  const meta = bucketMeta[r.bucket];
                  return (
                    <tr key={`${r.order_id}-${r.card_id}`}>
                      <td>
                        <div className="a-cell-main">
                          <strong>{r.order_no}</strong>
                          <small>
                            付款 {fmtTime(r.paid_at)} · 卡 #{r.card_id}
                          </small>
                        </div>
                      </td>
                      <td>
                        <div className="a-cell-main">
                          <strong>{r.product_name}</strong>
                          <small>
                            {(r.product_type || "gpt").toUpperCase()}
                            {r.plan_key ? ` · ${r.plan_key}` : ""}
                            {r.remote_order_id
                              ? ` · 远程 #${r.remote_order_id}`
                              : ""}
                          </small>
                        </div>
                      </td>
                      <td>
                        <span className={`a-redeem-badge is-${meta.cls}`}>
                          {meta.label}
                        </span>
                        {r.stale_unredeemed && (
                          <span className="a-redeem-badge is-warn">
                            超 15 分钟未兑
                          </span>
                        )}
                        <div className="a-muted-small">
                          {r.stage || r.status}
                          {r.cdk_status ? ` · CDK:${r.cdk_status}` : ""}
                        </div>
                      </td>
                      <td>
                        <div className="a-cell-main">
                          <span>
                            {r.account_email_masked || r.order_email || "—"}
                          </span>
                          <small>
                            {r.attempt_no > 0
                              ? `第 ${r.attempt_no} 次尝试`
                              : "尚未发起"}
                            {r.last_synced_at
                              ? ` · 同步 ${fmtTime(r.last_synced_at)}`
                              : ""}
                          </small>
                        </div>
                      </td>
                      <td className="a-redeem-msg-cell">
                        {r.last_error_code && (
                          <code className="a-inline-code">
                            {r.last_error_code}
                          </code>
                        )}
                        <div>{r.last_message || "等待客户在订单页发起充值"}</div>
                      </td>
                      <td>
                        <div className="a-row-actions">
                          <button
                            type="button"
                            className="a-table-button"
                            disabled={syncingOrder === r.order_no}
                            onClick={() => void syncOrder(r.order_no)}
                          >
                            <RefreshCw size={13} />
                            {syncingOrder === r.order_no
                              ? "同步中…"
                              : "实时同步"}
                          </button>
                          <Link
                            className="a-table-button"
                            to={`${base}/orders?q=${encodeURIComponent(r.order_no)}`}
                          >
                            <ExternalLink size={13} />
                            查看订单
                          </Link>
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        ) : (
          <Empty
            title="当前筛选下暂无直充记录"
            text="所有已付款直充商品卡密会自动出现在此处，方便统一排查与同步。"
          />
        )}

        <div className="a-table-footer">
          <span>
            共 {total} 条 · 第 {page} / {totalPages} 页
          </span>
          <div className="a-pagination">
            <button
              className="a-button"
              disabled={page <= 1}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
            >
              上一页
            </button>
            <button
              className="a-button"
              disabled={page >= totalPages}
              onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
            >
              下一页
            </button>
          </div>
        </div>
      </section>
    </>
  );
}
