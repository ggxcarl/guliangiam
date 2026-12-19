import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { createTestWrapper } from "@/test-utils/render";
import UserMfaTab from "./UserMfaTab";
import type { UserDetail } from "./types";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

type TabProps = Parameters<typeof UserMfaTab>[0];

// 通行密钥与受信设备分区自带请求，本用例只关注「添加验证方式」的编排。
vi.mock("@/shared/api/iam/user", () => ({
  listUserTrustedDevices: vi.fn<(...args: unknown[]) => Promise<unknown[]>>(async () => []),
  revokeUserTrustedDevice: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
}));
vi.mock("./WebAuthnCredentialsTab", () => ({ default: () => null }));

// Step-up 弹窗内部会发起 begin/finish 网络请求；这里替换成可控的确认按钮，
// 只验证 UserMfaTab 的编排：破坏性操作 → 弹窗 → 携带 challengeId 回调。
vi.mock("@/shared/ui/StepUpConfirmModal", () => ({
  StepUpConfirmModal: ({
    open,
    onConfirmed,
  }: {
    open: boolean;
    onConfirmed: (challengeId: string) => void;
  }) =>
    open ? (
      <button type="button" onClick={() => onConfirmed("challenge-test")}>
        step-up-confirm
      </button>
    ) : null,
}));

function addMethodSpy() {
  return vi.fn<NonNullable<TabProps["onAddMfaMethod"]>>();
}

function userWithMethods(mfaMethods: Array<Record<string, unknown>>): UserDetail {
  return {
    id: "u1",
    username: "alice",
    organizationId: "org-1",
    mfaMethods,
    preferredMfaType: "",
  } as unknown as UserDetail;
}

function renderTab(
  user: UserDetail,
  organizationMethods: Parameters<typeof UserMfaTab>[0]["organizationMethods"],
  onAddMfaMethod: NonNullable<TabProps["onAddMfaMethod"]>,
) {
  return render(
    <UserMfaTab
      user={user}
      organizationMethods={organizationMethods}
      onAddMfaMethod={onAddMfaMethod}
      onUpdateMfaMethods={vi.fn<TabProps["onUpdateMfaMethods"]>()}
      onSetPreferredMfa={vi.fn<TabProps["onSetPreferredMfa"]>()}
    />,
    { wrapper: createTestWrapper() },
  );
}

describe("UserMfaTab 添加验证方式", () => {
  it("offers org-enabled types, skips verified factors and keeps unverified ones retryable", async () => {
    const user = userWithMethods([
      { id: "m1", methodType: "totp", enabled: true, verified: true },
      // 只有「已验证」的因子才算绑定：未验证的行走注册仪式才能补救，否则永远卡在开关上。
      { id: "m2", methodType: "email", enabled: false, verified: false },
    ]);
    const onAddMfaMethod = addMethodSpy();
    renderTab(
      user,
      [
        { name: "TOTP", rule: "Required" },
        { name: "SMS", rule: "Optional" },
        { name: "Email", rule: "Optional" },
        { name: "RADIUS", rule: "Disabled" },
      ],
      onAddMfaMethod,
    );

    const setup = userEvent.setup();
    await setup.click(screen.getByRole("combobox", { name: "resource:user.addMfaMethodLabel" }));

    // 下拉项与表格行共用文案键，选项断言必须限定在浮层节点内。
    const option = (text: string) =>
      screen.queryByText(text, { selector: ".ant-select-item-option-content" });
    expect(
      await screen.findByText("resource:user.mfaTypeSms", {
        selector: ".ant-select-item-option-content",
      }),
    ).toBeInTheDocument();
    expect(option("resource:user.mfaTypeEmail")).toBeInTheDocument();
    // TOTP 已验证绑定，RADIUS 被组织停用。
    expect(option("resource:user.mfaTypeTotp")).toBeNull();
    expect(option("resource:user.mfaTypeRadius")).toBeNull();

    await setup.click(option("resource:user.mfaTypeSms")!);
    await setup.click(screen.getByRole("button", { name: "resource:user.addMfaMethod" }));

    await waitFor(() => expect(onAddMfaMethod).toHaveBeenCalledWith("sms"));
  });

  it("shows why nothing can be added when the org allows no further method", async () => {
    const user = userWithMethods([{ id: "m1", methodType: "totp", enabled: true, verified: true }]);
    renderTab(user, [{ name: "TOTP", rule: "Required" }], addMethodSpy());

    expect(await screen.findByText("resource:user.mfaNoAddableMethod")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "resource:user.addMfaMethod" }),
    ).not.toBeInTheDocument();
  });

  it("lets a verified RADIUS factor become the preferred method", async () => {
    // 后端 preferredMfaType 接受 radius；旧的硬编码选项表里没有它。
    const user = userWithMethods([
      { id: "m1", methodType: "radius", enabled: true, verified: true },
    ]);
    renderTab(user, [{ name: "RADIUS", rule: "Required" }], addMethodSpy());

    const preferred = await screen.findByRole("combobox", {
      name: "resource:user.preferredMfa",
    });
    expect(preferred).toBeEnabled();
  });
});

