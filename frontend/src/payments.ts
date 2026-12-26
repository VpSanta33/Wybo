import type { PaymentGateway } from "./api";

export function cashierEstimate(amountCents: number, gateway?: PaymentGateway) {
  const rateBps = gateway?.cashier_fee_bps ?? 0;
  const feeCents = Math.round(amountCents * rateBps / 10000);
  return { amountCents, rateBps, feeCents, totalCents: amountCents + feeCents };
}

export const niuniuTypeOptions = [
  { value: "alipay", label: "支付宝" },
  { value: "wxpay", label: "微信支付" },
  { value: "qqpay", label: "QQ 钱包" },
  { value: "bank", label: "银联支付" },
  { value: "jdpay", label: "京东支付" },
  { value: "paypal", label: "PayPal" },
  { value: "douyinpay", label: "抖音支付" },
] as const;

export const niuniuTypeLabels: Record<string, string> = Object.fromEntries(
  niuniuTypeOptions.map((o) => [o.value, o.label]),
);

export function parseNiuniuTypes(raw?: string): string[] {
  const parsed = (raw || "alipay")
    .split(",")
    .map((v) => v.trim())
    .filter((v) => v in niuniuTypeLabels);
  return parsed.length ? [...new Set(parsed)] : ["alipay"];
}

export const cyberpayTypeOptions = [
  { value: "alipay", label: "支付宝" },
  { value: "wxpay", label: "微信支付" },
  { value: "qqpay", label: "QQ 钱包" },
  { value: "bank", label: "云闪付" },
  { value: "jdpay", label: "京东支付" },
] as const;

export const cyberpayTypeLabels: Record<string, string> = Object.fromEntries(
  cyberpayTypeOptions.map((o) => [o.value, o.label]),
);

export function parseCyberpayTypes(raw?: string): string[] {
  const parsed = (raw || "alipay,wxpay")
    .split(",")
    .map((v) => v.trim())
    .filter((v) => v in cyberpayTypeLabels);
  return parsed.length ? [...new Set(parsed)] : ["alipay", "wxpay"];
}

export function paymentChoiceKey(
  g: Pick<PaymentGateway, "code" | "payment_type">,
) {
  return (g.code === "niuniupay" || g.code === "cyberpay") && g.payment_type
    ? `${g.code}:${g.payment_type}`
    : g.code;
}

export function findPaymentChoice(rows: PaymentGateway[], choice: string) {
  if (!choice) return undefined;
  return (
    rows.find((g) => paymentChoiceKey(g) === choice) ||
    rows.find((g) => g.code === choice)
  );
}

export function paymentMethodLogoCode(
  g: Pick<PaymentGateway, "code" | "payment_type">,
) {
  return g.payment_type &&
    ["alipay", "wxpay", "wechat_pay", "usdt"].includes(g.payment_type)
    ? g.payment_type
    : g.code;
}

export function paymentLogo(code: string) {
  const logos: Record<string, string> = {
    alipay: "/payments/alipay.svg",
    wxpay: "/payments/wxpay.svg",
    wechat_pay: "/payments/wxpay.svg",
    usdt: "/payments/usdt.svg",
    stripe: "/payments/stripe.svg",
    epay: "/payments/epay.svg",
    niuniupay: "/payments/niuniupay.svg",
    cyberpay: "/payments/cyberpay.svg",
    dujiaopay: "/payments/dujiaopay.webp",
    bepusdt: "/payments/bepusdt.svg",
  };
  return logos[code] || logos.epay;
}

export function gatewayValues(config: string): Record<string, string> {
  try {
    const values = JSON.parse(config);
    if (!values || typeof values !== "object" || Array.isArray(values))
      return {};
    return Object.fromEntries(
      Object.entries(values).filter((entry) => typeof entry[1] === "string"),
    ) as Record<string, string>;
  } catch {
    return {};
  }
}

export function defaultPaymentName(
  code: string,
  values: Record<string, string>,
) {
  if (code === "dujiaopay" || code === "bepusdt") return "USDT支付";
  if (code === "niuniupay")
    return (
      parseNiuniuTypes(values.type)
        .map((v) => niuniuTypeLabels[v])
        .filter(Boolean)
        .join(" / ") || "在线支付"
    );
  if (code === "cyberpay")
    return (
      parseCyberpayTypes(values.type)
        .map((v) => cyberpayTypeLabels[v])
        .filter(Boolean)
        .join(" / ") || "在线支付"
    );
  if (code === "epay")
    return (
      (
        { alipay: "支付宝", wxpay: "微信支付", qqpay: "QQ 钱包" } as Record<
          string,
          string
        >
      )[values.type || "alipay"] || "在线支付"
    );
  if (code === "stripe") {
    if (!values.payment_methods || values.payment_methods === "auto")
      return "银行卡 / 支付宝 / 微信";
    const names: Record<string, string> = {
      card: "银行卡",
      alipay: "支付宝",
      wechat_pay: "微信支付",
    };
    return (
      values.payment_methods
        .split(",")
        .map((v) => names[v.trim()])
        .filter(Boolean)
        .join(" / ") || "在线支付"
    );
  }
  return "在线支付";
}
