import { Button, Form } from "antd";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import UserProfileTab from "./UserProfileTab";
import type { AccountItemsMap } from "@/features/account-items/useAccountItems";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (
      key: string,
      fallback?: string | { defaultValue?: string },
      options?: { value?: string },
    ) => {
      const template = typeof fallback === "string" ? fallback : (fallback?.defaultValue ?? key);
      return options?.value ? template.replace("{{value}}", options.value) : template;
    },
    i18n: { language: "en", resolvedLanguage: "en" },
  }),
}));

function renderProfile(countryCode: string, birthday: string) {
  function TestForm() {
    return (
      <Form initialValues={{ countryCode, birthday }}>
        <UserProfileTab customProperties={[]} onCustomPropertiesChange={() => undefined} />
      </Form>
    );
  }
  return render(<TestForm />);
}

describe("UserProfileTab legacy values", () => {
  it("shows an unrepresentable country and birthday without discarding the form values", () => {
    renderProfile("+86", "not-a-date");

    expect(screen.getByText("+86 (legacy)")).toBeInTheDocument();
    expect(screen.getByText(/Unrecognized date value: not-a-date/)).toBeInTheDocument();
  });

  it("does not show legacy warnings for ISO country and canonical birthday", () => {
    renderProfile("CN", "1990-01-01");
    expect(screen.queryByText(/Unrecognized date value:/)).not.toBeInTheDocument();
    expect(screen.queryByText("+86 (legacy)")).not.toBeInTheDocument();
  });
});

function renderWithPermissions(
  fieldPermissions: AccountItemsMap,
  initialValues: Record<string, unknown> = {},
) {
  const onFinish = vi.fn<(values: Record<string, unknown>) => void>();
  const user = userEvent.setup();
  function TestForm() {
    return (
      <Form initialValues={initialValues} onFinish={onFinish}>
        <UserProfileTab
          customProperties={[]}
          onCustomPropertiesChange={() => undefined}
          fieldPermissions={fieldPermissions}
        />
        <Button htmlType="submit">submit-profile</Button>
      </Form>
    );
  }
  const rendered = render(<TestForm />);
  return { ...rendered, user, onFinish };
}

describe("UserProfileTab organization account items", () => {
  it("hides fields marked hidden and disables fields marked immutable/admin-only", () => {
    renderWithPermissions({
      Homepage: { visible: true, disabled: true, regex: "" },
      Education: { visible: false, disabled: false, regex: "" },
      Language: { visible: false, disabled: false, regex: "" },
      Bio: { visible: false, disabled: false, regex: "" },
    });

    expect(screen.getByLabelText("resource:user.homepage")).toBeDisabled();
    expect(screen.queryByLabelText("resource:user.education")).not.toBeInTheDocument();
    expect(screen.queryByLabelText("language")).not.toBeInTheDocument();
    expect(screen.queryByLabelText("resource:user.bio")).not.toBeInTheDocument();
  });

  it("blocks submission when a visible profile field violates the organization regex", async () => {
    const { user, onFinish } = renderWithPermissions(
      { Homepage: { visible: true, disabled: false, regex: "^https://example\\.com/.*$" } },
      { homepage: "https://other.example/x" },
    );

    await user.click(screen.getByRole("button", { name: "submit-profile" }));

    expect(await screen.findByText("resource:form.invalidFormat")).toBeInTheDocument();
    await waitFor(() => expect(onFinish).not.toHaveBeenCalled());
  });

  it("submits when the value matches the organization regex", async () => {
    const { user, onFinish } = renderWithPermissions(
      { Homepage: { visible: true, disabled: false, regex: "^https://example\\.com/.*$" } },
      { homepage: "https://example.com/profile" },
    );

    await user.click(screen.getByRole("button", { name: "submit-profile" }));

    await waitFor(() => expect(onFinish).toHaveBeenCalledTimes(1));
    expect(onFinish.mock.calls[0][0].homepage).toBe("https://example.com/profile");
  });
});
