import { describe, it, expect, vi, beforeEach } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { AccountMfaSection } from "./AccountMfaSection";
import type { UserMfaMethod, UserMfaSetupInitiateResult } from "@/shared/api/iam/user-types";
import { createTestWrapper } from "../../test-utils/render";

// ─────────────────────────────────────────────
// Mocks
// ─────────────────────────────────────────────

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string) => key,
    i18n: { language: "en" },
  }),
  Trans: ({ children }: { children: React.ReactNode }) => children,
}));

// 与 UserMfaTab 测试一致：把 step-up 弹窗替换成可控确认按钮，避免真实网络请求。
vi.mock("@/shared/ui/StepUpConfirmModal", () => ({
  StepUpConfirmModal: ({
    open,
    onCancel,
    onConfirmed,
  }: {
    open: boolean;
    onCancel: () => void;
    onConfirmed: (challengeId: string) => void;
  }) =>
    open ? (
      <div>
        <button type="button" onClick={() => onConfirmed("step-challenge")}>
          step-up-confirm
        </button>
        <button type="button" onClick={onCancel}>
          step-up-cancel
        </button>
      </div>
    ) : null,
}));

// ─────────────────────────────────────────────
// Helpers
// ─────────────────────────────────────────────

const createWrapper = createTestWrapper;

function createMockMutation<TData, TVariables>(overrides?: Record<string, unknown>) {
  return {
    mutate: vi.fn<(...args: unknown[]) => unknown>(),
    isPending: false,
    isSuccess: false,
    isError: false,
    isIdle: true,
    data: undefined,
    error: null,
    reset: vi.fn<(...args: unknown[]) => unknown>(),
    ...overrides,
  } as unknown as import("@tanstack/react-query").UseMutationResult<TData, Error, TVariables>;
}

const mockMfaMethods: UserMfaMethod[] = [
  { methodType: "totp", enabled: true, verified: true, displayName: "Authenticator" },
  { methodType: "sms", enabled: true, verified: true, displayName: "SMS" },
];

// ─────────────────────────────────────────────
// Tests
// ─────────────────────────────────────────────

