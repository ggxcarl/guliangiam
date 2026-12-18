import { describe, it, expect, vi, beforeEach } from "vitest";
import { act, renderHook, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { createTestQueryClient } from "@/test-utils/render";
import { useSignupPageController } from "./useSignupPageController";
import type { ApplicationPublicDetail } from "@/shared/api/iam/application";

const resolveApplicationMock =
  vi.fn<(ownerSlug: string, appSlug: string) => Promise<ApplicationPublicDetail | null>>();

type EntryResolutionValues = {
  pathSegment: string;
  applicationName: string;
  allowApplicationSlugEntry: boolean;
};

// 入口解析默认按组织段查询，既有断言仍可从 resolveApplicationMock 读参数。
const resolveEntryApplicationMock = vi.fn<
  (values: EntryResolutionValues) => Promise<ApplicationPublicDetail | null>
>((values) => resolveApplicationMock(values.pathSegment, values.applicationName));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: "en" } }),
}));

vi.mock("antd", async (importOriginal) => {
  const actual = await importOriginal<typeof import("antd")>();
  return {
    ...actual,
    App: {
      ...actual.App,
      useApp: () => ({
        message: { success: vi.fn<() => void>(), error: vi.fn<() => void>() },
      }),
    },
  };
});

vi.mock("@/shared/api/iam/application", () => ({
  resolveApplication: (ownerSlug: string, appSlug: string) =>
    resolveApplicationMock(ownerSlug, appSlug),
  resolveEntryApplication: (values: EntryResolutionValues) => resolveEntryApplicationMock(values),
  resolveApplicationBySlugOnly: (appSlug: string) => resolveApplicationMock("", appSlug),
}));

vi.mock("@/shared/api/iam/auth-signup", () => ({
  signup: vi.fn<(...args: unknown[]) => unknown>(),
}));

vi.mock("@/shared/api/iam/invitation", () => ({
  verifyInvitation: vi.fn<(...args: unknown[]) => unknown>(),
}));

let captchaProviderRequired = false;

// 出题次数是「点击才弹框」这条契约的唯一可观测证据，所以按调用计数而非仅桩返回值。
const captchaCalls = vi.hoisted(() => ({ status: 0, generate: 0 }));
const sendCodeMock = vi.fn<(payload: Record<string, unknown>) => Promise<{ id: string }>>(
  async () => ({ id: "verification-1" }),
);
const signupMock = vi.fn<(payload: Record<string, unknown>) => Promise<Record<string, unknown>>>(
  async () => ({}),
);

// 只桩 HTTP 层，让真实的 useCaptchaSendGate/useCaptchaChallenge 参与断言：桩掉 hook
// 本身时 force 参数在测试里根本不存在，「发码前强制出题」这条约束就永远测不到。
vi.mock("@/shared/lib/auth-captcha-shim", () => ({
  getCaptchaStatus: async () => {
    captchaCalls.status += 1;
    return { required: captchaProviderRequired, providerType: null, siteKey: null };
  },
  getCaptcha: async () => {
    captchaCalls.generate += 1;
    return { captchaId: "cap-1", captchaImage: "c3ludGhldGlj", type: "default" };
  },
}));

vi.mock("@/shared/lib/auth-verification-shim", () => ({
  sendVerificationCode: (payload: Record<string, unknown>) => sendCodeMock(payload),
}));

vi.mock("@/shared/api/iam/auth-signup", () => ({
  signup: (payload: Record<string, unknown>) => signupMock(payload),
}));

function publicApplication(
  overrides: Partial<ApplicationPublicDetail> = {},
): ApplicationPublicDetail {
  return {
    id: "app-1",
    organizationId: "org-1",
    organizationSlug: "my-org",
    slug: "my-app",
    name: "my-app",
    displayName: "My App",
    description: "",
    homepageUrl: "",
    clientId: "client-1",
    logo: "",
    title: "",
    favicon: "",
    isShared: false,
    enableAutoSignin: false,
    enableSignup: true,
    forcedRedirectOrigin: "",
    signupUrl: "",
    forgetUrl: "",
    termsOfUse: "",
    privacyPolicy: "",
    orgChoiceMode: "",
    signinHtml: "",
    signupHtml: "",
    headerHtml: "",
    footerHtml: "",
    customCss: "",
    customHeader: "",
    formCss: "",
    formCssMobile: "",
    formSideHtml: "",
    formBackgroundUrl: "",
    formBackgroundUrlMobile: "",
    formOffset: "2",
    signinMethods: [],
    signinItems: [],
    signupItems: [],
    ...overrides,
  };
}

