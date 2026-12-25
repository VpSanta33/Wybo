import {
  accountHint,
  buildExportPayload,
  buildFilename,
  emailFromAccountHTML,
  hasRequiredAuthCookies,
  missingCoreCookies,
  normalizeCookies,
  validEmail,
} from "./core.mjs";

const GOOGLE_ORIGINS = ["http://*.google.com/*", "https://*.google.com/*"];
const VERSION = chrome.runtime.getManifest().version;
const $ = (id) => document.getElementById(id);

let currentSnapshot = null;
let busy = false;

$("version").textContent = "v" + VERSION;

function setStatus(text, tone = "") {
  const el = $("status-msg");
  el.textContent = text;
  el.className = "status-msg" + (tone ? " is-" + tone : "");
}

function setBusy(v) {
  busy = v;
  $("refresh").disabled = v;
  $("grant").disabled = v;
  const ready = !!currentSnapshot && currentSnapshot.cookies.length > 0;
  $("copy-cookie").disabled = v || !ready;
  $("export-json").disabled = v || !ready;
}

function isAccountTab(tab) {
  try {
    return new URL(tab?.url || "").origin === "https://myaccount.google.com";
  } catch {
    return false;
  }
}

function readPageEmailMainWorld() {
  if (location.origin !== "https://myaccount.google.com") return "";
  return typeof window.WIZ_global_data?.oPEP7c === "string"
    ? window.WIZ_global_data.oPEP7c
    : "";
}

async function getActiveTab() {
  const tabs = await chrome.tabs.query({ active: true, currentWindow: true });
  return tabs[0];
}

async function detectGoogleEmail(tab) {
  if (Number.isInteger(tab?.id) && isAccountTab(tab)) {
    try {
      const res = await chrome.scripting.executeScript({
        target: { tabId: tab.id },
        world: "MAIN",
        func: readPageEmailMainWorld,
      });
      const email = res?.[0]?.result;
      if (validEmail(email)) return email;
    } catch {
      // fall through to fetch
    }
  }
  const hint = accountHint(tab?.url || "");
  const url = "https://myaccount.google.com/?authuser=" + encodeURIComponent(hint);
  try {
    const resp = await fetch(url, {
      credentials: "include",
      cache: "no-store",
      redirect: "follow",
      signal: AbortSignal.timeout(10000),
    });
    if (!resp.ok) return "";
    if (new URL(resp.url).origin !== "https://myaccount.google.com") return "";
    return emailFromAccountHTML(await resp.text());
  } catch {
    return "";
  }
}

async function refresh() {
  if (busy) return;
  setBusy(true);
  $("grant").hidden = true;
  $("badge").className = "badge";
  $("badge").textContent = "读取中";
  setStatus("正在读取当前浏览器的 Google 登录态…");

  try {
    const granted = await chrome.permissions.contains({ origins: GOOGLE_ORIGINS });
    if (!granted) {
      currentSnapshot = null;
      $("grant").hidden = false;
      $("email").textContent = "需要授权读取 Google Cookie";
      $("meta").textContent = "请点击下方授权按钮";
      $("badge").className = "badge is-warn";
      $("badge").textContent = "待授权";
      setStatus("尚未获得 Google 站点 Cookie 读取权限，点击下方按钮授权后自动重试。", "error");
      return;
    }

    const tab = await getActiveTab();
    const stores = await chrome.cookies.getAllCookieStores();
    const store =
      stores.find((s) => s.tabIds.includes(tab?.id)) ||
      (stores.length >= 1 ? stores[0] : null);
    if (!store) {
      throw new Error("未找到当前浏览器窗口的 Cookie 存储区");
    }

    const rawCookies = await chrome.cookies.getAll({
      domain: "google.com",
      storeId: store.id,
    });
    const cookies = normalizeCookies(rawCookies);
    const email = await detectGoogleEmail(tab);

    if (!cookies.length || !hasRequiredAuthCookies(cookies)) {
      currentSnapshot = null;
      $("email").textContent = email || "未检测到 Google 登录状态";
      $("meta").textContent = `已读取 ${cookies.length} 条 Cookie（缺少核心登录凭据）`;
      $("badge").className = "badge is-warn";
      $("badge").textContent = "未登录";
      setStatus(
        "请先点击「① 打开 / 切换 Google 账号页」登录需要充值的 Google 账号，再点「重新读取」。",
        "error",
      );
      return;
    }

    currentSnapshot = { email, cookies };
    const missing = missingCoreCookies(cookies);
    $("email").textContent = email || "已检测到 Google 登录 Cookie";
    $("meta").textContent = `已读取 ${cookies.length} 条有效 Google Cookie`;
    $("badge").className = "badge is-ok";
    $("badge").textContent = "已就绪";
    if (missing.length > 0) {
      setStatus(
        `已读取登录 Cookie（建议核对邮箱：${email || "请在 Google 账号页确认"}），点下方按钮一键复制后粘贴到泡泡铺即可。`,
      );
    } else {
      setStatus(
        "账号与核心 Cookie 读取完整！点击「② 一键复制 Gemini Cookie」，回到泡泡铺粘贴即可。",
        "ok",
      );
    }
  } catch (err) {
    currentSnapshot = null;
    $("email").textContent = "读取未完成";
    $("meta").textContent = "请重试";
    $("badge").className = "badge is-warn";
    $("badge").textContent = "待确认";
    setStatus(err instanceof Error ? err.message : "读取失败，请先打开 Google 账号页并重试。", "error");
  } finally {
    setBusy(false);
  }
}

$("refresh").addEventListener("click", () => void refresh());

$("grant").addEventListener("click", async () => {
  try {
    const ok = await chrome.permissions.request({ origins: GOOGLE_ORIGINS });
    if (ok) {
      await refresh();
    } else {
      setStatus("未授予读取权限，请在浏览器弹框中点击允许后重试。", "error");
    }
  } catch {
    setStatus("请求权限失败，请重试。", "error");
  }
});

$("open-account").addEventListener("click", async () => {
  try {
    const tabs = await chrome.tabs.query({
      currentWindow: true,
      url: "https://myaccount.google.com/*",
    });
    if (tabs[0]?.id) {
      await chrome.tabs.update(tabs[0].id, { active: true });
    } else {
      await chrome.tabs.create({ url: "https://myaccount.google.com/" });
    }
  } catch {
    setStatus("无法打开 Google 账号页，请手动访问 myaccount.google.com。", "error");
  }
});

$("copy-cookie").addEventListener("click", async () => {
  if (!currentSnapshot || busy) return;
  const payload = buildExportPayload(
    currentSnapshot.email,
    currentSnapshot.cookies,
    VERSION,
  );
  const text = JSON.stringify(payload);
  try {
    await navigator.clipboard.writeText(text);
    setStatus(
      `已复制完整 Cookie JSON（${(text.length / 1024).toFixed(1)} KB）！请切回泡泡铺站内兑换弹窗粘贴提交。`,
      "ok",
    );
  } catch {
    setStatus("自动复制受限，请点击下方「导出 .json 文件」并在泡泡铺弹窗导入。", "error");
  }
});

$("export-json").addEventListener("click", () => {
  if (!currentSnapshot || busy) return;
  const payload = buildExportPayload(
    currentSnapshot.email,
    currentSnapshot.cookies,
    VERSION,
  );
  const text = JSON.stringify(payload, null, 2) + "\n";
  const blob = new Blob([text], { type: "application/json;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = buildFilename(currentSnapshot.email);
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  setStatus("已导出 .json 文件，可在泡泡铺兑换弹窗点击「从 .json 文件导入」。", "ok");
});

void refresh();
