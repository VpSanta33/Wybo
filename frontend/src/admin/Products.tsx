import { useEffect, useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import {
  ArrowRight,
  Check,
  Copy,
  FolderPlus,
  ImagePlus,
  LoaderCircle,
  Pencil,
  Plus,
  Search,
  Tags,
  Trash2,
  Upload,
} from "lucide-react";
import { BrandImage } from "../ProductVisual";
import {
  productBrand,
  productBrandByImage,
  productBrands,
} from "../productBrands";
import { useAccess } from "./access";
import { Modal } from "../components";
import {
  adminApi,
  useAdminQuery,
  useAllProducts,
  yuan,
  toCents,
  type AdminProduct,
  type AdminCategory,
} from "./api";
import {
  Banner,
  Busy,
  Empty,
  Field,
  PageHeading,
  QueryError,
  Status,
} from "./ui";

function ProductPicture({ name, cover }: { name: string; cover?: string }) {
  const [failed, setFailed] = useState(false);
  if (cover && !failed) {
    const isBrandSvg = cover.startsWith("/brands/");
    return (
      <img
        className={isBrandSvg ? "brand-image" : undefined}
        src={cover}
        alt={`${name || "商品"}图片`}
        onError={() => setFailed(true)}
      />
    );
  }
  if (productBrand(name)) {
    return <BrandImage name={name} />;
  }
  return <ImagePlus size={24} />;
}

export const REGION_PRESETS = ["美区", "土耳其", "菲区", "日区", "港区", "英区", "全球"];

function ProductEditor({
  product,
  copyFrom,
  categories,
  onClose,
  onSaved,
}: {
  product: AdminProduct | null;
  copyFrom?: AdminProduct | null;
  categories: AdminCategory[];
  onClose: () => void;
  onSaved: (created?: boolean) => void;
}) {
  const seed = product ?? copyFrom ?? null;
  const isDuplicate = !product && !!copyFrom;
  const [name, setName] = useState(
    isDuplicate && seed ? `${seed.name}（副本）` : seed?.name || "",
  );
  const [region, setRegion] = useState(seed?.region || "");
  const [category, setCategory] = useState(
    seed?.category_id || categories[0]?.id || 0,
  );
  const [cost, setCost] = useState(
    seed?.cost_cents == null ? "" : (seed.cost_cents / 100).toFixed(2),
  );
  const [price, setPrice] = useState(
    seed ? (seed.price_cents / 100).toFixed(2) : "",
  );
  const [description, setDescription] = useState(seed?.description || "");
  const [cover, setCover] = useState(seed?.cover || "");
  const [brandPickerOpen, setBrandPickerOpen] = useState(false);
  const [brandQuery, setBrandQuery] = useState("");
  const [deliveryMode, setDeliveryMode] = useState(
    seed?.delivery_mode || "auto",
  );
  const [uploading, setUploading] = useState(false);
  const [guide, setGuide] = useState(seed?.redeem_guide || "");
  const [redeemUrl, setRedeemUrl] = useState(seed?.redeem_url || "");
  const [directRedeem, setDirectRedeem] = useState(seed?.direct_redeem ?? false);
  const [redeemHint, setRedeemHint] = useState(seed?.redeem_product_hint || "auto");
  const [billingCycleDays, setBillingCycleDays] = useState(
    seed?.billing_cycle_days ?? 0,
  );
  const [isNew, setIsNew] = useState(seed?.is_new ?? false);
  const [featured, setFeatured] = useState(isDuplicate ? false : (seed?.featured ?? false));
  const [enabled, setEnabled] = useState(seed?.enabled ?? true);
  const [sort, setSort] = useState(String(seed?.sort ?? 0));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  let profit: number | null = null;
  try {
    if (price && cost) profit = toCents(price) - toCents(cost);
  } catch {
    /* Incomplete decimal input has no preview. */
  }
  async function save(e: FormEvent) {
    e.preventDefault();
    if (busy || uploading) return;
    setBusy(true);
    setError("");
    try {
      const parsedSort = sort.trim() === "" ? 0 : Number(sort.trim());
      if (!Number.isSafeInteger(parsedSort) || parsedSort < -999999 || parsedSort > 999999) {
        throw new Error("排序权重须为 -999999 到 999999 之间的整数");
      }
      await adminApi(product ? `/products/${product.id}` : "/products", {
        method: product ? "PUT" : "POST",
        body: JSON.stringify({
          name: name.trim(),
          region: region.trim(),
          category_id: category,
          description,
          cover,
          delivery_mode: deliveryMode,
          cost_cents: toCents(cost),
          price_cents: toCents(price),
          redeem_guide: guide,
          redeem_url: redeemUrl.trim(),
          direct_redeem: deliveryMode === "auto" ? directRedeem : false,
          redeem_product_hint: deliveryMode === "auto" && directRedeem ? redeemHint : "",
          billing_cycle_days: billingCycleDays,
          is_new: isNew,
          featured,
          enabled,
          sort: parsedSort,
        }),
      });
      onSaved(!product);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function upload(file: File) {
    setError("");
    if (file.size > 2 * 1024 * 1024 || !/\.(png|jpe?g|gif)$/i.test(file.name)) {
      setError("请选择不超过 2 MB 的 PNG、JPG 或 GIF 图片");
      return;
    }
    setUploading(true);
    try {
      const body = new FormData();
      body.append("file", file);
      const result = await adminApi<{ url: string }>("/upload", {
        method: "POST",
        body,
      });
      setCover(result.url);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setUploading(false);
    }
  }
  return (
    <Modal
      title={product ? "编辑商品" : isDuplicate ? "复制商品" : "新增商品"}
      onClose={() => {
        if (!busy && !uploading) onClose();
      }}
    >
      <form className="a-editor" onSubmit={save}>
        <span className="a-eyebrow">
          {isDuplicate ? "DUPLICATE PRODUCT" : "PRODUCT & PRICING"}
        </span>
        <h2>
          {product ? "编辑商品" : isDuplicate ? "复制并创建新商品" : "添一份新好物"}
        </h2>
        <p>
          {isDuplicate && copyFrom
            ? `已继承「${copyFrom.name}」的分类、图片、价格、兑换方式与说明，按需改名或调整地区即可保存。`
            : "成本与售价分开记录，利润自然清楚。"}
        </p>
        {error && <Banner>{error}</Banner>}
        <Field label="商品名称">
          <input
            required
            maxLength={128}
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="例如 ChatGPT Plus · 一个月"
          />
        </Field>
        <div className="a-form-grid">
          <Field label="商品分类">
            <select
              required
              value={category}
              onChange={(e) => setCategory(Number(e.target.value))}
            >
              <option value={0} disabled>
                请选择分类
              </option>
              {categories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                  {!c.enabled ? "（已停用）" : ""}
                </option>
              ))}
            </select>
          </Field>
          <Field
            label="适用地区（选填）"
            hint="填写后前台自动按地区分组筛选，避免同名混淆"
          >
            <input
              maxLength={16}
              value={region}
              onChange={(e) => setRegion(e.target.value)}
              placeholder="如 美区、土耳其、菲区、日区"
            />
          </Field>
        </div>
        <div className="a-region-presets" aria-label="快捷地区标签">
          <span>快捷选择地区：</span>
          {REGION_PRESETS.map((r) => (
            <button
              key={r}
              type="button"
              className={region.trim() === r ? "is-active" : undefined}
              onClick={() => setRegion(region.trim() === r ? "" : r)}
            >
              {r}
            </button>
          ))}
          {region.trim() && (
            <button
              type="button"
              className="is-clear"
              onClick={() => setRegion("")}
            >
              清空
            </button>
          )}
        </div>
        <div className="a-form-grid">
          <Field label="采购成本（元）">
            <input
              required
              type="number"
              min="0"
              max="100000000"
              step="0.01"
              inputMode="decimal"
              placeholder="105.00"
              value={cost}
              onChange={(e) => setCost(e.target.value)}
            />
          </Field>
          <Field label="销售价格（元）" hint="填 0 表示待定价，前台不可购买">
            <input
              required
              type="number"
              min="0"
              max="100000000"
              step="0.01"
              inputMode="decimal"
              placeholder="115.00"
              value={price}
              onChange={(e) => setPrice(e.target.value)}
            />
          </Field>
          <Field label="排序权重" hint="数字越小越靠前，可填负数置顶">
            <input
              type="number"
              min={-999999}
              max={999999}
              step={1}
              placeholder="0"
              value={sort}
              onChange={(e) => setSort(e.target.value)}
            />
          </Field>
        </div>
        <div
          className={`a-price-preview ${profit !== null && profit < 0 ? "is-loss" : ""}`}
        >
          <span>预计每份销售利润</span>
          <strong>{profit === null ? "—" : yuan(profit)}</strong>
          <small>
            {profit !== null && price && Number(price) > 0
              ? `利润率 ${((profit / toCents(price)) * 100).toFixed(2)}%`
              : "售价 − 采购成本"}
          </small>
        </div>
        <div className="a-product-image-field">
          <span>商品图片</span>
          <div className="a-product-image-upload">
            <div className="a-product-image-preview">
              <ProductPicture key={cover} name={name} cover={cover} />
            </div>
            <div>
              <div className="a-catalog-actions">
                <button
                  type="button"
                  className={`a-button ${brandPickerOpen ? "primary" : ""}`}
                  disabled={busy || uploading}
                  onClick={() => setBrandPickerOpen((v) => !v)}
                >
                  <Tags size={15} />
                  {brandPickerOpen ? "收起内置图标" : "选择内置图标"}
                </button>
                <label className="a-button a-logo-upload">
                  {uploading ? (
                    <LoaderCircle size={15} className="spin" />
                  ) : (
                    <Upload size={15} />
                  )}
                  {uploading ? "上传中…" : cover ? "上传自定义" : "上传图片"}
                  <input
                    type="file"
                    aria-label="上传商品图片"
                    accept="image/png,image/jpeg,image/gif"
                    disabled={busy || uploading}
                    onChange={(e) => {
                      const file = e.target.files?.[0];
                      e.target.value = "";
                      if (file) void upload(file);
                    }}
                  />
                </label>
                {cover && (
                  <button
                    type="button"
                    className="a-button"
                    disabled={busy || uploading}
                    onClick={() => setCover("")}
                  >
                    恢复自动匹配
                  </button>
                )}
              </div>
              <p className="a-hint">
                {(() => {
                  const picked = productBrandByImage(cover);
                  if (picked) {
                    return `已选用内置品牌图标：${picked.name}，保存商品后生效。`;
                  }
                  const matched = !cover ? productBrand(name) : undefined;
                  if (matched) {
                    return `已按商品名自动匹配：${matched.name}；也可手动选择内置图标或上传自定义图片。`;
                  }
                  return `内置 ${productBrands.length} 个品牌图标（含 GitHub Copilot 等），或上传 PNG / JPG / GIF（最大 2 MB）。`;
                })()}
              </p>
            </div>
          </div>
          {brandPickerOpen && (
            <div className="a-brand-picker">
              <input
                type="search"
                className="a-brand-picker-search"
                placeholder="筛选内置图标，例如 GitHub Copilot、ChatGPT、Claude、Cursor…"
                value={brandQuery}
                onChange={(e) => setBrandQuery(e.target.value)}
              />
              <div className="a-brand-picker-grid">
                {productBrands
                  .filter((b) => {
                    const q = brandQuery.trim().toLowerCase();
                    if (!q) return true;
                    return (
                      b.name.toLowerCase().includes(q) ||
                      b.id.toLowerCase().includes(q) ||
                      Boolean(b.match?.test(q))
                    );
                  })
                  .map((b) => {
                    const active = cover === b.image;
                    return (
                      <button
                        type="button"
                        key={b.id}
                        className={`a-brand-picker-item ${active ? "is-selected" : ""}`}
                        onClick={() => {
                          setCover(b.image);
                          setBrandPickerOpen(false);
                        }}
                      >
                        <img src={b.image} alt="" width={20} height={20} />
                        <span>{b.name}</span>
                      </button>
                    );
                  })}
              </div>
            </div>
          )}
        </div>
        <Field
          label="发货方式"
          hint={
            deliveryMode === "manual"
              ? "无需预存卡密；付款后等待店主在订单详情填写发货内容，每份一行。"
              : "需要导入卡密，付款成功后自动发放；库存不足时不能下单。"
          }
        >
          <select
            value={deliveryMode}
            onChange={(e) => {
              const next = e.target.value === "manual" ? "manual" : "auto";
              setDeliveryMode(next);
              if (next === "manual") setDirectRedeem(false);
            }}
          >
            <option value="auto">自动发货</option>
            <option value="manual">手工发货</option>
          </select>
        </Field>
        {deliveryMode === "auto" && (
          <div className="a-direct-redeem-box">
            <label className="a-check">
              <input
                type="checkbox"
                checked={directRedeem}
                onChange={(e) => setDirectRedeem(e.target.checked)}
              />
              启用站内直接兑换（接自建代充服务，购买后在订单页内完成充值）
            </label>
            {directRedeem && (
              <Field
                label="代充商品识别类型"
                hint="默认「自动识别」由代充服务根据卡密套餐返回；也可显式指定以便展示更精准的凭据获取引导。"
              >
                <select
                  value={redeemHint}
                  onChange={(e) => setRedeemHint(e.target.value)}
                >
                  <option value="auto">自动识别（推荐）</option>
                  <option value="gpt">ChatGPT (gpt)</option>
                  <option value="claude">Claude (claude)</option>
                  <option value="grok">Grok / SuperGrok (grok)</option>
                  <option value="x">X Premium (x)</option>
                  <option value="gemini">Gemini (gemini)</option>
                  <option value="nous">Nous Hermes (nous)</option>
                  <option value="devin">Devin (devin)</option>
                  <option value="opencode">opencode (opencode)</option>
                </select>
              </Field>
            )}
          </div>
        )}
        <Field
          label="商品说明"
          hint="建议写清套餐规格、适用地区、开通方式与质保售后，有助于 Google 收录与提高转化。"
        >
          <textarea
            rows={3}
            value={description}
            onChange={(e) => setDescription(e.target.value)}
          />
        </Field>
        <Field
          label="兑换地址"
          hint="留空使用“站点设置 → 基本信息”中的默认兑换地址；单独填写可覆盖，订单页和发货邮件同步生效"
        >
          <input
            type="url"
            maxLength={255}
            value={redeemUrl}
            onChange={(e) => setRedeemUrl(e.target.value)}
            placeholder="留空使用站点默认兑换地址"
          />
        </Field>
        <Field
          label="兑换说明"
          hint="说明如何使用卡密、需要登录哪个账号，以及兑换步骤"
        >
          <textarea
            rows={2}
            value={guide}
            onChange={(e) => setGuide(e.target.value)}
          />
        </Field>
        <Field
          label="续费提醒周期"
          hint="开启「到期续费提醒」后，按此周期提前给老客发送续费邮件"
        >
          <select
            value={billingCycleDays}
            onChange={(e) => setBillingCycleDays(Number(e.target.value))}
          >
            <option value={0}>按商品名自动识别（月付 30 天 / 季付 90 天 / 年付 365 天）</option>
            <option value={30}>固定 30 天（月付订阅）</option>
            <option value={90}>固定 90 天（季付订阅）</option>
            <option value={180}>固定 180 天（半年订阅）</option>
            <option value={365}>固定 365 天（年付订阅）</option>
            <option value={-1}>关闭此商品的续费提醒（如一次性额度/买断）</option>
          </select>
        </Field>
        <div className="a-product-flags">
          <label className="a-check">
            <input
              type="checkbox"
              checked={enabled}
              onChange={(e) => setEnabled(e.target.checked)}
            />
            在前台上架销售
          </label>
          <label className="a-check">
            <input
              type="checkbox"
              checked={isNew}
              onChange={(e) => setIsNew(e.target.checked)}
            />
            标记为「上新 NEW」（前台展示上新角标与顶部速报条）
          </label>
          <label className="a-check">
            <input
              type="checkbox"
              checked={featured}
              onChange={(e) => setFeatured(e.target.checked)}
            />
            首屏卡组置顶主推（优先展示在首页右侧通行证正面）
          </label>
        </div>
        <div className="a-form-actions">
          <button
            type="button"
            className="a-button"
            disabled={busy || uploading}
            onClick={onClose}
          >
            取消
          </button>
          <button className="a-button primary" disabled={busy || uploading}>
            {busy ? (
              <LoaderCircle size={16} className="spin" />
            ) : (
              <Check size={16} />
            )}
            {isDuplicate ? "保存为新商品" : "保存商品"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
export default function Products({
  base,
  notify,
}: {
  base: string;
  notify: (m: string) => void;
}) {
  const { can, user } = useAccess();
  const q = useAllProducts();
  const c = useAdminQuery<AdminCategory[]>("/categories");
  const [search, setSearch] = useState("");
  const [catFilter, setCatFilter] = useState<number>(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(15);
  const [edit, setEdit] = useState<AdminProduct | null | undefined>(undefined);
  const [copySource, setCopySource] = useState<AdminProduct | null>(null);
  const [selectedIds, setSelectedIds] = useState<number[]>([]);
  const [batchBusy, setBatchBusy] = useState(false);
  const [batchRegion, setBatchRegion] = useState("");
  const [batchDeltaYuan, setBatchDeltaYuan] = useState("");
  const [togglingId, setTogglingId] = useState<number | null>(null);
  const [categoryOpen, setCategoryOpen] = useState(false);
  const [newCategory, setNewCategory] = useState("");
  const [newCategorySort, setNewCategorySort] = useState("0");
  const [editingCategory, setEditingCategory] = useState<{
    id: number;
    name: string;
    sort: string;
  } | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [removing, setRemoving] = useState<{
    kind: "products" | "categories";
    id: number;
    name: string;
  } | null>(null);
  const [deleteBusy, setDeleteBusy] = useState(false);
  const [deleteError, setDeleteError] = useState("");
  function requestDelete(
    kind: "products" | "categories",
    item: { id: number; name: string },
  ) {
    setDeleteError("");
    setRemoving({ kind, id: item.id, name: item.name });
  }
  async function remove() {
    if (!removing || deleteBusy) return;
    setDeleteBusy(true);
    setDeleteError("");
    try {
      const query = removing.kind === "categories" ? `?product_count=${memberCount}` : "";
      await adminApi(`/${removing.kind}/${removing.id}${query}`, {
        method: "DELETE",
      });
      notify(memberCount > 0
        ? `已删除分类「${removing.name}」及其中的 ${memberCount} 件商品`
        : `「${removing.name}」已删除`);
      setRemoving(null);
    } catch (e) {
      setDeleteError((e as Error).message);
    } finally {
      q.reload();
      c.reload();
      setDeleteBusy(false);
    }
  }
  function parseCategorySort(raw: string): number | null {
    const trimmed = raw.trim();
    if (trimmed === "") return 0;
    if (!/^-?\d+$/.test(trimmed)) return null;
    const value = Number(trimmed);
    if (!Number.isSafeInteger(value) || value < -999999 || value > 999999) return null;
    return value;
  }
  async function categorySave(e: FormEvent) {
    e.preventDefault();
    if (busy || !can("catalog.write")) return;
    const name = (editingCategory?.name ?? newCategory).trim();
    if (!name) return;
    const sort = parseCategorySort(editingCategory?.sort ?? newCategorySort);
    if (sort === null) {
      setError("分类权重须为 -999999 到 999999 之间的整数");
      return;
    }
    setBusy(true);
    setError("");
    try {
      await adminApi(editingCategory ? `/categories/${editingCategory.id}` : "/categories", {
        method: editingCategory ? "PUT" : "POST",
        body: JSON.stringify({ name, sort }),
      });
      if (editingCategory) setEditingCategory(null);
      else {
        setNewCategory("");
        setNewCategorySort("0");
      }
      c.reload();
      notify(editingCategory ? "分类已保存" : "分类已添加");
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  function closeCategoryEdit() {
    if (busy) return;
    setError("");
    setEditingCategory(null);
  }
  async function toggleEnabled(p: AdminProduct) {
    if (togglingId !== null || !can("catalog.write")) return;
    setTogglingId(p.id);
    try {
      await adminApi(`/products/${p.id}`, {
        method: "PUT",
        body: JSON.stringify({ enabled: !p.enabled }),
      });
      q.reload();
      notify(p.enabled ? `已下架「${p.name}」` : `已上架「${p.name}」`);
    } catch (e) {
      notify((e as Error).message);
    } finally {
      setTogglingId(null);
    }
  }
  async function runBatch(
    action: "enable" | "disable" | "set_region" | "adjust_price",
  ) {
    if (!selectedIds.length || batchBusy || !can("catalog.write")) return;
    const payload: Record<string, unknown> = { ids: selectedIds, action };
    if (action === "set_region") {
      payload.region = batchRegion.trim();
    } else if (action === "adjust_price") {
      const val = Number(batchDeltaYuan.trim());
      if (!Number.isFinite(val) || val === 0) {
        notify("请填写非零调价金额（正数涨价，负数降价，单位元）");
        return;
      }
      payload.delta_cents = Math.round(val * 100);
    }
    setBatchBusy(true);
    try {
      const res = await adminApi<{ affected: number }>("/products/batch", {
        method: "POST",
        body: JSON.stringify(payload),
      });
      setSelectedIds([]);
      setBatchDeltaYuan("");
      q.reload();
      notify(`批量操作成功，共更新 ${res.affected} 件商品`);
    } catch (e) {
      notify((e as Error).message);
    } finally {
      setBatchBusy(false);
    }
  }
  const products = q.data?.list || [];
  const memberCount = removing?.kind === "categories"
    ? products.filter((p) => p.category_id === removing.id).length
    : 0;
  const searchLower = search.trim().toLowerCase();
  const filtered = products.filter((p) => {
    if (catFilter > 0 && p.category_id !== catFilter) return false;
    if (!searchLower) return true;
    return (
      p.name.toLowerCase().includes(searchLower) ||
      (p.region || "").toLowerCase().includes(searchLower)
    );
  });
  const totalPages = Math.max(1, Math.ceil(filtered.length / pageSize));
  const safePage = Math.min(page, totalPages);
  const pagedProducts = filtered.slice(
    (safePage - 1) * pageSize,
    safePage * pageSize,
  );
  useEffect(() => {
    setPage(1);
  }, [search, catFilter, pageSize]);
  useEffect(() => {
    if (page > totalPages) setPage(totalPages);
  }, [page, totalPages]);

  if ((q.loading && !q.data) || (c.loading && !c.data)) return <Busy />;
  if (q.error || c.error)
    return (
      <QueryError
        error={q.error || c.error}
        reload={() => {
          q.reload();
          c.reload();
        }}
      />
    );
  const missing = products.filter((p) => p.cost_cents === null).length;
  return (
    <>
      <PageHeading
        title="商品与定价"
        description="好商品，合理定价；每一份利润都有依据。"
      >
        <button
          className="a-button"
          disabled={!can("catalog.write")}
          onClick={() => {
            setError("");
            setCategoryOpen(true);
          }}
        >
          <Tags size={15} />
          商品分类
        </button>
        <button
          className="a-button primary"
          onClick={() => {
            setCopySource(null);
            setEdit(null);
          }}
          disabled={!c.data?.length || !can("catalog.write")}
        >
          <Plus size={16} />
          新增商品
        </button>
      </PageHeading>
      {missing > 0 && user?.role !== "support" && (
        <div className="a-inline-note">
          <ImagePlus size={17} />
          <p>
            <strong>{missing} 件商品尚未设置采购成本</strong> ·
            保存成本后，新订单就会自动记录利润。
          </p>
        </div>
      )}
      <section className="a-panel">
        <div className="a-list-toolbar">
          <div>
            <h2>
              全部商品{" "}
              <span className="a-count">
                {catFilter > 0 || searchLower
                  ? `${filtered.length} / ${q.data?.total || products.length}`
                  : q.data?.total || products.length}
              </span>
            </h2>
          </div>
          <div className="a-products-toolbar-controls">
            <select
              className="a-filter-select"
              aria-label="按分类筛选商品"
              value={catFilter}
              onChange={(e) => setCatFilter(Number(e.target.value))}
            >
              <option value={0}>全部分类</option>
              {c.data?.map((cat) => (
                <option key={cat.id} value={cat.id}>
                  {cat.name}
                </option>
              ))}
            </select>
            <label className="a-search">
              <Search size={16} />
              <input
                aria-label="搜索商品"
                placeholder="搜索商品名或地区…"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
              />
            </label>
          </div>
        </div>
        {selectedIds.length > 0 && can("catalog.write") && (
          <div className="a-batch-bar" role="region" aria-label="批量操作商品">
            <span className="a-batch-count">
              已选 <strong>{selectedIds.length}</strong> 件
            </span>
            <div className="a-batch-actions">
              <button
                type="button"
                className="a-button"
                disabled={batchBusy}
                onClick={() => void runBatch("enable")}
              >
                批量上架
              </button>
              <button
                type="button"
                className="a-button"
                disabled={batchBusy}
                onClick={() => void runBatch("disable")}
              >
                批量下架
              </button>
              <div className="a-batch-inline">
                <input
                  maxLength={16}
                  placeholder="地区（留空则清空）"
                  value={batchRegion}
                  onChange={(e) => setBatchRegion(e.target.value)}
                />
                <button
                  type="button"
                  className="a-button"
                  disabled={batchBusy}
                  onClick={() => void runBatch("set_region")}
                >
                  设地区
                </button>
              </div>
              <div className="a-batch-inline">
                <input
                  type="number"
                  step="0.01"
                  placeholder="加减价（如 +5 或 -10）"
                  value={batchDeltaYuan}
                  onChange={(e) => setBatchDeltaYuan(e.target.value)}
                />
                <button
                  type="button"
                  className="a-button"
                  disabled={batchBusy || !batchDeltaYuan.trim()}
                  onClick={() => void runBatch("adjust_price")}
                >
                  调价
                </button>
              </div>
              <button
                type="button"
                className="a-table-button"
                disabled={batchBusy}
                onClick={() => setSelectedIds([])}
              >
                取消选择
              </button>
            </div>
          </div>
        )}
        {pagedProducts.length ? (
          <div className="a-table-wrap">
            <table className="a-products-table">
              <thead>
                <tr>
                  {can("catalog.write") && (
                    <th className="a-check-col">
                      <input
                        type="checkbox"
                        aria-label="全选当前页商品"
                        checked={
                          pagedProducts.length > 0 &&
                          pagedProducts.every((p) => selectedIds.includes(p.id))
                        }
                        onChange={(e) => {
                          const pageIds = pagedProducts.map((p) => p.id);
                          if (e.target.checked) {
                            setSelectedIds((prev) =>
                              Array.from(new Set([...prev, ...pageIds])),
                            );
                          } else {
                            setSelectedIds((prev) =>
                              prev.filter((id) => !pageIds.includes(id)),
                            );
                          }
                        }}
                      />
                    </th>
                  )}
                  <th>商品</th>
                  {user?.role !== "support" && <th>采购成本</th>}
                  <th>售价</th>
                  {user?.role !== "support" && <th>预计单份利润</th>}
                  <th>库存</th>
                  <th>状态</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {pagedProducts.map((p) => (
                  <tr key={p.id}>
                    {can("catalog.write") && (
                      <td className="a-check-col">
                        <input
                          type="checkbox"
                          aria-label={`选择 ${p.name}`}
                          checked={selectedIds.includes(p.id)}
                          onChange={(e) => {
                            setSelectedIds((prev) =>
                              e.target.checked
                                ? prev.includes(p.id)
                                  ? prev
                                  : [...prev, p.id]
                                : prev.filter((id) => id !== p.id),
                            );
                          }}
                        />
                      </td>
                    )}
                    <td>
                      <div className="a-product-cell">
                        <span className="a-product-avatar">
                          <ProductPicture
                            key={p.cover}
                            name={p.name}
                            cover={p.cover}
                          />
                        </span>
                        <div>
                          <strong>
                            {p.name}
                            {p.region && (
                              <span className="a-mini-tag is-region">
                                {p.region}
                              </span>
                            )}
                            {p.is_new && <span className="a-mini-tag is-new">NEW</span>}
                            {p.featured && <span className="a-mini-tag is-pin">置顶</span>}
                          </strong>
                          <small>
                            {c.data?.find((c) => c.id === p.category_id)
                              ?.name || "未分类"}{" "}
                            · #{p.id}
                            {p.sort !== 0 ? ` · 权重 ${p.sort}` : ""}
                          </small>
                        </div>
                      </div>
                    </td>
                    {user?.role !== "support" && (
                      <td>
                        {p.cost_cents === null ? (
                          <span className="a-muted">待设置</span>
                        ) : (
                          yuan(p.cost_cents)
                        )}
                      </td>
                    )}
                    <td>
                      {p.price_cents > 0 ? (
                        yuan(p.price_cents)
                      ) : (
                        <span className="a-muted">待定价</span>
                      )}
                    </td>
                    {user?.role !== "support" && (
                      <td
                        className={
                          p.cost_cents !== null &&
                          p.price_cents - p.cost_cents < 0
                            ? "a-negative"
                            : "a-profit"
                        }
                      >
                        {p.cost_cents === null || p.price_cents === 0
                          ? "—"
                          : yuan(p.price_cents - p.cost_cents)}
                      </td>
                    )}
                    <td>
                      {p.delivery_mode === "manual" ? (
                        <span className="a-muted">按需发货</span>
                      ) : (
                        <Link
                          className={
                            p.stock <= 5 ? "a-stock-low" : "a-text-link"
                          }
                          to={
                            can("inventory")
                              ? `${base}/inventory?product=${p.id}`
                              : `${base}/products`
                          }
                        >
                          {p.stock} 份
                        </Link>
                      )}
                    </td>
                    <td>
                      <button
                        type="button"
                        className="a-status-toggle"
                        disabled={!can("catalog.write") || togglingId === p.id}
                        title={p.enabled ? "点击快捷下架" : "点击快捷上架"}
                        onClick={() => void toggleEnabled(p)}
                      >
                        <Status
                          value={p.enabled ? "completed" : "disabled"}
                          label={
                            togglingId === p.id
                              ? "切换中…"
                              : p.enabled
                                ? "已上架"
                                : "已下架"
                          }
                        />
                      </button>
                      <small>
                        {p.delivery_mode === "manual" ? "手工发货" : "自动发货"}
                        {p.direct_redeem ? " · 站内直充" : ""}
                      </small>
                    </td>
                    <td>
                      <div className="a-catalog-actions">
                        <button
                          className="a-table-button"
                          aria-label={`编辑 ${p.name}`}
                          disabled={!can("catalog.write")}
                          onClick={() => {
                            setCopySource(null);
                            setEdit(p);
                          }}
                        >
                          <Pencil size={14} />
                          编辑
                        </button>
                        <button
                          className="a-table-button"
                          aria-label={`复制 ${p.name}`}
                          title="复制此商品配置并快速创建新商品"
                          disabled={!can("catalog.write")}
                          onClick={() => {
                            setCopySource(p);
                            setEdit(null);
                          }}
                        >
                          <Copy size={14} />
                          复制
                        </button>
                        <button
                          className="a-table-button a-danger-text"
                          aria-label={`删除 ${p.name}`}
                          disabled={!can("catalog.write")}
                          onClick={() => requestDelete("products", p)}
                        >
                          <Trash2 size={14} />
                          删除
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <Empty
            title={search ? "没有找到这件商品" : "小铺还没有商品"}
            text={search ? "试试其他名称。" : "先添加分类，再创建第一件商品。"}
          />
        )}
        <div className="a-table-footer a-products-footer">
          <div className="a-products-footer-info">
            <span>
              共 {filtered.length} 件商品 · 第 {safePage} / {totalPages} 页
            </span>
            <span className="a-products-footer-note">
              库存由可售卡密自动计算 <ArrowRight size={12} />
            </span>
          </div>
          <div className="a-pagination">
            <select
              className="a-pagesize-select"
              aria-label="每页显示条数"
              value={pageSize}
              onChange={(e) => setPageSize(Number(e.target.value))}
            >
              <option value={10}>10 条/页</option>
              <option value={15}>15 条/页</option>
              <option value={20}>20 条/页</option>
              <option value={50}>50 条/页</option>
            </select>
            <button
              type="button"
              className="a-button"
              disabled={safePage <= 1}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
            >
              上一页
            </button>
            <button
              type="button"
              className="a-button"
              disabled={safePage >= totalPages}
              onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
            >
              下一页
            </button>
          </div>
        </div>
      </section>
      {edit !== undefined && (
        <ProductEditor
          key={edit ? `edit-${edit.id}` : copySource ? `copy-${copySource.id}` : "new"}
          product={edit}
          copyFrom={copySource}
          categories={c.data || []}
          onClose={() => {
            setEdit(undefined);
            setCopySource(null);
          }}
          onSaved={(created) => {
            const wasCopy = !edit && !!copySource;
            setEdit(undefined);
            setCopySource(null);
            if (created) setPage(1);
            q.reload();
            notify(
              wasCopy
                ? "已复制并创建新商品，前台下次加载即会更新"
                : "商品已保存，前台下次加载即会更新",
            );
          }}
        />
      )}
      {categoryOpen && (
        <Modal
          title="商品分类"
          onClose={() => {
            if (!busy && !deleteBusy) setCategoryOpen(false);
          }}
        >
          <div className="a-editor">
            <span className="a-eyebrow">CATEGORIES</span>
            <h2>商品分类</h2>
            <p>用于前台顶部分类和商品归属。权重数字越低，排名越靠前（同权重按创建顺序）。</p>
            {!editingCategory && error && <Banner>{error}</Banner>}
            <div className="a-category-list">
              {c.data?.map((x) => (
                <div key={x.id}>
                  <span>
                    <FolderPlus size={16} />
                    {x.name}
                    <small className="a-category-sort">权重 {x.sort}</small>
                  </span>
                  <div className="a-catalog-actions">
                    <Status
                      value={x.enabled ? "completed" : "disabled"}
                      label={x.enabled ? "启用中" : "已停用"}
                    />
                    <button
                      className="a-table-button"
                      aria-label={`编辑分类 ${x.name}`}
                      disabled={busy || deleteBusy || !can("catalog.write")}
                      onClick={() => {
                        setError("");
                        setEditingCategory({
                          id: x.id,
                          name: x.name,
                          sort: String(x.sort),
                        });
                      }}
                    >
                      <Pencil size={14} />
                      编辑
                    </button>
                    <button
                      className="a-table-button a-danger-text"
                      aria-label={`删除分类 ${x.name}`}
                      disabled={busy || deleteBusy || !can("catalog.write")}
                      onClick={() => requestDelete("categories", x)}
                    >
                      <Trash2 size={14} />
                      删除
                    </button>
                  </div>
                </div>
              ))}
            </div>
            <form onSubmit={categorySave}>
              <div className="a-category-form-grid">
                <Field label="新增分类名称">
                  <input
                    required
                    maxLength={64}
                    value={newCategory}
                    onChange={(e) => setNewCategory(e.target.value)}
                    placeholder="例如 Gemini"
                  />
                </Field>
                <Field label="权重" hint="数字越低越靠前">
                  <input
                    type="number"
                    min={-999999}
                    max={999999}
                    step={1}
                    value={newCategorySort}
                    onChange={(e) => setNewCategorySort(e.target.value)}
                    placeholder="0"
                  />
                </Field>
              </div>
              <button className="a-button primary" disabled={busy || !newCategory.trim()}>
                <Plus size={15} />
                添加分类
              </button>
            </form>
          </div>
        </Modal>
      )}
      {editingCategory && (
        <Modal title="编辑分类" onClose={closeCategoryEdit}>
          <form className="a-editor" onSubmit={categorySave}>
            <h2>编辑分类</h2>
            <Field label="分类名称">
              <input
                autoFocus
                required
                maxLength={64}
                disabled={busy}
                value={editingCategory.name}
                onChange={(e) =>
                  setEditingCategory({ ...editingCategory, name: e.target.value })
                }
              />
            </Field>
            <Field label="权重" hint="数字越低，排名越靠前；默认 0，可填负数置顶。">
              <input
                type="number"
                required
                min={-999999}
                max={999999}
                step={1}
                disabled={busy}
                value={editingCategory.sort}
                onChange={(e) =>
                  setEditingCategory({ ...editingCategory, sort: e.target.value })
                }
              />
            </Field>
            {error && <Banner>{error}</Banner>}
            <div className="a-form-actions">
              <button type="button" className="a-button" disabled={busy} onClick={closeCategoryEdit}>
                取消
              </button>
              <button className="a-button primary" disabled={busy || !editingCategory.name.trim()}>
                {busy ? <LoaderCircle size={16} className="spin" /> : <Check size={16} />}
                保存分类
              </button>
            </div>
          </form>
        </Modal>
      )}
      {removing && (
        <Modal
          title={removing.kind === "products" ? "删除商品" : "删除分类"}
          onClose={() => {
            if (!deleteBusy) setRemoving(null);
          }}
        >
          <div className="a-editor">
            <h2>删除{removing.kind === "products" ? "商品" : "分类"}？</h2>
            <p>
              {removing.kind === "products"
                ? `将删除商品「${removing.name}」。`
                : `将删除分类「${removing.name}」及其中的全部商品（共 ${memberCount} 件，含已下架商品）。`}
            </p>
            <p className="a-hint">
              删除后无法在后台恢复。已有订单、卡密和采购记录会保留。
            </p>
            {deleteError && <Banner>{deleteError}</Banner>}
            <div className="a-form-actions">
              <button
                className="a-button"
                disabled={deleteBusy}
                onClick={() => setRemoving(null)}
              >
                取消
              </button>
              <button
                className="a-button danger"
                disabled={deleteBusy}
                onClick={() => void remove()}
              >
                {deleteBusy ? "删除中…" : "确认删除"}
              </button>
            </div>
          </div>
        </Modal>
      )}
    </>
  );
}
