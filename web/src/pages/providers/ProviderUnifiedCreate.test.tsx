import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { FormInstance } from "antd";
import type { ReactNode } from "react";
import type { QueryClient } from "@tanstack/react-query";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSessionStore } from "@/features/session/session-store";
import { HttpError } from "@/shared/api/http";
import { createTestQueryClient, createTestWrapper } from "@/test-utils/render";
import ProviderDetailPage from "./ProviderDetailPage";

let latestForm: FormInstance | undefined;

function CaptureForm({ form }: { form?: FormInstance }) {
  latestForm = form;
  return null;
}

const {
  mockCreateProvider,
  mockUpdateProviderConfig,
  mockCreateCaptcha,
  mockCreateNotification,
  mockCreateFaceId,
  mockGetOrganizationOptions,
  mockHasAction,
  mockHasResource,
  mockMessage,
  mockNavigate,
  routeState,
  allowedActions,
} = vi.hoisted(() => ({
  mockCreateProvider: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  mockUpdateProviderConfig: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  mockCreateCaptcha: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  mockCreateNotification: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  mockCreateFaceId: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  mockGetOrganizationOptions: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  mockHasAction: vi.fn<(action: string) => boolean>(),
  mockHasResource: vi.fn<(resource: string) => boolean>(),
  mockMessage: {
    success: vi.fn<(...args: unknown[]) => void>(),
    error: vi.fn<(...args: unknown[]) => void>(),
    warning: vi.fn<(...args: unknown[]) => void>(),
    info: vi.fn<(...args: unknown[]) => void>(),
  },
  mockNavigate: vi.fn<(to: string) => void>(),
  routeState: { search: "", params: new URLSearchParams("") },
  allowedActions: new Set<string>(),
}));

vi.mock("@/shared/api/iam/provider-extended", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/iam/provider-extended")>();
  return {
    ...actual,
    getProvider: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
    createProvider: (...args: unknown[]) => mockCreateProvider(...args),
    updateProvider: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
    updateProviderConfig: (...args: unknown[]) => mockUpdateProviderConfig(...args),
    getProviderConfig: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
    enableProvider: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
    deleteProvider: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
    testProviderConnection: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  };
});

vi.mock("@/shared/api/iam/captcha-provider", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/iam/captcha-provider")>();
  return {
    ...actual,
    createIamCaptchaProvider: (...args: unknown[]) => mockCreateCaptcha(...args),
  };
});

vi.mock("@/shared/api/iam/notification-provider", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/iam/notification-provider")>();
  return {
    ...actual,
    createIamNotificationProvider: (...args: unknown[]) => mockCreateNotification(...args),
  };
});

vi.mock("@/shared/api/iam/face-id-provider", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/iam/face-id-provider")>();
  return {
    ...actual,
    createIamFaceIdProvider: (...args: unknown[]) => mockCreateFaceId(...args),
  };
});

vi.mock("@/shared/api/iam/organization", () => ({
  getOrganizationOptions: (...args: unknown[]) => mockGetOrganizationOptions(...args),
}));

vi.mock("@/shared/hooks/usePermissions", () => ({
  usePermissions: () => ({
    hasAction: mockHasAction,
    hasResource: mockHasResource,
    isLoading: false,
  }),
}));

vi.mock("@/shared/ui/PermissionGuard", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/ui/PermissionGuard")>();
  return {
    ...actual,
    PermissionGuard: ({
      action,
      resource,
      children,
    }: {
      action?: string;
      resource?: string;
      children: ReactNode;
    }) =>
      action && !mockHasAction(action) ? (
        <actual.PermissionDeniedResult />
      ) : resource && !mockHasResource(resource) ? (
        <actual.PermissionDeniedResult />
      ) : (
        children
      ),
  };
});

