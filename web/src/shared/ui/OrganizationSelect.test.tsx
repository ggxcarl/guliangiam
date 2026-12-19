import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createTestWrapper } from "@/test-utils/render";
import { OrganizationSelect } from "./OrganizationSelect";

const { mockConstraints, mockOptions } = vi.hoisted(() => ({
  mockConstraints: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  mockOptions: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
}));

vi.mock("@/shared/api/iam/organization", () => ({
  getParentMoveConstraints: (...args: unknown[]) => mockConstraints(...args),
  getOrganizationOptions: (...args: unknown[]) => mockOptions(...args),
}));

vi.mock("@/features/session/session-store", () => ({
  useSessionStore: (selector: (state: { organization: null }) => unknown) =>
    selector({ organization: null }),
}));

describe("OrganizationSelect parent-move governance", () => {
  beforeEach(() => {
    mockOptions.mockResolvedValue([]);
  });

  it("disables cross-root options and keeps same-root parents selectable", async () => {
    mockOptions.mockResolvedValue([
      { id: "root", parentId: "", slug: "root", displayName: "Root" },
      { id: "same", parentId: "root", slug: "same", displayName: "Same tree" },
      { id: "other", parentId: "other-root", slug: "other", displayName: "Other tree" },
    ]);
    mockConstraints.mockResolvedValue({
      organizationId: "child",
      rootOrganizationId: "root",
      parentChangeLocked: false,
      allowCrossRoot: false,
      lockedPolicyKeys: [],
      // The API already filters this projection to the authorized root; the
      // cross-root candidate arrives via the general organization list.
      treeOrganizations: [
        { id: "root", parentId: "", slug: "root", displayName: "Root" },
        { id: "same", parentId: "root", slug: "same", displayName: "Same tree" },
      ],
    });
    render(<OrganizationSelect editOrganizationId="child" value="root" />, {
      wrapper: createTestWrapper({ withApp: false }),
    });

    const combobox = screen.getByRole("combobox");
    await waitFor(() => expect(combobox).not.toBeDisabled());
    await userEvent.click(combobox);
    const otherOption = await screen.findByText("Other tree (other)");
    const option = otherOption.closest(".ant-select-item-option");
    expect(option).toHaveClass("ant-select-item-option-disabled");
    expect(screen.getByText("Same tree (same)").closest(".ant-select-item-option")).not.toHaveClass(
      "ant-select-item-option-disabled",
    );
  });

  it("keeps platform cross-root selectors enabled despite ancestor lock metadata", async () => {
    mockOptions.mockResolvedValue([
      { id: "other", parentId: "other-root", slug: "other", displayName: "Other root" },
    ]);
    mockConstraints.mockResolvedValue({
      organizationId: "child",
      rootOrganizationId: "root",
      parentChangeLocked: false,
      allowCrossRoot: true,
      lockedPolicyKeys: ["mfaItems"],
      treeOrganizations: [],
    });
    render(<OrganizationSelect editOrganizationId="child" value="root" />, {
      wrapper: createTestWrapper({ withApp: false }),
    });
    const combobox = screen.getByRole("combobox");
    await waitFor(() => expect(combobox).not.toBeDisabled());
    await userEvent.click(combobox);
    const option = (await screen.findByText("Other root (other)")).closest(
      ".ant-select-item-option",
    );
    expect(option).not.toHaveClass("ant-select-item-option-disabled");
  });

  it("keeps the selector read-only for a targeted admin without parent scope", async () => {
    mockConstraints.mockResolvedValue({
      organizationId: "child",
      rootOrganizationId: "",
      parentChangeLocked: true,
      parentChangeRestricted: true,
      allowCrossRoot: false,
      lockedPolicyKeys: [],
      treeOrganizations: [],
    });
    render(<OrganizationSelect editOrganizationId="child" value="root" allowClear />, {
      wrapper: createTestWrapper({ withApp: false }),
    });

    await waitFor(() => expect(screen.getByRole("combobox")).toBeDisabled());
  });

  it("disables the whole selector while an ancestor lock prevents detachment", async () => {
    mockConstraints.mockResolvedValue({
      organizationId: "child",
      rootOrganizationId: "root",
      parentChangeLocked: true,
      lockedPolicyKeys: ["mfaItems"],
      treeOrganizations: [],
    });
    render(<OrganizationSelect editOrganizationId="child" value="root" />, {
      wrapper: createTestWrapper({ withApp: false }),
    });

    await waitFor(() => expect(screen.getByRole("combobox")).toBeDisabled());
  });
});
