export function isGoogleHost(value) {
  const domain = String(value || "").replace(/^\./, "").toLowerCase();
  return domain === "google.com" || domain.endsWith(".google.com");
}

export function validEmail(value) {
  return (
    typeof value === "string" &&
    value.length <= 254 &&
    /^[^\s<>"'\\/@]+@[^\s<>"'\\/@]+\.[^\s<>"'\\/@]+$/.test(value)
  );
}

export function accountHint(raw) {
  try {
    const url = new URL(raw);
    if (url.protocol !== "https:" || !isGoogleHost(url.hostname)) return "0";
    const hint =
      url.searchParams.get("authuser") ||
      url.pathname.match(/\/u\/(\d+)(?:\/|$)/)?.[1];
    return hint && (/^\d{1,3}$/.test(hint) || validEmail(hint)) ? hint : "0";
  } catch {
    return "0";
  }
}

export function emailFromAccountHTML(html) {
  const candidates = new Set();
  for (const match of html.matchAll(/"oPEP7c"\s*:\s*("(?:\\.|[^"\\])*")/g)) {
    try {
      const value = JSON.parse(match[1]);
      if (validEmail(value)) candidates.add(value);
    } catch {
      // ignore malformed match
    }
  }
  if (candidates.size !== 1) return "";
  return [...candidates][0];
}

export function normalizeCookies(input, now = Date.now() / 1000) {
  const cookies = [];
  const sameSites = { no_restriction: "None", lax: "Lax", strict: "Strict" };
  for (const c of input) {
    if (
      !c ||
      !isGoogleHost(c.domain) ||
      typeof c.name !== "string" ||
      typeof c.value !== "string" ||
      !String(c.path || "/").startsWith("/")
    ) {
      continue;
    }
    const session = c.session === true || c.expirationDate === undefined;
    if (!session && (!Number.isFinite(c.expirationDate) || c.expirationDate <= now)) {
      continue;
    }
    const cookie = {
      name: c.name,
      value: c.value,
      domain: c.domain,
      path: c.path || "/",
      secure: c.secure === true,
      httpOnly: c.httpOnly === true,
      session,
      expires: session ? -1 : c.expirationDate,
    };
    if (sameSites[c.sameSite]) cookie.sameSite = sameSites[c.sameSite];
    cookies.push(cookie);
  }
  return cookies.sort((a, b) =>
    `${a.domain}\n${a.path}\n${a.name}`.localeCompare(
      `${b.domain}\n${b.path}\n${b.name}`,
    ),
  );
}

const REQUIRED_ANY = [
  "SID",
  "SAPISID",
  "APISID",
  "__Secure-1PSID",
  "__Secure-3PSID",
  "__Secure-1PAPISID",
];

export function hasRequiredAuthCookies(cookies) {
  const names = new Set(cookies.map((c) => c.name));
  return REQUIRED_ANY.some((name) => names.has(name));
}

export function missingCoreCookies(cookies) {
  const names = new Set(
    cookies
      .filter((c) => c.domain === ".google.com" && c.path === "/")
      .map((c) => c.name),
  );
  return ["SID", "HSID", "APISID"].filter((name) => !names.has(name));
}

export function buildExportPayload(email, cookies, version, now = new Date()) {
  const payload = {
    format: "google-cookie-export/v1",
    source: "google-cookie-exporter",
    ...(validEmail(email) ? { email } : {}),
    exported_at: now.toISOString(),
    exporter_version: version,
    cookie_check: {
      complete: missingCoreCookies(cookies).length === 0,
      missing: missingCoreCookies(cookies),
    },
    cookies,
  };
  return payload;
}

export function buildFilename(email, now = new Date()) {
  const pad = (n) => String(n).padStart(2, "0");
  const stamp =
    `${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}-` +
    `${pad(now.getHours())}${pad(now.getMinutes())}${pad(now.getSeconds())}`;
  const safeEmail = (email || "google-account").replace(/[^A-Za-z0-9@._+-]/g, "_");
  return `google-cookie_${safeEmail}_${stamp}.json`;
}