function renderController(entry: string) {
  const queryClient = createTestQueryClient();
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[entry]}>
        <Routes>
          <Route path="/signup/:organizationName" element={children} />
          <Route path="/signup" element={children} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>
  );
  return renderHook(() => useSignupPageController(), { wrapper });
}

describe("useSignupPageController application discovery", () => {
  beforeEach(() => {
    resolveApplicationMock.mockReset();
    resolveEntryApplicationMock.mockReset();
    resolveEntryApplicationMock.mockImplementation((values) =>
      resolveApplicationMock(values.pathSegment, values.applicationName),
    );
    captchaProviderRequired = false;
  });

  it("resolves the application through the anonymous public projection", async () => {
    resolveApplicationMock.mockResolvedValue(
      publicApplication({ signupItems: [{ name: "Email", visible: true, required: true }] }),
    );
    const { result } = renderController("/signup/my-org?application=my-app");

    await waitFor(() => {
      expect(result.current.application?.name).toBe("my-app");
    });
    expect(resolveApplicationMock).toHaveBeenCalledWith("my-org", "my-app");
    expect(result.current.signupItems.map((item) => item.name)).toEqual(["Email"]);
  });

  it("falls back to the organization default application without ?application=", async () => {
    resolveApplicationMock.mockResolvedValue(
      publicApplication({ slug: "app-built-in", name: "app-built-in" }),
    );
    renderController("/signup/my-org");

    await waitFor(() => {
      expect(resolveApplicationMock).toHaveBeenCalledWith("my-org", "app-built-in");
    });
  });

  // `/signup/{应用slug}`：路径段是应用 slug，注册归属组织要靠入口解析回传值回填。
  it("backfills the organization from an application-slug entry", async () => {
    resolveApplicationMock.mockResolvedValue(
      publicApplication({ slug: "lims", name: "lims", organizationSlug: "ccbupt" }),
    );
    const { result } = renderController("/signup/lims");

    await waitFor(() => {
      expect(result.current.organizationSlug).toBe("ccbupt");
    });
    expect(resolveEntryApplicationMock).toHaveBeenCalledWith({
      pathSegment: "lims",
      applicationName: "app-built-in",
      allowApplicationSlugEntry: true,
    });
  });

  it("does not treat a query-selected organization as an application-slug entry", async () => {
    resolveApplicationMock.mockResolvedValue(publicApplication());
    renderController("/signup?organization=my-org&application=my-app");

    await waitFor(() => {
      expect(resolveApplicationMock).toHaveBeenCalledWith("my-org", "my-app");
    });
    expect(resolveEntryApplicationMock.mock.calls[0]?.[0].allowApplicationSlugEntry).toBe(false);
  });

  it("keeps platform defaults when the application cannot be resolved", async () => {
    resolveApplicationMock.mockResolvedValue(null);
    const { result } = renderController("/signup/my-org?application=missing");

    await waitFor(() => {
      expect(result.current.application).toBeNull();
    });
    expect(result.current.signupDisabled).toBe(false);
    expect(result.current.signupItems.length).toBeGreaterThan(0);
    expect(result.current.outerBackground).toContain("var(--gl-color-bg)");
  });

  it("disables signup when the application turns enableSignup off", async () => {
    resolveApplicationMock.mockResolvedValue(publicApplication({ enableSignup: false }));
    const { result } = renderController("/signup/my-org?application=my-app");

    await waitFor(() => {
      expect(result.current.signupDisabled).toBe(true);
    });
  });

  it("derives shell presentation from the same rules as the login page", async () => {
    resolveApplicationMock.mockResolvedValue(
      publicApplication({
        formBackgroundUrl: "https://cdn.example.com/bg.png",
        formOffset: "4",
        signupHtml: "<div>full page</div>",
      }),
    );
    const { result } = renderController("/signup/my-org?application=my-app");

    await waitFor(() => {
      expect(result.current.outerBackground).toContain("url(https://cdn.example.com/bg.png)");
    });
    expect(result.current.isSplitLayout).toBe(true);
    expect(result.current.formPositionStyles).toEqual({
      justifyContent: "center",
      alignItems: "stretch",
    });
    expect(result.current.customSignupHtml).toBe("<div>full page</div>");
  });
});

