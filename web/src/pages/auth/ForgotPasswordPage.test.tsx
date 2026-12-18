import { App } from "antd";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import ForgotPasswordPage, { normalizePasswordResetUsername } from "./ForgotPasswordPage";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

const mocks = vi.hoisted(() => ({
  getCaptchaStatus: vi.fn<(...args: unknown[]) => unknown>(),
  getCaptcha: vi.fn<(...args: unknown[]) => unknown>(),
  sendVerificationCode: vi.fn<(...args: unknown[]) => unknown>(),
  resetPassword: vi.fn<(...args: unknown[]) => unknown>(),
}));

vi.mock("@/shared/lib/auth-captcha-shim", () => ({
  getCaptchaStatus: mocks.getCaptchaStatus,
  getCaptcha: mocks.getCaptcha,
}));

vi.mock("@/shared/lib/auth-verification-shim", () => ({
  sendVerificationCode: mocks.sendVerificationCode,
}));

vi.mock("@/shared/api/iam/auth-signup", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/iam/auth-signup")>();
  return { ...actual, resetPassword: mocks.resetPassword };
});

vi.mock("@/shared/lib/auth-application-loader", () => ({
  loadOwnedApplicationDetail: vi.fn<(...args: unknown[]) => unknown>(async () => null),
}));

function renderPage() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>
      <App component={false}>
        <MemoryRouter initialEntries={["/forgot-password?organization=my-org"]}>
          {children}
        </MemoryRouter>
      </App>
    </QueryClientProvider>
  );
  return render(<ForgotPasswordPage />, { wrapper });
}

describe("normalizePasswordResetUsername", () => {
  it("normalizes local phone numbers like the verification-code request", () => {
    expect(normalizePasswordResetUsername("13800138000", "CN")).toBe("+8613800138000");
    expect(normalizePasswordResetUsername("+8613800138000", "CN")).toBe("+8613800138000");
  });

  it("leaves usernames and email addresses unchanged", () => {
    expect(normalizePasswordResetUsername("alice", "CN")).toBe("alice");
    expect(normalizePasswordResetUsername("alice@example.com", "CN")).toBe("alice@example.com");
  });
});

describe("ForgotPasswordPage 人机验证弹框", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.getCaptchaStatus.mockResolvedValue({
      required: false,
      providerType: null,
      siteKey: null,
    });
    mocks.getCaptcha.mockResolvedValue({
      captchaId: "cap-1",
      captchaImage: "c3ludGhldGlj",
      type: "default",
    });
    mocks.sendVerificationCode.mockResolvedValue({ id: "verification-1" });
    mocks.resetPassword.mockResolvedValue({});
  });

  it("holds the delivery until the modal challenge is confirmed, then advances the step", async () => {
    renderPage();

    // 挂载即出题是不期望的行为：图片请求应在点击发送之后才发生。
    expect(screen.queryByPlaceholderText("enterCaptcha")).toBeNull();
    expect(mocks.getCaptcha).not.toHaveBeenCalled();

    fireEvent.change(screen.getByPlaceholderText("forgotPassword.enterUsernameOrEmail"), {
      target: { value: "user@example.com" },
    });
    fireEvent.click(screen.getByRole("button", { name: "forgotPassword.sendVerificationCode" }));

    const challenge = await waitFor(() => screen.getByPlaceholderText("enterCaptcha"));
    expect(mocks.sendVerificationCode).not.toHaveBeenCalled();

    fireEvent.change(challenge, { target: { value: "answer-1" } });
    fireEvent.click(screen.getByRole("button", { name: "captchaGateConfirm" }));

    await waitFor(() =>
      expect(mocks.sendVerificationCode).toHaveBeenCalledWith(
        expect.objectContaining({
          dest: "user@example.com",
          type: "email",
          captchaId: "cap-1",
          captchaToken: "answer-1",
        }),
      ),
    );
    // 只有投递成功才进入重置步骤。
    await waitFor(() => expect(screen.getByText("forgotPassword.codeSentToDefault")).toBeTruthy());
  });

  it("collects a fresh challenge for the reset submit instead of reusing the delivery token", async () => {
    renderPage();
    fireEvent.change(screen.getByPlaceholderText("forgotPassword.enterUsernameOrEmail"), {
      target: { value: "user@example.com" },
    });
    fireEvent.click(screen.getByRole("button", { name: "forgotPassword.sendVerificationCode" }));
    fireEvent.change(await waitFor(() => screen.getByPlaceholderText("enterCaptcha")), {
      target: { value: "answer-1" },
    });
    fireEvent.click(screen.getByRole("button", { name: "captchaGateConfirm" }));
    await waitFor(() => expect(screen.getByText("forgotPassword.codeSentToDefault")).toBeTruthy());

    fireEvent.change(screen.getByPlaceholderText("forgotPassword.enterReceivedCode"), {
      target: { value: "123456" },
    });
    fireEvent.change(screen.getByLabelText("forgotPassword.newPassword"), {
      target: { value: "Guliang@Dev202601" },
    });
    fireEvent.change(screen.getByLabelText("forgotPassword.confirmNewPassword"), {
      target: { value: "Guliang@Dev202601" },
    });
    fireEvent.click(screen.getByRole("button", { name: "forgotPassword.resetButton" }));

    expect(mocks.resetPassword).not.toHaveBeenCalled();
    // 提交门自己重新出一张题：发码那张的 token 已被服务端消费，复用只会得到 400。
    await waitFor(() => expect(mocks.getCaptcha).toHaveBeenCalledTimes(2));
    const challenges = screen.getAllByPlaceholderText("enterCaptcha");
    const confirms = screen.getAllByRole("button", { name: "captchaGateConfirm" });
    const secondChallenge = challenges[challenges.length - 1];
    const secondConfirm = confirms[confirms.length - 1];
    fireEvent.change(secondChallenge, { target: { value: "answer-2" } });
    fireEvent.click(secondConfirm);

    await waitFor(() =>
      expect(mocks.resetPassword).toHaveBeenCalledWith(
        expect.objectContaining({ captchaToken: "answer-2", captchaId: "cap-1" }),
      ),
    );
  });
});
