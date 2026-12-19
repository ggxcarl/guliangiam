import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSessionStore } from "@/features/session/session-store";
import type { ProviderListParams } from "@/shared/api/iam/provider-extended";
import { deleteIamCaptchaProvider } from "@/shared/api/iam";
import { createTestWrapper } from "@/test-utils/render";
import ProvidersPage from "./ProvidersPage";

const mockGetUnifiedProviders = vi.fn<(...args: unknown[]) => Promise<unknown>>();
const mockHasAction = vi.fn<(action: string) => boolean>();
const mockHasResource = vi.fn<(resource: string) => boolean>();
const mockNavigate = vi.fn<(...args: unknown[]) => void>();

vi.mock("@/shared/api/iam/provider-extended", () => ({
  getUnifiedProvidersPaginated: (...args: unknown[]) => mockGetUnifiedProviders(...args),
  deleteProvider: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
}));

vi.mock("@/shared/api/iam", () => ({
  deleteIamCaptchaProvider: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  deleteIamNotificationProvider: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  deleteIamFaceIdProvider: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  getIamNotificationProvider: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  patchIamNotificationProvider: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
}));

vi.mock("@/shared/hooks/useResourceNames", () => ({
  useOrganizationNames: () => ({ nameMap: new Map() }),
}));

vi.mock("@/shared/hooks/usePermissions", () => ({
  usePermissions: () => ({
    hasAction: mockHasAction,
    hasResource: mockHasResource,
    isLoading: false,
  }),
}));

vi.mock("@/shared/ui/PermissionGuard", () => ({
  PermissionGuard: ({
    children,
    action,
    resource,
  }: {
    children: React.ReactNode;
    action?: string;
    resource?: string;
  }) =>
    action && !mockHasAction(action)
      ? null
      : resource && !mockHasResource(resource)
        ? null
        : children,
}));

vi.mock("react-router-dom", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react-router-dom")>();
  return { ...actual, useNavigate: () => mockNavigate };
});

function renderPage(entry: string) {
  return render(
    <MemoryRouter initialEntries={[entry]}>
      <Routes>
        <Route path="/providers" element={<ProvidersPage />} />
      </Routes>
    </MemoryRouter>,
    { wrapper: createTestWrapper() },
  );
}

function lastListParams(): ProviderListParams {
  return mockGetUnifiedProviders.mock.calls.at(-1)?.[0] as ProviderListParams;
}

beforeEach(() => {
  vi.clearAllMocks();
  mockHasAction.mockReturnValue(false);
  mockHasResource.mockReturnValue(true);
  useSessionStore.setState({
    account: { owner: "org-1", name: "operator", isAdmin: false },
    organization: {
      id: "org-1",
      name: "built-in",
      displayName: "Built-in",
      navItems: [],
      userNavItems: [],
    },
    impersonatedUser: null,
  });
  mockGetUnifiedProviders.mockResolvedValue({ items: [], page: 1, pageSize: 50, total: 0 });
  vi.mocked(deleteIamCaptchaProvider).mockResolvedValue(undefined);
});

describe("ProvidersPage bulk delete selection", () => {
  it("reselects only the failed source:id row after a partial bulk delete", async () => {
    const user = userEvent.setup();
    mockHasAction.mockImplementation(
      (action) => action === "provider:delete" || action === "captcha-provider:delete",
    );
    mockGetUnifiedProviders.mockResolvedValue({
      items: [
        {
          id: "shared-id",
          organizationId: "org-1",
          source: "unified",
          name: "Unified Provider",
          displayName: "Unified Provider",
          category: "Captcha",
          type: "reCAPTCHA",
          enabled: true,
        },
        {
          id: "shared-id",
          organizationId: "org-1",
          source: "captcha",
          name: "Captcha Provider",
          displayName: "Captcha Provider",
          category: "Captcha",
          type: "reCAPTCHA",
          enabled: true,
        },
      ],
      page: 1,
      pageSize: 50,
      total: 2,
    });
    vi.mocked(deleteIamCaptchaProvider).mockRejectedValue(new Error("conflict"));
    renderPage("/providers");

    await screen.findByRole("link", { name: "Unified Provider" });
    await screen.findByRole("link", { name: "Captcha Provider" });
    const unifiedRow = screen
      .getByRole("link", { name: "Unified Provider" })
      .closest("tr") as HTMLElement;
    const captchaRow = screen
      .getByRole("link", { name: "Captcha Provider" })
      .closest("tr") as HTMLElement;
    await user.click(within(unifiedRow).getByRole("checkbox"));
    await user.click(within(captchaRow).getByRole("checkbox"));
    await user.click(await screen.findByRole("button", { name: /batch delete|批量删除/i }));
    const confirm = await waitFor(() => {
      const button = document.querySelector<HTMLElement>(".ant-popconfirm .ant-btn-primary");
      if (!button) throw new Error("bulk delete confirmation did not open");
      return button;
    });
    fireEvent.click(confirm);

    await waitFor(() =>
      expect(deleteIamCaptchaProvider).toHaveBeenCalledWith("shared-id", "org-1"),
    );
    await waitFor(() => expect(within(captchaRow).getByRole("checkbox")).toBeChecked());
    expect(within(unifiedRow).getByRole("checkbox")).not.toBeChecked();
  });
});

