export interface ProductBrand {
  id: string;
  name: string;
  image: string;
  match?: RegExp;
}

export const productBrands: ProductBrand[] = [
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
  {
    id: "github-copilot",
    name: "GitHub Copilot",
    image: "/brands/github-copilot.svg",
    match: /github(?:\s*copilot)?|\bgh[\s_-]*copilot\b/i,
  },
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
  return productBrands.find((brand) =>
    brand.match ? brand.match.test(name) : normalized.includes(brand.id),
  );
}

export function productBrandByImage(image?: string) {
  if (!image) return undefined;
  return productBrands.find((brand) => brand.image === image);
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

export interface BrandAura {
  coverBg: string;
  washBg: string;
  passBg: string;
  kickerColor: string;
  maker: string;
}

const brandAuras: Record<string, BrandAura> = {
  chatgpt: {
    maker: "OPENAI",
    kickerColor: "#4338CA",
    washBg: "#EEF1FF",
    passBg: "linear-gradient(135deg, #1D2238 0%, #313B6E 56%, #4A438F 100%)",
    coverBg:
      "radial-gradient(circle at 24% 20%, rgba(79, 70, 229, 0.20), transparent 54%), radial-gradient(circle at 82% 84%, rgba(6, 182, 212, 0.18), transparent 56%), linear-gradient(145deg, #F2F3FF 0%, #EDF8FC 100%)",
  },
  codex: {
    maker: "OPENAI · CODEX",
    kickerColor: "#5B21B6",
    washBg: "#F4EFFE",
    passBg: "linear-gradient(135deg, #1E1633 0%, #432578 58%, #6D28D9 100%)",
    coverBg:
      "radial-gradient(circle at 26% 22%, rgba(124, 58, 237, 0.22), transparent 54%), radial-gradient(circle at 80% 82%, rgba(56, 189, 248, 0.18), transparent 56%), linear-gradient(145deg, #F5F1FF 0%, #EEF4FF 100%)",
  },
  sora: {
    maker: "OPENAI · SORA",
    kickerColor: "#0369A1",
    washBg: "#EDF7FE",
    passBg: "linear-gradient(135deg, #0F2537 0%, #075985 58%, #0284C7 100%)",
    coverBg:
      "radial-gradient(circle at 78% 22%, rgba(56, 189, 248, 0.24), transparent 54%), radial-gradient(circle at 22% 84%, rgba(167, 139, 250, 0.20), transparent 56%), linear-gradient(145deg, #EFF8FF 0%, #F3F0FF 100%)",
  },
  claude: {
    maker: "ANTHROPIC",
    kickerColor: "#C25934",
    washBg: "#FDF1EC",
    passBg: "linear-gradient(135deg, #2E1F1B 0%, #6B3322 55%, #B55434 100%)",
    coverBg:
      "radial-gradient(circle at 78% 22%, rgba(234, 118, 72, 0.24), transparent 54%), radial-gradient(circle at 18% 84%, rgba(245, 158, 11, 0.16), transparent 55%), linear-gradient(145deg, #FFF7F2 0%, #FDEEE5 100%)",
  },
  gemini: {
    maker: "GOOGLE",
    kickerColor: "#0369A1",
    washBg: "#EDF7FE",
    passBg: "linear-gradient(135deg, #0F2537 0%, #1D4ED8 58%, #0284C7 100%)",
    coverBg:
      "radial-gradient(circle at 22% 24%, rgba(59, 130, 246, 0.22), transparent 52%), radial-gradient(circle at 82% 78%, rgba(251, 191, 36, 0.18), transparent 55%), linear-gradient(145deg, #EFF5FF 0%, #F3F0FF 58%, #FFF9EB 100%)",
  },
  grok: {
    maker: "XAI",
    kickerColor: "#0F766E",
    washBg: "#EDF8F6",
    passBg: "linear-gradient(135deg, #142226 0%, #1D4449 55%, #0F766E 100%)",
    coverBg:
      "radial-gradient(circle at 76% 24%, rgba(20, 184, 166, 0.20), transparent 54%), radial-gradient(circle at 24% 80%, rgba(148, 163, 184, 0.22), transparent 55%), linear-gradient(145deg, #F0FAF8 0%, #ECEFF3 100%)",
  },
  cursor: {
    maker: "ANYSPHERE",
    kickerColor: "#4338CA",
    washBg: "#EEF2FF",
    passBg: "linear-gradient(135deg, #181B2C 0%, #313866 56%, #4F46E5 100%)",
    coverBg:
      "radial-gradient(circle at 75% 24%, rgba(99, 102, 241, 0.22), transparent 55%), radial-gradient(circle at 20% 80%, rgba(14, 165, 233, 0.16), transparent 55%), linear-gradient(145deg, #F3F5FF 0%, #E8EEFD 100%)",
  },
  "github-copilot": {
    maker: "GITHUB",
    kickerColor: "#5B21B6",
    washBg: "#F3F1FA",
    passBg: "linear-gradient(135deg, #161B22 0%, #2D264B 56%, #6E40C9 100%)",
    coverBg:
      "radial-gradient(circle at 24% 22%, rgba(110, 64, 201, 0.22), transparent 54%), radial-gradient(circle at 80% 82%, rgba(56, 139, 253, 0.18), transparent 55%), linear-gradient(145deg, #F4F2FA 0%, #EEF4FC 100%)",
  },
  deepseek: {
    maker: "DEEPSEEK",
    kickerColor: "#2563EB",
    washBg: "#EDF3FF",
    passBg: "linear-gradient(135deg, #132245 0%, #1E40AF 58%, #3B82F6 100%)",
    coverBg:
      "radial-gradient(circle at 26% 22%, rgba(77, 107, 254, 0.24), transparent 55%), radial-gradient(circle at 80% 82%, rgba(56, 189, 248, 0.20), transparent 55%), linear-gradient(145deg, #EDF2FF 0%, #E6F6FF 100%)",
  },
  kimi: {
    maker: "MOONSHOT",
    kickerColor: "#0284C7",
    washBg: "#EDF6FF",
    passBg: "linear-gradient(135deg, #122138 0%, #1E4E79 58%, #0284C7 100%)",
    coverBg:
      "radial-gradient(circle at 24% 24%, rgba(23, 131, 255, 0.20), transparent 55%), radial-gradient(circle at 82% 78%, rgba(125, 211, 252, 0.22), transparent 55%), linear-gradient(145deg, #EDF6FF 0%, #E7F0FF 100%)",
  },
  minimax: {
    maker: "MINIMAX",
    kickerColor: "#BE185D",
    washBg: "#FDF1F6",
    passBg: "linear-gradient(135deg, #351525 0%, #831843 58%, #DB2777 100%)",
    coverBg:
      "radial-gradient(circle at 78% 24%, rgba(226, 22, 126, 0.18), transparent 55%), radial-gradient(circle at 22% 82%, rgba(254, 96, 60, 0.18), transparent 55%), linear-gradient(145deg, #FFF2F7 0%, #FFF4EE 100%)",
  },
  perplexity: {
    maker: "PERPLEXITY",
    kickerColor: "#0F766E",
    washBg: "#ECFAF8",
    passBg: "linear-gradient(135deg, #102628 0%, #115E59 58%, #14B8A6 100%)",
    coverBg:
      "radial-gradient(circle at 24% 24%, rgba(20, 184, 166, 0.22), transparent 55%), radial-gradient(circle at 80% 80%, rgba(56, 189, 248, 0.18), transparent 55%), linear-gradient(145deg, #ECFEFC 0%, #E8F6FB 100%)",
  },
  hermes: {
    maker: "NOUS RESEARCH",
    kickerColor: "#9A3412",
    washBg: "#FBF4E8",
    passBg: "linear-gradient(135deg, #2D1E13 0%, #7C2D12 58%, #C2410C 100%)",
    coverBg:
      "radial-gradient(circle at 26% 24%, rgba(245, 158, 11, 0.20), transparent 54%), radial-gradient(circle at 80% 80%, rgba(251, 146, 60, 0.18), transparent 55%), linear-gradient(145deg, #FFFBEB 0%, #FEF3E2 100%)",
  },
  muse: {
    maker: "MUSE AI",
    kickerColor: "#7C3AED",
    washBg: "#F5F0FF",
    passBg: "linear-gradient(135deg, #231738 0%, #5B21B6 58%, #7C3AED 100%)",
    coverBg:
      "radial-gradient(circle at 76% 22%, rgba(168, 85, 247, 0.20), transparent 54%), radial-gradient(circle at 22% 82%, rgba(244, 114, 182, 0.18), transparent 55%), linear-gradient(145deg, #FAF5FF 0%, #FDF2F8 100%)",
  },
};

const fallbackAuras: BrandAura[] = [
  {
    maker: "DIGITAL",
    kickerColor: "#0F766E",
    washBg: "#EDF8F6",
    passBg: "linear-gradient(135deg, #142226 0%, #1D4449 56%, #0F766E 100%)",
    coverBg:
      "radial-gradient(circle at 24% 22%, rgba(45, 212, 191, 0.20), transparent 55%), radial-gradient(circle at 80% 80%, rgba(96, 165, 250, 0.18), transparent 55%), linear-gradient(145deg, #F0FDFA 0%, #EFF6FF 100%)",
  },
  {
    maker: "DIGITAL",
    kickerColor: "#C25934",
    washBg: "#FDF1EC",
    passBg: "linear-gradient(135deg, #2E1F1B 0%, #6B3322 56%, #B55434 100%)",
    coverBg:
      "radial-gradient(circle at 78% 22%, rgba(251, 146, 60, 0.20), transparent 55%), radial-gradient(circle at 20% 82%, rgba(251, 191, 36, 0.16), transparent 55%), linear-gradient(145deg, #FFF8F1 0%, #FEF3E7 100%)",
  },
  {
    maker: "DIGITAL",
    kickerColor: "#4338CA",
    washBg: "#EEF1FF",
    passBg: "linear-gradient(135deg, #1D2238 0%, #313B6E 56%, #4A438F 100%)",
    coverBg:
      "radial-gradient(circle at 25% 24%, rgba(129, 140, 248, 0.20), transparent 55%), radial-gradient(circle at 80% 82%, rgba(192, 132, 252, 0.18), transparent 55%), linear-gradient(145deg, #F5F3FF 0%, #EEF2FF 100%)",
  },
  {
    maker: "DIGITAL",
    kickerColor: "#0369A1",
    washBg: "#EDF7FE",
    passBg: "linear-gradient(135deg, #0F2537 0%, #075985 58%, #0284C7 100%)",
    coverBg:
      "radial-gradient(circle at 76% 24%, rgba(56, 189, 248, 0.22), transparent 55%), radial-gradient(circle at 22% 80%, rgba(125, 211, 252, 0.18), transparent 55%), linear-gradient(145deg, #F0F9FF 0%, #EAF4FF 100%)",
  },
  {
    maker: "DIGITAL",
    kickerColor: "#BE185D",
    washBg: "#FDF1F6",
    passBg: "linear-gradient(135deg, #351525 0%, #831843 58%, #DB2777 100%)",
    coverBg:
      "radial-gradient(circle at 24% 24%, rgba(244, 114, 182, 0.18), transparent 55%), radial-gradient(circle at 82% 80%, rgba(251, 146, 60, 0.16), transparent 55%), linear-gradient(145deg, #FDF2F8 0%, #FFF5F0 100%)",
  },
  {
    maker: "DIGITAL",
    kickerColor: "#047857",
    washBg: "#ECFDF5",
    passBg: "linear-gradient(135deg, #0D2920 0%, #065F46 58%, #059669 100%)",
    coverBg:
      "radial-gradient(circle at 76% 22%, rgba(52, 211, 153, 0.20), transparent 55%), radial-gradient(circle at 20% 82%, rgba(167, 243, 208, 0.20), transparent 55%), linear-gradient(145deg, #ECFDF5 0%, #F0FDF9 100%)",
  },
];

export function brandAura(name: string, index = 0, cover?: string): BrandAura {
  const brand = productBrandByImage(cover) ?? productBrand(name);
  if (brand && brandAuras[brand.id]) return brandAuras[brand.id];
  const base = fallbackAuras[Math.abs(index) % fallbackAuras.length];
  if (brand) {
    return { ...base, maker: brand.name.toUpperCase() };
  }
  return base;
}
