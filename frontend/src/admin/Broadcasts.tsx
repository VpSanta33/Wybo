import { useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import {
  BellRing,
  Check,
  LoaderCircle,
  Mail,
  Send,
  Sparkles,
  Trash2,
  Users,
} from "lucide-react";
import {
  adminApi,
  useAdminQuery,
  useAllProducts,
  yuan,
} from "./api";
import { Banner, Busy, Empty, Field, PageHeading, QueryError } from "./ui";

function formatTime(iso: string) {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString("zh-CN", { hour12: false });
}

interface BroadcastRecord {
  id: number;
  channel: "telegram" | "email";
  kind: string;
  title: string;
  summary: string;
  target_scope: string;
  total_count: number;
  sent_count: number;
  failed_count: number;
  status: string;
  last_error: string;
  created_at: string;
}

interface SubscriberRow {
  id: number;
  email: string;
  kind: "all" | "restock";
  product_id: number;
  product_name: string;
  active: boolean;
  notified_at?: string;
  created_at: string;
}

interface BroadcastOverviewData {
  all_subscribers: number;
  restock_subscribers: number;
  buyer_emails: number;
  resend_enabled: boolean;
  tg_channel_enabled: boolean;
  tg_channel_url: string;
  broadcasts: BroadcastRecord[];
  subscribers: SubscriberRow[];
}

export default function Broadcasts({
  base,
  notify,
}: {
  base: string;
  notify: (msg: string) => void;
}) {
  const ov = useAdminQuery<BroadcastOverviewData>("/broadcasts");
  const prods = useAllProducts();
  const [selectedIds, setSelectedIds] = useState<number[]>([]);
  const [kind, setKind] = useState<"new_arrival" | "restock">("new_arrival");
  const [title, setTitle] = useState("");
  const [summary, setSummary] = useState("");
  const [scope, setScope] = useState<
    "subscribers" | "restock" | "subscribers_and_buyers"
  >("subscribers");
  const [busy, setBusy] = useState<"" | "telegram" | "email">("");
  const [error, setError] = useState("");
  const [resultMsg, setResultMsg] = useState("");

  if (ov.loading || prods.loading) return <Busy />;
  if (ov.error) return <QueryError error={ov.error} reload={ov.reload} />;

  const data = ov.data;
  const activeProducts = (prods.data?.list || []).filter((p) => p.enabled);
  const restockCountForSelected = (data?.subscribers || []).filter(
    (s) => s.active && s.kind === "restock" && selectedIds.includes(s.product_id),
  ).length;

  function toggleProduct(id: number) {
    setError("");
    setSelectedIds((prev) =>
      prev.includes(id)
        ? prev.filter((x) => x !== id)
        : prev.length >= 12
          ? prev
          : [...prev, id],
    );
  }

  async function sendTelegram() {
    if (busy || !selectedIds.length) return;
    setBusy("telegram");
    setError("");
    setResultMsg("");
    try {
      await adminApi<BroadcastRecord>("/broadcasts/telegram", {
        method: "POST",
        body: JSON.stringify({
          kind,
          title: title.trim(),
          summary: summary.trim(),
          product_ids: selectedIds,
        }),
      });
      setResultMsg("已成功向 Telegram 频道播报所选商品！");
      notify("Telegram 频道上新播报已发送");
      ov.reload();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy("");
    }
  }

  async function sendEmail(e: FormEvent) {
    e.preventDefault();
    if (busy || !selectedIds.length) return;
    if (
      scope === "subscribers_and_buyers" &&
      !window.confirm("确认向全部订阅用户及历史成交客户邮箱发送本次上新通知邮件吗？")
    ) {
      return;
    }
    setBusy("email");
    setError("");
    setResultMsg("");
    try {
      const rec = await adminApi<BroadcastRecord>("/broadcasts/email", {
        method: "POST",
        body: JSON.stringify({
          kind,
          title: title.trim(),
          summary: summary.trim(),
          product_ids: selectedIds,
          target_scope: scope,
        }),
      });
      setResultMsg(
        `邮件推送完成：成功 ${rec.sent_count} 封${rec.failed_count ? `，失败 ${rec.failed_count} 封` : ""}。`,
      );
      notify(`已发送 ${rec.sent_count} 封上新通知邮件`);
      ov.reload();
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy("");
    }
  }

  async function removeSubscriber(id: number) {
    try {
      await adminApi(`/broadcasts/subscribers/${id}`, { method: "DELETE" });
      notify("已移除订阅记录");
      ov.reload();
    } catch (err) {
      setError((err as Error).message);
    }
  }

  return (
    <div className="a-page">
      <PageHeading
        eyebrow="GROWTH & BROADCAST"
        title="上新与触达"
        description="一键向 Telegram 通知频道播报新品，或给订阅用户与历史老客发送泡泡铺风格上新 / 补货邮件。"
      >
        <Link className="a-button" to={`${base}/settings?tab=email`}>
          配置邮件与 Telegram 频道
        </Link>
      </PageHeading>

      <div className="a-stat-strip">
        <div className="a-panel a-stat-card">
          <span>上新订阅邮箱</span>
          <strong>{data?.all_subscribers ?? 0}</strong>
          <small>前台主动订阅上新</small>
        </div>
        <div className="a-panel a-stat-card">
          <span>单品到货提醒</span>
          <strong>{data?.restock_subscribers ?? 0}</strong>
          <small>售罄商品留邮箱待补货</small>
        </div>
        <div className="a-panel a-stat-card">
          <span>历史成交邮箱</span>
          <strong>{data?.buyer_emails ?? 0}</strong>
          <small>已完成订单去重邮箱</small>
        </div>
        <div className="a-panel a-stat-card">
          <span>推送通道状态</span>
          <strong>
            {data?.tg_channel_enabled ? "TG 已开" : "TG 未开"} ·{" "}
            {data?.resend_enabled ? "邮件已开" : "邮件未开"}
          </strong>
          <small>
            {data?.tg_channel_url ? data.tg_channel_url : "可在站点设置中开启"}
          </small>
        </div>
      </div>

      {error && <Banner>{error}</Banner>}
      {resultMsg && <Banner success>{resultMsg}</Banner>}

      <section className="a-panel a-broadcast-composer">
        <div className="a-broadcast-head">
          <h2>
            <Sparkles size={17} aria-hidden="true" />
            选择要推广的新品或补货商品（已选 {selectedIds.length} / 12）
          </h2>
          <div className="a-seg-row" role="group" aria-label="通知类型">
            <button
              type="button"
              className={`a-button ${kind === "new_arrival" ? "primary" : ""}`}
              onClick={() => setKind("new_arrival")}
            >
              ✨ 新品上架
            </button>
            <button
              type="button"
              className={`a-button ${kind === "restock" ? "primary" : ""}`}
              onClick={() => setKind("restock")}
            >
              🔥 现货补货
            </button>
          </div>
        </div>

        {activeProducts.length ? (
          <div className="a-broadcast-picks">
            {activeProducts.map((p) => {
              const checked = selectedIds.includes(p.id);
              return (
                <button
                  type="button"
                  key={p.id}
                  className={`a-broadcast-pick ${checked ? "is-selected" : ""}`}
                  onClick={() => toggleProduct(p.id)}
                >
                  <span className="a-pick-check" aria-hidden="true">
                    {checked && <Check size={12} strokeWidth={3} />}
                  </span>
                  <div className="a-pick-info">
                    <div className="a-pick-title">
                      <strong>{p.name}</strong>
                      {p.is_new && <span className="a-mini-tag is-new">NEW</span>}
                    </div>
                    <small>
                      {p.price_cents > 0 ? yuan(p.price_cents) : "待定价"} ·{" "}
                      {p.delivery_mode === "manual"
                        ? "手工发货"
                        : p.stock > 0
                          ? `库存 ${p.stock}`
                          : "售罄"}
                    </small>
                  </div>
                </button>
              );
            })}
          </div>
        ) : (
          <Empty title="暂无上架商品" text="请先在「商品与定价」上架商品后再发通知。" />
        )}

        <div className="a-form-grid" style={{ marginTop: 16 }}>
          <Field
            label="通知标题（选填）"
            hint="留空将根据第一款所选商品自动生成标题。"
          >
            <input
              maxLength={160}
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder={
                kind === "restock"
                  ? "例如：ChatGPT Plus / Claude Pro 现货已补齐"
                  : "例如：Gemini AI Pro 2TB 站内直充重磅上线"
              }
            />
          </Field>
          <Field
            label="补充卖点 / 活动说明（选填）"
            hint="将同时展示在 Telegram 播报正文与邮件开篇。"
          >
            <input
              maxLength={300}
              value={summary}
              onChange={(e) => setSummary(e.target.value)}
              placeholder="例如：付款自动发卡，附配套插件一键提取 Cookie 站内直充"
            />
          </Field>
        </div>

        <div className="a-broadcast-actions">
          <div className="a-broadcast-channel-box">
            <h3>
              <Send size={16} aria-hidden="true" />
              Telegram 频道播报
            </h3>
            <p>立即向已配置的官方频道发送带直达按钮的上新卡片消息。</p>
            <button
              type="button"
              className="a-button primary"
              disabled={
                !!busy || !selectedIds.length || !data?.tg_channel_enabled
              }
              onClick={() => void sendTelegram()}
            >
              {busy === "telegram" ? (
                <>
                  <LoaderCircle size={15} className="spin" />
                  正在推送频道…
                </>
              ) : (
                <>
                  <Send size={15} />
                  一键播报到 Telegram 频道
                </>
              )}
            </button>
            {!data?.tg_channel_enabled && (
              <small className="a-muted">
                请先前往「站点设置 → 邮件与推送」开启并配置 Telegram 频道。
              </small>
            )}
          </div>

          <form
            className="a-broadcast-channel-box"
            onSubmit={(e) => void sendEmail(e)}
          >
            <h3>
              <Mail size={16} aria-hidden="true" />
              Resend 品牌邮件群发
            </h3>
            <div className="a-scope-radios">
              <label>
                <input
                  type="radio"
                  name="bc-scope"
                  checked={scope === "subscribers"}
                  onChange={() => setScope("subscribers")}
                />
                <span>上新订阅用户（{data?.all_subscribers ?? 0} 人）</span>
              </label>
              <label>
                <input
                  type="radio"
                  name="bc-scope"
                  checked={scope === "restock"}
                  onChange={() => setScope("restock")}
                />
                <span>所选商品到货提醒用户（{restockCountForSelected} 人）</span>
              </label>
              <label>
                <input
                  type="radio"
                  name="bc-scope"
                  checked={scope === "subscribers_and_buyers"}
                  onChange={() => setScope("subscribers_and_buyers")}
                />
                <span>
                  全部订阅 + 历史成交老客（自动去重并排除已退订）
                </span>
              </label>
            </div>
            <button
              type="submit"
              className="a-button primary"
              disabled={!!busy || !selectedIds.length || !data?.resend_enabled}
            >
              {busy === "email" ? (
                <>
                  <LoaderCircle size={15} className="spin" />
                  正在分批发送邮件…
                </>
              ) : (
                <>
                  <Mail size={15} />
                  发送上新 / 补货邮件
                </>
              )}
            </button>
            {!data?.resend_enabled && (
              <small className="a-muted">
                请先前往「站点设置 → 邮件与推送」启用 Resend 邮件。
              </small>
            )}
          </form>
        </div>
      </section>

      <div className="a-broadcast-two-col">
        <section className="a-panel">
          <div className="a-list-toolbar">
            <h2>
              <BellRing size={16} aria-hidden="true" /> 推送记录
            </h2>
          </div>
          {data?.broadcasts?.length ? (
            <div className="a-table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>渠道</th>
                    <th>标题</th>
                    <th>结果</th>
                    <th>时间</th>
                  </tr>
                </thead>
                <tbody>
                  {data.broadcasts.map((b) => (
                    <tr key={b.id}>
                      <td>
                        <span className="a-mini-tag">
                          {b.channel === "telegram" ? "Telegram" : "邮件"}
                        </span>
                      </td>
                      <td>
                        <strong>{b.title}</strong>
                        {b.last_error && (
                          <small className="a-negative">{b.last_error}</small>
                        )}
                      </td>
                      <td>
                        成功 {b.sent_count} / {b.total_count}
                        {b.failed_count > 0 && `（失败 ${b.failed_count}）`}
                      </td>
                      <td>{formatTime(b.created_at)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <Empty title="尚无推送记录" text="发送首次频道播报或上新邮件后会记录在这里。" />
          )}
        </section>

        <section className="a-panel">
          <div className="a-list-toolbar">
            <h2>
              <Users size={16} aria-hidden="true" /> 订阅用户列表
            </h2>
          </div>
          {data?.subscribers?.length ? (
            <div className="a-table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>邮箱</th>
                    <th>类型</th>
                    <th>状态</th>
                    <th>操作</th>
                  </tr>
                </thead>
                <tbody>
                  {data.subscribers.map((s) => (
                    <tr key={s.id}>
                      <td>{s.email}</td>
                      <td>
                        {s.kind === "restock"
                          ? `到货 · ${s.product_name || "#" + s.product_id}`
                          : "上新总订阅"}
                      </td>
                      <td>{s.active ? "订阅中" : "已退订"}</td>
                      <td>
                        <button
                          type="button"
                          className="a-icon-btn"
                          aria-label="删除订阅记录"
                          onClick={() => void removeSubscriber(s.id)}
                        >
                          <Trash2 size={14} />
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <Empty
              title="暂无邮箱订阅"
              text="顾客在首页底部「订阅上新通知」或售罄商品页登记「到货通知我」后会出现在这里。"
            />
          )}
        </section>
      </div>
    </div>
  );
}
