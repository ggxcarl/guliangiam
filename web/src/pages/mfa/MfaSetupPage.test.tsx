import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { MemoryRouter } from "react-router-dom";
import MfaSetupPage from "./MfaSetupPage";
import { createTestWrapper } from "@/test-utils/render";

const mocks = vi.hoisted(() => ({
  getOrganizationIdentityBySlug: vi.fn<(...args: unknown[]) => unknown>(),
  getUserOptions: vi.fn<(...args: unknown[]) => unknown>(),
  getUser: vi.fn<(...args: unknown[]) => unknown>(),
  initiateUserMfaSetup: vi.fn<(...args: unknown[]) => unknown>(),
  verifyUserMfaSetup: vi.fn<(...args: unknown[]) => unknown>(),
  enableUserMfaSetup: vi.fn<(...args: unknown[]) => unknown>(),
  getProvidersPaginated: vi.fn<(...args: unknown[]) => unknown>(),
  consumePendingMfaSetup: vi.fn<(...args: unknown[]) => unknown>(),
  sendUserMfaSetupCode: vi.fn<(...args: unknown[]) => unknown>(),
  getCaptchaStatus: vi.fn<(...args: unknown[]) => unknown>(),
  getCaptcha: vi.fn<(...args: unknown[]) => unknown>(),
  translate: vi.fn<(key: string, options?: Record<string, unknown>) => string>(),
}));

// 只桩 HTTP 层：hook 与字段渲染都走真实实现，才能证明「发码前出现图形码」这条
// 用户可见约束，而不是证明某个 mock 被调用过。
vi.mock("@/shared/lib/auth-captcha-shim", () => ({
  getCaptchaStatus: mocks.getCaptchaStatus,
  getCaptcha: mocks.getCaptcha,
}));

vi.mock("@/shared/api/iam/organization", () => ({
  getOrganizationIdentityBySlug: mocks.getOrganizationIdentityBySlug,
}));

vi.mock("@/shared/api/iam/user", () => ({
  getUserOptions: mocks.getUserOptions,
  getUser: mocks.getUser,
  initiateUserMfaSetup: mocks.initiateUserMfaSetup,
  sendUserMfaSetupCode: mocks.sendUserMfaSetupCode,
  verifyUserMfaSetup: mocks.verifyUserMfaSetup,
  enableUserMfaSetup: mocks.enableUserMfaSetup,
}));

vi.mock("@/shared/api/iam/provider-extended", () => ({
  getProvidersPaginated: mocks.getProvidersPaginated,
}));

vi.mock("@/shared/lib/auth-mfa-setup", () => ({
  buildCompletedMfaSetupLoginUrl: vi.fn<(...args: unknown[]) => unknown>(),
  consumePendingMfaSetup: mocks.consumePendingMfaSetup,
  storePendingMfaSetup: vi.fn<(...args: unknown[]) => unknown>(),
}));

vi.mock("@/shared/i18n", () => ({
  default: { getFixedT: () => (key: string) => key },
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: mocks.translate,
    i18n: { language: "en" },
  }),
}));

// 每个用例一个新 QueryClient：模块级共享 client 会把上一个用例缓存的 getUser
// 结果（含手机号）带进下一个用例，「接收方为空」分支就永远测不到。
function renderWith(path: string) {
  const TestProvider = createTestWrapper();
  return render(
    <MemoryRouter initialEntries={[path]}>
      <TestProvider>
        <MfaSetupPage />
      </TestProvider>
    </MemoryRouter>,
  );
}

function renderPage() {
  return renderWith("/mfa/setup?owner=example&name=alice&mfaType=radius");
}

