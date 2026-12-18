import { useEffect, useRef } from "react";
import { Alert, Button, Form, Input, Select } from "antd";
import type { Rule } from "antd/es/form";
import { useTranslation } from "react-i18next";
import type { UserDetail, UpdateUserProfilePayload } from "@/shared/api/iam/user-types";
import type { AuthAccountContext } from "@/shared/api/iam/auth";
import type { AccountItem } from "@/shared/api/iam/organization";
import type { UseMutationResult } from "@tanstack/react-query";
import { CountryCodeSelect } from "@/shared/ui/CountryCodeSelect";
import { normalizeIsoCountryCode, toDialCode } from "@/shared/ui/country-data";
import {
  getProfileGenderOptions,
  getProfileLanguageOptions,
  toPhoneFieldValue,
  withLegacyProfileOption,
} from "@/features/profile/profile-values";
import { clearTouchedFields } from "@/features/profile/profile-sync";
import { FormSection } from "@/shared/ui/FormSection";
import { isHttpError } from "@/shared/api/http";
import { applyServerFieldErrors, buildServerFieldResolver } from "@/shared/lib/server-error";
import {
  useAccountItems,
  isFieldVisible,
  isFieldDisabled,
  getFieldRegex,
} from "@/features/account-items/useAccountItems";

type AccountProfileSectionProps = {
  account: AuthAccountContext | undefined;
  user: UserDetail | undefined;
  profileForm: ReturnType<typeof Form.useForm>[0];
  /** @deprecated Draft preservation is handled by touched-field inspection. */
  preserveFormThroughRefetch?: { current: boolean };
  updateProfileMutation: UseMutationResult<void, Error, UpdateUserProfilePayload>;
  /** 组织级账户项规则；仅明确为空配置时全部字段可见可编辑。 */
  accountItems?: AccountItem[];
  accountItemsError?: boolean;
  onRetryAccountItems?: () => void;
};

