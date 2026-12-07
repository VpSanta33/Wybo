export interface ProductBrand {
  id: string;
  name: string;
  image: string;
  match?: RegExp;
}

const brands: ProductBrand[] = [
  // OpenAI specific products first so they don't fall back to generic ChatGPT.
  { id: "codex", name: "Codex", image: "/brands/codex.svg", match: /\bcodex/i },
  { id: "sora", name: "Sora", image: "/brands/sora.svg", match: /\bsora\b/i },
  {
    id: "chatgpt",
    name: "ChatGPT",
    image: "/brands/chatgpt.svg",
    match: /chatgpt|\bopenai\b|\bgpt(?:\b|\d)/i,
  },
  {
    id: "claude",
    name: "Claude",
    image: "/brands/claude.svg",
    match: /claude|anthropic/i,
  },
  { id: "gemini", name: "Gemini", image: "/brands/gemini.svg" },
  {
    id: "grok",
    name: "Grok",
    image: "/brands/grok.svg",
    match: /grok|\bxai\b/i,
  },
  {
    id: "hermes",
    name: "Nous Hermes",
    image: "/brands/hermes.svg",
    match: /hermes|\bnous/i,
  },
  {
    id: "muse",
    name: "Muse",
    image: "/brands/muse.svg",
    match: /\bmuse(?:\b|spark)/i,
  },
  // Mainstream Chinese AI models & creative platforms.
  {
    id: "deepseek",
    name: "DeepSeek",
    image: "/brands/deepseek.svg",
    match: /deepseek|深度求索/i,
  },
  {
    id: "kimi",
    name: "Kimi",
    image: "/brands/kimi.svg",
    match: /\bkimi|moonshot|月之暗面/i,
  },
  {
    id: "hailuo",
    name: "海螺 AI",
    image: "/brands/hailuo.svg",
    match: /hailuo|海螺/i,
  },
  {
    id: "minimax",
    name: "MiniMax",
    image: "/brands/minimax.svg",
    match: /minimax|稀宇/i,
  },
  {
    id: "qwen",
    name: "Qwen",
    image: "/brands/qwen.svg",
    match: /qwen|通义|千问/i,
  },
  {
    id: "zhipu",
    name: "智谱 GLM",
    image: "/brands/zhipu.svg",
    match: /zhipu|chatglm|\bglm(?:\b|[-_ ]?\d)|智谱|清言/i,
  },
  {
    id: "doubao",
    name: "豆包",
    image: "/brands/doubao.svg",
    match: /doubao|豆包/i,
  },
  {
    id: "jimeng",
    name: "即梦",
    image: "/brands/jimeng.svg",
    match: /jimeng|即梦/i,
  },
  {
    id: "yuanbao",
    name: "元宝",
    image: "/brands/yuanbao.svg",
    match: /yuanbao|元宝/i,
  },
  {
    id: "hunyuan",
    name: "混元",
    image: "/brands/hunyuan.svg",
    match: /hunyuan|混元/i,
  },
  {
    id: "stepfun",
    name: "阶跃星辰",
    image: "/brands/stepfun.svg",
    match: /stepfun|阶跃/i,
  },
  {
    id: "wenxin",
    name: "文心一言",
    image: "/brands/wenxin.svg",
    match: /wenxin|\bernie\b|文心/i,
  },
  {
    id: "spark",
    name: "讯飞星火",
    image: "/brands/spark.svg",
    match: /讯飞|星火|iflytek|sparkdesk/i,
  },
  {
    id: "kling",
    name: "可灵",
    image: "/brands/kling.svg",
    match: /kling|可灵/i,
  },
  { id: "vidu", name: "Vidu", image: "/brands/vidu.svg", match: /\bvidu\b/i },
  {
    id: "mimo",
    name: "MiMo",
    image: "/brands/mimo.svg",
    match: /\bmimo\b|xiaomimimo/i,
  },
  { id: "trae", name: "TRAE", image: "/brands/trae.svg", match: /\btrae\b/i },
  // Mainstream international AI assistants, coding, audio & video tools.
  { id: "perplexity", name: "Perplexity", image: "/brands/perplexity.svg" },
  {
    id: "cursor",
    name: "Cursor",
    image: "/brands/cursor.svg",
    match: /\bcursor\b/i,
  },
  { id: "windsurf", name: "Windsurf", image: "/brands/windsurf.svg" },
  { id: "copilot", name: "Copilot", image: "/brands/copilot.svg" },
  { id: "openclaw", name: "OpenClaw", image: "/brands/openclaw.svg" },
  {
    id: "manus",
    name: "Manus",
    image: "/brands/manus.svg",
    match: /\bmanus\b/i,
  },
  { id: "openrouter", name: "OpenRouter", image: "/brands/openrouter.svg" },
  {
    id: "midjourney",
    name: "Midjourney",
    image: "/brands/midjourney.svg",
    match: /midjourney|\bmj\b/i,
  },
  { id: "suno", name: "Suno", image: "/brands/suno.svg", match: /\bsuno\b/i },
  {
    id: "runway",
    name: "Runway",
    image: "/brands/runway.svg",
    match: /\brunway\b/i,
  },
  { id: "elevenlabs", name: "ElevenLabs", image: "/brands/elevenlabs.svg" },
  { id: "mistral", name: "Mistral", image: "/brands/mistral.svg" },
  { id: "poe", name: "Poe", image: "/brands/poe.svg", match: /\bpoe\b/i },
  {
    id: "meta",
    name: "Meta AI",
    image: "/brands/meta.svg",
    match: /\bmeta\b|\bllama/i,
  },
];

export function productBrand(name: string) {
  const normalized = name.toLowerCase();
  return brands.find((brand) =>
    brand.match ? brand.match.test(name) : normalized.includes(brand.id),
  );
}

export function productTier(name: string) {
  const pro = name.match(/\bpro\s*(5|20|50)\s*x\b/i);
  if (pro) return `PRO ${pro[1]}x`;
  if (/\bultra\b/i.test(name)) return "ULTRA";
  if (/\bplus\b/i.test(name)) return "PLUS";
  if (/\bpro\b/i.test(name)) return "PRO";
  if (/\bgo\b/i.test(name)) return "GO";
  return "MEMBERSHIP";
}

// A zero price means the merchant has not priced this product yet.
export const pricePending = (product: { price_cents: number }) =>
  product.price_cents <= 0;
