import { describe, expect, it } from "vitest";
import { resolvePromptRedirectUrl } from "./auth-signin-url";

const base = "https://prompt.guliangiam.example";
const registeredCallback = "https://rp.example.com/callback?existing=1";

function promptSearch(params: Record<string, string>) {
  return `?${new URLSearchParams(params).toString()}`;
}

describe("resolvePromptRedirectUrl", () => {
  it("appends code and state to an exact registered callback once", () => {
    const search = promptSearch({
      redirectUri: registeredCallback,
      code: "code-1",
      state: "state-1",
    });

    expect(
      resolvePromptRedirectUrl({
        search,
        base,
        allowedRedirectUris: [registeredCallback],
      }),
    ).toBe("https://rp.example.com/callback?existing=1&code=code-1&state=state-1");
  });

  it("resolves same-origin relative callbacks when no external allowlist is available", () => {
    const search = promptSearch({
      redirectUri: "/callback?existing=1",
      code: "code-1",
      state: "state-1",
    });

    expect(resolvePromptRedirectUrl({ search, base })).toBe(
      "https://prompt.guliangiam.example/callback?existing=1&code=code-1&state=state-1",
    );
  });

  it("rejects an external callback that is not in the registered allowlist", () => {
    const search = promptSearch({
      redirectUri: "https://evil.example/callback",
      code: "code-1",
      state: "state-1",
    });

    expect(
      resolvePromptRedirectUrl({
        search,
        base,
        allowedRedirectUris: [registeredCallback],
      }),
    ).toBe("");
  });

  it("rejects a protocol-relative cross-origin callback", () => {
    const search = promptSearch({
      redirectUri: "//evil.example/callback",
      code: "code-1",
      state: "state-1",
    });

    expect(resolvePromptRedirectUrl({ search, base })).toBe("");
  });

  it.each([
    ["javascript scheme", "javascript:alert(document.domain)"],
    ["data scheme", "data:text/html,<script>alert(1)</script>"],
    ["vbscript scheme", "vbscript:msgbox(1)"],
    ["malformed absolute URL", "https://"],
    ["backslash parser differential", "https://rp.example.com\\@evil.example/callback"],
    ["userinfo", "https://user:pass@rp.example.com/callback"],
    ["raw whitespace", "https://rp.example.com /callback"],
  ])("refuses %s without returning a redirect target", (_name, redirectUri) => {
    const search = promptSearch({
      redirectUri,
      code: "code-1",
      state: "state-1",
    });

    expect(
      resolvePromptRedirectUrl({
        search,
        base,
        allowedRedirectUris: [registeredCallback],
      }),
    ).toBe("");
  });

  it("does not use an invalid redirect when code or state is missing", () => {
    expect(
      resolvePromptRedirectUrl({
        search: promptSearch({ redirectUri: "javascript:alert(1)", code: "code-1" }),
        base,
      }),
    ).toBe("");
  });

  it("preserves a same-origin stored OAuth sign-in URL in the fallback branch", () => {
    expect(
      resolvePromptRedirectUrl({
        search: "?oauth=true",
        storedSigninUrl: "/login/oauth/authorize?client_id=gl_cid_1",
        base,
      }),
    ).toBe("/login/oauth/authorize?client_id=gl_cid_1");

    expect(
      resolvePromptRedirectUrl({
        search: "",
        storedSigninUrl: "/login/oauth/authorize?client_id=gl_cid_1",
        base,
      }),
    ).toBe("");
  });

  it("rejects protocol-relative or backslash stored fallback URLs", () => {
    expect(
      resolvePromptRedirectUrl({
        search: "?oauth=true",
        storedSigninUrl: "//evil.example/phish",
        base,
      }),
    ).toBe("");

    expect(
      resolvePromptRedirectUrl({
        search: "?oauth=true",
        storedSigninUrl: "/\\evil.example/phish",
        base,
      }),
    ).toBe("");
  });
});