vi.mock("react-router-dom", () => ({
  useNavigate: () => mockNavigate,
  useParams: () => ({ providerId: "new" }),
  useSearchParams: () => [routeState.params],
  Link: ({ to, children }: { to: string; children: ReactNode }) => <a href={to}>{children}</a>,
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("antd", async (importOriginal) => {
  const actual = await importOriginal<typeof import("antd")>();
  const AppWithMock = Object.assign(actual.App, {
    useApp: () => ({ message: mockMessage, notification: {}, modal: {} }),
  });
  return { ...actual, App: AppWithMock };
});

vi.mock("@/shared/ui/ResourceFormPage", async () => {
  const { Button, Form } = await import("antd");
  const { isHttpError } = await import("@/shared/api/http");
  const { applyServerFieldErrors, buildServerFieldResolver } =
    await import("@/shared/lib/server-error");
  const t = ((key: string) => key) as unknown as import("i18next").TFunction;
  return {
    FORM_ITEM_FULL_WIDTH_CLASS: "gl-form-item-full",
    ResourceFormPage: (props: {
      title?: string;
      children?: ReactNode;
      form?: FormInstance;
      onFinish?: (values: unknown) => void | Promise<void>;
      onCancel?: () => void;
      saving?: boolean;
      fieldAliases?: Record<string, string>;
    }) => (
      <div>
        <h1>{props.title}</h1>
        <CaptureForm form={props.form} />
        <Form form={props.form} layout="vertical">
          {props.children}
        </Form>
        <Button
          type="primary"
          loading={props.saving}
          onClick={async () => {
            let values: unknown;
            try {
              values = await props.form!.validateFields();
            } catch {
              return;
            }
            try {
              await props.onFinish?.({ ...props.form!.getFieldsValue(true), ...values });
            } catch (cause) {
              if (props.form && isHttpError(cause)) {
                applyServerFieldErrors(
                  props.form,
                  cause,
                  buildServerFieldResolver(props.form, {
                    aliases: props.fieldAliases,
                    labels: {},
                  }),
                  t,
                );
              }
            }
          }}
        >
          save-provider
        </Button>
        <Button onClick={() => props.onCancel?.()}>cancel-provider</Button>
      </div>
    ),
  };
});

const ALL_WRITE_ACTIONS = [
  "provider:write",
  "provider:read",
  "captcha-provider:write",
  "notification-provider:write",
  "face-id-provider:write",
];

function renderPage(search = "") {
  routeState.search = search;
  routeState.params = new URLSearchParams(search);
  const queryClient: QueryClient = createTestQueryClient();
  const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");
  const Wrapper = createTestWrapper({ queryClient });
  const view = render(<ProviderDetailPage />, { wrapper: Wrapper });
  return { ...view, invalidateSpy };
}

const PROVIDER_TYPE_VALUES: Record<string, string> = {
  reCAPTCHA: "reCAPTCHA",
  AliyunIdv: "AliyunIdv",
};

async function selectOption(label: string, optionText: string) {
  await waitFor(() => expect(latestForm).toBeDefined());
  if (label === "type" && PROVIDER_TYPE_VALUES[optionText]) {
    latestForm!.setFieldValue("providerType", PROVIDER_TYPE_VALUES[optionText]);
    return;
  }
  const user = userEvent.setup();
  const select = screen.getByLabelText(label);
  await user.click(select);
  const option = await screen.findByRole("option", { name: new RegExp(optionText, "i") });
  await user.click(option);
}

async function fillName(name = "demo") {
  const input = await screen.findByLabelText("name");
  const user = userEvent.setup();
  await user.clear(input);
  await user.type(input, name);
}

async function fillDisplayName(name = "Demo") {
  const input = await screen.findByLabelText("displayName");
  const user = userEvent.setup();
  await user.clear(input);
  await user.type(input, name);
}

function oauthClientIdInput() {
  return screen.getByPlaceholderText("Client ID / App ID");
}

function oauthClientSecretInput() {
  // The dynamic secret input has no stable placeholder in create mode. Select
  // it from its visible form-item label until label/control association is
  // fixed; this still verifies the value the operator can see and edit.
  const item = Array.from(document.querySelectorAll(".ant-form-item")).find((candidate) =>
    candidate.querySelector("label")?.textContent?.includes("clientSecret"),
  );
  const input = item?.querySelector("input");
  if (!input) throw new Error("OAuth clientSecret input not found");
  return input;
}

async function save() {
  await userEvent.setup().click(screen.getByRole("button", { name: "save-provider" }));
}

function nameFieldError(message = "invalid name") {
  const rejection = new HttpError(422, {}, message);
  rejection.details = { field: "name" };
  return rejection;
}

async function chooseInitialType(category: string, option?: string) {
  const categorySelect = await screen.findByLabelText("category");
  await waitFor(() => {
    expect(categorySelect.closest(".ant-select")?.textContent).toContain(
      category === "IDVerification" ? "ID Verification" : category,
    );
  });
  if (!option) return;
  const typeSelect = screen.getByLabelText("type");
  await waitFor(() => {
    expect(typeSelect.closest(".ant-select")?.textContent).toMatch(new RegExp(option, "i"));
  });
}

beforeEach(() => {
  vi.clearAllMocks();
  localStorage.clear();
  allowedActions.clear();
  for (const action of ALL_WRITE_ACTIONS) allowedActions.add(action);
  mockHasAction.mockImplementation((action) => allowedActions.has(action));
  mockHasResource.mockReturnValue(true);
  mockGetOrganizationOptions.mockResolvedValue([
    { id: "org-1", name: "built-in", slug: "built-in", displayName: "Built-in" },
  ]);
  mockCreateProvider.mockResolvedValue({ id: "provider-new" });
  mockUpdateProviderConfig.mockResolvedValue(undefined);
  mockCreateCaptcha.mockResolvedValue(undefined);
  mockCreateNotification.mockResolvedValue(undefined);
  mockCreateFaceId.mockResolvedValue(undefined);
  useSessionStore.setState({
    account: { owner: "built-in", name: "admin", isAdmin: true },
    organization: {
      id: "org-1",
      name: "built-in",
      displayName: "Built-in",
      navItems: [],
      userNavItems: [],
    },
    impersonatedUser: null,
  });
});

describe("ProviderDetailPage unified create adapters", () => {
  it("creates an identity OAuth provider through the unified API", async () => {
    const user = userEvent.setup();
    const { invalidateSpy } = renderPage("?category=OAuth");
    await fillName("oauth-demo");
    await fillDisplayName("OAuth Demo");
    await chooseInitialType("OAuth", "Custom");
    await user.type(await screen.findByPlaceholderText("Client ID / App ID"), "oauth-client");
    await user.type(oauthClientSecretInput(), "oauth-secret");
    await save();

    await waitFor(() => expect(mockCreateProvider).toHaveBeenCalledTimes(1));
    expect(mockCreateProvider.mock.calls[0][0]).toMatchObject({
      organizationId: "org-1",
      name: "oauth-demo",
      displayName: "OAuth Demo",
      category: "OAuth",
      providerType: "Custom",
      clientId: "oauth-client",
      clientSecret: "oauth-secret",
    });
    expect(mockCreateCaptcha).not.toHaveBeenCalled();
    expect(mockCreateNotification).not.toHaveBeenCalled();
    expect(mockCreateFaceId).not.toHaveBeenCalled();
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ["providers"] });
    expect(mockNavigate).toHaveBeenCalledWith("/providers/provider-new?organizationId=org-1");
  });

  it("keeps OAuth inputs and maps API field errors after a failed create", async () => {
    const user = userEvent.setup();
    mockCreateProvider.mockRejectedValue(nameFieldError());
    renderPage("?category=OAuth");
    await fillName("oauth-retry");
    await fillDisplayName("OAuth Retry");
    await chooseInitialType("OAuth", "Custom");
    await user.type(await screen.findByPlaceholderText("Client ID / App ID"), "oauth-client");
    await save();

    await waitFor(() => expect(mockCreateProvider).toHaveBeenCalledTimes(1));
    expect(screen.getByLabelText("name")).toHaveValue("oauth-retry");
    expect(oauthClientIdInput()).toHaveValue("oauth-client");
    await waitFor(() =>
      expect(screen.getByLabelText("name").closest(".ant-form-item")).toHaveClass(
        "ant-form-item-has-error",
      ),
    );
    expect(mockNavigate).not.toHaveBeenCalled();
  });

  it("creates Captcha through the dedicated API and invalidates its source cache", async () => {
    const user = userEvent.setup();
    const { invalidateSpy } = renderPage("?category=Captcha");
    await fillName("captcha-demo");
    await chooseInitialType("Captcha");
    await selectOption("type", "reCAPTCHA");
    await user.type(screen.getByLabelText("siteKey"), "site-key");
    await user.type(screen.getByLabelText("secretKey"), "secret-key");
    await save();

    await waitFor(() => expect(mockCreateCaptcha).toHaveBeenCalledTimes(1));
    expect(mockCreateCaptcha.mock.calls[0][0]).toMatchObject({
      organizationId: "org-1",
      name: "captcha-demo",
      providerType: "recaptcha",
      siteKey: "site-key",
      secretKey: "secret-key",
      isEnabled: true,
    });
    expect(mockCreateProvider).not.toHaveBeenCalled();
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ["captcha-providers"] });
    expect(mockNavigate).toHaveBeenCalledWith("/providers?category=Captcha");
  });

  it("submits the backend default captcha kind without manually choosing a type", async () => {
    renderPage("?category=Captcha");
    await fillName("captcha-default-demo");
    await chooseInitialType("Captcha");
    await userEvent.setup().type(screen.getByLabelText("siteKey"), "site-key");
    await userEvent.setup().type(screen.getByLabelText("secretKey"), "secret-key");
    await save();

    await waitFor(() => expect(mockCreateCaptcha).toHaveBeenCalledTimes(1));
    expect(mockCreateCaptcha.mock.calls[0][0]).toMatchObject({
      organizationId: "org-1",
      name: "captcha-default-demo",
      providerType: "default",
      siteKey: "site-key",
      secretKey: "secret-key",
    });
    expect(mockCreateProvider).not.toHaveBeenCalled();
  });

  it("creates a dedicated Notification channel with only the selected channel config", async () => {
    const user = userEvent.setup();
    const { invalidateSpy } = renderPage("?category=Notification");
    await fillName("mail-demo");
    await fillDisplayName("Mail Demo");
    await chooseInitialType("Notification", "email");
    await user.type(await screen.findByLabelText("smtpHost"), "smtp.example.com");
    await user.type(screen.getByLabelText("fromAddress"), "noreply@example.com");
    await user.type(screen.getByLabelText("smtpPort"), "587");
    await user.type(screen.getByLabelText("notificationProvider.accessToken"), "smtp-password");
    await save();

    await waitFor(() => expect(mockCreateNotification).toHaveBeenCalledTimes(1));
    expect(mockCreateNotification.mock.calls[0][0]).toMatchObject({
      organizationId: "org-1",
      name: "mail-demo",
      providerType: "email",
      accessToken: "smtp-password",
      isEnabled: true,
      config: {
        host: "smtp.example.com",
        port: "587",
        from: "noreply@example.com",
        username: "",
      },
    });
    expect(mockCreateProvider).not.toHaveBeenCalled();
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ["notification-providers"] });
    expect(mockNavigate).toHaveBeenCalledWith("/providers?category=Notification");
  });

  it("creates FaceId through the dedicated API and returns to the unified FaceId list", async () => {
    const user = userEvent.setup();
    const { invalidateSpy } = renderPage("?category=FaceId");
    await fillName("face-demo");
    await fillDisplayName("Face Demo");
    await user.type(screen.getByLabelText("AccessKey ID"), "access-id");
    await user.type(screen.getByLabelText("AccessKey Secret"), "access-secret");
    await user.type(screen.getByLabelText("faceId.endpoint"), "face.example.com");
    await save();

    await waitFor(() => expect(mockCreateFaceId).toHaveBeenCalledTimes(1));
    expect(mockCreateFaceId.mock.calls[0][0]).toMatchObject({
      organizationId: "org-1",
      name: "face-demo",
      providerType: "aliyun",
      accessKeyId: "access-id",
      accessKeySecret: "access-secret",
      endpoint: "face.example.com",
      isEnabled: true,
    });
    expect(mockCreateProvider).not.toHaveBeenCalled();
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ["face-id-providers"] });
    expect(mockNavigate).toHaveBeenCalledWith("/providers?category=FaceId");
  });

  it("keeps IDVerification on the unified API and retries only config after POST succeeded", async () => {
    const user = userEvent.setup();
    mockUpdateProviderConfig.mockRejectedValueOnce(new Error("config unavailable"));
    renderPage("?category=IDVerification");
    await fillName("idv-demo");
    await fillDisplayName("IDV Demo");
    await chooseInitialType("IDVerification");
    await selectOption("type", "AliyunIdv");
    await user.type(await screen.findByLabelText("accessKeyId"), "idv-access");
    await user.type(screen.getByLabelText("accessKeySecret"), "idv-secret");
    await user.type(screen.getByLabelText("idvSceneId"), "scene-1");
    await save();

    await waitFor(() => expect(mockCreateProvider).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(mockUpdateProviderConfig).toHaveBeenCalledTimes(1));
    expect(mockMessage.error).toHaveBeenCalledWith("provider.savedButConfigFailed");
    expect(screen.getByText("provider.savedButConfigFailed")).toBeInTheDocument();
    expect(mockNavigate).not.toHaveBeenCalled();

    await save();
    await waitFor(() => expect(mockUpdateProviderConfig).toHaveBeenCalledTimes(2));
    expect(mockCreateProvider).toHaveBeenCalledTimes(1);
    expect(mockUpdateProviderConfig).toHaveBeenLastCalledWith(
      "provider-new",
      { idvSceneId: "scene-1" },
      "org-1",
    );
    await waitFor(() =>
      expect(mockNavigate).toHaveBeenCalledWith("/providers/provider-new?organizationId=org-1"),
    );
  });

  it("keeps the created ID and original target after identity fields change during config retry", async () => {
    mockUpdateProviderConfig.mockRejectedValueOnce(new Error("config unavailable"));
    renderPage("?category=IDVerification");
    await fillName("idv-original");
    await fillDisplayName("IDV Original");
    await chooseInitialType("IDVerification");
    await selectOption("type", "AliyunIdv");
    await userEvent.setup().type(await screen.findByLabelText("idvSceneId"), "scene-1");
    await save();

    await waitFor(() => expect(mockCreateProvider).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(mockUpdateProviderConfig).toHaveBeenCalledTimes(1));

    // Simulate a stale/form-store write or browser autofill bypassing disabled
    // controls. The committed resource identity must remain authoritative.
    latestForm?.setFieldsValue({
      name: "idv-changed",
      organizationId: "org-other",
    });
    await save();

    await waitFor(() => expect(mockUpdateProviderConfig).toHaveBeenCalledTimes(2));
    expect(mockCreateProvider).toHaveBeenCalledTimes(1);
    const retryCall = mockUpdateProviderConfig.mock.calls[1];
    expect(retryCall[0]).toBe("provider-new");
    expect(retryCall[2]).toBe("org-1");
    expect(screen.getByLabelText("name")).toBeDisabled();
    expect(document.querySelector(".ant-select-disabled")).not.toBeNull();
  });

  it("uses organizationId from a legacy deep link for the create payload", async () => {
    renderPage("?category=FaceId&organizationId=org-from-list");
    await waitFor(() => expect(latestForm?.getFieldValue("organizationId")).toBe("org-from-list"));
  });

  it.each(["OAuth", "Captcha", "Notification", "FaceId"])(
    "cancels %s creation and returns to the unified provider list",
    async (category) => {
      const user = userEvent.setup();
      renderPage(`?category=${category}`);
      await user.click(await screen.findByRole("button", { name: "cancel-provider" }));
      expect(mockNavigate).toHaveBeenCalledWith("/providers");
    },
  );

  it("preserves Captcha inputs after a failed dedicated create", async () => {
    const user = userEvent.setup();
    mockCreateCaptcha.mockRejectedValue(nameFieldError());
    renderPage("?category=Captcha");
    await fillName("captcha-retry");
    await chooseInitialType("Captcha");
    await selectOption("type", "reCAPTCHA");
    await user.type(screen.getByLabelText("siteKey"), "site-key-keep");
    await user.type(screen.getByLabelText("secretKey"), "secret-key-keep");
    await save();

    await waitFor(() => expect(mockCreateCaptcha).toHaveBeenCalledTimes(1));
    expect(screen.getByLabelText("name")).toHaveValue("captcha-retry");
    expect(screen.getByLabelText("siteKey")).toHaveValue("site-key-keep");
    expect(screen.getByLabelText("secretKey")).toHaveValue("secret-key-keep");
    expect(mockNavigate).not.toHaveBeenCalled();
  });

  it("preserves FaceId inputs after a failed dedicated create", async () => {
    const user = userEvent.setup();
    mockCreateFaceId.mockRejectedValue(nameFieldError());
    renderPage("?category=FaceId");
    await fillName("face-retry");
    await fillDisplayName("Face Retry");
    await user.type(screen.getByLabelText("AccessKey ID"), "access-id-keep");
    await user.type(screen.getByLabelText("AccessKey Secret"), "access-secret-keep");
    await user.type(screen.getByLabelText("faceId.endpoint"), "face.example.com");
    await save();

    await waitFor(() => expect(mockCreateFaceId).toHaveBeenCalledTimes(1));
    expect(screen.getByLabelText("name")).toHaveValue("face-retry");
    expect(screen.getByLabelText("AccessKey ID")).toHaveValue("access-id-keep");
    expect(screen.getByLabelText("AccessKey Secret")).toHaveValue("access-secret-keep");
    expect(screen.getByLabelText("faceId.endpoint")).toHaveValue("face.example.com");
    expect(mockNavigate).not.toHaveBeenCalled();
  });

  it("preserves inputs and maps API field errors after a failed create", async () => {
    const user = userEvent.setup();
    mockCreateNotification.mockRejectedValue(nameFieldError());
    renderPage("?category=Notification");
    await fillName("keep-this-name");
    await fillDisplayName("Keep This Name");
    await chooseInitialType("Notification", "email");
    await user.type(await screen.findByLabelText("smtpHost"), "smtp.example.com");
    await user.type(screen.getByLabelText("fromAddress"), "noreply@example.com");
    await save();

    await waitFor(() => expect(mockCreateNotification).toHaveBeenCalledTimes(1));
    expect(screen.getByLabelText("name")).toHaveValue("keep-this-name");
    await waitFor(() =>
      expect(screen.getByLabelText("name").closest(".ant-form-item")).toHaveClass(
        "ant-form-item-has-error",
      ),
    );
    expect(mockNavigate).not.toHaveBeenCalled();
  });
});

