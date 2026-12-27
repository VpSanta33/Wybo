import { useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import { Link, useSearchParams } from "react-router-dom";
import {
  AlertTriangle,
  ArrowRight,
  KeyRound,
  LoaderCircle,
  Lock,
  RefreshCw,
  ShieldCheck,
  Sparkles,
  Zap,
} from "lucide-react";
import {
  standaloneRedeemCaptchaComplete,
  standaloneRedeemCaptchaParams,
  standaloneRedeemPreflight,
  standaloneRedeemPreview,
  standaloneRedeemRecover,
  standaloneRedeemStatus,
  standaloneRedeemSubmit,
  type CardRedemptionView,
} from "./api";
import { RedemptionModal, type RedeemApiAdapter } from "./InSiteRedemption";
import { useSite } from "./Site";

export default function StandaloneRedeem() {
  const { site } = useSite();
  const [params, setParams] = useSearchParams();
  const initialCode = (params.get("code") || "").trim();

  const [codeInput, setCodeInput] = useState(initialCode);
  const [activeCode, setActiveCode] = useState("");
  const [rec, setRec] = useState<CardRedemptionView | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const sessionTokenRef = useRef("");
  const autoSubmittedRef = useRef(false);

  async function startRedeem(rawCode: string) {
    const trimmed = rawCode.trim();
    if (!trimmed) {
      setError("请输入您的卡密兑换码");
      return;
    }
    setBusy(true);
    setError("");
    try {
      const res = await standaloneRedeemPreview(trimmed, "");
      sessionTokenRef.current = res.session_token;
      setActiveCode(trimmed);
      setRec(res.redemption);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  useEffect(() => {
    if (initialCode && !autoSubmittedRef.current) {
      autoSubmittedRef.current = true;
      void startRedeem(initialCode);
    }
  }, [initialCode]);

  const adapter = useMemo<RedeemApiAdapter>(
    () => ({
      preview: async () => {
        const res = await standaloneRedeemPreview(
          activeCode,
          sessionTokenRef.current,
        );
        sessionTokenRef.current = res.session_token;
        return {
          already_active: res.already_active,
          redemption: res.redemption,
        };
      },
      preflight: async (session: string) => {
        const res = await standaloneRedeemPreflight(
          sessionTokenRef.current,
          session,
        );
        if (res.session_token) sessionTokenRef.current = res.session_token;
        return res;
      },
      recover: async (preflightToken: string) => {
        const res = await standaloneRedeemRecover(
          sessionTokenRef.current,
          preflightToken,
        );
        if (res.session_token) sessionTokenRef.current = res.session_token;
        return res;
      },
      submit: async (payload) => {
        const res = await standaloneRedeemSubmit(
          sessionTokenRef.current,
          payload,
        );
        if (res.session_token) sessionTokenRef.current = res.session_token;
        return res.redemption;
      },
      status: async () => {
        const res = await standaloneRedeemStatus(sessionTokenRef.current);
        if (res.session_token) sessionTokenRef.current = res.session_token;
        return res.redemption;
      },
      captchaParams: async () => {
        return standaloneRedeemCaptchaParams(sessionTokenRef.current);
      },
      captchaComplete: async () => {
        const res = await standaloneRedeemCaptchaComplete(
          sessionTokenRef.current,
        );
        if (res.session_token) sessionTokenRef.current = res.session_token;
        return res;
      },
    }),
    [activeCode],
  );

  function handleSubmitCode(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    void startRedeem(codeInput);
  }

  function handleResetCode() {
    sessionTokenRef.current = "";
    setActiveCode("");
    setRec(null);
    setError("");
    if (params.has("code")) {
      const next = new URLSearchParams(params);
      next.delete("code");
      setParams(next, { replace: true });
    }
  }

  return (
    <div className="container standalone-redeem-page">
      <section className="standalone-redeem-hero">
        <span className="standalone-redeem-eyebrow">
          <Sparkles size={13} aria-hidden="true" />
          {site.site_brand || site.site_name} · 自助兑换中心
        </span>
        <h1>卡密自助兑换充值</h1>
        <p>
          无论您是在本站、Telegram 还是其他渠道获得的兑换卡密，输入卡密即可完成安全预检与一键自助直充。全程加密透传，绝不留存任何账号凭据。
        </p>
        <div className="standalone-redeem-badges">
          <span>
            <ShieldCheck size={14} aria-hidden="true" />
            凭据零落库
          </span>
          <span>
            <Zap size={14} aria-hidden="true" />
            支持 GPT / Claude / Gemini / Grok / X 等全系列
          </span>
          <span>
            <Lock size={14} aria-hidden="true" />
            原生支持 3DS 安全验证与失败重试
          </span>
        </div>
      </section>

      {!rec ? (
        <section className="standalone-redeem-entry">
          <form className="standalone-redeem-form" onSubmit={handleSubmitCode}>
            <label htmlFor="standalone-cdk-input">
              <KeyRound size={16} aria-hidden="true" />
              请输入您的卡密兑换码（CDK）
            </label>
            <div className="standalone-redeem-input-row">
              <input
                id="standalone-cdk-input"
                type="text"
                autoComplete="off"
                spellCheck={false}
                placeholder="粘贴或输入卡密，例如 CDK-XXXX-XXXX"
                value={codeInput}
                onChange={(e) => {
                  setCodeInput(e.target.value);
                  if (error) setError("");
                }}
              />
              <button
                type="submit"
                className="button button-primary"
                disabled={busy || !codeInput.trim()}
              >
                {busy ? (
                  <>
                    <LoaderCircle size={16} className="spin" />
                    正在验码…
                  </>
                ) : (
                  <>
                    立即验码兑换
                    <ArrowRight size={16} />
                  </>
                )}
              </button>
            </div>
            {error && (
              <div className="insite-alert is-danger" role="alert">
                <AlertTriangle size={16} aria-hidden="true" />
                <span>{error}</span>
              </div>
            )}
            <div className="standalone-redeem-tip">
              <span>
                如果您是在本站直接下单购买的顾客，也可以前往{" "}
                <Link to="/orders">我的订单</Link> 免复制卡密直接点「立即兑换充值」。
              </span>
            </div>
          </form>

          <div className="standalone-redeem-steps-grid">
            <article>
              <span>01</span>
              <h3>输入卡密验码</h3>
              <p>系统自动识别卡密对应的平台套餐（ChatGPT / Gemini / Claude 等）与当前状态。</p>
            </article>
            <article>
              <span>02</span>
              <h3>粘贴账号凭据</h3>
              <p>按引导获取目标账号 Session 或通过「泡泡铺 Gemini 插件」一键复制 Cookie。</p>
            </article>
            <article>
              <span>03</span>
              <h3>安全预检与直充</h3>
              <p>自动检测账号套餐、到期日与资格，确认后即刻执行自动充值并实时回显进度。</p>
            </article>
          </div>
        </section>
      ) : (
        <section className="standalone-redeem-workspace">
          <div className="standalone-redeem-codebar">
            <span>
              当前卡密：
              <code>
                {activeCode.length > 10
                  ? `${activeCode.slice(0, 4)}••••${activeCode.slice(-4)}`
                  : "••••••"}
              </code>
            </span>
            <button
              type="button"
              className="standalone-redeem-switch-btn"
              onClick={handleResetCode}
            >
              <RefreshCw size={13} aria-hidden="true" />
              更换其他卡密
            </button>
          </div>
          <RedemptionModal
            key={activeCode}
            orderNo="standalone"
            contact=""
            rec={rec}
            index={0}
            total={1}
            onUpdate={setRec}
            onSyncOrder={() => {}}
            onClose={handleResetCode}
            adapter={adapter}
            inline
            closeLabel="更换卡密"
          />
        </section>
      )}
    </div>
  );
}
