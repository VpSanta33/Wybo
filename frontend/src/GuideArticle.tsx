import { useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";
import {
  ArrowLeft,
  ArrowRight,
  BookOpen,
  Headphones,
  LoaderCircle,
  Plus,
} from "lucide-react";
import { api, demoMode } from "./api";

export interface GuideSummary {
  slug: string;
  title: string;
  short_title: string;
  description: string;
  count: number;
  last_mod?: string;
}

interface GuideProductRow {
  id: number;
  name: string;
  price: string;
  price_cents: number;
  unit_note?: string;
  delivery: string;
  availability: string;
  highlight: string;
}

interface GuideArticleData {
  slug: string;
  title: string;
  short_title: string;
  description: string;
  lead: string;
  table_title: string;
  unit_header?: string;
  products: GuideProductRow[];
  sections: { heading: string; paragraphs?: string[]; bullets?: string[] }[];
  faqs: { q: string; a: string }[];
  updated_at?: string;
  others?: GuideSummary[];
}

export function matchGuideSlugForProduct(name: string): string {
  const low = name.toLowerCase();
  if (low.includes("chatgpt") && (low.includes("go") || low.includes("plus") || low.includes("pro"))) {
    return "chatgpt-plans";
  }
  if (low.includes("gemini")) return "gemini-plans";
  if (low.includes("codex")) return "codex-credits";
  return "";
}

export function usePublicGuides(enabled = true) {
  const [guides, setGuides] = useState<GuideSummary[]>([]);
  useEffect(() => {
    if (!enabled || demoMode) {
      setGuides([]);
      return;
    }
    const controller = new AbortController();
    api<GuideSummary[]>("/guides", { signal: controller.signal })
      .then((rows) => {
        if (!controller.signal.aborted) setGuides(rows || []);
      })
      .catch(() => {
        if (!controller.signal.aborted) setGuides([]);
      });
    return () => controller.abort();
  }, [enabled]);
  return guides;
}

export default function GuideArticle({ onHelp }: { onHelp: () => void }) {
  const { slug = "" } = useParams();
  const [article, setArticle] = useState<GuideArticleData | null>(null);
  const [loading, setLoading] = useState(true);
  const [notFound, setNotFound] = useState(false);

  useEffect(() => {
    if (!slug || demoMode) {
      setArticle(null);
      setNotFound(true);
      setLoading(false);
      return;
    }
    const controller = new AbortController();
    setLoading(true);
    setNotFound(false);
    api<GuideArticleData>(`/guides/${encodeURIComponent(slug)}`, {
      signal: controller.signal,
    })
      .then((data) => {
        if (!controller.signal.aborted) {
          setArticle(data);
          setLoading(false);
        }
      })
      .catch(() => {
        if (!controller.signal.aborted) {
          setArticle(null);
          setNotFound(true);
          setLoading(false);
        }
      });
    return () => controller.abort();
  }, [slug]);

  if (loading) {
    return (
      <section className="container inner-page guide-article-page">
        <div className="store-loading" role="status">
          <LoaderCircle className="spin" size={26} />
          <h2>正在加载选购指南</h2>
          <p>正在同步最新商品价格与库存…</p>
        </div>
      </section>
    );
  }

  if (notFound || !article) {
    return (
      <div className="empty-page container">
        <BookOpen size={36} aria-hidden="true" />
        <h1>这篇指南暂不可用</h1>
        <p>返回购买指南或商店首页，查看当前在售的数字商品。</p>
        <Link className="button button-primary" to="/guide">
          返回购买指南
          <ArrowRight size={17} />
        </Link>
      </div>
    );
  }

  const updatedLabel = article.updated_at
    ? new Date(article.updated_at).toLocaleDateString("zh-CN")
    : "";

  return (
    <article className="container inner-page guide-article-page">
      <nav className="guide-breadcrumb" aria-label="面包屑导航">
        <Link to="/" className="back-link">
          <ArrowLeft size={16} />
          首页
        </Link>
        <span aria-hidden="true">/</span>
        <Link to="/guide">购买指南</Link>
        <span aria-hidden="true">/</span>
        <span>{article.short_title}</span>
      </nav>

      <header className="guide-article-header">
        <span className="guide-article-badge">
          <BookOpen size={14} aria-hidden="true" />
          选购与对比指南{updatedLabel ? ` · 价格同步于 ${updatedLabel}` : ""}
        </span>
        <h1>{article.title}</h1>
        <p className="guide-article-lead">{article.lead}</p>
      </header>

      <section className="guide-article-block" aria-labelledby="guide-compare-heading">
        <h2 id="guide-compare-heading">{article.table_title}</h2>
        <div className="guide-compare-wrap">
          <table className="guide-compare-table">
            <thead>
              <tr>
                <th>套餐</th>
                <th>当前售价</th>
                {article.unit_header && <th>{article.unit_header}</th>}
                <th>发货方式</th>
                <th>库存状态</th>
                <th>要点说明</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              {article.products.map((row) => (
                <tr key={row.id}>
                  <td>
                    <Link className="guide-product-link" to={`/p/${row.id}`}>
                      {row.name}
                    </Link>
                  </td>
                  <td className="guide-price-cell">{row.price}</td>
                  {article.unit_header && <td>{row.unit_note || "—"}</td>}
                  <td>{row.delivery}</td>
                  <td>
                    <span
                      className={`guide-stock-pill ${
                        row.availability === "暂时售罄" ? "is-empty" : ""
                      }`}
                    >
                      {row.availability}
                    </span>
                  </td>
                  <td>{row.highlight}</td>
                  <td>
                    <Link className="guide-buy-link" to={`/p/${row.id}`}>
                      查看
                      <ArrowRight size={13} aria-hidden="true" />
                    </Link>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      {article.sections.map((section) => (
        <section className="guide-article-block" key={section.heading}>
          <h2>{section.heading}</h2>
          {section.paragraphs?.map((text, i) => (
            <p key={i}>{text}</p>
          ))}
          {section.bullets && section.bullets.length > 0 && (
            <ul className="guide-bullet-list">
              {section.bullets.map((item, i) => (
                <li key={i}>{item}</li>
              ))}
            </ul>
          )}
        </section>
      ))}

      {article.faqs.length > 0 && (
        <section className="guide-article-block">
          <h2>常见问题解答</h2>
          <div className="faq-list">
            {article.faqs.map((item, i) => (
              <details key={item.q}>
                <summary>
                  <span className="faq-number">0{i + 1}</span>
                  {item.q}
                  <Plus size={17} aria-hidden="true" />
                </summary>
                <p>{item.a}</p>
              </details>
            ))}
          </div>
        </section>
      )}

      {article.others && article.others.length > 0 && (
        <section className="guide-article-block" aria-label="更多选购指南">
          <h2>更多选购与对比指南</h2>
          <div className="guide-topic-grid">
            {article.others.map((g) => (
              <Link className="guide-topic-card" key={g.slug} to={`/guides/${g.slug}`}>
                <strong>{g.short_title}</strong>
                <p>{g.description}</p>
                <span>
                  阅读对比（{g.count} 个在售套餐）
                  <ArrowRight size={14} aria-hidden="true" />
                </span>
              </Link>
            ))}
          </div>
        </section>
      )}

      <div className="guide-bottom">
        <Headphones size={28} aria-hidden="true" />
        <div>
          <h2>下单前仍有疑问？</h2>
          <p>如需确认库存、升级路径或大额下单，可直接联系店铺客服。</p>
        </div>
        <button onClick={onHelp} className="button button-secondary">
          联系客服
          <Headphones size={17} />
        </button>
      </div>

      <Link className="button button-primary guide-cta" to="/">
        返回首页挑选套餐
        <ArrowRight size={17} />
      </Link>
    </article>
  );
}