describe("MfaSetupPage RADIUS setup", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    stubCaptchaEndpoints();
    mocks.translate.mockImplementation((key, options) => {
      if (key === "mfa.rememberHours") return `Remember for ${options?.hours} hours`;
      if (key === "mfa.currentStatusDesc") return `MFA is currently ${options?.status}.`;
      let translated = key;
      for (const [name, value] of Object.entries(options ?? {})) {
        if (typeof value === "string" || typeof value === "number") {
          translated = translated.replaceAll(`{{${name}}}`, String(value));
        }
      }
      return translated;
    });
    mocks.getOrganizationIdentityBySlug.mockResolvedValue({ id: "org-1", slug: "example" });
    mocks.getUserOptions.mockResolvedValue([{ id: "user-1", username: "alice" }]);
    mocks.getUser.mockResolvedValue({
      id: "user-1",
      organizationId: "org-1",
      username: "alice",
      profile: { countryCode: "CN" },
      mfaSetupSummary: [],
    });
    mocks.getProvidersPaginated.mockResolvedValue({
      items: [
        { id: "provider-1", displayName: "Primary RADIUS", enabled: true },
        { id: "provider-2", displayName: "Disabled RADIUS", enabled: false },
      ],
      page: 1,
      pageSize: 100,
      total: 2,
    });
    mocks.initiateUserMfaSetup.mockResolvedValue({
      secret: "provider-1",
      recoveryCodes: ["synthetic-recovery-code"],
    });
    mocks.verifyUserMfaSetup.mockResolvedValue(undefined);
    mocks.enableUserMfaSetup.mockResolvedValue(undefined);
    mocks.consumePendingMfaSetup.mockReturnValue(null);
  });

  it("completes setup with the selected provider and initiated provider secret", async () => {
    renderPage();

    const providerField = await screen.findByLabelText("mfa.provider");
    fireEvent.keyDown(providerField, { key: "ArrowDown", keyCode: 40 });
    expect(await screen.findByRole("option", { name: "Primary RADIUS" })).toBeInTheDocument();
    expect(screen.queryByRole("option", { name: "Disabled RADIUS" })).not.toBeInTheDocument();
    fireEvent.keyDown(providerField, { key: "ArrowDown", keyCode: 40 });
    fireEvent.keyDown(providerField, { key: "Enter", keyCode: 13 });
    await waitFor(() =>
      expect(providerField.closest(".ant-select")).toHaveTextContent("Primary RADIUS"),
    );

    fireEvent.change(screen.getByLabelText("mfa.targetAccount"), {
      target: { value: "radius-user" },
    });
    fireEvent.change(screen.getByLabelText("mfaSetup.passcode"), {
      target: { value: "123456" },
    });
    fireEvent.click(screen.getByRole("button", { name: "mfa.generateConfig" }));

    await waitFor(() =>
      expect(mocks.initiateUserMfaSetup).toHaveBeenCalledWith(
        "user-1",
        { mfaType: "radius", providerId: "provider-1" },
        "org-1",
      ),
    );
    expect(providerField).toBeDisabled();

    fireEvent.click(screen.getByRole("button", { name: "mfa.verifyCode" }));
    await waitFor(() =>
      expect(mocks.verifyUserMfaSetup).toHaveBeenCalledWith(
        "user-1",
        expect.objectContaining({
          mfaType: "radius",
          secret: "provider-1",
          dest: "radius-user",
          passcode: "123456",
          countryCode: "CN",
        }),
        "org-1",
      ),
    );

    const enableButton = screen.getByRole("button", { name: "mfa.enable" });
    await waitFor(() => expect(enableButton).toBeEnabled());
    fireEvent.click(enableButton);
    await waitFor(() =>
      expect(mocks.enableUserMfaSetup).toHaveBeenCalledWith(
        "user-1",
        expect.objectContaining({
          mfaType: "radius",
          secret: "provider-1",
          dest: "radius-user",
          recoveryCodes: ["synthetic-recovery-code"],
          countryCode: "CN",
        }),
        "org-1",
      ),
    );
  });

  it("clears the selected provider when the MFA type changes", async () => {
    renderPage();

    const providerField = await screen.findByLabelText("mfa.provider");
    fireEvent.keyDown(providerField, { key: "ArrowDown", keyCode: 40 });
    expect(await screen.findByRole("option", { name: "Primary RADIUS" })).toBeInTheDocument();
    fireEvent.keyDown(providerField, { key: "ArrowDown", keyCode: 40 });
    fireEvent.keyDown(providerField, { key: "Enter", keyCode: 13 });
    await waitFor(() =>
      expect(providerField.closest(".ant-select")).toHaveTextContent("Primary RADIUS"),
    );

    const typeField = screen.getByRole("combobox", { name: "mfa.type" });
    fireEvent.mouseDown(typeField);
    // 直接点选目标类型：依赖 ArrowDown 落点会把选项顺序写进断言，加一项就误判。
    fireEvent.click(
      await screen.findByText("mfaSetup.typeAuthenticatorApp", {
        selector: ".ant-select-item-option-content",
      }),
    );

    await waitFor(() => expect(screen.queryByLabelText("mfa.provider")).not.toBeInTheDocument());
    fireEvent.click(screen.getByRole("button", { name: "mfa.generateConfig" }));
    await waitFor(() =>
      expect(mocks.initiateUserMfaSetup).toHaveBeenCalledWith(
        "user-1",
        { mfaType: "app" },
        "org-1",
      ),
    );
  });

  it("masks the RADIUS password", async () => {
    renderPage();
    const passcode = await screen.findByLabelText("mfaSetup.passcode");
    expect(passcode).toHaveAttribute("type", "password");
  });

  it("uses the RADIUS password placeholder", async () => {
    renderPage();
    const passcode = await screen.findByLabelText("mfaSetup.passcode");
    expect(passcode).toHaveAttribute("placeholder", "enterRadiusPassword");
  });

  it("interpolates the remember duration and current MFA status", async () => {
    renderPage();
    expect(await screen.findByText("Remember for 0 hours")).toBeInTheDocument();
    expect(screen.getByText("MFA is currently disabled.")).toBeInTheDocument();
  });

  it("requires a provider before initiating RADIUS setup", async () => {
    renderPage();
    await screen.findByLabelText("mfa.provider");
    // 按钮在用户身份查询落地前是 disabled，点它不会触发校验。
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "mfa.generateConfig" })).toBeEnabled(),
    );

    fireEvent.click(screen.getByRole("button", { name: "mfa.generateConfig" }));

    expect(await screen.findByText("required")).toBeInTheDocument();
    expect(mocks.initiateUserMfaSetup).not.toHaveBeenCalled();
  });
});

