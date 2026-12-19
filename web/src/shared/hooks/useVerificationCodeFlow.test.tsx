import { renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it, vi, beforeEach } from "vitest";
import { Form } from "antd";
import { createTestWrapper } from "@/test-utils/render";
import { useVerificationCodeFlow } from "./useVerificationCodeFlow";
import { HttpError } from "@/shared/api/http";

const sendCode = vi.fn<(...args: unknown[]) => Promise<unknown>>();

// 只桩 HTTP 层：真实的 mutation 流程才证明「未确认不投递、429 走服务端冷却」。
vi.mock("@/shared/lib/auth-verification-shim", () => ({
  sendVerificationCode: (...args: unknown[]) => sendCode(...args),
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: "en" } }),
}));

function renderFlow() {
  const errors: string[] = [];
  const startCooldown = vi.fn<(seconds?: number) => void>();
  const cancel = vi.fn<() => void>();
  const Wrapper = createTestWrapper();
  const { result } = renderHook(
    () => {
      const [form] = Form.useForm();
      form.setFieldsValue({
        organization: "my-org",
        application: "my-app",
        username: "alice@example.com",
      });
      return {
        form,
        flow: useVerificationCodeFlow({
          form,
          loginMethod: "verificationCodeEmail",
          application: null,
          sendGate: { required: true, startCooldown, cancel },
          showSuccess: () => undefined,
          showError: (message: string) => errors.push(message),
        }),
      };
    },
    { wrapper: Wrapper },
  );
  return { ...result.current, errors, startCooldown, cancel };
}

describe("useVerificationCodeFlow 发码弹框门", () => {
  beforeEach(() => {
    sendCode.mockReset();
  });

  // 机器重放的入口是「无题直发」：没有确认过的答案就不许触达服务商。
  it("refuses to deliver a code without a confirmed challenge answer", async () => {
    const { flow, errors } = renderFlow();

    flow.mutate({ captchaId: "", token: "" });

    await waitFor(() => expect(errors).toHaveLength(1));
    expect(sendCode).not.toHaveBeenCalled();
  });

  it("delivers the confirmed challenge with its own id", async () => {
    sendCode.mockResolvedValue({});
    const { flow } = renderFlow();

    flow.mutate({ captchaId: "cap-1", token: "answer-1" });

    await waitFor(() =>
      expect(sendCode).toHaveBeenCalledWith({
        organizationId: "my-org",
        applicationId: undefined,
        purpose: "login",
        dest: "alice@example.com",
        type: "email",
        countryCode: undefined,
        invalidPhoneMessage: "form.invalidPhone",
        captchaToken: "answer-1",
        captchaId: "cap-1",
      }),
    );
  });

  // 服务端 60 秒地板用 Retry-After 回报：前端据此锁定按钮，弹框同时收起。
  it("applies the server-side send floor as the resend cooldown", async () => {
    const throttled = new HttpError(429, { code: "too_many_requests" });
    throttled.retryAfterSeconds = 45;
    sendCode.mockRejectedValue(throttled);
    const { flow, startCooldown, cancel } = renderFlow();

    flow.mutate({ captchaId: "cap-1", token: "answer-1" });

    await waitFor(() => expect(startCooldown).toHaveBeenCalledWith(45));
    expect(cancel).toHaveBeenCalledTimes(1);
  });
});
