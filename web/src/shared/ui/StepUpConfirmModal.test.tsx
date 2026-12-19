import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { createTestWrapper } from "@/test-utils/render";
import { StepUpConfirmModal } from "./StepUpConfirmModal";
import { beginStepUp, finishStepUp } from "@/shared/api/iam/auth-step-up";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: "en" } }),
}));

vi.mock("@/shared/api/iam/auth-step-up", async (importOriginal) => {
  // 保留与生产实现一致的纯函数 mfaReplaceMethodsScope，仅替换两个网络函数。
  const actual = await importOriginal<typeof import("@/shared/api/iam/auth-step-up")>();
  return {
    ...actual,
    beginStepUp: vi.fn<typeof actual.beginStepUp>(),
    finishStepUp: vi.fn<typeof actual.finishStepUp>(),
  };
});

const beginMock = vi.mocked(beginStepUp);
const finishMock = vi.mocked(finishStepUp);

function renderModal(props: Partial<Parameters<typeof StepUpConfirmModal>[0]> = {}) {
  const onCancel = vi.fn<() => void>();
  const onConfirmed = vi.fn<(challengeId: string) => void>();
  const result = render(
    <StepUpConfirmModal
      open
      targetUserId="u-1"
      onCancel={onCancel}
      onConfirmed={onConfirmed}
      {...props}
    />,
    { wrapper: createTestWrapper() },
  );
  return { ...result, onCancel, onConfirmed };
}

describe("StepUpConfirmModal (SEC-INFO-004)", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    beginMock.mockResolvedValue({
      challengeId: "ch-1",
      operationScope: "mfa.replace_methods:u-1",
      expiresAt: "2026-12-19T10:00:00Z",
    });
    finishMock.mockResolvedValue({
      assuranceLevel: "aal2",
      sessionId: "s-1",
      operationScope: "mfa.replace_methods:u-1",
      elevatedAt: "2026-12-19T09:00:00Z",
    });
  });

  it("begins a scoped challenge and completes the TOTP branch with the same challenge id", async () => {
    const { onConfirmed } = renderModal();

    await waitFor(() => expect(beginMock).toHaveBeenCalledWith("mfa.replace_methods:u-1"));

    // jsdom 下 antd Modal 焦点陷阱会让 userEvent.type 丢键，受控输入用 fireEvent.change 最稳。
    fireEvent.change(screen.getByLabelText("resource:mfa.placeholder.passcode"), {
      target: { value: "123456" },
    });
    // 按钮内含 KeyOutlined（aria-label=key），可访问名是 “key auth:verifyCode.title”，用正则匹配。
    // begin query 落地且验证码满 6 位前按钮为 disabled。
    const verifyButton = screen.getByRole("button", { name: /auth:verifyCode\.title/ });
    await waitFor(() => expect(verifyButton).toBeEnabled());
    await userEvent.setup().click(verifyButton);

    await waitFor(() =>
      expect(finishMock).toHaveBeenCalledWith({
        challengeId: "ch-1",
        operationScope: "mfa.replace_methods:u-1",
        passcode: "123456",
      }),
    );
    // 弹窗把 begin 得到的同一 challengeId 交给调用方，供 MFA 替换 PUT 原子消费。
    expect(onConfirmed).toHaveBeenCalledTimes(1);
    expect(onConfirmed).toHaveBeenCalledWith("ch-1");
  });

  it("surfaces finish errors without confirming and allows a corrected retry", async () => {
    finishMock.mockRejectedValueOnce(new Error("bad passcode"));
    const { onConfirmed } = renderModal();
    await waitFor(() => expect(beginMock).toHaveBeenCalled());

    const codeInput = screen.getByLabelText("resource:mfa.placeholder.passcode");
    const verifyButton = screen.getByRole("button", { name: /auth:verifyCode\.title/ });
    fireEvent.change(codeInput, { target: { value: "000000" } });
    await waitFor(() => expect(verifyButton).toBeEnabled());
    const setup = userEvent.setup();
    await setup.click(verifyButton);

    await waitFor(() => expect(finishMock).toHaveBeenCalledTimes(1));
    expect(onConfirmed).not.toHaveBeenCalled();
    // 失败后清空验证码并展示错误，可重新输入。
    await waitFor(() => expect(codeInput).toHaveValue(""));

    fireEvent.change(codeInput, { target: { value: "654321" } });
    await waitFor(() => expect(verifyButton).toBeEnabled());
    await setup.click(verifyButton);
    await waitFor(() => expect(finishMock).toHaveBeenCalledTimes(2));
    expect(onConfirmed).toHaveBeenCalledWith("ch-1");
  });

  it("cancels without finishing", async () => {
    const { onCancel, onConfirmed } = renderModal();
    await waitFor(() => expect(beginMock).toHaveBeenCalled());

    const setup = userEvent.setup();
    await setup.click(screen.getByRole("button", { name: "common:cancel" }));

    expect(onCancel).toHaveBeenCalledTimes(1);
    expect(finishMock).not.toHaveBeenCalled();
    expect(onConfirmed).not.toHaveBeenCalled();
  });

  it("does not begin a challenge while closed", () => {
    renderModal({ open: false });
    expect(beginMock).not.toHaveBeenCalled();
  });
});
