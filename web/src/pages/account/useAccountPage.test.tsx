import { describe, it, expect, vi, beforeEach, afterAll } from "vitest";
import { renderHook, waitFor, act } from "@testing-library/react";

import { useAccountPage } from "./useAccountPage";
import type {
  getCurrentSession as GetCurrentSession,
  getProviders as GetProviders,
  getSessions as GetSessions,
} from "@/shared/api/iam";
import type { getIDVVerification as GetIDVVerification } from "@/shared/api/iam/idv";
import type { getOrganizationSettings as GetOrganizationSettings } from "@/shared/api/iam/organization";

import { HttpError } from "@/shared/api/http";
import { createTestQueryClient, createTestWrapper } from "../../test-utils/render";

// ─────────────────────────────────────────────
// Mocks
// ─────────────────────────────────────────────

const mockGetAuthAccountContext = vi.fn<(...args: unknown[]) => unknown>();
const mockGetOwnProfile = vi.fn<(...args: unknown[]) => unknown>();
const mockUpdateOwnProfile = vi.fn<(...args: unknown[]) => unknown>();
const mockVerifyOwnIdentification = vi.fn<(...args: unknown[]) => unknown>();
const mockInitiateOwnMfaSetup = vi.fn<(...args: unknown[]) => unknown>();
const mockVerifyOwnMfaSetup = vi.fn<(...args: unknown[]) => unknown>();
const mockEnableOwnMfaSetup = vi.fn<(...args: unknown[]) => unknown>();
const mockListOwnRadiusMfaProviders = vi.fn<(...args: unknown[]) => unknown>();
const mockReplaceOwnMfaMethods = vi.fn<(...args: unknown[]) => unknown>();
const mockUpdateOwnPreferredMfa = vi.fn<(...args: unknown[]) => unknown>();
const mockGetProviders = vi.fn<typeof GetProviders>();
const mockGetSessions = vi.fn<typeof GetSessions>();
const mockGetCurrentSession = vi.fn<typeof GetCurrentSession>();
const mockGetIDVVerification = vi.fn<typeof GetIDVVerification>();
const mockGetOrganizationSettings = vi.fn<typeof GetOrganizationSettings>();
const mockRevokeSession = vi.fn<(...args: unknown[]) => unknown>();
const mockRevokeOtherSessions = vi.fn<(...args: unknown[]) => unknown>();
const mockRegisterOwnFaceId = vi.fn<(...args: unknown[]) => unknown>();
const mockRevokeOwnFaceId = vi.fn<(...args: unknown[]) => unknown>();
const mockDeleteOwnIdentity = vi.fn<(...args: unknown[]) => unknown>();
const mockSocialAuthorize = vi.fn<(...args: unknown[]) => unknown>();

vi.mock("@/shared/api/iam/auth", () => ({
  getAuthAccountContext: (...args: unknown[]) => mockGetAuthAccountContext(...args),
  socialAuthorize: (...args: unknown[]) => mockSocialAuthorize(...args),
}));

const sdk = vi.hoisted(() => {
  class CloudAuthMetaError extends Error {
    reason: string;
    constructor(reason: string) {
      super(`cloudauth: ${reason}`);
      this.name = "CloudAuthMetaError";
      this.reason = reason;
    }
  }
  return {
    collectMetaInfo: vi.fn<() => Promise<string>>(),
    buildIdvReturnUrl: (path: string) => `https://console.test${path}`,
    CloudAuthMetaError,
  };
});

vi.mock("@/shared/lib/cloudauth-sdk", () => sdk);

vi.mock("@/shared/api/iam/auth-selfprofile", () => ({
  getOwnProfile: (...args: unknown[]) => mockGetOwnProfile(...args),
  updateOwnProfile: (...args: unknown[]) => mockUpdateOwnProfile(...args),
  verifyOwnIdentification: (...args: unknown[]) => mockVerifyOwnIdentification(...args),
  registerOwnFaceId: (...args: unknown[]) => mockRegisterOwnFaceId(...args),
  revokeOwnFaceId: (...args: unknown[]) => mockRevokeOwnFaceId(...args),
}));

