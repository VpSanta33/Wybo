import { useRef, useState, type ChangeEvent, type ClipboardEvent } from "react";
import { createPortal } from "react-dom";
import { ImagePlus, LoaderCircle, X } from "lucide-react";

const env = (import.meta as ImportMeta & { env: Record<string, string> }).env;
const API_BASE = env.VITE_API_BASE_URL || "/api/v1";

const SAFE_TICKET_IMAGE_RE =
  /^\/uploads\/(?:ticket|payment-logo)-[A-Za-z0-9_-]+\.(?:png|jpg|gif)$/;

export const MAX_TICKET_IMAGES = 4;

export function safeTicketImageUrl(url?: string): string {
  const v = (url || "").trim();
  return SAFE_TICKET_IMAGE_RE.test(v) ? v : "";
}

/**
 * Ensures screenshots (including WebP or huge 4K Retina captures) are valid PNG/JPG/GIF
 * within the 5 MB backend limit before uploading.
 */
export async function prepareTicketImageFile(file: File): Promise<File> {
  const mime = (file.type || "").toLowerCase();
  const isNativeAllowed =
    mime === "image/png" || mime === "image/jpeg" || mime === "image/gif";
  const isImage =
    mime.startsWith("image/") ||
    /\.(png|jpe?g|gif|webp|bmp)$/i.test(file.name || "");
  if (!isImage) {
    throw new Error("仅支持上传图片文件（PNG / JPG / GIF / WebP）");
  }
  if (isNativeAllowed && file.size <= 4.5 * 1024 * 1024) {
    return file;
  }
  // Convert WebP or downscale oversized screenshots onto a clean JPEG canvas.
  const imgUrl = URL.createObjectURL(file);
  try {
    const img = await new Promise<HTMLImageElement>((resolve, reject) => {
      const el = new Image();
      el.onload = () => resolve(el);
      el.onerror = () => reject(new Error("无法解析该图片，请改用 PNG 或 JPG 格式截图"));
      el.src = imgUrl;
    });
    const maxEdge = 2048;
    let width = img.naturalWidth || img.width;
    let height = img.naturalHeight || img.height;
    if (width > maxEdge || height > maxEdge) {
      const ratio = Math.min(maxEdge / width, maxEdge / height);
      width = Math.max(1, Math.round(width * ratio));
      height = Math.max(1, Math.round(height * ratio));
    }
    const canvas = document.createElement("canvas");
    canvas.width = width;
    canvas.height = height;
    const ctx = canvas.getContext("2d");
    if (!ctx) {
      throw new Error("浏览器不支持图片处理，请上传小于 5 MB 的 PNG 或 JPG 图片");
    }
    ctx.fillStyle = "#ffffff";
    ctx.fillRect(0, 0, width, height);
    ctx.drawImage(img, 0, 0, width, height);
    const blob = await new Promise<Blob | null>((resolve) =>
      canvas.toBlob(resolve, "image/jpeg", 0.86),
    );
    if (!blob || blob.size > 5 * 1024 * 1024) {
      throw new Error("截图体积过大，请裁剪后重新上传（上限 5 MB）");
    }
    return new File([blob], "screenshot.jpg", { type: "image/jpeg" });
  } finally {
    URL.revokeObjectURL(imgUrl);
  }
}

export async function uploadCustomerTicketImage(
  orderNo: string,
  contact: string,
  rawFile: File,
): Promise<string> {
  const file = await prepareTicketImageFile(rawFile);
  const body = new FormData();
  body.append("contact", contact);
  body.append("file", file);
  const res = await fetch(
    `${API_BASE}/orders/${encodeURIComponent(orderNo)}/tickets/upload`,
    {
      method: "POST",
      body,
      signal: AbortSignal.timeout(30000),
    },
  );
  let parsed: { code?: number; message?: string; data?: { url?: string } } | null = null;
  try {
    parsed = await res.json();
  } catch {
    parsed = null;
  }
  if (!res.ok || !parsed || parsed.code !== 0 || !parsed.data?.url) {
    throw new Error(parsed?.message || "截图上传失败，请稍后重试");
  }
  return parsed.data.url;
}

export function extractClipboardImages(e: ClipboardEvent): File[] {
  const items = e.clipboardData?.items;
  if (!items) return [];
  const files: File[] = [];
  for (let i = 0; i < items.length; i += 1) {
    const item = items[i];
    if (item.kind === "file" && item.type.startsWith("image/")) {
      const f = item.getAsFile();
      if (f) files.push(f);
    }
  }
  return files;
}

export function TicketImageGallery({ images }: { images?: string[] }) {
  const [preview, setPreview] = useState("");
  const valid = (images || []).map(safeTicketImageUrl).filter(Boolean);
  if (!valid.length) return null;
  return (
    <>
      <div className="ticket-images-grid">
        {valid.map((url) => (
          <button
            key={url}
            type="button"
            className="ticket-image-thumb"
            onClick={() => setPreview(url)}
            aria-label="查看大图"
          >
            <img src={url} alt="工单截图" loading="lazy" decoding="async" />
          </button>
        ))}
      </div>
      {preview &&
        typeof document !== "undefined" &&
        createPortal(
          <div
            className="ticket-lightbox"
            role="dialog"
            aria-modal="true"
            aria-label="截图预览"
            onClick={() => setPreview("")}
          >
            <button
              type="button"
              className="ticket-lightbox-close"
              onClick={() => setPreview("")}
              aria-label="关闭预览"
            >
              <X size={20} />
            </button>
            <img
              src={preview}
              alt="工单截图大图"
              onClick={(e) => e.stopPropagation()}
            />
          </div>,
          document.body,
        )}
    </>
  );
}

export function TicketImageUploader({
  images,
  disabled,
  uploading,
  onFiles,
  onRemove,
}: {
  images: string[];
  disabled?: boolean;
  uploading?: boolean;
  onFiles: (files: File[]) => void;
  onRemove: (url: string) => void;
}) {
  const inputRef = useRef<HTMLInputElement>(null);
  const canAdd = images.length < MAX_TICKET_IMAGES && !disabled && !uploading;
  function handleChange(e: ChangeEvent<HTMLInputElement>) {
    const picked = Array.from(e.target.files || []);
    e.target.value = "";
    if (picked.length) onFiles(picked);
  }
  return (
    <div className="ticket-uploader">
      <div className="ticket-uploader-bar">
        <input
          ref={inputRef}
          type="file"
          accept="image/png,image/jpeg,image/gif,image/webp"
          multiple
          hidden
          onChange={handleChange}
        />
        <button
          type="button"
          className="ticket-upload-btn"
          disabled={!canAdd}
          onClick={() => inputRef.current?.click()}
        >
          {uploading ? (
            <>
              <LoaderCircle size={14} className="spin" />
              正在上传截图…
            </>
          ) : (
            <>
              <ImagePlus size={14} />
              上传截图（{images.length}/{MAX_TICKET_IMAGES}）
            </>
          )}
        </button>
        <span className="ticket-upload-hint">
          支持 PNG / JPG / GIF / WebP，或在输入框直接粘贴（Ctrl+V / ⌘V）
        </span>
      </div>
      {images.length > 0 && (
        <div className="ticket-preview-strip">
          {images.map((url) => (
            <div className="ticket-preview-item" key={url}>
              <img src={url} alt="待发送截图" />
              <button
                type="button"
                className="ticket-preview-remove"
                aria-label="移除截图"
                disabled={disabled || uploading}
                onClick={() => onRemove(url)}
              >
                <X size={12} />
              </button>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