function renderSmsPage() {
  return renderWith("/mfa/setup?owner=example&name=alice&mfaType=sms");
}

// 发码门改为服务端强制后，页面在任意 mfaType 下都会出题。vi.clearAllMocks() 会把
// 桩实现清掉，未打桩时 hook 的 void reload() 以 undefined.type 抛未处理拒绝。
function stubCaptchaEndpoints() {
  mocks.getCaptchaStatus.mockResolvedValue({ required: false, providerType: null, siteKey: null });
  mocks.getCaptcha.mockResolvedValue({
    captchaId: "cap-1",
    captchaImage: "c3ludGhldGlj",
    type: "default",
  });
}

describe("MfaSetupPage 验证码下发", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.translate.mockImplementation((key) => key);
    mocks.getOrganizationIdentityBySlug.mockResolvedValue({ id: "org-1", slug: "example" });
    mocks.getUserOptions.mockResolvedValue([{ id: "user-1", username: "alice" }]);
    mocks.getUser.mockResolvedValue({
      id: "user-1",
      organizationId: "org-1",
      username: "alice",
      profile: { countryCode: "CN", phone: "13800000000" },
      mfaSetupSummary: [],
    });
    // 生产事实：email/sms 的 Initiate 只返回 MfaType（internal/app/users/mfa_util.go:102-104、
    // :121-123），secret 恒为空串。旧用例把它伪造成接收方才让断言变绿。
    mocks.initiateUserMfaSetup.mockResolvedValue({
      secret: "",
      countryCode: "CN",
      recoveryCodes: ["synthetic-recovery-code"],
    });
    mocks.sendUserMfaSetupCode.mockResolvedValue({ id: "verification-1" });
    // 组织未启用任何 captcha provider：内置 default 仍必须出题（服务端发码门不可关）。
    stubCaptchaEndpoints();
  });

  it("prefills the recipient from the user profile so the admin sees who gets the code", async () => {
    renderSmsPage();

    // waitFor 而不是 findBy + toBeInTheDocument：查询结果落在渲染中间态时节点会
    // 被替换，断言应针对稳定后的界面。
    await waitFor(() => expect(screen.getByDisplayValue("13800000000")).toBeInTheDocument());
  });

  it("opens the image challenge as a modal on click and delivers only after it is solved", async () => {
    renderSmsPage();
    // 等界面稳定再操作：在中间态节点上 fireEvent 改动不会写进 Form store。
    await waitFor(() => expect(screen.getByDisplayValue("13800000000")).toBeInTheDocument());
    const destField = screen.getByDisplayValue("13800000000");
    fireEvent.change(destField, { target: { value: "13900000000" } });
    await waitFor(() => expect(destField).toHaveValue("13900000000"));

    fireEvent.click(screen.getByRole("button", { name: "mfa.generateConfig" }));
    await waitFor(() => expect(mocks.initiateUserMfaSetup).toHaveBeenCalledTimes(1));

    // 用户要求：图形码在点击「发送验证码」时才以弹框出现。挂载即出题会白耗一次
    // 图片请求，也让弹框与按钮的先后关系反了。
    expect(screen.queryByPlaceholderText("enterCaptcha")).toBeNull();
    expect(mocks.getCaptcha).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: "sendMfaCode" }));
    const captchaField = await waitFor(() => screen.getByPlaceholderText("enterCaptcha"));
    expect(mocks.sendUserMfaSetupCode).not.toHaveBeenCalled();

    const confirm = screen.getByRole("button", { name: "captchaGateConfirm" });
    expect(confirm).toBeDisabled();
    fireEvent.change(captchaField, { target: { value: "answer-1" } });
    await waitFor(() => expect(confirm).toBeEnabled());
    fireEvent.click(confirm);

    await waitFor(() =>
      expect(mocks.sendUserMfaSetupCode).toHaveBeenCalledWith(
        "user-1",
        {
          mfaType: "sms",
          dest: "13900000000",
          countryCode: "CN",
          captchaId: "cap-1",
          captchaToken: "answer-1",
        },
        "org-1",
      ),
    );
    // 60 秒最小发送间隔：成功后按钮变成倒计时，无法再次点击（弹框节点由 AntD 保留，
    // 关闭状态由 gate.open 的用例覆盖）。
    const cooldownLabel = await waitFor(() => screen.getByText("resendInSec"));
    expect(cooldownLabel.closest("button")).toBeDisabled();
  });

  it("names the recipient field when it is empty instead of a generic error", async () => {
    mocks.getUser.mockResolvedValue({
      id: "user-1",
      organizationId: "org-1",
      username: "alice",
      profile: { countryCode: "CN" },
      mfaSetupSummary: [],
    });
    renderSmsPage();
    const generateButton = screen.getByRole("button", { name: "mfa.generateConfig" });
    // 用户身份查询落地前按钮是 disabled，点它不会触发任何流程。
    await waitFor(() => expect(generateButton).toBeEnabled());

    fireEvent.click(generateButton);
    await waitFor(() => expect(mocks.initiateUserMfaSetup).toHaveBeenCalledTimes(1));

    fireEvent.click(screen.getByRole("button", { name: "mfa.verifyCode" }));

    expect(await screen.findByText("mfa.codeRecipientMissing")).toBeInTheDocument();
    expect(mocks.verifyUserMfaSetup).not.toHaveBeenCalled();
  });

  it("keeps the send affordance out of authenticator-app setup", async () => {
    renderWith("/mfa/setup?owner=example&name=alice&mfaType=app");
    await screen.findByLabelText("mfaSetup.passcode");

    expect(screen.queryByRole("button", { name: "sendMfaCode" })).toBeNull();
  });
});

