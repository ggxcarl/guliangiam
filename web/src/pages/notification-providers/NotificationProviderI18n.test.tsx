import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createMemoryRouter, RouterProvider } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createTestWrapper } from "@/test-utils/render";
import i18n from "@/shared/i18n";
import enCommon from "@/shared/i18n/locales/en/common.json";
import NotificationProviderDetailPage from "./NotificationProviderDetailPage";

const api = vi.hoisted(() => ({
  getIamNotificationProvider: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  patchIamNotificationProvider: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  deleteIamNotificationProvider: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
}));

vi.mock("@/shared/api/iam", () => api);

vi.mock("@/shared/hooks/usePermissions", () => ({
  usePermissions: () => ({
    hasAction: () => true,
    hasResource: () => true,
    isLoading: false,
  }),
}));

vi.mock("@/shared/ui/PermissionGuard", () => ({
  PermissionGuard: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

const channelCases = [
  {
    type: "wecom_app",
    labels: [enCommon.corpId, enCommon.agentId],
    messages: ["Please enter the WeCom Corp ID", "Please enter the WeCom application Agent ID"],
  },
  {
    type: "wechat_official",
    labels: [enCommon.appId, enCommon.templateId],
    messages: [
      "Please enter the WeChat Official Account App ID",
      "Please enter the template message ID",
    ],
  },
  {
    type: "email",
    labels: [enCommon.smtpHost, enCommon.fromAddress],
    messages: ["Please enter the SMTP server address", "Please enter the sender address"],
  },
  {
    type: "sms",
    labels: [enCommon.accessKeyId, enCommon.signName, enCommon.templateCode],
    messages: [
      "Please enter the SMS Access Key ID",
      "Please enter the SMS signature",
      "Please enter the SMS template code",
    ],
  },
];

function renderDetailPage(providerType: string) {
  api.getIamNotificationProvider.mockResolvedValue({
    id: "provider-1",
    organizationId: "built-in",
    name: "Demo provider",
    providerType,
    webhookUrl: "",
    accessTokenSet: true,
    accessTokenMasked: "****",
    isEnabled: true,
    revision: 1,
    config: {
      corp_id: "demo-corp",
      agent_id: "1000002",
      app_id: "demo-app",
      template_id: "demo-template",
      host: "smtp.example.com",
      port: "587",
      from: "noreply@example.com",
      username: "demo",
      access_key_id: "demo-access-key",
      sign_name: "Demo",
      template_code: "SMS_DEMO",
    },
  });
  const router = createMemoryRouter(
    [{ path: "/notification-providers/:id", element: <NotificationProviderDetailPage /> }],
    { initialEntries: ["/notification-providers/provider-1"] },
  );
  render(<RouterProvider router={router} />, { wrapper: createTestWrapper() });
}

async function expectLocalizedRequiredMessages(
  user: ReturnType<typeof userEvent.setup>,
  labels: string[],
  messages: string[],
) {
  for (const label of labels) {
    await user.clear(screen.getByLabelText(label, { exact: true }));
  }
  await user.click(screen.getByRole("button", { name: enCommon.save }));
  for (const message of messages) {
    expect(await screen.findByText(message)).toBeInTheDocument();
  }
  expect(document.body.textContent).not.toMatch(/请填写|签名名称/);
}

describe("notification provider form localization", () => {
  beforeEach(async () => {
    vi.clearAllMocks();
    await i18n.changeLanguage("en");
  });

  it.each(channelCases)(
    "localizes required messages on detail for $type",
    async ({ type, labels, messages }) => {
      expect.hasAssertions();
      const user = userEvent.setup();
      renderDetailPage(type);
      await screen.findByText("Notification Provider: Demo provider");
      await expectLocalizedRequiredMessages(user, labels, messages);
    },
  );

  it("uses the localized SMS signature placeholder on detail", async () => {
    renderDetailPage("sms");
    const field = await screen.findByLabelText(enCommon.signName);
    expect(field).toHaveAttribute("placeholder", enCommon.signName);
    expect(screen.queryByPlaceholderText("签名名称")).not.toBeInTheDocument();
  });
});
