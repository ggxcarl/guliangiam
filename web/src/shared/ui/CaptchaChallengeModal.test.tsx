import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createTestWrapper } from "@/test-utils/render";
import { useCaptchaSendGate } from "@/shared/hooks/useCaptchaSendGate";
import { CaptchaChallengeModal } from "./CaptchaChallengeModal";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

const mocks = vi.hoisted(() => ({
  getCaptchaStatus: vi.fn<(...args: unknown[]) => unknown>(),
  getCaptcha: vi.fn<(...args: unknown[]) => unknown>(),
}));

vi.mock("@/shared/lib/auth-captcha-shim", () => ({
  getCaptchaStatus: mocks.getCaptchaStatus,
  getCaptcha: mocks.getCaptcha,
}));

type Answer = { captchaId: string; token: string };

function Harness({
  send,
  okText,
  hint,
}: {
  send: (answer: Answer) => unknown;
  okText?: string;
  hint?: string;
}) {
  const gate = useCaptchaSendGate("org-1", { force: true });
  return (
    <>
      <span data-testid="gate-open">{String(gate.open)}</span>
      <button type="button" onClick={() => void gate.requestSend(send)}>
        send-trigger
      </button>
      <CaptchaChallengeModal gate={gate} okText={okText} hint={hint} />
    </>
  );
}

async function openModal(send: (answer: Answer) => unknown) {
  render(<Harness send={send} />, { wrapper: createTestWrapper() });
  fireEvent.click(screen.getByRole("button", { name: "send-trigger" }));
  await waitFor(() => expect(screen.getByTestId("gate-open").textContent).toBe("true"));
  // The challenge image is minted by the modal itself, not before the click.
  await waitFor(() => expect(mocks.getCaptcha).toHaveBeenCalledTimes(1));
  await waitFor(() => expect(screen.getByPlaceholderText("enterCaptcha")).toBeTruthy());
}

describe("CaptchaChallengeModal", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.getCaptchaStatus.mockResolvedValue({
      required: false,
      providerType: null,
      siteKey: null,
    });
    mocks.getCaptcha.mockResolvedValue({
      captchaId: "cap-1",
      captchaImage: "img",
      type: "default",
    });
  });

  it("withholds the send until the challenge is answered", async () => {
    const send = vi.fn<(answer: Answer) => unknown>();
    await openModal(send);

    expect(send).not.toHaveBeenCalled();
    const ok = screen.getByRole("button", { name: "captchaGateConfirm" });
    expect(ok.hasAttribute("disabled")).toBe(true);

    fireEvent.change(screen.getByPlaceholderText("enterCaptcha"), { target: { value: "abcd" } });
    await waitFor(() => expect(ok.hasAttribute("disabled")).toBe(false));

    fireEvent.click(ok);
    await waitFor(() => expect(send).toHaveBeenCalledWith({ captchaId: "cap-1", token: "abcd" }));
    await waitFor(() => expect(screen.getByTestId("gate-open").textContent).toBe("false"));
  });

  it("allows non-send gates to override the confirm label and hint (UI-013)", async () => {
    const send = vi.fn<(answer: Answer) => unknown>();
    render(<Harness send={send} okText="注册" hint="请先完成人机验证，确认后继续提交注册" />, {
      wrapper: createTestWrapper(),
    });
    fireEvent.click(screen.getByRole("button", { name: "send-trigger" }));
    await waitFor(() => expect(screen.getByTestId("gate-open").textContent).toBe("true"));
    await waitFor(() => expect(mocks.getCaptcha).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(screen.getByPlaceholderText("enterCaptcha")).toBeTruthy());

    // AntD inserts a visual space between two CJK chars ("注册" -> "注 册").
    expect(screen.getByRole("button", { name: /注\s*册/ })).toBeTruthy();
    expect(screen.getByText("请先完成人机验证，确认后继续提交注册")).toBeTruthy();
    // The default code-send label must not be rendered for this override.
    expect(screen.queryByRole("button", { name: "captchaGateConfirm" })).toBeNull();
  });

  it("sends nothing when the challenge is dismissed", async () => {
    const send = vi.fn<(answer: Answer) => unknown>();
    await openModal(send);

    fireEvent.change(screen.getByPlaceholderText("enterCaptcha"), { target: { value: "abcd" } });
    fireEvent.click(screen.getByRole("button", { name: /Cancel/i }));

    await waitFor(() => expect(screen.getByTestId("gate-open").textContent).toBe("false"));
    expect(send).not.toHaveBeenCalled();
  });
});
