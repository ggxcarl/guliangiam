import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor, act } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { App } from "antd";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { AccountContactBindingSection } from "./AccountContactBindingSection";

const mockSendVerificationCode = vi.fn<(...args: unknown[]) => Promise<unknown>>();
const mockUpdateOwnAccount = vi.fn<(...args: unknown[]) => Promise<unknown>>();

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string) => key,
    i18n: { language: "en", resolvedLanguage: "en" },
  }),
}));

vi.mock("@/shared/lib/auth-verification-shim", () => ({
  sendVerificationCode: (...args: unknown[]) => mockSendVerificationCode(...args),
}));

vi.mock("@/shared/api/iam/auth", () => ({
  updateOwnAccount: (...args: unknown[]) => mockUpdateOwnAccount(...args),
}));

// 只桩 HTTP 层：真实的 useCaptchaChallenge 才证明「发码前必须先答完图形码」。
// 内置 default provider 无需组织配置即可出题，与生产一致。
vi.mock("@/shared/lib/auth-captcha-shim", () => ({
  getCaptchaStatus: () => Promise.resolve({ required: false, providerType: null, siteKey: null }),
  getCaptcha: () =>
    Promise.resolve({ captchaId: "cap-1", captchaImage: "c3ludGhldGlj", type: "default" }),
}));

function renderSection(onBound = vi.fn<() => void>()) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <App>
        <AccountContactBindingSection organizationId="org-1" onBound={onBound} />
      </App>
    </QueryClientProvider>,
  );
  return onBound;
}

async function selectChina() {
  const user = userEvent.setup();
  const combobox = screen.getByRole("combobox", { name: "auth:countryCode" });
  await user.click(combobox);
  await user.type(combobox, "China");
  await user.click(await screen.findByText("People's Republic of China"));
}

// 发码门是服务端强制的：图形码以弹框出现在点击「发送验证码」之后，答完确认才投递。
async function solveAndConfirmCaptcha() {
  const field = await screen.findByPlaceholderText("enterCaptcha");
  fireEvent.change(field, { target: { value: "answer-1" } });
  await waitFor(() => expect(field).toHaveValue("answer-1"));
  // 确认会串起「投递 → 提示 → 按钮 loading 收起」整条链，act 之内才flush得干净。
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "captchaGateConfirm" }));
  });
}

describe("AccountContactBindingSection", () => {
  beforeEach(() => {
    mockSendVerificationCode.mockReset();
    mockUpdateOwnAccount.mockReset();
  });

  it("sends a verification code to the entered contact as E.164", async () => {
    mockSendVerificationCode.mockResolvedValue({});
    renderSection();
    await selectChina();

    fireEvent.change(screen.getByPlaceholderText("account.phone"), {
      target: { value: "13800000000" },
    });
    fireEvent.click(screen.getByText("auth:sendCode"));
    await solveAndConfirmCaptcha();

    await waitFor(() =>
      expect(mockSendVerificationCode).toHaveBeenCalledWith({
        organizationId: "org-1",
        purpose: "contact_binding",
        dest: "+8613800000000",
        type: "phone",
        countryCode: "CN",
        invalidPhoneMessage: "form.invalidPhone",
        captchaToken: "answer-1",
        captchaId: "cap-1",
      }),
    );
  });

  // 机器重放的入口就是「无题直发」：弹框确认之前，一个字节都不能出去。
  it("opens the challenge as a modal on click and sends nothing when it is dismissed", async () => {
    mockSendVerificationCode.mockResolvedValue({});
    renderSection();
    await selectChina();

    fireEvent.change(screen.getByPlaceholderText("account.phone"), {
      target: { value: "13800000000" },
    });
    // 挂载即出题会白耗一次图片请求，也让弹框与按钮的先后关系颠倒。
    expect(screen.queryByPlaceholderText("enterCaptcha")).toBeNull();

    fireEvent.click(screen.getByText("auth:sendCode"));

    await screen.findByPlaceholderText("enterCaptcha");
    expect(mockSendVerificationCode).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: /Cancel/i }));
    await waitFor(() => expect(mockSendVerificationCode).not.toHaveBeenCalled());
  });

  // 60 秒最小发送间隔：投递成功后按钮进入倒计时，未到期点它不会二次投递。
  it("counts the send button down after a delivery so a resend is refused", async () => {
    mockSendVerificationCode.mockResolvedValue({});
    renderSection();
    await selectChina();

    fireEvent.change(screen.getByPlaceholderText("account.phone"), {
      target: { value: "13800000000" },
    });
    fireEvent.click(screen.getByText("auth:sendCode"));
    await solveAndConfirmCaptcha();
    await waitFor(() => expect(mockSendVerificationCode).toHaveBeenCalledTimes(1));

    // 该用例的 t 桩原样回显 key（含命名空间前缀），所以断言「auth:」全文。
    const cooldownLabel = await waitFor(() => screen.getByText("auth:resendInSec"));
    expect(cooldownLabel.closest("button")).toBeDisabled();

    fireEvent.click(cooldownLabel.closest("button") as HTMLElement);
    expect(mockSendVerificationCode).toHaveBeenCalledTimes(1);
  });

  it("binds the contact with the code and refreshes the account", async () => {
    mockUpdateOwnAccount.mockResolvedValue({});
    const onBound = renderSection();
    await selectChina();

    fireEvent.change(screen.getByPlaceholderText("account.phone"), {
      target: { value: "13800000000" },
    });
    fireEvent.change(screen.getByPlaceholderText("auth:enterCode"), {
      target: { value: "123456" },
    });
    fireEvent.click(screen.getByText("auth:bind"));

    await waitFor(() =>
      expect(mockUpdateOwnAccount).toHaveBeenCalledWith({
        phone: "+8613800000000",
        verificationCode: "123456",
      }),
    );
    expect(onBound).toHaveBeenCalledTimes(1);
  });

  it("does not send a code without a recipient", async () => {
    renderSection();

    fireEvent.click(screen.getByText("auth:sendCode"));

    // 收件人缺失时连题都不出：校验先于弹框，避免无效出题占用配额。
    await waitFor(() => expect(mockSendVerificationCode).not.toHaveBeenCalled());
    expect(screen.queryByPlaceholderText("enterCaptcha")).toBeNull();
  });

  it("requires a country before sending a phone code", async () => {
    renderSection();

    fireEvent.change(screen.getByPlaceholderText("account.phone"), {
      target: { value: "13800000000" },
    });
    fireEvent.click(screen.getByText("auth:sendCode"));

    await waitFor(() => expect(mockSendVerificationCode).not.toHaveBeenCalled());
    expect(screen.queryByPlaceholderText("enterCaptcha")).toBeNull();
  });

  it("reports a failed send without binding", async () => {
    mockSendVerificationCode.mockRejectedValue(new Error("rate limited"));
    renderSection();
    await selectChina();

    fireEvent.change(screen.getByPlaceholderText("account.phone"), {
      target: { value: "13800000000" },
    });
    fireEvent.click(screen.getByText("auth:sendCode"));
    await solveAndConfirmCaptcha();

    await waitFor(() => expect(mockSendVerificationCode).toHaveBeenCalledTimes(1));
    expect(mockUpdateOwnAccount).not.toHaveBeenCalled();
  });
});