vi.mock("@/shared/api/iam/auth-selfservice", () => ({
  initiateOwnMfaSetup: (...args: unknown[]) => mockInitiateOwnMfaSetup(...args),
  verifyOwnMfaSetup: (...args: unknown[]) => mockVerifyOwnMfaSetup(...args),
  enableOwnMfaSetup: (...args: unknown[]) => mockEnableOwnMfaSetup(...args),
  listOwnRadiusMfaProviders: (...args: unknown[]) => mockListOwnRadiusMfaProviders(...args),
  replaceOwnMfaMethods: (...args: unknown[]) => mockReplaceOwnMfaMethods(...args),
  updateOwnPreferredMfa: (...args: unknown[]) => mockUpdateOwnPreferredMfa(...args),
  deleteOwnIdentity: (...args: unknown[]) => mockDeleteOwnIdentity(...args),
  listOwnConsents: vi.fn<(...args: unknown[]) => Promise<unknown>>().mockResolvedValue([]),
}));

vi.mock("@/shared/api/iam", () => ({
  getProviders: (...args: Parameters<typeof GetProviders>) => mockGetProviders(...args),
  getSessions: (...args: Parameters<typeof GetSessions>) => mockGetSessions(...args),
  getCurrentSession: () => mockGetCurrentSession(),
  revokeSession: (...args: unknown[]) => mockRevokeSession(...args),
  revokeOtherSessions: (...args: unknown[]) => mockRevokeOtherSessions(...args),
}));

vi.mock("@/shared/api/iam/idv", () => ({
  getIDVVerification: (...args: Parameters<typeof GetIDVVerification>) =>
    mockGetIDVVerification(...args),
}));

vi.mock("@/shared/api/iam/organization", () => ({
  getOrganizationSettings: (...args: Parameters<typeof GetOrganizationSettings>) =>
    mockGetOrganizationSettings(...args),
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string) => key,
    i18n: { language: "en" },
  }),
  Trans: ({ children }: { children: React.ReactNode }) => children,
}));

// ─────────────────────────────────────────────
// Helpers
// ─────────────────────────────────────────────

const createWrapper = createTestWrapper;

const originalLocation = window.location;

function stubLocation() {
  Object.defineProperty(window, "location", {
    value: { ...originalLocation, href: "" },
    writable: true,
    configurable: true,
  });
}

afterAll(() => {
  Object.defineProperty(window, "location", {
    value: originalLocation,
    writable: true,
    configurable: true,
  });
});

const mockAccount = {
  account: {
    id: "user-1",
    owner: "org-1",
    name: "admin",
    displayName: "Admin User",
    avatar: null,
    isAdmin: true,
  },
  organization: {
    id: "org-1",
    name: "default",
    displayName: "Default Org",
    logoUrl: null,
    faviconUrl: null,
    navItems: [],
    userNavItems: [],
  },
};

const mockUserDetail = {
  id: "user-1",
  organizationId: "org-1",
  username: "admin",
  displayName: "Admin User",
  avatarUrl: "",
  email: "admin@example.com",
  phone: "",
  userType: "normal",
  status: "active",
  isAdmin: true,
  isForbidden: false,
  isDeleted: false,
  isVerified: false,
  tag: "",
  score: 100,
  balance: 0,
  lastSigninAt: null,
  createdAt: "2024-01-01T00:00:00Z",
  externalId: "",
  signupApplicationId: "",
  registerType: "",
  registerSource: "",
  preferredMfaType: "totp",
  recoveryCodes: [],
  mfaSetupSummary: [],
  profile: {},
  credentialSummary: {},
  identities: [],
  mfaMethods: [{ methodType: "totp", enabled: true, verified: true }],
  webauthnCredentialCount: 0,
  roleBindings: [],
  groupMemberships: [],
  consentSummary: {},
  balanceCredit: 0,
  balanceCurrency: "USD",
  ipWhitelist: "",
  addresses: [],
  managedAccounts: [],
  faceIds: [],
  cart: [],
  mfaItems: [],
  mfaAccounts: [],
  applicationScopes: [],
  custom1: "",
  custom2: "",
  custom3: "",
  custom4: "",
  custom5: "",
  custom6: "",
  custom7: "",
  custom8: "",
  custom9: "",
  custom10: "",
  revision: 1,
};

// ─────────────────────────────────────────────
// Tests
// ─────────────────────────────────────────────