describe("ProviderDetailPage unified create permissions", () => {
  it("blocks a direct dedicated URL without that source permission", () => {
    allowedActions.clear();
    allowedActions.add("captcha-provider:write");
    renderPage("?category=Notification&source=dedicated");
    expect(screen.getByText("403")).toBeInTheDocument();
    expect(screen.queryByLabelText("name")).not.toBeInTheDocument();
  });

  it("blocks identity OAuth direct create without the unified write permission", () => {
    allowedActions.clear();
    allowedActions.add("captcha-provider:write");
    renderPage("?category=OAuth");
    expect(screen.getByText("403")).toBeInTheDocument();
    expect(screen.queryByLabelText("name")).not.toBeInTheDocument();
  });

  it("allows a dedicated-only operator into its category but hides unauthorized categories", async () => {
    allowedActions.clear();
    allowedActions.add("captcha-provider:write");
    renderPage("?category=Captcha");
    const category = await screen.findByLabelText("category");
    expect(screen.queryByText("403")).not.toBeInTheDocument();
    fireEvent.mouseDown(category);
    expect(await screen.findByRole("option", { name: "Captcha" })).toBeInTheDocument();
    expect(screen.queryByRole("option", { name: "OAuth" })).not.toBeInTheDocument();
    expect(screen.queryByRole("option", { name: "Notification" })).not.toBeInTheDocument();
    expect(screen.queryByRole("option", { name: "FaceId" })).not.toBeInTheDocument();
  });

  it.each([
    ["Captcha", "captcha-provider:write"],
    ["Notification", "notification-provider:write"],
    ["FaceId", "face-id-provider:write"],
  ])("blocks %s direct create for a unified-only operator", (category, dedicatedAction) => {
    allowedActions.clear();
    allowedActions.add("provider:write");
    allowedActions.add("provider:read");
    expect(dedicatedAction).toBeTruthy();
    renderPage(`?category=${category}`);
    expect(screen.getByText("403")).toBeInTheDocument();
    expect(screen.queryByLabelText("name")).not.toBeInTheDocument();
  });

  it("blocks the no-category create entry when none of the four write permissions exists", () => {
    allowedActions.clear();
    renderPage();
    expect(screen.getByText("403")).toBeInTheDocument();
  });
});