describe("useSignupPageController captcha gating", () => {
  beforeEach(() => {
    resolveApplicationMock.mockReset();
    resolveEntryApplicationMock.mockReset();
    resolveEntryApplicationMock.mockImplementation((values) =>
      resolveApplicationMock(values.pathSegment, values.applicationName),
    );
    captchaProviderRequired = false;
  });

  // FE-B-21：注册页必然提供邮箱/手机号发码，而后端 EnforceCaptchaForCodeDelivery
  // 对发码是强制门（内置 default provider 无需配置即可出题）。下面三条共同锁定
  // 「没有任何配置开关能把这道题关掉」——此前它们断言的是反向行为。
  it("demands the built-in challenge when the organization enables no captcha provider", async () => {
    captchaProviderRequired = false;
    resolveApplicationMock.mockResolvedValue(
      publicApplication({ signupItems: [{ name: "Email", visible: true, required: false }] }),
    );
    const { result } = renderController("/signup/my-org?application=my-app");

    await waitFor(() => {
      expect(result.current.application?.name).toBe("my-app");
    });
    expect(result.current.captchaRequired).toBe(true);
  });

  it("keeps the challenge when the app hides its Captcha signup item", async () => {
    captchaProviderRequired = true;
    resolveApplicationMock.mockResolvedValue(
      publicApplication({
        signupItems: [{ name: "Captcha", visible: false, required: false }],
      }),
    );
    const { result } = renderController("/signup/my-org?application=my-app");

    await waitFor(() => {
      expect(result.current.application?.name).toBe("my-app");
    });
    expect(result.current.captchaRequired).toBe(true);
  });

  it("keeps the challenge under the None rule for the Captcha signup item", async () => {
    captchaProviderRequired = true;
    resolveApplicationMock.mockResolvedValue(
      publicApplication({
        signupItems: [{ name: "Captcha", visible: true, required: true, rule: "None" }],
      }),
    );
    const { result } = renderController("/signup/my-org?application=my-app");

    await waitFor(() => {
      expect(result.current.application?.name).toBe("my-app");
    });
    expect(result.current.captchaRequired).toBe(true);
  });
});

