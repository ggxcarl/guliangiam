import { describe, expect, it } from "vitest";
import { render } from "@testing-library/react";
import { createTestWrapper } from "@/test-utils/render";
import { LoginShellLayout } from "./LoginShellLayout";

function renderShell(previewBreakpoint: "desktop" | "mobile") {
  const TestProvider = createTestWrapper();
  return render(
    <TestProvider>
      <LoginShellLayout
        application={{
          name: "my-app",
          displayName: "My App",
          description: "Application description",
        }}
        customSigninHtml=""
        outerBackground="var(--gl-color-bg)"
        formPositionStyles={{ justifyContent: "center", alignItems: "center" }}
        isSplitLayout
        previewBreakpoint={previewBreakpoint}
      >
        <form aria-label="sign-in-form" />
      </LoginShellLayout>
    </TestProvider>,
  );
}

describe("LoginShellLayout preview responsive structure", () => {
  it("keeps the split grid in desktop preview", () => {
    const { container } = renderShell("desktop");
    const grid = container.querySelector<HTMLElement>(".login-shell-grid");
    expect(grid?.style.gridTemplateColumns).toContain("minmax(260px, 360px)");
    expect(container.querySelector(".side-image")).toBeInTheDocument();
  });

  it("stacks the brand side and form in mobile preview instead of squeezing the form", () => {
    const { container } = renderShell("mobile");
    const grid = container.querySelector<HTMLElement>(".login-shell-grid");
    expect(grid?.style.gridTemplateColumns).toBe("minmax(0, 1fr)");
    expect(container.querySelector(".side-image")).toBeInTheDocument();
    expect(container.querySelector<HTMLElement>(".side-image")?.style.minHeight).toBe("auto");
    expect(container.querySelector('form[aria-label="sign-in-form"]')).toBeInTheDocument();
    expect(container.querySelector<HTMLElement>(".login-content")?.style.padding).toBe(
      "var(--gl-space-3)",
    );
  });
});
