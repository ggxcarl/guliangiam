import { describe, expect, it, vi } from "vitest";
import { render } from "@testing-library/react";
import { createTestWrapper } from "@/test-utils/render";
import { LoginPreviewPanel } from "./LoginPreviewPanel";
import { LoginShellLayout } from "@/pages/auth/LoginShellLayout";
import type { SigninItem } from "@/shared/api/iam/application";

vi.mock("@/shared/hooks/useBrowserCapabilities", () => ({
  useBrowserCapabilities: () => ({
    isSecureContext: true,
    supportsWebAuthn: true,
    hasMediaDevices: true,
    supportsPlatformAuth: true,
  }),
}));

vi.mock("@/pages/auth/CaptchaWidget", () => ({
  CaptchaWidget: () => <div className="real-captcha-widget" />,
}));

const attack = `
  <script>window.xssExecuted = true;</script>
  <img src="https://cdn.example.com/logo.png" onerror="window.xssExecuted=true">
  <a id="unsafe-link" href="javascript:window.xssExecuted=true">click</a>
  <svg onload="window.xssExecuted=true"><script>alert(1)</script></svg>
  <p>Safe branding text</p>
`;

function injectedLinkHref(scope: ParentNode): string | null | undefined {
  return scope.querySelector("#unsafe-link")?.getAttribute("href");
}

describe("login and application preview HTML sanitization", () => {
  it("sanitizes header, footer, side and custom sign-in HTML in the real shell", () => {
    const { container } = render(
      <LoginShellLayout
        application={{
          name: "app",
          headerHtml: attack,
          footerHtml: attack,
          formSideHtml: attack,
        }}
        customSigninHtml={attack}
      >
        <div>login form</div>
      </LoginShellLayout>,
      { wrapper: createTestWrapper() },
    );
    expect(
      container.querySelectorAll("script, iframe, object, embed, svg, form, input"),
    ).toHaveLength(0);
    expect(
      container.querySelectorAll("[onerror], [onload], [onclick], [onmouseover]"),
    ).toHaveLength(0);
    expect(injectedLinkHref(container) ?? "").not.toMatch(/javascript\s*:/i);
    expect(container.textContent).toContain("Safe branding text");
    expect((window as Window & { xssExecuted?: boolean }).xssExecuted).toBeUndefined();
  });

  it("uses the same sanitizer for a custom item in the application preview", () => {
    const item = {
      name: "Text marketing",
      isCustom: true,
      visible: true,
      customCss: attack,
    } as unknown as SigninItem;
    const { container } = render(
      <LoginPreviewPanel
        signinItems={
          [
            { name: "Username", visible: false },
            { name: "Password", visible: false },
            item,
          ] as unknown as SigninItem[]
        }
      />,
      { wrapper: createTestWrapper() },
    );
    const injected = container.querySelector(".login-custom-signin-item");
    expect(injected).not.toBeNull();
    expect(
      injected?.querySelectorAll("script, iframe, object, embed, svg, form, input"),
    ).toHaveLength(0);
    expect(
      container.querySelectorAll("[onerror], [onload], [onclick], [onmouseover]"),
    ).toHaveLength(0);
    expect(injectedLinkHref(injected ?? container) ?? "").not.toMatch(/javascript\s*:/i);
    expect(injected?.textContent).toContain("Safe branding text");
    expect((window as Window & { xssExecuted?: boolean }).xssExecuted).toBeUndefined();
  });
});