describe("UserMfaTab 删除验证方式", () => {
  it("removes a bound factor from the replacement list after confirmation", async () => {
    const updates = vi.fn<TabProps["onUpdateMfaMethods"]>();
    const user = userWithMethods([
      { id: "m1", methodType: "totp", enabled: true, verified: true },
      { id: "m2", methodType: "sms", enabled: true, verified: true },
    ]);
    render(
      <UserMfaTab
        user={user}
        organizationMethods={[]}
        onUpdateMfaMethods={updates}
        onSetPreferredMfa={vi.fn<TabProps["onSetPreferredMfa"]>()}
      />,
      { wrapper: createTestWrapper() },
    );

    const setup = userEvent.setup();
    await setup.click(screen.getByRole("button", { name: "resource:user.deleteMfaMethod totp" }));
    // 停用只是关开关；删除必须先经过 Popconfirm 二次确认，再经过 step-up 重新认证。
    expect(updates).not.toHaveBeenCalled();
    const confirmButton = document.querySelector(
      ".ant-popconfirm-buttons .ant-btn-primary",
    ) as HTMLElement;
    await setup.click(confirmButton);

    // Popconfirm 确认后只打开 step-up 弹窗，尚未提交替换。
    expect(updates).not.toHaveBeenCalled();
    await setup.click(await screen.findByRole("button", { name: "step-up-confirm" }));

    // 一次性 challengeId 必须随替换请求回传，由后端在同一事务消费。
    expect(updates).toHaveBeenCalledWith(
      [{ methodType: "sms", enabled: true, displayName: undefined }],
      "challenge-test",
    );
  });

  it("gates disabling a verified factor behind step-up but allows re-enable directly", async () => {
    const updates = vi.fn<TabProps["onUpdateMfaMethods"]>();
    const user = userWithMethods([
      { id: "m1", methodType: "totp", enabled: true, verified: true },
      { id: "m2", methodType: "sms", enabled: false, verified: true },
    ]);
    render(
      <UserMfaTab
        user={user}
        organizationMethods={[]}
        onUpdateMfaMethods={updates}
        onSetPreferredMfa={vi.fn<TabProps["onSetPreferredMfa"]>()}
      />,
      { wrapper: createTestWrapper() },
    );

    const setup = userEvent.setup();
    const switches = screen.getAllByRole("switch");
    expect(switches).toHaveLength(2);
    // 第一行 TOTP 为开启状态：关闭已验证因子属于破坏性变更，必须 step-up。
    await setup.click(switches[0]);
    expect(updates).not.toHaveBeenCalled();
    await setup.click(await screen.findByRole("button", { name: "step-up-confirm" }));
    // 全量替换语义：未操作的 SMS 行保留其原始 enabled=false。
    expect(updates).toHaveBeenLastCalledWith(
      [
        { methodType: "totp", enabled: false, displayName: undefined },
        { methodType: "sms", enabled: false, displayName: undefined },
      ],
      "challenge-test",
    );

    // 第二行 SMS 当前关闭：重新启用不是破坏性变更，直接提交且不带 challenge。
    await setup.click(switches[1]);
    expect(updates).toHaveBeenLastCalledWith([
      { methodType: "totp", enabled: true, displayName: undefined },
      { methodType: "sms", enabled: true, displayName: undefined },
    ]);
  });

  it("hides the delete affordance without write permission", async () => {
    const user = userWithMethods([{ id: "m1", methodType: "totp", enabled: true, verified: true }]);
    render(
      <UserMfaTab
        user={user}
        organizationMethods={[]}
        canWrite={false}
        onUpdateMfaMethods={vi.fn<TabProps["onUpdateMfaMethods"]>()}
        onSetPreferredMfa={vi.fn<TabProps["onSetPreferredMfa"]>()}
      />,
      { wrapper: createTestWrapper() },
    );

    expect(screen.queryByRole("button", { name: "resource:user.deleteMfaMethod totp" })).toBeNull();
  });
});