describe("MfaSetupPage TOTP 绑定引导", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    stubCaptchaEndpoints();
    mocks.translate.mockImplementation((key) => key);
    mocks.getOrganizationIdentityBySlug.mockResolvedValue({ id: "org-1", slug: "example" });
    mocks.getUserOptions.mockResolvedValue([{ id: "user-1", username: "alice" }]);
    mocks.getUser.mockResolvedValue({
      id: "user-1",
      organizationId: "org-1",
      username: "alice",
      profile: { countryCode: "CN" },
      mfaSetupSummary: [],
    });
    // 生产事实：app 的 Initiate 由 otpauth key 生成 URL（internal/app/users/mfa_util.go:76、
    // mfa_setup.go:129），此前页面只把它塞进只读文本框，管理员扫不到码。
    mocks.initiateUserMfaSetup.mockResolvedValue({
      secret: "JBSWY3DPEHPK3PXP",
      url: "otpauth://totp/example:alice?secret=JBSWY3DPEHPK3PXP&issuer=GuliangIAM",
      recoveryCodes: ["synthetic-recovery-code"],
    });
  });

  it("renders a scannable QR once the authenticator config is generated", async () => {
    renderWith("/mfa/setup?owner=example&name=alice&mfaType=app");
    const generateButton = screen.getByRole("button", { name: "mfa.generateConfig" });
    await waitFor(() => expect(generateButton).toBeEnabled());

    fireEvent.click(generateButton);
    await waitFor(() => expect(mocks.initiateUserMfaSetup).toHaveBeenCalledTimes(1));

    expect(await screen.findByRole("img", { name: "mfa.scanQRCode" })).toBeInTheDocument();
  });
});