describe("useAccountPage", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.removeItem("idv:pending:user-1");
    mockGetProviders.mockResolvedValue([]);
    mockListOwnRadiusMfaProviders.mockResolvedValue([]);
    mockGetSessions.mockResolvedValue([]);
    mockGetIDVVerification.mockResolvedValue(undefined);
    mockGetOrganizationSettings.mockResolvedValue({ accountItems: [] });
    mockGetCurrentSession.mockResolvedValue({
      id: "session-1",
      userId: "user-1",
      username: "admin",
      organizationId: "org-1",
      organizationSlug: "default",
      applicationId: "app-1",
      applicationSlug: "console",
      sessionState: "active",
      ipAddress: "127.0.0.1",
      userAgent: "vitest",
      expiresAt: "2099-01-01T00:00:00Z",
      revokedAt: null,
      createdAt: "2026-01-01T00:00:00Z",
      lastSeenAt: "2026-01-01T00:00:00Z",
      updatedAt: "2026-01-01T00:00:00Z",
      deviceInfo: {},
      revision: 1,
    });
  });

  it("loads auxiliary account queries without undefined query results", async () => {
    const consoleError = vi.spyOn(console, "error");
    const queryClient = createTestQueryClient();
    mockGetAuthAccountContext.mockResolvedValue(mockAccount);
    mockGetOwnProfile.mockResolvedValue(mockUserDetail);
    try {
      renderHook(() => useAccountPage(), {
        wrapper: createWrapper({ queryClient }),
      });
      const queryKeys = [["providers"], ["sessions", "iam"], ["session", "current"]] as const;

      await waitFor(() => {
        for (const queryKey of queryKeys) {
          expect(queryClient.getQueryState(queryKey)?.status).toBe("success");
          expect(queryClient.getQueryData(queryKey)).not.toBeUndefined();
        }
      });
      expect(consoleError.mock.calls.flat().join(" ")).not.toContain(
        "Query data cannot be undefined",
      );
    } finally {
      consoleError.mockRestore();
      queryClient.clear();
    }
  });

  it("loads organization settings without entering real fetch", async () => {
    const fetchSpy = vi
      .spyOn(globalThis, "fetch")
      .mockRejectedValue(new Error("unexpected real fetch"));
    const queryClient = createTestQueryClient();
    mockGetAuthAccountContext.mockResolvedValue(mockAccount);
    mockGetOwnProfile.mockResolvedValue(mockUserDetail);
    try {
      const { result } = renderHook(() => useAccountPage(), {
        wrapper: createWrapper({ queryClient }),
      });
      await waitFor(() => {
        expect(result.current.userId).toBe("user-1");
      });
      const queryKey = ["organization-settings", "org-1"] as const;
      await waitFor(() => {
        expect(queryClient.getQueryState(queryKey)?.status).toBe("success");
      });
      expect(queryClient.getQueryData(queryKey)).toEqual({ accountItems: [] });
      expect(mockGetOrganizationSettings).toHaveBeenCalledTimes(1);
      expect(mockGetOrganizationSettings).toHaveBeenCalledWith("org-1");
      expect(fetchSpy).not.toHaveBeenCalled();
    } finally {
      fetchSpy.mockRestore();
      queryClient.clear();
    }
  });

  describe("initial state", () => {
    it("returns userId from account data", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.userId).toBe("user-1");
      });
    });

    it("returns empty MFA methods initially", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue({ ...mockUserDetail, mfaMethods: [] });

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.mfaMethods).toEqual([]);
      });
    });
  });

  describe("account query", () => {
    it("fetches account context on mount", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);

      renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(mockGetAuthAccountContext).toHaveBeenCalled();
      });
    });

    it("fetches own profile when userId is available", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);

      renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(mockGetOwnProfile).toHaveBeenCalledWith();
      });
    });

    it("returns account data", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.account).toEqual(mockAccount);
      });
    });
  });

  describe("MFA data", () => {
    it("returns MFA methods from user data", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.mfaMethods).toHaveLength(1);
        expect(result.current.mfaMethods[0].methodType).toBe("totp");
      });
    });

    it("returns preferred MFA from user data", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.preferredMfa).toBe("totp");
      });
    });
  });

  describe("profile update identity synchronization", () => {
    function renderProfileHook() {
      const queryClient = createTestQueryClient();
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);
      for (const queryKey of [
        ["user", "user-1"],
        ["users"],
        ["auth", "account"],
        ["session"],
        ["session", "current"],
      ]) {
        queryClient.setQueryData(queryKey, { seeded: true });
      }
      const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");
      const utils = renderHook(() => useAccountPage(), {
        wrapper: createWrapper({ queryClient }),
      });
      return { ...utils, queryClient, invalidateSpy };
    }

    it("refreshes user, account and both session cache roots after success", async () => {
      mockUpdateOwnProfile.mockResolvedValue(undefined);
      const { result, invalidateSpy, queryClient } = renderProfileHook();
      await waitFor(() => expect(result.current.userId).toBe("user-1"));
      invalidateSpy.mockClear();

      await act(async () => {
        await result.current.updateProfileMutation.mutateAsync({ displayName: "Renamed" });
      });

      for (const queryKey of [
        ["user"],
        ["users"],
        ["auth", "account"],
        ["session"],
        ["session", "current"],
      ]) {
        expect(invalidateSpy).toHaveBeenCalledWith({ queryKey });
      }
      expect(mockUpdateOwnProfile).toHaveBeenCalledWith({ displayName: "Renamed" });
      queryClient.clear();
    });

    it.each([422, 409, 412, 403])(
      "does not invalidate identity caches after profile update HTTP %i",
      async (status) => {
        mockUpdateOwnProfile.mockRejectedValue(new HttpError(status, {}, "profile rejected"));
        const { result, invalidateSpy, queryClient } = renderProfileHook();
        await waitFor(() => expect(result.current.userId).toBe("user-1"));
        invalidateSpy.mockClear();

        await act(async () => {
          await expect(
            result.current.updateProfileMutation.mutateAsync({ displayName: "Unsaved" }),
          ).rejects.toBeInstanceOf(HttpError);
        });

        await waitFor(() => expect(result.current.updateProfileMutation.isError).toBe(true));
        for (const queryKey of [
          ["user"],
          ["users"],
          ["auth", "account"],
          ["session"],
          ["session", "current"],
        ]) {
          expect(invalidateSpy).not.toHaveBeenCalledWith({ queryKey });
        }
        queryClient.clear();
      },
    );
  });

  describe("mutations", () => {
    it("provides updateProfileMutation", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.updateProfileMutation).toBeDefined();
        expect(result.current.updateProfileMutation.mutate).toBeDefined();
      });
    });

    it("provides mfaSetupMutation", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.mfaSetupMutation).toBeDefined();
      });
    });

    it("provides mfaDisableMutation", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.mfaDisableMutation).toBeDefined();
      });
    });

    it("provides setPreferredMfaMutation", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.setPreferredMfaMutation).toBeDefined();
      });
    });

    it("provides revokeSessionMutation", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.revokeSessionMutation).toBeDefined();
      });
    });

    it("provides revokeOthersMutation", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.revokeOthersMutation).toBeDefined();
      });
    });

    it("provides verifyIdMutation", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.verifyIdMutation).toBeDefined();
      });
    });
  });

  describe("verifyId mutation", () => {
    it("sends the collected metaInfo and the self-service return path", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);
      sdk.collectMetaInfo.mockResolvedValue(JSON.stringify({ deviceType: "h5" }));
      mockVerifyOwnIdentification.mockResolvedValue({ status: "pending" });

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });
      await waitFor(() => {
        expect(result.current.userId).toBe("user-1");
      });

      await act(async () => {
        result.current.verifyIdMutation.mutate();
      });

      // 后端对 metaInfo / returnUrl 双 fail-closed，缺失即 400：两者必须随请求发出。
      await waitFor(() =>
        expect(mockVerifyOwnIdentification).toHaveBeenCalledWith({
          metaInfo: JSON.stringify({ deviceType: "h5" }),
          returnUrl: "https://console.test/account",
        }),
      );
    });

    it("keeps the request local when metaInfo collection fails", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);
      sdk.collectMetaInfo.mockRejectedValue(new sdk.CloudAuthMetaError("load"));

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });
      await waitFor(() => {
        expect(result.current.userId).toBe("user-1");
      });

      await act(async () => {
        result.current.verifyIdMutation.mutate();
      });

      await waitFor(() => {
        expect(result.current.verifyIdMutation.isError).toBe(true);
      });
      expect(mockVerifyOwnIdentification).not.toHaveBeenCalled();
      // 采集状态必须回落，否则按钮永久停在「采集中」。
      expect(result.current.idvCollecting).toBe(false);
    });

    it("stores the pending verification so the redirect back resumes polling", async () => {
      localStorage.removeItem("idv:pending:user-1");
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);
      sdk.collectMetaInfo.mockResolvedValue("{}");
      mockVerifyOwnIdentification.mockResolvedValue({
        status: "pending",
        data: { verificationId: "v-9", redirectUrl: "https://verify.test/certify/v-9" },
      });

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });
      await waitFor(() => {
        expect(result.current.userId).toBe("user-1");
      });

      await act(async () => {
        result.current.verifyIdMutation.mutate();
      });

      // 自服务是本人操作：跳转厂商页前落盘标记，回跳后才有可恢复的轮询入口。
      await waitFor(() => {
        expect(localStorage.getItem("idv:pending:user-1")).toBe("v-9");
      });
    });
  });

  describe("updateProfile mutation", () => {
    it("calls updateOwnProfile with the form values (partial merge)", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);
      mockUpdateOwnProfile.mockResolvedValue(undefined);

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.userId).toBe("user-1");
      });
      expect(mockGetIDVVerification).not.toHaveBeenCalled();

      await act(async () => {
        result.current.updateProfileMutation.mutate({
          displayName: "New Name",
          bio: "hello",
        });
      });

      await waitFor(() => {
        expect(mockUpdateOwnProfile).toHaveBeenCalledWith({
          displayName: "New Name",
          bio: "hello",
        });
      });
    });

    it("refreshes user, account and session projections after a successful save", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);
      mockUpdateOwnProfile.mockResolvedValue(undefined);

      const queryClient = createTestQueryClient();
      const { result } = renderHook(() => useAccountPage(), {
        wrapper: createWrapper({ queryClient }),
      });
      await waitFor(() => expect(result.current.userId).toBe("user-1"));
      await waitFor(() => expect(mockGetOwnProfile).toHaveBeenCalledTimes(1));
      mockGetAuthAccountContext.mockClear();
      mockGetOwnProfile.mockClear();
      mockGetCurrentSession.mockClear();

      await act(async () => {
        await result.current.updateProfileMutation.mutateAsync({ displayName: "New Name" });
      });

      await waitFor(() => {
        expect(mockGetOwnProfile).toHaveBeenCalledTimes(1);
        expect(mockGetAuthAccountContext).toHaveBeenCalled();
        expect(mockGetCurrentSession).toHaveBeenCalled();
      });
      queryClient.clear();
    });

    it("clears touched state only for submitted values that did not change during save", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);
      let resolveSave: (() => void) | undefined;
      mockUpdateOwnProfile.mockImplementationOnce(
        () =>
          new Promise<void>((resolve) => {
            resolveSave = resolve;
          }),
      );

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });
      await waitFor(() => expect(result.current.userId).toBe("user-1"));
      await act(async () => {
        result.current.profileForm.setFieldsValue({ displayName: "Submitted", bio: "old bio" });
        result.current.profileForm.setFields([
          { name: "displayName", touched: true },
          { name: "bio", touched: true },
        ]);
      });

      let saving: Promise<unknown> | undefined;
      act(() => {
        saving = result.current.updateProfileMutation.mutateAsync({
          displayName: "Submitted",
          bio: "old bio",
        });
      });
      await waitFor(() => expect(mockUpdateOwnProfile).toHaveBeenCalledTimes(1));
      await act(async () => {
        result.current.profileForm.setFieldsValue({ bio: "edited during save" });
      });
      const setFieldsSpy = vi.spyOn(result.current.profileForm, "setFields");
      await act(async () => resolveSave?.());
      await act(async () => saving);

      expect(setFieldsSpy).toHaveBeenCalledWith([{ name: "displayName", touched: false }]);
      expect(setFieldsSpy).not.toHaveBeenCalledWith([{ name: "bio", touched: false }]);
    });

    it("refreshAccountIdentity also invalidates contact binding projections", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);
      const queryClient = createTestQueryClient();
      const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");
      const { result } = renderHook(() => useAccountPage(), {
        wrapper: createWrapper({ queryClient }),
      });
      await waitFor(() => expect(result.current.userId).toBe("user-1"));
      invalidateSpy.mockClear();

      await act(async () => {
        await result.current.refreshAccountIdentity();
      });

      const invalidatedKeys = invalidateSpy.mock.calls.map(([filters]) => filters?.queryKey);
      expect(invalidatedKeys).toEqual(
        expect.arrayContaining([
          ["user"],
          ["users"],
          ["auth", "account"],
          ["session"],
          ["session", "current"],
        ]),
      );
      queryClient.clear();
    });

    it("throws error when userId is not available", async () => {
      mockGetAuthAccountContext.mockResolvedValue({
        ...mockAccount,
        account: { ...mockAccount.account, id: undefined },
      });
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.accountQuery.isLoading).toBe(false);
      });

      // userId should be undefined, mutation should throw
      await act(async () => {
        result.current.updateProfileMutation.mutate({ displayName: "Test" });
      });

      // The mutation should have an error since userId is not available
      await waitFor(() => {
        expect(result.current.updateProfileMutation.isError).toBe(true);
      });
    });
  });

  describe("MFA setup mutation", () => {
    it("loads RADIUS options from the session-bound endpoint", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);
      mockListOwnRadiusMfaProviders.mockResolvedValue([
        { id: "radius-1", displayName: "Primary RADIUS" },
      ]);

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.radiusProviderOptions).toEqual([
          { id: "radius-1", displayName: "Primary RADIUS" },
        ]);
      });
      expect(mockListOwnRadiusMfaProviders).toHaveBeenCalledWith();
    });

    it("calls initiateOwnMfaSetup with the selected provider (session-bound)", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);
      mockInitiateOwnMfaSetup.mockResolvedValue({ secret: "radius-1", recoveryCodes: ["r"] });

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.userId).toBe("user-1");
      });

      await act(async () => {
        result.current.mfaSetupMutation.mutate({ mfaType: "radius", providerId: "radius-1" });
      });

      await waitFor(() => {
        expect(mockInitiateOwnMfaSetup).toHaveBeenCalledWith({
          mfaType: "radius",
          providerId: "radius-1",
        });
      });
    });

    it("forwards the RADIUS username and initiated provider through verify and enable", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);
      mockVerifyOwnMfaSetup.mockResolvedValue(undefined);
      mockEnableOwnMfaSetup.mockResolvedValue(undefined);

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });
      await waitFor(() => expect(result.current.userId).toBe("user-1"));

      await act(async () => {
        result.current.mfaVerifyMutation.mutate({
          mfaType: "radius",
          secret: "radius-1",
          dest: "radius-user",
          passcode: "123456",
        });
      });
      await waitFor(() => {
        expect(mockVerifyOwnMfaSetup).toHaveBeenCalledWith({
          mfaType: "radius",
          secret: "radius-1",
          dest: "radius-user",
          passcode: "123456",
        });
      });

      await act(async () => {
        result.current.mfaEnableMutation.mutate({
          mfaType: "radius",
          secret: "radius-1",
          dest: "radius-user",
          passcode: "123456",
          recoveryCodes: ["r"],
        });
      });
      await waitFor(() => {
        expect(mockEnableOwnMfaSetup).toHaveBeenCalledWith({
          mfaType: "radius",
          secret: "radius-1",
          dest: "radius-user",
          passcode: "123456",
          recoveryCodes: ["r"],
        });
      });
    });
  });

  describe("MFA disable mutation", () => {
    it("sends the user revision and drops the client-supplied verified flag", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue({
        ...mockUserDetail,
        revision: 3,
        mfaMethods: [
          { methodType: "totp", enabled: true, verified: true },
          { methodType: "sms", enabled: true, verified: true, displayName: "SMS" },
        ],
      });
      mockReplaceOwnMfaMethods.mockResolvedValue(undefined);

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.userId).toBe("user-1");
      });
      await waitFor(() => {
        expect(result.current.mfaMethods).toHaveLength(2);
      });

      await act(async () => {
        result.current.mfaDisableMutation.mutate({
          methodType: "totp",
          stepUpChallengeId: "ch-1",
        });
      });

      await waitFor(() => {
        expect(mockReplaceOwnMfaMethods).toHaveBeenCalledTimes(1);
      });
      expect(mockReplaceOwnMfaMethods.mock.calls[0]).toEqual([
        3,
        [{ methodType: "sms", enabled: true, displayName: "SMS" }],
        "ch-1",
      ]);
    });
  });

  describe("session revoke mutation", () => {
    it("calls revokeSession with sessionId", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);
      mockRevokeSession.mockResolvedValue(undefined);

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.userId).toBe("user-1");
      });

      await act(async () => {
        result.current.revokeSessionMutation.mutate("session-123");
      });

      await waitFor(() => {
        expect(mockRevokeSession).toHaveBeenCalledWith("session-123");
      });
    });
  });

  describe("revoke other sessions mutation", () => {
    it("calls revokeOtherSessions", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);
      mockRevokeOtherSessions.mockResolvedValue({ status: "revoked", revokedCount: 3 });

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.userId).toBe("user-1");
      });

      await act(async () => {
        result.current.revokeOthersMutation.mutate();
      });

      await waitFor(() => {
        expect(mockRevokeOtherSessions).toHaveBeenCalled();
      });
    });
  });

  describe("faceId mutations", () => {
    it("registerFaceIdMutation calls registerOwnFaceId with file, providerId and deviceInfo", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);
      mockRegisterOwnFaceId.mockResolvedValue({
        id: "face-1",
        imageUrl: "",
        createdAt: "2024-01-01T00:00:00Z",
      });

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.userId).toBe("user-1");
      });

      const file = new File(["bytes"], "face.png", { type: "image/png" });
      await act(async () => {
        result.current.registerFaceIdMutation.mutate({ file, providerId: "face-provider-1" });
      });

      await waitFor(() => {
        expect(mockRegisterOwnFaceId).toHaveBeenCalledWith({
          file,
          providerId: "face-provider-1",
          deviceInfo: navigator.userAgent,
        });
      });
    });

    it("registerFaceIdMutation omits providerId when not selected", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);
      mockRegisterOwnFaceId.mockResolvedValue({
        id: "face-1",
        imageUrl: "",
        createdAt: "2024-01-01T00:00:00Z",
      });

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.userId).toBe("user-1");
      });

      const file = new File(["bytes"], "face.png", { type: "image/png" });
      await act(async () => {
        result.current.registerFaceIdMutation.mutate({ file });
      });

      await waitFor(() => {
        expect(mockRegisterOwnFaceId).toHaveBeenCalledWith({
          file,
          providerId: undefined,
          deviceInfo: navigator.userAgent,
        });
      });
    });

    it("revokeFaceIdMutation calls revokeOwnFaceId without arguments", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);
      mockRevokeOwnFaceId.mockResolvedValue(undefined);

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.userId).toBe("user-1");
      });

      await act(async () => {
        result.current.revokeFaceIdMutation.mutate();
      });

      await waitFor(() => {
        expect(mockRevokeOwnFaceId).toHaveBeenCalledWith();
      });
    });
  });

  describe("identity unlink mutation", () => {
    it("deleteIdentityMutation calls deleteOwnIdentity with the identity id", async () => {
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);
      mockDeleteOwnIdentity.mockResolvedValue(undefined);

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.userId).toBe("user-1");
      });

      await act(async () => {
        result.current.deleteIdentityMutation.mutate("identity-1");
      });

      await waitFor(() => {
        expect(mockDeleteOwnIdentity).toHaveBeenCalledWith("identity-1");
      });
    });
  });

  describe("linkIdentity", () => {
    it("calls socialAuthorize with the organization slug and link state, then redirects", async () => {
      stubLocation();
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);
      mockSocialAuthorize.mockResolvedValue({ redirectUrl: "https://provider.example/authorize" });

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.userId).toBe("user-1");
      });

      await act(async () => {
        await result.current.linkIdentity("provider-google");
      });

      expect(mockSocialAuthorize).toHaveBeenCalledWith({
        providerId: "provider-google",
        organizationSlug: "default",
        state: "link:user-1:provider-google",
      });
      expect(window.location.href).toBe("https://provider.example/authorize");
    });

    it("surfaces an error message when socialAuthorize fails", async () => {
      stubLocation();
      mockGetAuthAccountContext.mockResolvedValue(mockAccount);
      mockGetOwnProfile.mockResolvedValue(mockUserDetail);
      mockSocialAuthorize.mockRejectedValue(new Error("boom"));

      const { result } = renderHook(() => useAccountPage(), { wrapper: createWrapper() });

      await waitFor(() => {
        expect(result.current.userId).toBe("user-1");
      });

      await act(async () => {
        await result.current.linkIdentity("provider-google");
      });

      expect(window.location.href).toBe("");
    });
  });
});