describe("ProvidersPage source permissions", () => {
  const rows = [
    {
      id: "unified-1",
      organizationId: "org-1",
      source: "unified",
      name: "Unified",
      displayName: "Unified",
      category: "OAuth",
      type: "GitHub",
      enabled: true,
    },
    {
      id: "captcha-1",
      organizationId: "org-1",
      source: "captcha",
      name: "Captcha",
      displayName: "Captcha",
      category: "Captcha",
      type: "recaptcha",
      enabled: true,
    },
    {
      id: "notification-1",
      organizationId: "org-1",
      source: "notification",
      name: "Notification",
      displayName: "Notification",
      category: "Notification",
      type: "email",
      enabled: true,
    },
    {
      id: "face-1",
      organizationId: "org-1",
      source: "face-id",
      name: "Face",
      displayName: "Face",
      category: "FaceId",
      type: "aliyun",
      enabled: true,
    },
  ];

  beforeEach(() => {
    mockGetUnifiedProviders.mockResolvedValue({ items: rows, page: 1, pageSize: 50, total: 4 });
  });

  it("shows create for a dedicated-only operator and routes all menu items to the unified page", async () => {
    mockHasAction.mockImplementation((action) => action === "captcha-provider:write");
    const user = userEvent.setup();
    renderPage("/providers");

    const create = await screen.findByRole("button", { name: "Create" });
    expect(create).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "moreActions" })).toBeNull();
    await user.click(create);
    expect(mockNavigate).toHaveBeenCalledWith("/providers/new?category=Captcha&source=dedicated");
  });

  it("gates edit on :write and delete on :delete independently (UI-016)", async () => {
    // Captcha: write+delete → both actions. Notification: write only → edit
    // without delete (the exact editor-role shape proven by L6: DELETE 403).
    mockHasAction.mockImplementation(
      (action) =>
        action === "captcha-provider:write" ||
        action === "captcha-provider:delete" ||
        action === "notification-provider:write",
    );
    renderPage("/providers");

    const captchaRow = (await screen.findByRole("link", { name: "Captcha" })).closest("tr")!;
    const notificationRow = screen.getByRole("link", { name: "Notification" }).closest("tr")!;
    const faceRow = screen.getByRole("link", { name: "Face" }).closest("tr")!;
    const unifiedRow = screen.getByRole("link", { name: "Unified" }).closest("tr")!;

    expect(within(captchaRow).getByRole("button", { name: "Edit" })).toBeInTheDocument();
    expect(within(captchaRow).getByRole("button", { name: "Delete" })).toBeInTheDocument();
    expect(within(notificationRow).getByRole("button", { name: "Edit" })).toBeInTheDocument();
    expect(within(notificationRow).queryByRole("button", { name: "Delete" })).toBeNull();
    expect(within(faceRow).queryByRole("button", { name: "Edit" })).toBeNull();
    expect(within(faceRow).queryByRole("button", { name: "Delete" })).toBeNull();
    expect(within(unifiedRow).queryByRole("button", { name: "Edit" })).toBeNull();
    expect(within(unifiedRow).queryByRole("button", { name: "Delete" })).toBeNull();
  });

  it("disables selection for rows the operator cannot delete and never sends filtered DELETEs", async () => {
    const user = userEvent.setup();
    mockHasAction.mockImplementation((action) => action === "captcha-provider:delete");
    renderPage("/providers");

    const captchaRow = (await screen.findByRole("link", { name: "Captcha" })).closest("tr")!;
    const notificationRow = screen.getByRole("link", { name: "Notification" }).closest("tr")!;
    expect(within(notificationRow).getByRole("checkbox")).toBeDisabled();
    await user.click(within(captchaRow).getByRole("checkbox"));
    expect(screen.getByRole("button", { name: /batch delete|批量删除/i })).toBeInTheDocument();
    expect(deleteIamCaptchaProvider).not.toHaveBeenCalled();
  });
});