describe("AccountMfaSection", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  describe("renders MFA section", () => {
    it("renders card title", () => {
      render(
        <AccountMfaSection
          mfaMethods={[]}
          preferredMfa={undefined}
          mfaSetupMutation={createMockMutation<
            UserMfaSetupInitiateResult,
            { mfaType: string; providerId?: string }
          >()}
          mfaDisableMutation={createMockMutation<void, string>()}
          setPreferredMfaMutation={createMockMutation<void, string>()}
        />,
        { wrapper: createWrapper() },
      );
      expect(screen.getByText("account.mfaSection")).toBeInTheDocument();
    });

    it("renders info alert when no MFA methods", () => {
      render(
        <AccountMfaSection
          mfaMethods={[]}
          preferredMfa={undefined}
          mfaSetupMutation={createMockMutation<
            UserMfaSetupInitiateResult,
            { mfaType: string; providerId?: string }
          >()}
          mfaDisableMutation={createMockMutation<void, string>()}
          setPreferredMfaMutation={createMockMutation<void, string>()}
        />,
        { wrapper: createWrapper() },
      );
      expect(screen.getByText("account.noMfaEnabled")).toBeInTheDocument();
    });

    it("renders table when MFA methods exist", () => {
      render(
        <AccountMfaSection
          mfaMethods={mockMfaMethods}
          preferredMfa="totp"
          mfaSetupMutation={createMockMutation<
            UserMfaSetupInitiateResult,
            { mfaType: string; providerId?: string }
          >()}
          mfaDisableMutation={createMockMutation<void, string>()}
          setPreferredMfaMutation={createMockMutation<void, string>()}
        />,
        { wrapper: createWrapper() },
      );
      expect(screen.getByText("totp")).toBeInTheDocument();
      expect(screen.getByText("sms")).toBeInTheDocument();
    });

    it("renders setup TOTP button", () => {
      render(
        <AccountMfaSection
          mfaMethods={[]}
          preferredMfa={undefined}
          mfaSetupMutation={createMockMutation<
            UserMfaSetupInitiateResult,
            { mfaType: string; providerId?: string }
          >()}
          mfaDisableMutation={createMockMutation<void, string>()}
          setPreferredMfaMutation={createMockMutation<void, string>()}
        />,
        { wrapper: createWrapper() },
      );
      expect(screen.getByText("account.setupTotp")).toBeInTheDocument();
    });

    it("renders column headers in table", () => {
      render(
        <AccountMfaSection
          mfaMethods={mockMfaMethods}
          preferredMfa="totp"
          mfaSetupMutation={createMockMutation<
            UserMfaSetupInitiateResult,
            { mfaType: string; providerId?: string }
          >()}
          mfaDisableMutation={createMockMutation<void, string>()}
          setPreferredMfaMutation={createMockMutation<void, string>()}
        />,
        { wrapper: createWrapper() },
      );
      expect(screen.getByText("account.mfaType")).toBeInTheDocument();
      expect(screen.getByText("account.mfaEnabled")).toBeInTheDocument();
      expect(screen.getByText("account.mfaPreferred")).toBeInTheDocument();
      expect(screen.getByText("account.mfaActions")).toBeInTheDocument();
    });
  });

  describe("MFA method display", () => {
    it("renders single MFA method", () => {
      render(
        <AccountMfaSection
          mfaMethods={[{ methodType: "totp", enabled: true, verified: true }]}
          preferredMfa="totp"
          mfaSetupMutation={createMockMutation<
            UserMfaSetupInitiateResult,
            { mfaType: string; providerId?: string }
          >()}
          mfaDisableMutation={createMockMutation<void, string>()}
          setPreferredMfaMutation={createMockMutation<void, string>()}
        />,
        { wrapper: createWrapper() },
      );
      expect(screen.getByText("totp")).toBeInTheDocument();
    });

    it("renders multiple MFA methods", () => {
      render(
        <AccountMfaSection
          mfaMethods={mockMfaMethods}
          preferredMfa="totp"
          mfaSetupMutation={createMockMutation<
            UserMfaSetupInitiateResult,
            { mfaType: string; providerId?: string }
          >()}
          mfaDisableMutation={createMockMutation<void, string>()}
          setPreferredMfaMutation={createMockMutation<void, string>()}
        />,
        { wrapper: createWrapper() },
      );
      const totpElements = screen.getAllByText("totp");
      const smsElements = screen.getAllByText("sms");
      expect(totpElements.length).toBeGreaterThanOrEqual(1);
      expect(smsElements.length).toBeGreaterThanOrEqual(1);
    });

    it("renders disable button for each method", () => {
      render(
        <AccountMfaSection
          mfaMethods={mockMfaMethods}
          preferredMfa="totp"
          mfaSetupMutation={createMockMutation<
            UserMfaSetupInitiateResult,
            { mfaType: string; providerId?: string }
          >()}
          mfaDisableMutation={createMockMutation<void, string>()}
          setPreferredMfaMutation={createMockMutation<void, string>()}
        />,
        { wrapper: createWrapper() },
      );
      const disableButtons = screen.getAllByText("account.disable");
      expect(disableButtons.length).toBe(2);
    });
  });

  describe("mutation state", () => {
    it("shows loading on setup button when mutation is pending", () => {
      render(
        <AccountMfaSection
          mfaMethods={[]}
          preferredMfa={undefined}
          mfaSetupMutation={createMockMutation<UserMfaSetupInitiateResult, string>({
            isPending: true,
          })}
          mfaDisableMutation={createMockMutation<void, string>()}
          setPreferredMfaMutation={createMockMutation<void, string>()}
        />,
        { wrapper: createWrapper() },
      );
      const setupButton = screen.getByRole("button", { name: /account\.setupTotp/i });
      // antd 6: `loading` adds the `ant-btn-loading` class and blocks clicks, but
      // does NOT emit the `disabled` attribute (that requires an explicit `disabled`).
      expect(setupButton).toHaveClass("ant-btn-loading");
    });

    it("shows loading on disable button when disable mutation is pending", () => {
      render(
        <AccountMfaSection
          mfaMethods={[{ methodType: "totp", enabled: true, verified: true }]}
          preferredMfa="totp"
          mfaSetupMutation={createMockMutation<
            UserMfaSetupInitiateResult,
            { mfaType: string; providerId?: string }
          >()}
          mfaDisableMutation={createMockMutation<void, string>({ isPending: true })}
          setPreferredMfaMutation={createMockMutation<void, string>()}
        />,
        { wrapper: createWrapper() },
      );
      const disableButtons = screen
        .getAllByRole("button")
        .filter((btn) => btn.textContent?.includes("account.disable"));
      expect(disableButtons.length).toBeGreaterThanOrEqual(1);
    });
  });

  describe("user interaction", () => {
    function getEnabledSwitch(methodType: string) {
      const row = screen.getByRole("row", { name: new RegExp(methodType, "i") });
      return within(row).getAllByRole("switch")[0]!;
    }

    it("enabling a RADIUS row opens configuration without initiating TOTP", async () => {
      const initiate = vi.fn<(...args: unknown[]) => unknown>();
      const user = userEvent.setup();
      render(
        <AccountMfaSection
          mfaMethods={[{ methodType: "radius", enabled: false, verified: false }]}
          preferredMfa={undefined}
          radiusProviderOptions={[{ id: "radius-1", displayName: "Primary RADIUS" }]}
          mfaSetupMutation={createMockMutation<
            UserMfaSetupInitiateResult,
            { mfaType: string; providerId?: string }
          >({ mutate: initiate })}
          mfaDisableMutation={createMockMutation<void, string>()}
          setPreferredMfaMutation={createMockMutation<void, string>()}
        />,
        { wrapper: createWrapper() },
      );

      await user.click(getEnabledSwitch("radius"));

      expect(screen.getByLabelText("account.radiusProvider")).toBeInTheDocument();
      expect(screen.getByLabelText("account.radiusUsername")).toBeInTheDocument();
      expect(screen.queryByText("account.mfaPreparing")).not.toBeInTheDocument();
      expect(initiate).not.toHaveBeenCalled();
    });

    it("enabling a TOTP row still initiates TOTP setup", async () => {
      const initiate = vi.fn<(...args: unknown[]) => unknown>();
      const user = userEvent.setup();
      render(
        <AccountMfaSection
          mfaMethods={[{ methodType: "totp", enabled: false, verified: false }]}
          preferredMfa={undefined}
          mfaSetupMutation={createMockMutation<
            UserMfaSetupInitiateResult,
            { mfaType: string; providerId?: string }
          >({ mutate: initiate })}
          mfaDisableMutation={createMockMutation<void, string>()}
          setPreferredMfaMutation={createMockMutation<void, string>()}
        />,
        { wrapper: createWrapper() },
      );

      await user.click(getEnabledSwitch("totp"));

      expect(initiate).toHaveBeenCalledWith({ mfaType: "totp" }, expect.any(Object));
      expect(screen.getByText("account.mfaPreparing")).toBeInTheDocument();
    });

    it("enabling an unsupported method does not initiate TOTP setup", async () => {
      const initiate = vi.fn<(...args: unknown[]) => unknown>();
      const user = userEvent.setup();
      render(
        <AccountMfaSection
          mfaMethods={[{ methodType: "sms", enabled: false, verified: false }]}
          preferredMfa={undefined}
          mfaSetupMutation={createMockMutation<
            UserMfaSetupInitiateResult,
            { mfaType: string; providerId?: string }
          >({ mutate: initiate })}
          mfaDisableMutation={createMockMutation<void, string>()}
          setPreferredMfaMutation={createMockMutation<void, string>()}
        />,
        { wrapper: createWrapper() },
      );

      await user.click(getEnabledSwitch("sms"));

      expect(initiate).not.toHaveBeenCalled();
      expect(screen.queryByText("account.mfaPreparing")).not.toBeInTheDocument();
    });

    it("clicking setup TOTP button triggers mutation", async () => {
      const mockMutate = vi.fn<(...args: unknown[]) => unknown>();
      const user = userEvent.setup();
      render(
        <AccountMfaSection
          mfaMethods={[]}
          preferredMfa={undefined}
          mfaSetupMutation={createMockMutation<UserMfaSetupInitiateResult, string>({
            mutate: mockMutate,
          })}
          mfaDisableMutation={createMockMutation<void, string>()}
          setPreferredMfaMutation={createMockMutation<void, string>()}
        />,
        { wrapper: createWrapper() },
      );
      await user.click(screen.getByText("account.setupTotp"));
      expect(mockMutate).toHaveBeenCalledWith({ mfaType: "totp" }, expect.any(Object));
    });
  });

  describe("TOTP enable passcode proof", () => {
    function renderSetupFlow(enableMutate: ReturnType<typeof vi.fn>) {
      const setupMutation = createMockMutation<UserMfaSetupInitiateResult, string>({
        mutate: vi.fn<(...args: unknown[]) => unknown>((...args: unknown[]) => {
          const opts = args[1] as { onSuccess?: (d: unknown) => void } | undefined;
          opts?.onSuccess?.({
            url: "otpauth://totp/demo",
            secret: "SECRET",
            recoveryCodes: ["rc-1"],
          });
        }),
      });
      const verifyMutation = createMockMutation<
        void,
        { mfaType: string; passcode: string; secret?: string }
      >({
        mutate: vi.fn<(...args: unknown[]) => unknown>((...args: unknown[]) => {
          const opts = args[1] as { onSuccess?: () => void } | undefined;
          opts?.onSuccess?.();
        }),
      });
      const enableMutation = createMockMutation<
        void,
        { mfaType: string; secret?: string; passcode: string; recoveryCodes: string[] }
      >({ mutate: enableMutate });
      render(
        <AccountMfaSection
          mfaMethods={[]}
          preferredMfa={undefined}
          mfaSetupMutation={setupMutation}
          mfaVerifyMutation={verifyMutation}
          mfaEnableMutation={enableMutation}
          mfaDisableMutation={createMockMutation<void, string>()}
          setPreferredMfaMutation={createMockMutation<void, string>()}
        />,
        { wrapper: createWrapper() },
      );
    }

    async function advanceToRecovery(user: ReturnType<typeof userEvent.setup>) {
      await user.click(screen.getByText("account.setupTotp"));
      await user.click(screen.getByText("account.mfaNext"));
      await user.type(screen.getByPlaceholderText("000000"), "123456");
      await user.click(screen.getByText("account.mfaVerify"));
    }

    it("gives the setup QR a non-secret accessible name", async () => {
      const user = userEvent.setup();
      renderSetupFlow(vi.fn());

      await user.click(screen.getByText("account.setupTotp"));

      const qr = screen.getByRole("img", { name: "account.mfaScanQRCode" });
      expect(qr).not.toHaveAccessibleName(/SECRET|otpauth/i);
    });

    it("forwards a fresh passcode to the enable mutation", async () => {
      const enableMutate = vi.fn<(...args: unknown[]) => unknown>();
      const user = userEvent.setup();
      renderSetupFlow(enableMutate);
      await advanceToRecovery(user);

      const codeInput = screen.getByPlaceholderText("000000");
      await user.clear(codeInput);
      await user.type(codeInput, "654321");
      await user.click(screen.getByText("account.mfaEnable"));

      expect(enableMutate).toHaveBeenCalledWith(
        {
          mfaType: "totp",
          secret: "SECRET",
          passcode: "654321",
          recoveryCodes: ["rc-1"],
        },
        expect.any(Object),
      );
    });

    it("blocks enable when no passcode is entered", async () => {
      const enableMutate = vi.fn<(...args: unknown[]) => unknown>();
      const user = userEvent.setup();
      renderSetupFlow(enableMutate);
      await advanceToRecovery(user);

      await user.clear(screen.getByPlaceholderText("000000"));
      await user.click(screen.getByText("account.mfaEnable"));

      expect(enableMutate).not.toHaveBeenCalled();
    });
  });

  describe("RADIUS setup flow", () => {
    function renderRadiusFlow(initiateOverride?: (...args: unknown[]) => unknown) {
      const initiate = vi.fn<(...args: unknown[]) => unknown>(
        initiateOverride ??
          ((...args: unknown[]) => {
            const opts = args[1] as { onSuccess?: (data: unknown) => void } | undefined;
            opts?.onSuccess?.({
              url: "",
              secret: "radius-1",
              recoveryCodes: ["radius-recovery"],
            });
          }),
      );
      const verify = vi.fn<(...args: unknown[]) => unknown>((...args: unknown[]) => {
        const opts = args[1] as { onSuccess?: () => void } | undefined;
        opts?.onSuccess?.();
      });
      const enable = vi.fn<(...args: unknown[]) => unknown>();
      render(
        <AccountMfaSection
          mfaMethods={[]}
          preferredMfa={undefined}
          radiusProviderOptions={[{ id: "radius-1", displayName: "Primary RADIUS" }]}
          radiusProvidersLoading={false}
          mfaSetupMutation={createMockMutation<
            UserMfaSetupInitiateResult,
            { mfaType: string; providerId?: string }
          >({ mutate: initiate })}
          mfaVerifyMutation={createMockMutation<
            void,
            { mfaType: string; passcode: string; secret?: string; dest?: string }
          >({ mutate: verify })}
          mfaEnableMutation={createMockMutation<
            void,
            {
              mfaType: string;
              secret?: string;
              dest?: string;
              passcode: string;
              recoveryCodes: string[];
            }
          >({ mutate: enable })}
          mfaDisableMutation={createMockMutation<void, string>()}
          setPreferredMfaMutation={createMockMutation<void, string>()}
        />,
        { wrapper: createWrapper() },
      );
      return { initiate, verify, enable };
    }

    it("uses the initiated provider and RADIUS username throughout setup", async () => {
      const { initiate, verify, enable } = renderRadiusFlow();
      const user = userEvent.setup();
      await user.click(screen.getByText("account.setupRadius"));

      const provider = screen.getByLabelText("account.radiusProvider");
      fireEvent.keyDown(provider, { key: "ArrowDown", keyCode: 40 });
      expect(await screen.findByRole("option", { name: "Primary RADIUS" })).toBeInTheDocument();
      fireEvent.keyDown(provider, { key: "ArrowDown", keyCode: 40 });
      fireEvent.keyDown(provider, { key: "Enter", keyCode: 13 });
      await waitFor(() =>
        expect(provider.closest(".ant-select")).toHaveTextContent("Primary RADIUS"),
      );

      await user.type(screen.getByLabelText("account.radiusUsername"), "radius-user");
      await user.click(screen.getByText("account.mfaNext"));
      expect(initiate).toHaveBeenCalledWith(
        { mfaType: "radius", providerId: "radius-1" },
        expect.any(Object),
      );

      const passcode = await screen.findByPlaceholderText("account.radiusPassword");
      expect(passcode).toHaveAttribute("type", "password");
      await user.type(passcode, "  radius password  ");
      await user.click(screen.getByText("account.mfaVerify"));
      expect(verify).toHaveBeenCalledWith(
        {
          mfaType: "radius",
          secret: "radius-1",
          dest: "radius-user",
          passcode: "  radius password  ",
        },
        expect.any(Object),
      );

      const freshPasscode = screen.getByPlaceholderText("account.radiusPassword");
      await user.clear(freshPasscode);
      await user.type(freshPasscode, "rotated-password");
      await user.click(screen.getByText("account.mfaEnable"));
      expect(enable).toHaveBeenCalledWith(
        {
          mfaType: "radius",
          secret: "radius-1",
          dest: "radius-user",
          passcode: "rotated-password",
          recoveryCodes: ["radius-recovery"],
        },
        expect.any(Object),
      );
    });

    it("keeps the configure step available when initiation fails", async () => {
      renderRadiusFlow((...args: unknown[]) => {
        const opts = args[1] as { onError?: () => void } | undefined;
        opts?.onError?.();
      });
      const user = userEvent.setup();
      await user.click(screen.getByText("account.setupRadius"));
      const provider = screen.getByLabelText("account.radiusProvider");
      fireEvent.keyDown(provider, { key: "ArrowDown", keyCode: 40 });
      expect(await screen.findByRole("option", { name: "Primary RADIUS" })).toBeInTheDocument();
      fireEvent.keyDown(provider, { key: "ArrowDown", keyCode: 40 });
      fireEvent.keyDown(provider, { key: "Enter", keyCode: 13 });
      await user.type(screen.getByLabelText("account.radiusUsername"), "radius-user");
      await user.click(screen.getByText("account.mfaNext"));

      expect(screen.getByLabelText("account.radiusProvider")).toBeInTheDocument();
      expect(screen.getByLabelText("account.radiusUsername")).toHaveValue("radius-user");
      expect(screen.queryByText("account.mfaPreparing")).not.toBeInTheDocument();
    });

    it("requires a provider and RADIUS username before initiating", async () => {
      const { initiate } = renderRadiusFlow();
      const user = userEvent.setup();
      await user.click(screen.getByText("account.setupRadius"));
      await user.click(screen.getByText("account.mfaNext"));
      expect(initiate).not.toHaveBeenCalled();
      await waitFor(() => expect(screen.getAllByText("required").length).toBeGreaterThanOrEqual(2));
    });
  });

  describe("edge cases", () => {
    it("handles empty MFA methods array", () => {
      render(
        <AccountMfaSection
          mfaMethods={[]}
          preferredMfa={undefined}
          mfaSetupMutation={createMockMutation<
            UserMfaSetupInitiateResult,
            { mfaType: string; providerId?: string }
          >()}
          mfaDisableMutation={createMockMutation<void, string>()}
          setPreferredMfaMutation={createMockMutation<void, string>()}
        />,
        { wrapper: createWrapper() },
      );
      expect(screen.getByText("account.noMfaEnabled")).toBeInTheDocument();
      expect(screen.queryByText("totp")).not.toBeInTheDocument();
    });

    it("handles undefined preferredMfa", () => {
      render(
        <AccountMfaSection
          mfaMethods={[{ methodType: "totp", enabled: true, verified: true }]}
          preferredMfa={undefined}
          mfaSetupMutation={createMockMutation<
            UserMfaSetupInitiateResult,
            { mfaType: string; providerId?: string }
          >()}
          mfaDisableMutation={createMockMutation<void, string>()}
          setPreferredMfaMutation={createMockMutation<void, string>()}
        />,
        { wrapper: createWrapper() },
      );
      expect(screen.getByText("totp")).toBeInTheDocument();
    });

    it("handles disabled MFA method", () => {
      render(
        <AccountMfaSection
          mfaMethods={[{ methodType: "totp", enabled: false, verified: false }]}
          preferredMfa={undefined}
          mfaSetupMutation={createMockMutation<
            UserMfaSetupInitiateResult,
            { mfaType: string; providerId?: string }
          >()}
          mfaDisableMutation={createMockMutation<void, string>()}
          setPreferredMfaMutation={createMockMutation<void, string>()}
        />,
        { wrapper: createWrapper() },
      );
      expect(screen.getByText("totp")).toBeInTheDocument();
    });
  });

  describe("destructive disable requires step-up", () => {
    it("gates the Popconfirm disable action and passes the consumed challenge", async () => {
      const mutate = vi.fn<(...args: unknown[]) => unknown>();
      render(
        <AccountMfaSection
          mfaMethods={mockMfaMethods}
          preferredMfa="totp"
          userId="self-1"
          mfaSetupMutation={createMockMutation<
            UserMfaSetupInitiateResult,
            { mfaType: string; providerId?: string }
          >()}
          mfaDisableMutation={createMockMutation<void, unknown>({ mutate })}
          setPreferredMfaMutation={createMockMutation<void, string>()}
        />,
        { wrapper: createWrapper() },
      );

      const setup = userEvent.setup();
      // 每行 Actions 列各有一个禁用按钮；点第一行（totp）。
      const disableTriggers = screen.getAllByRole("button", { name: "account.disable" });
      await setup.click(disableTriggers[0]);

      // Popconfirm 确认前不得发起禁用。
      expect(mutate).not.toHaveBeenCalled();
      const popconfirmOk = document.querySelector(
        ".ant-popconfirm-buttons .ant-btn-primary",
      ) as HTMLElement;
      await setup.click(popconfirmOk);

      // 确认后进入 step-up 弹窗，仍未写。
      expect(mutate).not.toHaveBeenCalled();
      await setup.click(await screen.findByRole("button", { name: "step-up-confirm" }));

      expect(mutate).toHaveBeenCalledTimes(1);
      expect(mutate).toHaveBeenCalledWith({
        methodType: "totp",
        stepUpChallengeId: "step-challenge",
      });
    });

    it("does not disable when the step-up dialog is cancelled", async () => {
      const mutate = vi.fn<(...args: unknown[]) => unknown>();
      render(
        <AccountMfaSection
          mfaMethods={mockMfaMethods}
          preferredMfa="totp"
          userId="self-1"
          mfaSetupMutation={createMockMutation<
            UserMfaSetupInitiateResult,
            { mfaType: string; providerId?: string }
          >()}
          mfaDisableMutation={createMockMutation<void, unknown>({ mutate })}
          setPreferredMfaMutation={createMockMutation<void, string>()}
        />,
        { wrapper: createWrapper() },
      );

      const setup = userEvent.setup();
      await setup.click(screen.getAllByRole("button", { name: "account.disable" })[0]);
      await setup.click(
        document.querySelector(".ant-popconfirm-buttons .ant-btn-primary") as HTMLElement,
      );
      // 弹窗出现后取消：不得发起禁用，弹窗关闭。
      await setup.click(await screen.findByRole("button", { name: "step-up-cancel" }));

      expect(mutate).not.toHaveBeenCalled();
      await waitFor(() =>
        expect(screen.queryByRole("button", { name: "step-up-confirm" })).toBeNull(),
      );
    });
  });
});
