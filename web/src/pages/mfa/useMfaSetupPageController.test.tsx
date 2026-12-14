import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { MemoryRouter } from "react-router-dom";
import type { ReactNode } from "react";
import { createTestWrapper } from "@/test-utils/render";
import { HttpError } from "@/shared/api/http";
import { useMfaSetupPageController } from "./useMfaSetupPageController";

const mocks = vi.hoisted(() => ({
  getOrganizationIdentityBySlug: vi.fn<(...args: unknown[]) => unknown>(),
  getUserOptions: vi.fn<(...args: unknown[]) => unknown>(),
  getUser: vi.fn<(...args: unknown[]) => unknown>(),
  initiateUserMfaSetup: vi.fn<(...args: unknown[]) => unknown>(),
  verifyUserMfaSetup: vi.fn<(...args: unknown[]) => unknown>(),
  enableUserMfaSetup: vi.fn<(...args: unknown[]) => unknown>(),
  getProvidersPaginated: vi.fn<(...args: unknown[]) => unknown>(),
  storePendingMfaSetup: vi.fn<(...args: unknown[]) => unknown>(),
  consumePendingMfaSetup: vi.fn<(...args: unknown[]) => unknown>(),
  sendUserMfaSetupCode: vi.fn<(...args: unknown[]) => unknown>(),
  getCaptchaStatus: vi.fn<(...args: unknown[]) => unknown>(),
  getCaptcha: vi.fn<(...args: unknown[]) => unknown>(),
}));

// 只桩掉 HTTP 层：useCaptchaChallenge 走真实实现，「强制出题」才是在测生产逻辑
// 而不是测一个假 hook。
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
  storePendingMfaSetup: mocks.storePendingMfaSetup,
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

// 每个用例一个 QueryClient：模块级共享 client 会把上一个用例缓存的 getUser
// 结果（含手机号）带进下一个用例，让「接收方缺失」分支永远走不到。
function makeWrapper(path: string) {
  const TestProvider = createTestWrapper();
  return function Wrapper({ children }: { children: ReactNode }) {
    return (
      <MemoryRouter initialEntries={[path]}>
        <TestProvider>{children}</TestProvider>
      </MemoryRouter>
    );
  };
}

const radiusWrapper = () => makeWrapper("/mfa/setup?owner=example&name=alice&mfaType=radius");
const appWrapper = () => makeWrapper("/mfa/setup?owner=example&name=alice&mfaType=app");
const smsWrapper = () => makeWrapper("/mfa/setup?owner=example&name=alice&mfaType=sms");

describe("useMfaSetupPageController RADIUS provider selection", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    // 发码门强制出题后，任何渲染该 hook 的用例都需要出题接口可用。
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
  });

  it("collects every RADIUS provider page instead of truncating at 100", async () => {
    mocks.getProvidersPaginated
      .mockResolvedValueOnce({
        items: Array.from({ length: 100 }, (_, i) => ({
          id: `provider-${i}`,
          displayName: `RADIUS ${i}`,
          enabled: true,
        })),
        page: 1,
        pageSize: 100,
        total: 101,
      })
      .mockResolvedValueOnce({
        items: [{ id: "provider-100", displayName: "RADIUS 100", enabled: true }],
        page: 2,
        pageSize: 100,
        total: 101,
      });
    const { result } = renderHook(() => useMfaSetupPageController(), { wrapper: radiusWrapper() });

    await waitFor(() => expect(result.current.radiusProvidersQuery.isSuccess).toBe(true));
    expect(mocks.getProvidersPaginated).toHaveBeenCalledTimes(2);
    expect(mocks.getProvidersPaginated).toHaveBeenLastCalledWith({
      organizationId: "org-1",
      category: "MFA",
      providerType: "radius",
      page: 2,
      pageSize: 100,
    });
    expect(result.current.radiusProviderOptions).toHaveLength(101);
    expect(result.current.radiusProviderOptions.at(-1)).toEqual({
      id: "provider-100",
      displayName: "RADIUS 100",
    });
  });

  it("loads enabled tenant RADIUS providers and sends the selected provider", async () => {
    const { result } = renderHook(() => useMfaSetupPageController(), { wrapper: radiusWrapper() });

    await waitFor(() => expect(result.current.detailQuery.isSuccess).toBe(true));
    await waitFor(() => expect(result.current.radiusProvidersQuery.isSuccess).toBe(true));

    expect(mocks.getProvidersPaginated).toHaveBeenCalledWith({
      organizationId: "org-1",
      category: "MFA",
      providerType: "radius",
      page: 1,
      pageSize: 100,
    });
    expect(result.current.radiusProviderOptions).toEqual([
      { id: "provider-1", displayName: "Primary RADIUS" },
    ]);

    act(() => {
      result.current.form.setFieldsValue({ mfaType: "radius", providerId: "provider-1" });
    });
    await act(async () => {
      await result.current.initiateMutation.mutateAsync({
        owner: "example",
        name: "alice",
        mfaType: "radius",
        providerId: "provider-1",
      });
    });

    expect(mocks.initiateUserMfaSetup).toHaveBeenCalledWith(
      "user-1",
      { mfaType: "radius", providerId: "provider-1" },
      "org-1",
    );
  });
});

