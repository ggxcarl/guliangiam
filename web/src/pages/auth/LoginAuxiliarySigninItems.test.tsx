import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { Form } from "antd";
import { createTestWrapper } from "@/test-utils/render";
import { useCaptchaSendGate } from "@/shared/hooks/useCaptchaSendGate";
import {
  CaptchaSigninItem,
  UsernameSigninItem,
  VerificationCodeSigninItem,
} from "./LoginAuxiliarySigninItems";

const mocks = vi.hoisted(() => ({
  getCaptchaStatus: vi.fn<(...args: unknown[]) => unknown>(),
  getCaptcha: vi.fn<(...args: unknown[]) => unknown>(),
}));

// 只桩 HTTP 层：真实的 useCaptchaSendGate 才证明「点击才弹框、冷却才锁表」。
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

const noopCss = () => null;

function Harness({ onDeliver }: { onDeliver: (answer: unknown) => unknown }) {
  const gate = useCaptchaSendGate("my-org", { force: true });
  return (
    <Form>
      <VerificationCodeSigninItem
        codeSendGate={gate}
        item={{ name: "Verification code", visible: true }}
        itemKey="verification-code"
        loginMethod="verificationCodePhone"
        onSendCode={() => {
          void gate.requestSend(onDeliver).catch(() => undefined);
        }}
        renderSigninItemCss={noopCss}
        sendCodePending={false}
      />
    </Form>
  );
}

function renderItem(onDeliver = vi.fn<() => Promise<void>>(async () => {})) {
  const TestProvider = createTestWrapper();
  render(
    <TestProvider>
      <Harness onDeliver={onDeliver} />
    </TestProvider>,
  );
  return onDeliver;
}

describe("UsernameSigninItem 手机验证码字段", () => {
  it("keeps distinct accessible controls and exposes validation errors for both fields", async () => {
    const user = userEvent.setup();
    function PhoneHarness() {
      const [form] = Form.useForm();
      return (
        <Form form={form}>
          <UsernameSigninItem
            availableCountryCodes={["CN", "US"]}
            form={form}
            item={{ name: "Username", visible: true }}
            itemKey="phone-username"
            loginMethod="verificationCodePhone"
            onReloadQrSignin={() => undefined}
            qrSigninState={{ status: "idle", code: null, expiresIn: null, error: null }}
            renderSigninItemCss={noopCss}
            usernamePlaceholder="enterPhone"
          />
          <button type="submit">submit</button>
        </Form>
      );
    }

    const TestProvider = createTestWrapper();
    const { container } = render(
      <TestProvider>
        <PhoneHarness />
      </TestProvider>,
    );

    const phone = screen.getByRole("textbox", { name: "phone" });
    expect(phone).toHaveAttribute("id", "username");
    expect(phone).toHaveAttribute("autocomplete", "tel");
    expect(phone).toHaveAttribute("inputmode", "tel");
    expect(screen.getByText("phone").closest("label")).toHaveAttribute("for", "username");
    expect(container.querySelectorAll("#username")).toHaveLength(1);
    expect(container.querySelectorAll("#countryCode")).toHaveLength(1);

    await user.click(screen.getByRole("button", { name: "submit" }));

    expect(await screen.findByText("selectCountryCode")).toBeInTheDocument();
    expect(screen.getByText("enterPhone")).toBeInTheDocument();
    expect(phone).toHaveAttribute("aria-invalid", "true");
    expect(phone.getAttribute("aria-describedby")).toBeTruthy();
  });

  it("rejects an invalid phone without hiding the inline validator message", async () => {
    const user = userEvent.setup();
    function PhoneHarness() {
      const [form] = Form.useForm();
      return (
        <Form form={form} initialValues={{ countryCode: "CN", username: "123" }}>
          <UsernameSigninItem
            availableCountryCodes={["CN"]}
            form={form}
            item={{ name: "Username", visible: true }}
            itemKey="phone-username-invalid"
            loginMethod="verificationCodePhone"
            onReloadQrSignin={() => undefined}
            qrSigninState={{ status: "idle", code: null, expiresIn: null, error: null }}
            renderSigninItemCss={noopCss}
            usernamePlaceholder="enterPhone"
          />
          <button type="submit">submit</button>
        </Form>
      );
    }

    const TestProvider = createTestWrapper();
    render(
      <TestProvider>
        <PhoneHarness />
      </TestProvider>,
    );

    await user.click(screen.getByRole("button", { name: "submit" }));
    expect(await screen.findByText("enterValidPhone")).toBeInTheDocument();
  });
});

describe("CaptchaSigninItem accessibility", () => {
  it("gives the image refresh control an accessible name and reloads on click", async () => {
    const user = userEvent.setup();
    const reloadCaptcha = vi.fn<() => Promise<void>>(async () => {});
    const TestProvider = createTestWrapper();

    function CaptchaHarness() {
      const [form] = Form.useForm();
      return (
        <Form>
          <CaptchaSigninItem
            CaptchaWidget={() => null}
            captchaReloadSeed={0}
            captchaRequired
            captchaState={{ type: "default", captchaImage: "c3ludGhldGlj" }}
            form={form}
            item={{ name: "Captcha", visible: true }}
            itemKey="captcha"
            loginMethod="password"
            reloadCaptcha={reloadCaptcha}
            renderSigninItemCss={noopCss}
          />
        </Form>
      );
    }

    render(
      <TestProvider>
        <CaptchaHarness />
      </TestProvider>,
    );

    const reload = screen.getByRole("button", { name: "reloadCaptcha" });
    await user.click(reload);
    expect(reloadCaptcha).toHaveBeenCalledTimes(1);
  });
});

describe("VerificationCodeSigninItem 发码弹框门", () => {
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
  });

  // 挂载即出题会白耗一次图片请求，也让弹框与按钮的先后关系颠倒。
  it("keeps the challenge out of the form until 发送验证码 is clicked", async () => {
    const deliver = renderItem();
    expect(screen.queryByPlaceholderText("enterCaptcha")).toBeNull();
    expect(mocks.getCaptcha).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: "sendCode" }));

    await waitFor(() => expect(mocks.getCaptcha).toHaveBeenCalledTimes(1));
    await screen.findByPlaceholderText("enterCaptcha");
    expect(deliver).not.toHaveBeenCalled();
  });

  // 60 秒最小发送间隔由服务端裁决，前端把窗口显示出来并锁住按钮。
  it("locks the send affordance into a countdown after a delivery", async () => {
    const deliver = renderItem();
    fireEvent.click(screen.getByRole("button", { name: "sendCode" }));
    const field = await screen.findByPlaceholderText("enterCaptcha");
    fireEvent.change(field, { target: { value: "answer-1" } });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "captchaGateConfirm" }));
    });
    await waitFor(() => expect(deliver).toHaveBeenCalledTimes(1));

    const cooldown = await waitFor(() => screen.getByText(/^resendInSec/));
    expect(cooldown.closest("button")).toBeDisabled();
  });
});
