import { useEffect, useState, type ClipboardEvent, type FormEvent } from "react";
import { MessageCircle, Send, Plus, RefreshCw, CheckCircle2 } from "lucide-react";
import { api } from "./api";
import { ErrorMessage } from "./components";
import {
  MAX_TICKET_IMAGES,
  TicketImageGallery,
  TicketImageUploader,
  extractClipboardImages,
  uploadCustomerTicketImage,
} from "./ticketImages";

type Thread = {
  ticket: {
    number: string;
    subject: string;
    status: string;
    updated_at: string;
  };
  messages: {
    id: number;
    author: string;
    content: string;
    images?: string[];
    created_at: string;
  }[];
};

export default function SupportTickets({
  orderNo,
  contact,
}: {
  orderNo: string;
  contact: string;
}) {
  const [threads, setThreads] = useState<Thread[]>([]),
    [loading, setLoading] = useState(true),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    [uploading, setUploading] = useState(false),
    [open, setOpen] = useState(false),
    [subject, setSubject] = useState(""),
    [content, setContent] = useState(""),
    [newImages, setNewImages] = useState<string[]>([]),
    [reply, setReply] = useState(""),
    [replyImages, setReplyImages] = useState<string[]>([]),
    [active, setActive] = useState("");

  async function load(signal?: AbortSignal) {
    setLoading(true);
    setError("");
    try {
      setThreads(
        await api<Thread[]>(
          `/orders/${encodeURIComponent(orderNo)}/tickets?contact=${encodeURIComponent(contact)}`,
          { signal },
        ),
      );
    } catch (e) {
      if (!signal?.aborted) setError((e as Error).message);
    } finally {
      if (!signal?.aborted) setLoading(false);
    }
  }

  useEffect(() => {
    const ctrl = new AbortController();
    load(ctrl.signal);
    return () => ctrl.abort();
  }, [orderNo, contact]);

  async function uploadFiles(
    files: File[],
    current: string[],
    setter: (updater: (prev: string[]) => string[]) => void,
  ) {
    const remaining = MAX_TICKET_IMAGES - current.length;
    if (remaining <= 0) {
      setError(`单条留言最多上传 ${MAX_TICKET_IMAGES} 张截图`);
      return;
    }
    const batch = files.slice(0, remaining);
    setUploading(true);
    setError("");
    try {
      for (const file of batch) {
        const url = await uploadCustomerTicketImage(orderNo, contact, file);
        setter((prev) =>
          prev.includes(url) || prev.length >= MAX_TICKET_IMAGES
            ? prev
            : [...prev, url],
        );
      }
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setUploading(false);
    }
  }

  function handlePaste(
    e: ClipboardEvent,
    current: string[],
    setter: (updater: (prev: string[]) => string[]) => void,
  ) {
    const pasted = extractClipboardImages(e);
    if (pasted.length > 0) {
      e.preventDefault();
      void uploadFiles(pasted, current, setter);
    }
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy || uploading) return;
    if (active) {
      if (reply.trim().length < 2 && replyImages.length === 0) {
        setError("请输入至少 2 个字的留言内容，或上传截图");
        return;
      }
    } else {
      if (content.trim().length < 2 && newImages.length === 0) {
        setError("请填写问题说明，或至少上传一张截图");
        return;
      }
    }
    setBusy(true);
    setError("");
    try {
      if (active) {
        await api(`/orders/${encodeURIComponent(orderNo)}/tickets/${encodeURIComponent(active)}/replies`, {
          method: "POST",
          body: JSON.stringify({
            contact,
            content: reply,
            images: replyImages,
          }),
        });
        setReply("");
        setReplyImages([]);
      } else {
        const t = await api<{ number: string }>(
          `/orders/${encodeURIComponent(orderNo)}/tickets`,
          {
            method: "POST",
            body: JSON.stringify({
              contact,
              subject,
              content,
              images: newImages,
            }),
          },
        );
        setActive(t.number);
        setOpen(false);
        setSubject("");
        setContent("");
        setNewImages([]);
      }
      await load();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  async function closeTicket(ticketNumber: string) {
    if (busy || uploading) return;
    setBusy(true);
    setError("");
    try {
      await api(
        `/orders/${encodeURIComponent(orderNo)}/tickets/${encodeURIComponent(ticketNumber)}/close`,
        {
          method: "POST",
          body: JSON.stringify({ contact }),
        },
      );
      setReply("");
      setReplyImages([]);
      await load();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="support-tickets">
      <div className="support-heading">
        <h3>
          <MessageCircle size={18} />
          订单售后
        </h3>
        <button
          type="button"
          className="text-button"
          disabled={busy || uploading}
          onClick={() => {
            setActive("");
            setOpen(!open);
            setError("");
          }}
        >
          <Plus size={15} />
          提交问题
        </button>
      </div>
      {error && <ErrorMessage>{error}</ErrorMessage>}
      {loading ? (
        <p role="status">正在读取工单…</p>
      ) : threads.length ? (
        <div className="support-list">
          {threads.map((t) => (
            <article key={t.ticket.number}>
              <button
                type="button"
                className="support-ticket-toggle"
                aria-expanded={active === t.ticket.number}
                onClick={() => {
                  setActive(active === t.ticket.number ? "" : t.ticket.number);
                  setReply("");
                  setReplyImages([]);
                  setOpen(false);
                }}
              >
                <strong>{t.ticket.subject}</strong>
                <span
                  className={
                    t.ticket.status === "closed"
                      ? "is-closed"
                      : t.ticket.status === "resolved"
                        ? "is-resolved"
                        : ""
                  }
                >
                  {{
                    open: "处理中",
                    waiting: "等待你的回复",
                    resolved: "已解决",
                    closed: "已关闭",
                  }[t.ticket.status] || t.ticket.status}
                </span>
              </button>
              {active === t.ticket.number && (
                <div className="support-thread">
                  <div className="support-thread-meta">
                    <small>{t.ticket.number}</small>
                    {t.ticket.status !== "closed" && (
                      <button
                        type="button"
                        className="text-button"
                        disabled={busy || uploading}
                        onClick={() => void closeTicket(t.ticket.number)}
                      >
                        <CheckCircle2 size={14} />
                        关闭工单
                      </button>
                    )}
                  </div>
                  {t.messages.map((m) => (
                    <div
                      className={`support-message ${
                        m.author === "merchant"
                          ? "from-merchant"
                          : m.author === "system"
                            ? "from-system"
                            : ""
                      }`}
                      key={m.id}
                    >
                      <div>
                        <b>
                          {m.author === "merchant"
                            ? "店主回复"
                            : m.author === "system"
                              ? "系统通知"
                              : "我的留言"}
                        </b>
                        <time>
                          {new Date(m.created_at).toLocaleString("zh-CN")}
                        </time>
                      </div>
                      {m.content && <p>{m.content}</p>}
                      <TicketImageGallery images={m.images} />
                    </div>
                  ))}
                  {t.ticket.status === "closed" ? (
                    <p className="support-closed-note">
                      该工单已关闭。如需继续售后，请点击右上角「提交问题」新建工单。
                    </p>
                  ) : (
                    <form onSubmit={submit}>
                      <label>
                        继续留言
                        <textarea
                          required={replyImages.length === 0}
                          minLength={replyImages.length === 0 ? 2 : 0}
                          maxLength={4000}
                          rows={3}
                          value={reply}
                          onChange={(e) => setReply(e.target.value)}
                          onPaste={(e) =>
                            handlePaste(e, replyImages, setReplyImages)
                          }
                          placeholder="补充问题或回复店主…（支持 Ctrl+V / ⌘V 直接粘贴截图）"
                        />
                      </label>
                      <TicketImageUploader
                        images={replyImages}
                        disabled={busy}
                        uploading={uploading}
                        onFiles={(files) =>
                          void uploadFiles(files, replyImages, setReplyImages)
                        }
                        onRemove={(url) =>
                          setReplyImages((prev) =>
                            prev.filter((x) => x !== url),
                          )
                        }
                      />
                      <div className="support-thread-actions">
                        <button
                          className="button button-primary"
                          disabled={busy || uploading}
                        >
                          <Send size={15} />
                          {busy ? "发送中…" : "发送留言"}
                        </button>
                        <button
                          type="button"
                          className="button button-ghost"
                          disabled={busy || uploading}
                          onClick={() => void closeTicket(t.ticket.number)}
                        >
                          <CheckCircle2 size={15} />
                          已解决，关闭工单
                        </button>
                      </div>
                    </form>
                  )}
                </div>
              )}
            </article>
          ))}
        </div>
      ) : (
        <p className="support-note">
          遇到使用问题，可以在这里联系店主、上传报错截图并查看回复。
        </p>
      )}
      {open && (
        <form className="support-new" onSubmit={submit}>
          <label>
            问题主题
            <input
              required
              minLength={2}
              maxLength={120}
              value={subject}
              onChange={(e) => setSubject(e.target.value)}
              placeholder="例如：兑换遇到问题"
            />
          </label>
          <label>
            详细说明
            <textarea
              required={newImages.length === 0}
              minLength={newImages.length === 0 ? 2 : 0}
              maxLength={4000}
              rows={4}
              value={content}
              onChange={(e) => setContent(e.target.value)}
              onPaste={(e) => handlePaste(e, newImages, setNewImages)}
              placeholder="请描述具体问题，勿填写密码或完整卡密。（支持 Ctrl+V / ⌘V 直接粘贴截图）"
            />
          </label>
          <TicketImageUploader
            images={newImages}
            disabled={busy}
            uploading={uploading}
            onFiles={(files) =>
              void uploadFiles(files, newImages, setNewImages)
            }
            onRemove={(url) =>
              setNewImages((prev) => prev.filter((x) => x !== url))
            }
          />
          <button
            className="button button-primary"
            disabled={busy || uploading}
          >
            {busy ? "提交中…" : "提交工单"}
          </button>
        </form>
      )}
      <button
        type="button"
        className="text-button support-refresh"
        disabled={loading || busy || uploading}
        onClick={() => load()}
      >
        <RefreshCw size={14} />
        刷新回复
      </button>
    </section>
  );
}