describe("ProvidersPage URL filter validation", () => {
  it("does not send a Captcha type that is absent from the selected category options", async () => {
    renderPage("/providers?category=Captcha&filter.type=Google");

    await waitFor(() => expect(mockGetUnifiedProviders).toHaveBeenCalled());
    expect(lastListParams()).toMatchObject({ category: "Captcha", providerType: undefined });
    expect(
      mockGetUnifiedProviders.mock.calls.every(
        ([params]) => (params as ProviderListParams).providerType !== "Google",
      ),
    ).toBe(true);
  });

  it.each([
    ["Captcha", "reCAPTCHA"],
    ["Notification", "dingtalk"],
    ["IDVerification", "Jumio"],
  ])("restores the valid %s/%s filter combination", async (category, type) => {
    renderPage(`/providers?category=${category}&filter.type=${type}`);

    await waitFor(() => expect(lastListParams()).toMatchObject({ category, providerType: type }));
  });

  it("clears a Captcha type when the UI category changes to Notification", async () => {
    renderPage("/providers?category=Captcha&filter.type=reCAPTCHA");

    await waitFor(() =>
      expect(lastListParams()).toMatchObject({
        category: "Captcha",
        providerType: "reCAPTCHA",
      }),
    );
    const category = screen.getByRole("combobox", { name: "Category" });
    fireEvent.mouseDown(category);
    await screen.findByRole("option", { name: "Notification" });
    fireEvent.keyDown(category, { key: "ArrowUp", keyCode: 38 });
    fireEvent.keyDown(category, { key: "Enter", keyCode: 13 });

    await waitFor(() =>
      expect(lastListParams()).toMatchObject({
        category: "Notification",
        providerType: undefined,
      }),
    );
  });

  it("preserves the existing Captcha category deep link", async () => {
    renderPage("/providers?category=Captcha");

    await waitFor(() =>
      expect(lastListParams()).toMatchObject({ category: "Captcha", providerType: undefined }),
    );
  });

  it("offers reCAPTCHA but not social types in the Captcha subtype dropdown", async () => {
    renderPage("/providers?category=Captcha");

    await waitFor(() => expect(mockGetUnifiedProviders).toHaveBeenCalled());
    const subtype = screen.getByRole("combobox", { name: "Provider Type" });
    fireEvent.mouseDown(subtype);

    expect(await screen.findByRole("option", { name: "reCAPTCHA" })).toBeInTheDocument();
    expect(screen.queryByRole("option", { name: "Google" })).not.toBeInTheDocument();
  });

  it("rejects every type for FaceId because that category has no type options", async () => {
    renderPage("/providers?category=FaceId&filter.type=Custom");

    await waitFor(() =>
      expect(lastListParams()).toMatchObject({ category: "FaceId", providerType: undefined }),
    );

    const category = screen.getByRole("combobox", { name: "Category" });
    fireEvent.mouseDown(category);
    await screen.findByRole("option", { name: "Captcha" });
    fireEvent.keyDown(category, { key: "ArrowUp", keyCode: 38 });
    fireEvent.keyDown(category, { key: "Enter", keyCode: 13 });

    await waitFor(() =>
      expect(lastListParams()).toMatchObject({ category: "Captcha", providerType: undefined }),
    );
  });

  it("falls back when the URL contains an unknown category and type", async () => {
    renderPage("/providers?filter.category=Unknown&filter.type=Unknown");

    await waitFor(() => expect(mockGetUnifiedProviders).toHaveBeenCalled());
    expect(lastListParams()).toMatchObject({ category: undefined, providerType: undefined });
  });

  it("keeps a valid category but drops a type outside its options", async () => {
    renderPage("/providers?category=Captcha&filter.type=Unknown");

    await waitFor(() =>
      expect(lastListParams()).toMatchObject({ category: "Captcha", providerType: undefined }),
    );
  });
});