describe("useSignupPageController 发码与注册的弹框人机门", () => {
  beforeEach(() => {
    resolveApplicationMock.mockReset();
    resolveEntryApplicationMock.mockReset();
    resolveEntryApplicationMock.mockImplementation((values) =>
      resolveApplicationMock(values.pathSegment, values.applicationName),
    );
    captchaProviderRequired = false;
    captchaCalls.status = 0;
    captchaCalls.generate = 0;
    sendCodeMock.mockClear();
    signupMock.mockClear();
    resolveApplicationMock.mockResolvedValue(
      publicApplication({ signupItems: [{ name: "Email", visible: true, required: true }] }),
    );
  });

  // 用户要求：图形码以弹框形式在点击「发送验证码」时出现，答完才把发码请求提交给
  // 服务商。挂载即出题会白耗一次图片请求，也让弹框与按钮的先后关系颠倒。
  it("mints the delivery challenge only after 发送验证码 is clicked", async () => {
    const { result } = renderController("/signup/my-org?application=my-app");
    await waitFor(() => expect(result.current.application?.name).toBe("my-app"));
    act(() => {
      result.current.form.setFieldsValue({ email: "user@example.com" });
    });
    // 钩子单独渲染时没有注册 email 字段，Form.useWatch 拿不到值；发码收件人读的是
    // getFieldValue，所以这里只断言出题时机与投递门，按钮禁用条件由页面用例覆盖。

    expect(captchaCalls.generate).toBe(0);

    act(() => {
      result.current.handleSendVerificationCode();
    });

    await waitFor(() => expect(result.current.sendGate.open).toBe(true));
    await waitFor(() => expect(captchaCalls.generate).toBe(1));
    expect(sendCodeMock).not.toHaveBeenCalled();

    act(() => {
      result.current.sendGate.setToken("answer-1");
    });
    await act(async () => {
      await result.current.sendGate.confirm();
    });

    expect(sendCodeMock).toHaveBeenCalledWith(
      expect.objectContaining({ captchaId: "cap-1", captchaToken: "answer-1" }),
    );
    // 60 秒发送间隔由服务端裁决，前端同步进入冷却，按钮在倒计时结束前不可点。
    expect(result.current.sendGate.canSend).toBe(false);
  });

  it("gates the register submit behind its own fresh challenge", async () => {
    const { result } = renderController("/signup/my-org?application=my-app");
    await waitFor(() => expect(result.current.application?.name).toBe("my-app"));

    act(() => {
      result.current.onFinish({
        username: "alice",
        password: "Guliang@Dev2026",
        email: "user@example.com",
        verificationCode: "123456",
      });
    });

    await waitFor(() => expect(result.current.submitGate.open).toBe(true));
    expect(signupMock).not.toHaveBeenCalled();

    act(() => {
      result.current.submitGate.setToken("answer-2");
    });
    await act(async () => {
      await result.current.submitGate.confirm();
    });

    expect(signupMock).toHaveBeenCalledWith(
      expect.objectContaining({ captchaId: "cap-1", captchaToken: "answer-2" }),
    );
  });

  it("distinguishes agreement validation failures from other field failures", async () => {
    const { result } = renderController("/signup/my-org?application=my-app");
    await waitFor(() => expect(result.current.application?.name).toBe("my-app"));

    act(() => result.current.handleFormFinishFailed({ errorFields: [{ name: ["agreement"] }] }));
    expect(result.current.agreementModalOpen).toBe(true);

    act(() => result.current.setAgreementModalOpen(false));
    act(() => result.current.handleFormFinishFailed({ errorFields: [{ name: ["username"] }] }));
    expect(result.current.agreementModalOpen).toBe(false);
  });

  it("prevents an unchecked register click from submitting and opening the challenge", async () => {
    const { result } = renderController("/signup/my-org?application=my-app");
    await waitFor(() => expect(result.current.application?.name).toBe("my-app"));
    const preventDefault = vi.fn<() => void>();

    act(() => result.current.handleRegisterClick({ preventDefault }));

    expect(preventDefault).toHaveBeenCalledTimes(1);
    expect(result.current.agreementModalOpen).toBe(true);
    expect(result.current.submitGate.open).toBe(false);
    expect(signupMock).not.toHaveBeenCalled();
  });

  it("does not let an implicit submit skip agreement or duplicate the open challenge", async () => {
    const { result } = renderController("/signup/my-org?application=my-app");
    await waitFor(() => expect(result.current.application?.name).toBe("my-app"));
    const values = {
      username: "alice",
      password: "Guliang@Dev2026",
      email: "user@example.com",
      verificationCode: "123456",
    };

    act(() => result.current.handleFormFinish(values));
    expect(result.current.agreementModalOpen).toBe(true);
    expect(result.current.submitGate.open).toBe(false);
    expect(signupMock).not.toHaveBeenCalled();

    act(() => result.current.handleAgreeAndContinue());
    act(() => result.current.handleFormFinish(values));
    await waitFor(() => expect(result.current.submitGate.open).toBe(true));
    await waitFor(() => expect(captchaCalls.generate).toBe(1));
    expect(result.current.agreementModalOpen).toBe(false);

    act(() => result.current.onFinish(values));
    act(() => result.current.handleFormFinish(values));
    expect(captchaCalls.generate).toBe(1);
    expect(signupMock).not.toHaveBeenCalled();
  });
});
