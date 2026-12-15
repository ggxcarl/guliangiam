import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Form, type FormInstance } from "antd";
import type { ReactNode } from "react";
import { createTestWrapper } from "@/test-utils/render";
import SignupPage from "./SignupPage";
import { useSignupPageController } from "./useSignupPageController";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string) => key,
    i18n: { language: "en", resolvedLanguage: "en" },
  }),
  Trans: ({ children }: { children: ReactNode }) => <>{children}</>,
}));

vi.mock("./useSignupPageController", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./useSignupPageController")>();
  return {
    ...actual,
    useSignupPageController: vi.fn<typeof actual.useSignupPageController>(),
  };
});

vi.mock("./SignupAgreementModal", () => ({
  SignupAgreementModal: () => null,
}));

vi.mock("@/shared/ui/CaptchaChallengeModal", () => ({
  CaptchaChallengeModal: () => null,
}));

const controllerMock = vi.mocked(useSignupPageController);

type FinishHandler = (values: Record<string, unknown>) => void;
type FinishFailedHandler = (info: { errorFields: Array<{ name: Array<string | number> }> }) => void;
type ClickHandler = (event?: { preventDefault?: () => void }) => void;

type Handlers = {
  onFinish: FinishHandler;
  onFinishFailed: FinishFailedHandler;
  onRegisterClick: ClickHandler;
};

function installController(form: FormInstance, handlers: Handlers) {
  controllerMock.mockReturnValue({
    t: (key: string) => key,
    ta: (key: string) => key,
    navigate: vi.fn<(...args: unknown[]) => void>(),
    form,
    agreedToTerms: true,
    setAgreedToTerms: vi.fn<(...args: unknown[]) => void>(),
    agreementModalOpen: false,
    setAgreementModalOpen: vi.fn<(...args: unknown[]) => void>(),
    passwordValue: "",
    organizationSlug: "my-org",
    isOAuthFlow: false,
    application: null,
    signupMutation: { isPending: false },
    signupItems: [
      { name: "Username", visible: true, required: true },
      { name: "Agreement", visible: true, required: true },
    ],
    invitationCode: "",
    invitationInfo: null,
    invitationChecking: false,
    invitationInvalid: false,
    handleFormFinish: handlers.onFinish,
    handleFormFinishFailed: handlers.onFinishFailed,
    handleRegisterClick: handlers.onRegisterClick,
    handleAgreeAndContinue: vi.fn<(...args: unknown[]) => void>(),
    handleSendVerificationCode: vi.fn<(...args: unknown[]) => void>(),
    sendVerificationCodeDisabled: true,
    sendGate: {},
    submitGate: {},
    outerBackground: "var(--gl-color-bg)",
    formPositionStyles: {},
    isSplitLayout: false,
    customSignupHtml: "",
    signupDisabled: false,
  } as unknown as ReturnType<typeof useSignupPageController>);
}

describe("SignupPage keyboard submission", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("uses a native submit button and routes Enter through validated form finish", async () => {
    const user = userEvent.setup();
    const onFinish = vi.fn<FinishHandler>();
    const onFinishFailed = vi.fn<FinishFailedHandler>();
    const onRegisterClick = vi.fn<ClickHandler>();

    function Harness() {
      const [form] = Form.useForm();
      installController(form, { onFinish, onFinishFailed, onRegisterClick });
      return <SignupPage />;
    }

    const TestProvider = createTestWrapper();
    render(
      <TestProvider>
        <Harness />
      </TestProvider>,
    );

    const submit = screen.getByRole("button", { name: "auth:signup" });
    expect(submit).toHaveAttribute("type", "submit");

    const username = screen.getByRole("textbox", { name: "auth:username" });
    await user.type(username, "alice{Enter}");

    await waitFor(() => expect(onFinishFailed).toHaveBeenCalledTimes(1));
    expect(onFinish).not.toHaveBeenCalled();

    await user.click(screen.getByRole("checkbox"));
    await user.type(username, "{Enter}");

    await waitFor(() => expect(onFinish).toHaveBeenCalledTimes(1));
    expect(onFinish.mock.calls[0]?.[0]).toEqual(
      expect.objectContaining({ username: "alice", agreement: true }),
    );
  });
});
