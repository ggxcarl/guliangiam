const SIGNIN_URL_STORAGE_KEY = "signinUrl";

function resolveSigninUrlStorage(storage?: Storage) {
  if (storage) {
    return storage;
  }

  if (typeof window === "undefined") {
    return null;
  }

  return window.sessionStorage;
}

export function loadStoredSigninUrl(storage?: Storage) {
  return resolveSigninUrlStorage(storage)?.getItem(SIGNIN_URL_STORAGE_KEY) ?? "";
}

export function storeSigninUrlFromLocation(values: {
  pathname: string;
  search: string;
  storage?: Storage;
}) {
  const targetStorage = resolveSigninUrlStorage(values.storage);
  if (!targetStorage) {
    return;
  }

  targetStorage.setItem(SIGNIN_URL_STORAGE_KEY, `${values.pathname}${values.search}`);
}

function resolvePromptRedirectBase(base?: string) {
  if (base !== undefined) {
    return base;
  }

  return typeof window === "undefined" ? undefined : window.location.origin;
}

function hasControlCharacter(value: string) {
  return Array.from(value).some((character) => {
    const code = character.charCodeAt(0);
    return code <= 0x1f || code === 0x7f;
  });
}

function parseSafePromptRedirectUrl(redirectUri: string, base?: string): URL | null {
  const trimmed = redirectUri.trim();

  // Encoded backslashes are decoded by URLSearchParams and create parser
  // differentials between WHATWG URL handling and some server/proxy clients.
  // OAuth callback targets also must not carry raw whitespace/control chars.
  if (!trimmed || /\s/.test(trimmed) || trimmed.includes("\\") || hasControlCharacter(trimmed)) {
    return null;
  }

  let target: URL;
  try {
    target = new URL(trimmed, resolvePromptRedirectBase(base));
  } catch {
    return null;
  }

  if (target.protocol !== "http:" && target.protocol !== "https:") {
    return null;
  }

  // Credentials in a callback URL are unnecessary and are a phishing vector.
  if (target.username || target.password) {
    return null;
  }

  return target;
}

function isAllowedPromptRedirectTarget(
  target: URL,
  values: { base?: string; allowedRedirectUris?: readonly string[] },
) {
  const allowedRedirectUris = values.allowedRedirectUris ?? [];
  if (allowedRedirectUris.length > 0) {
    const targetHref = target.toString();
    return allowedRedirectUris.some((allowedUri) => {
      const allowedTarget = parseSafePromptRedirectUrl(allowedUri, values.base);
      return allowedTarget?.toString() === targetHref;
    });
  }

  const resolvedBase = resolvePromptRedirectBase(values.base);
  if (!resolvedBase) {
    return false;
  }

  try {
    return target.origin === new URL(resolvedBase).origin;
  } catch {
    return false;
  }
}

function resolveInternalSigninUrl(value?: string) {
  if (!value) {
    return "";
  }

  const trimmed = value.trim();
  if (
    !trimmed.startsWith("/") ||
    trimmed.startsWith("//") ||
    trimmed.startsWith("/\\") ||
    trimmed.includes("\\") ||
    hasControlCharacter(trimmed)
  ) {
    return "";
  }

  return trimmed;
}

export function resolvePromptRedirectUrl(values: {
  search: string;
  storedSigninUrl?: string;
  base?: string;
  allowedRedirectUris?: readonly string[];
}) {
  const params = new URLSearchParams(values.search);
  const redirectUri = params.get("redirectUri");
  const code = params.get("code");
  const state = params.get("state");
  const oauth = params.get("oauth");

  if (!redirectUri || !code || !state) {
    return oauth === "true" ? resolveInternalSigninUrl(values.storedSigninUrl) : "";
  }

  const target = parseSafePromptRedirectUrl(redirectUri, values.base);
  if (!target || !isAllowedPromptRedirectTarget(target, values)) {
    return "";
  }

  target.searchParams.set("code", code);
  target.searchParams.set("state", state);
  return target.toString();
}
