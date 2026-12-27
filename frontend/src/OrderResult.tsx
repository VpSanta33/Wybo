import { lazy, Suspense, useState } from "react";
import {
  ArrowUpRight,
  Copy,
  KeyRound,
  LoaderCircle,
  MessageCircle,
  RefreshCw,
  Sparkles,
} from "lucide-react";
import type { ShopOrder } from "./api";
import { money } from "./data";
import { Modal, PaymentAction } from "./components";
const InSiteRedemption = lazy(() => import("./InSiteRedemption"));
import SupportTickets from "./SupportTickets";

const statusLabels: Record<string, string> = {
  preview: "演示订单",
  pending: "等待支付",
  paid: "正在发货",
  completed: "支付成功 · 已发货",
  closed: "订单已关闭",
  refunded: "已退款",
  refunding: "退款处理中",
};

function redeemLink(value: string) {
  try {
    const url = new URL(value);
    return ["https:", "http:"].includes(url.protocol) &&
      !url.username &&
      !url.password
      ? url
      : null;
  } catch {
    return null;
  }
}

export default function OrderResult({
  order,
  onCopy,
  onRefresh,
  onCancel,
  onViewOrder,
  busy,
  cancelBusy,
}: {
  order: ShopOrder;
  onCopy: (value: string) => void;
  onRefresh: () => void;
  onCancel: () => void;
  onViewOrder: (orderNo: string) => void;
  busy: boolean;
  cancelBusy: boolean;
}) {
  const [showRawCards, setShowRawCards] = useState(false);
  const [supportOpen, setSupportOpen] = useState(false);

  const manual = order.items?.some((item) => item.delivery_mode === "manual");
  const upgraded = order.after_sales?.some(
    (v) => v.kind === "upgrade" && v.status === "completed",
  );
  const directRedeemList = (order.card_redemptions || []).filter(
    (r) => r.direct_redeem,
  );
  const allDirectRedeem =
    directRedeemList.length > 0 &&
    !!order.cards?.length &&
    directRedeemList.length === order.cards.length;

  const statusText =
    order.status === "paid" && manual
      ? "支付成功 · 等待手工发货"
      : statusLabels[order.status] || order.status;

  const cardsBlock = (
    <div className="delivered-cards is-compact">
      <h3>
        {manual ? "发货内容" : "原始卡密凭证"}{" "}
        <span>点击右侧复制</span>
      </h3>
      {order.cards?.length ? (
        <div className="delivered-card-list">
          {order.cards.map((card, index) => (
            <div className="delivered-card" key={card.id ?? index}>
              <code>
                {card.code}
                {card.secret ? `\n密码：${card.secret}` : ""}
              </code>
              <button
                className="icon-button"
                type="button"
                onClick={() =>
                  onCopy(
                    `${card.code}${card.secret ? `\n${card.secret}` : ""}`,
                  )
                }
                aria-label={
                  manual
                    ? `复制第${index + 1}份发货内容`
                    : `复制第${index + 1}张卡密`
                }
              >
                <Copy size={16} />
              </button>
            </div>
          ))}
        </div>
      ) : (
        <p className="muted">
          {upgraded
            ? "原卡已升级，请查看补差订单获取新卡密。"
            : "卡密正在准备中，请稍后刷新订单状态。"}
        </p>
      )}
    </div>
  );

  return (
    <div className="order-receipt-body">
      {/* Compact Unified Receipt Header */}
      <header className="receipt-header">
        <div className="receipt-header-main">
          <div className="receipt-badges">
            <strong
              className={`order-status status-${order.status}`}
              role="status"
            >
              {statusText}
            </strong>
            {["pending", "paid"].includes(order.status) && (
              <span className="receipt-live-chip">状态自动更新</span>
            )}
          </div>
          {order.items?.map((item, i) => (
            <h2 className="receipt-title" key={i}>
              {item.product_name}
              <span>× {item.quantity}</span>
            </h2>
          ))}
          <div className="receipt-meta-line">
            <button
              type="button"
              className="receipt-orderno-btn"
              onClick={() => onCopy(order.order_no)}
              title="点击复制订单号"
            >
              <span>单号 {order.order_no}</span>
              <Copy size={12} aria-hidden="true" />
            </button>
            <span className="receipt-dot" aria-hidden="true">·</span>
            <time>
              {new Date(order.created_at).toLocaleString("zh-CN", {
                hour12: false,
              })}
            </time>
          </div>
        </div>
        <div className="receipt-price-col">
          <strong className="order-price">¥{money(order.total_cents)}</strong>
        </div>
      </header>

      {/* Primary Action Area: Direct In-Site Recharge OR Standard Delivered Cards */}
      {order.status === "completed" && (
        <>
          {directRedeemList.length > 0 && (
            <Suspense
              fallback={
                <div className="order-notice" role="status">
                  正在加载站内直充模块…
                </div>
              }
            >
              <InSiteRedemption order={order} onSyncOrder={onRefresh} />
            </Suspense>
          )}

          {(!allDirectRedeem || showRawCards) && cardsBlock}

          {!!order.cards?.length && !allDirectRedeem && (
            <section className="redemption-section is-compact" aria-label="兑换与使用">
              {order.redemptions?.length ? (
                order.redemptions.map((guide, i) => {
                  const url = redeemLink(guide.redeem_url);
                  return (
                    <article
                      className="redemption-guide"
                      key={`${guide.product_id}-${i}`}
                    >
                      <div className="redemption-heading">
                        <div>
                          <strong>{guide.product_name}</strong>
                          {url && (
                            <span className="redemption-domain">
                              兑换平台：{url.hostname}
                            </span>
                          )}
                        </div>
                        {url && (
                          <a
                            className="button button-primary"
                            href={url.href}
                            target="_blank"
                            rel="noopener noreferrer"
                          >
                            前往兑换
                            <ArrowUpRight size={15} aria-hidden="true" />
                            <span className="sr-only">（在新标签页打开）</span>
                          </a>
                        )}
                      </div>
                      {guide.redeem_guide &&
                        (guide.redeem_guide.length > 180 ? (
                          <details>
                            <summary>查看详细兑换步骤</summary>
                            <p>{guide.redeem_guide}</p>
                          </details>
                        ) : (
                          <p>{guide.redeem_guide}</p>
                        ))}
                    </article>
                  );
                })
              ) : (
                <p>如需兑换说明，可点击下方「订单售后」联系店主。</p>
              )}
            </section>
          )}
        </>
      )}

      {order.status === "paid" && (
        <p className="soft-note" role="status">
          <LoaderCircle size={16} className="spin" />
          {manual
            ? "支付成功，等待店主手工发货。发货内容会在这里显示。"
            : "支付成功，正在发放卡密。发货后会立即在此展示。"}
        </p>
      )}

      {order.after_sales
        ?.filter((v) => v.kind === "upgrade")
        .map((v) => (
          <div className="soft-note" key={v.child_order_no}>
            <span>
              {v.status === "completed"
                ? "已完成升级；原卡已被替换。"
                : v.status === "canceled"
                  ? "升级补差订单已关闭。"
                  : "有一笔升级补差订单等待付款。"}
            </span>
            <button
              className="text-button"
              disabled={busy}
              onClick={() => onViewOrder(v.child_order_no)}
            >
              查看补差订单
            </button>
          </div>
        ))}

      {order.after_sales
        ?.filter((v) => v.kind !== "upgrade")
        .map((v, i) => (
          <p className="soft-note" key={`${v.kind}-${i}`}>
            {v.kind === "replacement"
              ? "此订单已换发卡密，上方为当前有效卡密。"
              : "此订单已登记售后退款。"}
          </p>
        ))}

      {order.status === "preview" && (
        <p className="soft-note">
          <Sparkles size={16} />
          演示订单仅用于体验，不产生付款或真实卡密。
        </p>
      )}

      {order.status === "pending" && <PaymentAction order={order} />}

      {order.status === "closed" && (
        <p className="soft-note">
          此订单已关闭，无需继续付款。如需购买，请返回小铺重新下单。
        </p>
      )}

      {/* Single Clean Utility Footer Bar */}
      {order.status !== "preview" && (
        <footer className="orders-utility-bar">
          <div className="orders-utility-group">
            {order.status === "completed" && allDirectRedeem && (
              <button
                type="button"
                className="orders-utility-btn"
                onClick={() => setShowRawCards((v) => !v)}
              >
                <KeyRound size={14} aria-hidden="true" />
                {showRawCards ? "隐藏原始卡密" : "查看原始卡密"}
              </button>
            )}
            <button
              type="button"
              className="orders-utility-btn"
              onClick={() => setSupportOpen(true)}
            >
              <MessageCircle size={14} aria-hidden="true" />
              订单售后
            </button>
            <button
              type="button"
              className="orders-utility-btn"
              onClick={onRefresh}
              disabled={busy || cancelBusy}
            >
              <RefreshCw size={14} className={busy ? "spin" : ""} aria-hidden="true" />
              {busy ? "刷新中…" : "刷新订单"}
            </button>
          </div>
          {order.status === "pending" && (
            <button
              type="button"
              className="cancel-order"
              onClick={onCancel}
              disabled={cancelBusy || busy}
            >
              {cancelBusy ? "正在取消…" : "取消订单"}
            </button>
          )}
        </footer>
      )}

      {supportOpen && (
        <Modal
          title="订单售后"
          onClose={() => setSupportOpen(false)}
          wide
        >
          <div className="support-modal-wrap">
            <h2>订单售后 · {order.order_no}</h2>
            <SupportTickets
              orderNo={order.order_no}
              contact={order.contact || ""}
            />
          </div>
        </Modal>
      )}
    </div>
  );
}
