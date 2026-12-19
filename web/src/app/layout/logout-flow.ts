import { logoutSession, ssoLogout } from "@/shared/api/iam/auth";

/**
 * SSO front-channel logout broadcasting.
 *
 * Each URL is loaded in a hidden iframe so the external OIDC/SAML provider can
 * clear its own SSO cookies. Every iframe is best-effort: load/error/timeout all
 * settle the promise and remove the node, so a slow provider cannot block logout.
 */
export async function broadcastFrontChannelLogout(
  urls: readonly string[],
  options: { timeoutMs?: number } = {},
): Promise<void> {
  const timeoutMs = options.timeoutMs ?? 5000;

  await Promise.all(
    urls.map(
      (url) =>
        new Promise<void>((resolve) => {
          const iframe = document.createElement("iframe");
          iframe.style.display = "none";
          let settled = false;
          let timer = 0;

          const finish = () => {
            if (settled) return;
            settled = true;
            window.clearTimeout(timer);
            if (iframe.parentNode) {
              iframe.parentNode.removeChild(iframe);
            }
            resolve();
          };

          iframe.onload = finish;
          iframe.onerror = finish;
          // Timeout fallback: remove iframe after the bounded wait.
          timer = window.setTimeout(finish, timeoutMs);

          iframe.src = url;
          document.body.appendChild(iframe);
        }),
    ),
  );
}

export type PerformAppLogoutDeps = {
  /** Authenticated endpoint returning RP/IdP front-channel logout URLs. */
  fetchSsoLogout?: () => Promise<{ logoutUrls?: unknown }>;
  /** Destroys the local IAM session. */
  destroySession?: () => Promise<unknown>;
  /** Broadcasts the front-channel logout URLs. */
  broadcast?: (urls: string[]) => Promise<void>;
};

export type PerformAppLogoutResult = {
  logoutUrls: string[];
};

/**
 * Orchestrate the application logout sequence (FS-011).
 *
 * `/auth/sso-logout` is an authenticated endpoint, so its front-channel URLs
 * MUST be fetched while the IAM session is still valid. The previous order
 * destroyed the session first (`POST /auth/logout`) and then called
 * `/auth/sso-logout`, which always failed with 401 and made the iframe
 * broadcast unreachable on every normal logout.
 *
 * SSO discovery and broadcasting remain best-effort and must never block the
 * local logout intent; only `destroySession` failure propagates to the caller
 * (AppShell still clears local session state in `onSettled`).
 */
export async function performAppLogout(
  deps: PerformAppLogoutDeps = {},
): Promise<PerformAppLogoutResult> {
  const fetchSsoLogout = deps.fetchSsoLogout ?? ssoLogout;
  const destroySession = deps.destroySession ?? logoutSession;
  const broadcast = deps.broadcast ?? broadcastFrontChannelLogout;

  let logoutUrls: string[] = [];
  try {
    const result = await fetchSsoLogout();
    if (Array.isArray(result.logoutUrls)) {
      logoutUrls = result.logoutUrls.filter(
        (url): url is string => typeof url === "string" && url.length > 0,
      );
    }
  } catch {
    // SSO URL discovery is best-effort; continue with local session destruction.
  }

  await destroySession();

  if (logoutUrls.length > 0) {
    try {
      await broadcast(logoutUrls);
    } catch {
      // Front-channel broadcast is best-effort; logout itself already succeeded.
    }
  }

  return { logoutUrls };
}
