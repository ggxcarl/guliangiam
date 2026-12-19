import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import type { ReactNode } from "react";
import { QueryClientProvider } from "@tanstack/react-query";
import { createTestQueryClient } from "@/test-utils/render";
import { HttpError } from "@/shared/api/http";
import { useLoginSubmissionFlow } from "./useLoginSubmissionFlow";

// 模块顶层直接引用 i18next 的 t，文案断言按 key 比对即可。
vi.mock("i18next", () => ({
  t: (key: string) => key,
}));

const loginMock = vi.fn<() => Promise<unknown>>();

vi.mock("@/shared/api/iam/auth", () => ({
  loginWithPassword: () => loginMock(),
  ldapLogin: () => loginMock(),
}));

type FlowOverrides = {
  captchaProviderType?: string | null;
  captchaRequired?: boolean;
  loginMethod?: "password" | "ldap";
  resolvedApplicationId?: string | null;
};

function renderFlow(overrides: FlowOverrides = {}) {
  const showError = vi.fn<(message: string) => void>();
  const onSuccess = vi.fn<() => Promise<void>>();
  const queryClient = createTestQueryClient();
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  const { result } = renderHook(
    () =>
      useLoginSubmissionFlow({
        loginMethod: overrides.loginMethod ?? "password",
        captchaRequired: overrides.captchaRequired ?? false,
        captchaProviderType: overrides.captchaProviderType ?? null,
        captchaId: "captcha-1",
        // null 是「应用未解析」这一被测状态，不能用 ?? 兜底。
        resolvedApplicationId:
          overrides.resolvedApplicationId === undefined ? "app-1" : overrides.resolvedApplicationId,
        createProtocolContextPayload: () => ({}),
        createCaptchaPayload: () => ({}),
        signInWithWebAuthn: vi.fn<() => Promise<void>>(),
        signInWithFaceId: vi.fn<() => Promise<void>>(),
        onSuccess,
        showError,
      }),
    { wrapper },
  );

  const submit = (formValues: Record<string, string> = {}) =>
    act(() => {
      result.current.mutate({
        organization: "acme",
        application: "lims",
        username: "alice",
        password: "secret",
        ...formValues,
      });
    });

  return { result, showError, submit };
}

describe("useLoginSubmissionFlow error attribution", () => {
  beforeEach(() => {
    loginMock.mockReset();
    loginMock.mockResolvedValue({ accessToken: "t" });
  });

  // 访问入口地址写错时应用解析不出 ID，此前与网络中断共用兜底文案，
  // 管理员看到「无法连接到服务器」，真实原因（应用未解析）被掩盖。
  it("names the unresolved application instead of a network failure", async () => {
    const { showError, submit } = renderFlow({ resolvedApplicationId: null });
    submit();

    await waitFor(() => expect(showError).toHaveBeenCalledTimes(1));
    expect(showError).toHaveBeenCalledWith("auth:signin.appNotResolved");
    expect(loginMock).not.toHaveBeenCalled();
  });

  it("names an unanswered captcha challenge", async () => {
    const { showError, submit } = renderFlow({
      captchaRequired: true,
      captchaProviderType: "Default",
    });
    submit();

    await waitFor(() => expect(showError).toHaveBeenCalledTimes(1));
    expect(showError).toHaveBeenCalledWith("auth:signin.captcha.imageFirst");
  });

  it("uses the third-party wording for a non-default captcha provider", async () => {
    const { showError, submit } = renderFlow({
      captchaRequired: true,
      captchaProviderType: "go_captcha",
    });
    submit();

    await waitFor(() => expect(showError).toHaveBeenCalledTimes(1));
    expect(showError).toHaveBeenCalledWith("auth:signin.captcha.verifyFirst");
  });

  it("maps HTTP 401 to invalid credentials", async () => {
    const { showError, submit } = renderFlow();
    loginMock.mockRejectedValue(new HttpError(401, {}));
    submit();

    await waitFor(() => expect(showError).toHaveBeenCalledTimes(1));
    expect(showError).toHaveBeenCalledWith("auth:invalidCredentials");
  });

  it("does not claim every HTTP 403 means a disabled account", async () => {
    const { showError, submit } = renderFlow();
    loginMock.mockRejectedValue(new HttpError(403, {}));
    submit();

    await waitFor(() => expect(showError).toHaveBeenCalledTimes(1));
    expect(showError).not.toHaveBeenCalledWith("auth:accountDisabled");
    expect(showError).toHaveBeenCalledWith("common:forbidden");
  });

  it("reserves the network message for HTTP 5xx", async () => {
    const { showError, submit } = renderFlow();
    loginMock.mockRejectedValue(new HttpError(503, {}));
    submit();

    await waitFor(() => expect(showError).toHaveBeenCalledTimes(1));
    expect(showError).toHaveBeenCalledWith("auth:signin.networkError");
  });

  it("reports a network failure when the request never got a response", async () => {
    const { showError, submit } = renderFlow();
    loginMock.mockRejectedValue(new TypeError("Failed to fetch"));
    submit();

    await waitFor(() => expect(showError).toHaveBeenCalledTimes(1));
    expect(showError).toHaveBeenCalledWith("auth:signin.networkError");
  });
});