describe("useMfaSetupPageController 验证码发送", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.getOrganizationIdentityBySlug.mockResolvedValue({ id: "org-1", slug: "example" });
    mocks.getUserOptions.mockResolvedValue([{ id: "user-1", username: "alice" }]);
    mocks.getUser.mockResolvedValue({
      id: "user-1",
      organizationId: "org-1",
      username: "alice",
      profile: { countryCode: "CN" },
      mfaSetupSummary: [],
    });
    // 生产事实：email/sms 的 Initiate 只返回 MfaType（internal/app/users/mfa_util.go:102-104、
    // :121-123 返回 &mfaSetupProps{MfaType: ...}，secret/url 均为空串），接收方由管理端
    // 在 dest 字段给出；此前用 mock 伪造「initiate 把接收方记在 secret」才让旧断言变绿。
    mocks.initiateUserMfaSetup.mockResolvedValue({
      secret: "",
      countryCode: "CN",
      recoveryCodes: ["synthetic-recovery-code"],
    });
    mocks.sendUserMfaSetupCode.mockResolvedValue({ id: "verification-1" });
    // 组织没有启用任何 captcha provider：发码门仍必须出题（内置 default 无需配置）。
    mocks.getCaptchaStatus.mockResolvedValue({
      required: false,
      providerType: null,
      siteKey: null,
    });
    mocks.getCaptcha.mockResolvedValue({
      captchaId: "cap-1",
      captchaImage: "data:image/png;base64,synthetic",
      type: "default",
    });
  });

  it("refuses to deliver a code before the forced human challenge is solved", async () => {
    const { result } = renderHook(() => useMfaSetupPageController(), { wrapper: smsWrapper() });
    await waitFor(() => expect(result.current.detailQuery.isSuccess).toBe(true));
    act(() => {
      result.current.form.setFieldsValue({ dest: "+8613800000000", countryCode: "CN" });
    });

    act(() => {
      result.current.requestSendCode();
    });
    await waitFor(() => expect(result.current.captcha.open).toBe(true));

    await act(async () => {
      await result.current.captcha.confirm();
    });

    // 空答确认：既不打服务商，也不关掉弹框（用户还得把题答完）。
    expect(mocks.sendUserMfaSetupCode).not.toHaveBeenCalled();
    expect(result.current.captcha.open).toBe(true);
  });

  it("forces a built-in challenge when the organization enables no captcha provider", async () => {
    const { result } = renderHook(() => useMfaSetupPageController(), { wrapper: smsWrapper() });
    await waitFor(() => expect(result.current.detailQuery.isSuccess).toBe(true));
    act(() => {
      result.current.requestSendCode();
    });

    expect(result.current.captcha.required).toBe(true);
    await waitFor(() => expect(mocks.getCaptcha).toHaveBeenCalledWith({ organizationId: "org-1" }));
    await waitFor(() => expect(result.current.captcha.providerType).toBe("default"));
  });

  it("mints the challenge only once the admin clicks 发送验证码, and not before", async () => {
    const { result } = renderHook(() => useMfaSetupPageController(), { wrapper: smsWrapper() });
    await waitFor(() => expect(result.current.detailQuery.isSuccess).toBe(true));

    // 弹窗化后图形码由点击触发：挂载即出题会白耗一次图片请求，且与「点击才弹」的
    // 交互契约相反。
    expect(result.current.captcha.open).toBe(false);
    expect(mocks.getCaptcha).not.toHaveBeenCalled();
    expect(result.current.captcha.required).toBe(true);

    act(() => {
      result.current.requestSendCode();
    });

    await waitFor(() => expect(result.current.captcha.open).toBe(true));
    await waitFor(() => expect(mocks.getCaptcha).toHaveBeenCalledWith({ organizationId: "org-1" }));
    await waitFor(() => expect(result.current.captcha.captchaId).toBe("cap-1"));
    expect(mocks.sendUserMfaSetupCode).not.toHaveBeenCalled();
  });

  it("delivers the code with the confirmed challenge and then cools the send down", async () => {
    const { result } = renderHook(() => useMfaSetupPageController(), { wrapper: smsWrapper() });
    await waitFor(() => expect(result.current.detailQuery.isSuccess).toBe(true));
    act(() => {
      result.current.form.setFieldsValue({ dest: "+8613800000000", countryCode: "CN" });
    });
    act(() => {
      result.current.requestSendCode();
    });
    await waitFor(() => expect(result.current.captcha.captchaId).toBe("cap-1"));
    act(() => {
      result.current.captcha.setToken("answer-1");
    });

    await act(async () => {
      await result.current.captcha.confirm();
    });

    await waitFor(() =>
      expect(mocks.sendUserMfaSetupCode).toHaveBeenCalledWith(
        "user-1",
        {
          mfaType: "sms",
          dest: "+8613800000000",
          countryCode: "CN",
          captchaToken: "answer-1",
          captchaId: "cap-1",
        },
        "org-1",
      ),
    );
    // 60 秒发送间隔：确认成功后按钮立刻进入冷却，二次点击不会打到服务商。
    expect(result.current.captcha.canSend).toBe(false);
    expect(result.current.captcha.cooldownSeconds).toBeGreaterThan(0);
    expect(result.current.captcha.open).toBe(false);

    await act(async () => {
      result.current.requestSendCode();
    });
    expect(mocks.sendUserMfaSetupCode).toHaveBeenCalledTimes(1);
  });

  it("keeps the modal open and spends no delivery when the send is refused", async () => {
    mocks.sendUserMfaSetupCode.mockRejectedValueOnce(
      Object.assign(new Error("bad captcha"), { status: 400 }),
    );
    const { result } = renderHook(() => useMfaSetupPageController(), { wrapper: smsWrapper() });
    await waitFor(() => expect(result.current.detailQuery.isSuccess).toBe(true));
    act(() => {
      result.current.form.setFieldsValue({ dest: "+8613800000000", countryCode: "CN" });
    });
    act(() => {
      result.current.requestSendCode();
    });
    await waitFor(() => expect(result.current.captcha.captchaId).toBe("cap-1"));
    act(() => {
      result.current.captcha.setToken("wrong-answer");
    });

    await act(async () => {
      await expect(result.current.captcha.confirm()).rejects.toBeTruthy();
    });

    expect(mocks.sendUserMfaSetupCode).toHaveBeenCalledTimes(1);
    expect(result.current.captcha.open).toBe(true);
    expect(result.current.captcha.token).toBe("");
    expect(result.current.captcha.cooldownSeconds).toBe(0);
  });

  it("applies the server-side send floor as the resend countdown", async () => {
    const throttled = new HttpError(429, { code: "too_many_requests" });
    throttled.retryAfterSeconds = 37;
    mocks.sendUserMfaSetupCode.mockRejectedValueOnce(throttled);
    const { result } = renderHook(() => useMfaSetupPageController(), { wrapper: smsWrapper() });
    await waitFor(() => expect(result.current.detailQuery.isSuccess).toBe(true));
    act(() => {
      result.current.form.setFieldsValue({ dest: "+8613800000000", countryCode: "CN" });
    });
    act(() => {
      result.current.requestSendCode();
    });
    await waitFor(() => expect(result.current.captcha.captchaId).toBe("cap-1"));
    act(() => {
      result.current.captcha.setToken("answer-1");
    });

    await act(async () => {
      await expect(result.current.captcha.confirm()).rejects.toBeTruthy();
    });
    await waitFor(() => expect(result.current.captcha.cooldownSeconds).toBe(37));
    // 间隔未到就再弹一次题没有意义：弹框收起，按钮显示倒计时。
    expect(result.current.captcha.open).toBe(false);
  });

  it("sends the code to the destination the admin typed, not to initiate.secret", async () => {
    const { result } = renderHook(() => useMfaSetupPageController(), { wrapper: smsWrapper() });
    await waitFor(() => expect(result.current.detailQuery.isSuccess).toBe(true));
    act(() => {
      result.current.form.setFieldsValue({ dest: "+8613800000000", countryCode: "CN" });
    });
    await act(async () => {
      await result.current.initiateMutation.mutateAsync({
        owner: "example",
        name: "alice",
        mfaType: "sms",
      });
    });
    // FE-B-21：发码门改为服务端强制，用例必须先答完图形码——原先「无码直发」的
    // 期望正是本次要消灭的行为。
    act(() => {
      result.current.requestSendCode();
    });
    await waitFor(() => expect(result.current.captcha.captchaId).toBe("cap-1"));
    act(() => {
      result.current.captcha.setToken("answer-1");
    });
    await act(async () => {
      await result.current.captcha.confirm();
    });

    await waitFor(() =>
      expect(mocks.sendUserMfaSetupCode).toHaveBeenCalledWith(
        "user-1",
        {
          mfaType: "sms",
          dest: "+8613800000000",
          countryCode: "CN",
          captchaToken: "answer-1",
          captchaId: "cap-1",
        },
        "org-1",
      ),
    );
  });

  it("falls back to the user's profile phone when the admin leaves dest empty", async () => {
    mocks.getUser.mockResolvedValue({
      id: "user-1",
      organizationId: "org-1",
      username: "alice",
      profile: { countryCode: "CN", phone: "13800000000" },
      mfaSetupSummary: [],
    });
    const { result } = renderHook(() => useMfaSetupPageController(), { wrapper: smsWrapper() });
    await waitFor(() => expect(result.current.detailQuery.isSuccess).toBe(true));
    await act(async () => {
      await result.current.initiateMutation.mutateAsync({
        owner: "example",
        name: "alice",
        mfaType: "sms",
      });
    });
    act(() => {
      result.current.requestSendCode();
    });
    await waitFor(() => expect(result.current.captcha.captchaId).toBe("cap-1"));
    act(() => {
      result.current.captcha.setToken("answer-1");
    });
    await act(async () => {
      await result.current.captcha.confirm();
    });

    await waitFor(() =>
      expect(mocks.sendUserMfaSetupCode).toHaveBeenCalledWith(
        "user-1",
        expect.objectContaining({ dest: "13800000000", mfaType: "sms" }),
        "org-1",
      ),
    );
  });

  it("names the missing destination instead of a generic required-field error", async () => {
    const { result } = renderHook(() => useMfaSetupPageController(), { wrapper: smsWrapper() });
    await waitFor(() => expect(result.current.detailQuery.isSuccess).toBe(true));
    await act(async () => {
      await result.current.initiateMutation.mutateAsync({
        owner: "example",
        name: "alice",
        mfaType: "sms",
      });
    });
    act(() => {
      void result.current.sendCodeMutation.mutate();
    });

    // 用户报障文案是 common:required「此字段为必填项」——它既不指向接收方字段也不说明原因。
    await waitFor(() => expect(document.body.textContent).toContain("mfa.codeRecipientMissing"));
    expect(document.body.textContent).not.toMatch(/(^|[^\w.])required([^\w.]|$)/);
    expect(mocks.sendUserMfaSetupCode).not.toHaveBeenCalled();
  });

  it("offers the send affordance for code-based factors", async () => {
    const { result } = renderHook(() => useMfaSetupPageController(), { wrapper: smsWrapper() });
    await waitFor(() => expect(result.current.detailQuery.isSuccess).toBe(true));
    expect(result.current.showSendCodeField).toBe(true);
  });

  it("keeps the affordance hidden for authenticator apps", async () => {
    const { result } = renderHook(() => useMfaSetupPageController(), { wrapper: appWrapper() });
    await waitFor(() => expect(result.current.detailQuery.isSuccess).toBe(true));
    expect(result.current.showSendCodeField).toBe(false);
  });
});

describe("useMfaSetupPageController 可注册类型", () => {
  // 管理侧注册仪式的 push 校验在服务端恒 422（pushSetupVerifyFn 未接线），
  // Push 只在自助面 /auth/mfa/push/* 可注册；这里再列一次就是「可点却必失败」。
  it("only offers types the enrollment ceremony can actually complete", async () => {
    const { result } = renderHook(() => useMfaSetupPageController(), { wrapper: appWrapper() });
    await waitFor(() => expect(result.current.detailQuery.isSuccess).toBe(true));
    expect(result.current.MFA_TYPE_OPTIONS.map((option) => option.value)).toEqual([
      "app",
      "email",
      "sms",
      "radius",
    ]);
  });
});
