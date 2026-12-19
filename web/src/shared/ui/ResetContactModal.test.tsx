import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { act } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createTestWrapper } from "@/test-utils/render";
import { ResetContactModal } from "./ResetContactModal";

const mocks = vi.hoisted(() => ({
  requestDocumentJson: vi.fn<(...args: unknown[]) => unknown>(),
  getCaptchaStatus: vi.fn<(...args: unknown[]) => unknown>(),
  getCaptcha: vi.fn<(...args: unknown[]) => unknown>(),
  getUser: vi.fn<(...args: unknown[]) => unknown>(),
  updateUserProfile: vi.fn<(...args: unknown[]) => unknown>(),
  sendUserContactVerification: vi.fn<(...args: unknown[]) => unknown>(),
  verifyUserContactVerification: vi.fn<(...args: unknown[]) => unknown>(),
}));

// 只替换网络出口：isHttpError 等判定保持真实实现，429 分支才是在测生产逻辑。
vi.mock("@/shared/api/http", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/http")>();
  return {
    ...actual,
    requestDocumentJson: (...args: unknown[]) => mocks.requestDocumentJson(...args),
  };
});

vi.mock("@/shared/api/iam/user", () => ({
  getUser: (...args: unknown[]) => mocks.getUser(...args),
  updateUserProfile: (...args: unknown[]) => mocks.updateUserProfile(...args),
  sendUserContactVerification: (...args: unknown[]) => mocks.sendUserContactVerification(...args),
  verifyUserContactVerification: (...args: unknown[]) =>
    mocks.verifyUserContactVerification(...args),
}));

// 只桩 HTTP 层：真实的 useCaptchaSendGate 才证明「点击才弹框、确认才投递」。
vi.mock("@/shared/lib/auth-captcha-shim", () => ({
  getCaptchaStatus: mocks.getCaptchaStatus,
  getCaptcha: mocks.getCaptcha,
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string, options?: Record<string, unknown>) =>
      options ? `${key}:${JSON.stringify(options)}` : key,
    i18n: { language: "en", resolvedLanguage: "en" },
  }),
}));

function renderEmailModal() {
  const TestProvider = createTestWrapper();
  render(
    <TestProvider>
      <ResetContactModal userId="user-1" organizationId="org-1" mode="email" />
    </TestProvider>,
  );
  // 触发按钮内含 aria-label="mail" 的图标，可访问名是「mail resetEmail」，故用子串匹配。
  fireEvent.click(screen.getByRole("button", { name: /resetEmail/ }));
  const contact = screen.getByPlaceholderText("user@example.com");
  fireEvent.change(contact, { target: { value: "user@example.com" } });
  return contact;
}

// 假计时器下 RTL 的 waitFor 仍依赖真实时钟推进，改用「推进一点 + 冲洗微任务」驱动状态机。
async function settle() {
  for (let i = 0; i < 8; i += 1) {
    await act(async () => {
      await vi.advanceTimersByTimeAsync(50);
    });
  }
}

function captchaAnswerInput() {
  const inputs = screen.getAllByPlaceholderText("enterCaptcha");
  return inputs[inputs.length - 1];
}

describe("ResetContactModal 发码弹框门", () => {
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
    mocks.requestDocumentJson.mockResolvedValue({ id: "verification-1" });
    mocks.getUser.mockResolvedValue({ profile: { email: "old@example.com" } });
    mocks.updateUserProfile.mockResolvedValue({ id: "user-1" });
    mocks.sendUserContactVerification.mockResolvedValue({ id: "ticket-1" });
    mocks.verifyUserContactVerification.mockResolvedValue({ id: "user-1" });
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  // 该端点复用的正是服务端强制的发码门：没有确认过的人机答案，投递必然被拒，
  // 所以弹框先出现、答案确认后才把请求发出去。
  it("opens the challenge as a modal and delivers only after it is confirmed", async () => {
    renderEmailModal();

    expect(screen.queryByPlaceholderText("enterCaptcha")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "next" }));

    const challenge = await waitFor(() => screen.getByPlaceholderText("enterCaptcha"));
    expect(mocks.requestDocumentJson).not.toHaveBeenCalled();

    fireEvent.change(challenge, { target: { value: "answer-1" } });
    fireEvent.click(screen.getByRole("button", { name: "captchaGateConfirm" }));

    await waitFor(() => expect(mocks.getCaptcha).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(mocks.sendUserContactVerification).toHaveBeenCalledTimes(1));
    expect(mocks.requestDocumentJson).not.toHaveBeenCalled();
    expect(mocks.sendUserContactVerification).toHaveBeenCalledWith(
      "user-1",
      "email",
      "org-1",
      { captchaId: "cap-1", token: "answer-1" },
      "user@example.com",
      "",
    );
  });

  // 60 秒最小发送间隔：投递成功后重发入口进入倒计时并锁住。
  it("locks the resend affordance into a countdown after a delivery", async () => {
    renderEmailModal();
    fireEvent.click(screen.getByRole("button", { name: "next" }));
    const challenge = await waitFor(() => screen.getByPlaceholderText("enterCaptcha"));
    fireEvent.change(challenge, { target: { value: "answer-1" } });
    fireEvent.click(screen.getByRole("button", { name: "captchaGateConfirm" }));

    const cooldown = await waitFor(() => screen.getByText(/^auth:resendInSec/));
    expect(cooldown.closest("button")).toBeDisabled();
    expect(mocks.sendUserContactVerification).toHaveBeenCalledTimes(1);
  });

  // 联系方式落库后的「二次验证」改走管理端点，服务端复用同一发码门：
  // 未确认人机答案前，这条投递同样不能到达提供商。
  it("gates the post-update resend behind the same challenge", async () => {
    vi.useFakeTimers();
    try {
      renderEmailModal();
      fireEvent.click(screen.getByRole("button", { name: "next" }));
      await settle();
      fireEvent.change(captchaAnswerInput(), { target: { value: "answer-1" } });
      fireEvent.click(screen.getByRole("button", { name: "captchaGateConfirm" }));
      await settle();

      fireEvent.change(screen.getByPlaceholderText(/^enterCode/), { target: { value: "123456" } });
      fireEvent.click(screen.getByRole("button", { name: "common:confirm" }));
      await settle();
      expect(mocks.updateUserProfile).toHaveBeenCalledTimes(1);
      expect(mocks.updateUserProfile.mock.calls[0]?.[1]).toMatchObject({
        email: "user@example.com",
        verificationCode: "123456",
        verificationChannel: "email",
      });

      // 服务端最小间隔同样锁住管理端点，窗口走完后重发入口才可用。
      await vi.advanceTimersByTimeAsync(60_000);
      await settle();

      fireEvent.click(screen.getByRole("button", { name: "auth:resendCode" }));
      await settle();
      // The initial new-contact delivery is call 1; clicking while the
      // client-side cooldown is active must not add another provider send.
      expect(mocks.sendUserContactVerification).toHaveBeenCalledTimes(1);

      fireEvent.change(captchaAnswerInput(), { target: { value: "answer-2" } });
      fireEvent.click(screen.getByRole("button", { name: "captchaGateConfirm" }));
      await settle();
      expect(mocks.sendUserContactVerification).toHaveBeenCalledTimes(2);
      expect(mocks.sendUserContactVerification).toHaveBeenLastCalledWith(
        "user-1",
        "email",
        "org-1",
        { captchaId: "cap-1", token: "answer-2" },
        "",
        "",
      );
    } finally {
      vi.useRealTimers();
    }
  });
});
