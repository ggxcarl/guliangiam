import { Form } from "antd";
import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import UserProfileTab from "./UserProfileTab";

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