export function AccountProfileSection({
  account,
  user,
  profileForm,
  updateProfileMutation,
  accountItems,
  accountItemsError = false,
  onRetryAccountItems,
}: AccountProfileSectionProps) {
  const { t } = useTranslation("resource");
  const { t: tc } = useTranslation("common");
  const watchedCountryCode = Form.useWatch("countryCode", profileForm) as string | undefined;
  const watchedLanguage = Form.useWatch("language", profileForm);
  const watchedGender = Form.useWatch("gender", profileForm);
  const legacyCountryCodeRef = useRef<string | null>(null);
  const countryChangedByUserRef = useRef(false);
  const dialCode = toDialCode(watchedCountryCode ?? "");
  const languageOptions = withLegacyProfileOption(getProfileLanguageOptions(tc), watchedLanguage);
  const genderOptions = withLegacyProfileOption(getProfileGenderOptions(t), watchedGender);
  const itemsMap = useAccountItems({ accountItems, viewerRole: "self" });
  const isDisabled = (fieldName: string) => isFieldDisabled(itemsMap, fieldName, accountItemsError);

  // 组织配置的 regex 应用到表单校验；历史脏数据里的非法表达式安全忽略。
  const withPattern = (rules: Rule[], itemName: string): Rule[] => {
    const source = getFieldRegex(itemsMap, itemName);
    if (!source) return rules;
    let pattern: RegExp;
    try {
      pattern = new RegExp(source);
    } catch {
      return rules;
    }
    return [
      ...rules,
      { pattern, message: tc("form.patternInvalid", "Value does not match the required pattern") },
    ];
  };

  useEffect(() => {
    if (!user) return;
    if (profileForm.isFieldsTouched()) return;
    const profile = user.profile;
    const profileCountryCode = typeof profile.countryCode === "string" ? profile.countryCode : "";
    const storedPhone = typeof profile.phone === "string" ? profile.phone : user.phone;
    const phoneValue = toPhoneFieldValue(profileCountryCode, storedPhone);
    // The select cannot represent a legacy dial prefix such as +86. Keep the
    // raw value so an unrelated save can omit rather than clear it.
    legacyCountryCodeRef.current = phoneValue.legacyCountryCode ?? null;
    countryChangedByUserRef.current = false;
    profileForm.setFieldsValue({
      displayName: profile.displayName ?? user.displayName ?? "",
      email: profile.email ?? user.email ?? "",
      phone: phoneValue.localPhone,
      countryCode: phoneValue.countryCode,
      region: profile.region ?? "",
      location: profile.location ?? "",
      gender: profile.gender ?? "",
      birthday: profile.birthday ?? "",
      bio: profile.bio ?? "",
      homepage: profile.homepage ?? profile.websiteUrl ?? "",
      education: profile.education ?? "",
      language: profile.language ?? "",
    });
    clearTouchedFields(profileForm, [
      "displayName",
      "email",
      "phone",
      "countryCode",
      "region",
      "location",
      "gender",
      "birthday",
      "bio",
      "homepage",
      "education",
      "language",
    ]);
  }, [user, profileForm]);

  return (
    <>
      {accountItemsError && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message={tc("loadFailed", "Failed to load")}
          description={tc(
            "accountItemsLoadFailed",
            "Field visibility and editing rules are unavailable. Profile fields are read-only until the settings are reloaded.",
          )}
          action={
            onRetryAccountItems ? (
              <Button size="small" onClick={onRetryAccountItems}>
                {tc("retry", "Retry")}
              </Button>
            ) : undefined
          }
        />
      )}
      <Form
        form={profileForm}
        layout="vertical"
        scrollToFirstError
        onFinish={async (values) => {
          const profileValues = values as UpdateUserProfilePayload;
          const countryCode = normalizeIsoCountryCode(profileValues.countryCode);
          // Email/phone are read-only here: the strict self-profile DTO rejects
          // them, and verified changes go through the contact binding flow.
          const { email: _email, phone: _phone, ...editableValues } = profileValues;
          const nextValues: UpdateUserProfilePayload = { ...editableValues };
          if (countryCode) {
            nextValues.countryCode = countryCode;
          } else if (
            legacyCountryCodeRef.current &&
            !countryChangedByUserRef.current &&
            !profileValues.countryCode
          ) {
            // Omit the untouched legacy value; sending "" would clear it.
            delete nextValues.countryCode;
          } else {
            nextValues.countryCode = "";
          }
          // Await the mutation so the submit button stays locked until the request
          // settles; the mutation's onError already surfaces the failure message.
          try {
            await updateProfileMutation.mutateAsync(nextValues);
          } catch (error) {
            // 裸 Form 没有 ResourceFormPage 的集中标红，这里自行落字段红字；
            // toast 仍由 mutation onError 发出。
            if (isHttpError(error)) {
              applyServerFieldErrors(profileForm, error, buildServerFieldResolver(profileForm), tc);
            }
          }
        }}
      >
        <FormSection title={t("user.basicSection")} description={t("user.basicSectionDesc")}>
          {isFieldVisible(itemsMap, "Username") && (
            <Form.Item label={t("account.username")} data-help-field="username">
              <span>{account?.account?.name ?? "N/A"}</span>
            </Form.Item>
          )}
          <Form.Item label={t("account.organization")} data-help-field="organization">
            <span>{account?.organization?.displayName ?? account?.account?.owner ?? "N/A"}</span>
          </Form.Item>
          {isFieldVisible(itemsMap, "Display name") && (
            <Form.Item
              label={t("account.displayName")}
              name="displayName"
              rules={withPattern(
                [{ required: true, message: t("account.displayNameRequired") }],
                "Display name",
              )}
            >
              <Input disabled={isDisabled("Display name")} />
            </Form.Item>
          )}
        </FormSection>
        <FormSection title={t("user.profileSection")} description={t("user.profileSectionDesc")}>
          {isFieldVisible(itemsMap, "Email") && (
            <Form.Item label={t("account.email")} name="email" rules={withPattern([], "Email")}>
              <Input type="email" readOnly disabled={isDisabled("Email")} />
            </Form.Item>
          )}
          {isFieldVisible(itemsMap, "Phone") && (
            <Form.Item label={t("account.phone")} name="phone">
              {/* prefix 常驻渲染：账号数据到达后动态增删前后缀会触发 antd 的 DOM 重排警告 */}
              <Input prefix={<span>{dialCode}</span>} readOnly disabled={isDisabled("Phone")} />
            </Form.Item>
          )}
          {isFieldVisible(itemsMap, "Country/Region") && (
            <Form.Item
              label={tc("auth:countryCode")}
              name="countryCode"
              rules={withPattern([], "Country/Region")}
            >
              <CountryCodeSelect
                ariaLabel={tc("auth:countryCode")}
                style={{ width: "100%" }}
                disabled={isDisabled("Country/Region")}
                onChange={() => {
                  countryChangedByUserRef.current = true;
                }}
              />
            </Form.Item>
          )}
          <Form.Item label={tc("region", "Region")} name="region">
            <Input />
          </Form.Item>
          {isFieldVisible(itemsMap, "Location") && (
            <Form.Item
              label={t("account.location")}
              name="location"
              rules={withPattern([], "Location")}
            >
              <Input disabled={isDisabled("Location")} />
            </Form.Item>
          )}
          {isFieldVisible(itemsMap, "Gender") && (
            <Form.Item label={t("user.gender")} name="gender">
              <Select
                allowClear
                placeholder={t("account.selectGender")}
                options={genderOptions}
                disabled={isDisabled("Gender")}
              />
            </Form.Item>
          )}
          {isFieldVisible(itemsMap, "Birthday") && (
            <Form.Item
              label={t("user.birthday")}
              name="birthday"
              rules={withPattern([], "Birthday")}
            >
              <Input placeholder="YYYY-MM-DD" disabled={isDisabled("Birthday")} />
            </Form.Item>
          )}
          {isFieldVisible(itemsMap, "Bio") && (
            <Form.Item label={t("user.bio")} name="bio" rules={withPattern([], "Bio")}>
              <Input.TextArea rows={3} disabled={isDisabled("Bio")} />
            </Form.Item>
          )}
          {isFieldVisible(itemsMap, "Homepage") && (
            <Form.Item
              label={t("user.homepage")}
              name="homepage"
              rules={withPattern(
                [{ type: "url", message: tc("form.invalidUrl", "Please enter a valid URL") }],
                "Homepage",
              )}
            >
              <Input placeholder="https://example.com" disabled={isDisabled("Homepage")} />
            </Form.Item>
          )}
          {isFieldVisible(itemsMap, "Education") && (
            <Form.Item
              label={t("user.education")}
              name="education"
              rules={withPattern([], "Education")}
            >
              <Input
                placeholder={t("user.placeholder.education")}
                disabled={isDisabled("Education")}
              />
            </Form.Item>
          )}
          {isFieldVisible(itemsMap, "Language") && (
            <Form.Item label={tc("language")} name="language">
              <Select
                allowClear
                placeholder={t("account.selectLanguage")}
                options={languageOptions}
                disabled={isDisabled("Language")}
              />
            </Form.Item>
          )}
        </FormSection>
        <Form.Item>
          <Button
            type="primary"
            htmlType="submit"
            loading={updateProfileMutation.isPending}
            disabled={accountItemsError}
          >
            {t("account.saveChanges")}
          </Button>
        </Form.Item>
      </Form>
    </>
  );
}
