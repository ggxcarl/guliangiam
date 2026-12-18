import dayjs, { type Dayjs } from "dayjs";
import { normalizeIsoCountryCode, toDialCode } from "@/shared/ui/country-data";

export type LegacyValue<T> = {
  value: T;
  /** A non-empty stored value that cannot be represented by the editor. */
  legacyRaw?: string;
};

export type ProfilePhoneValue = {
  countryCode: string;
  localPhone: string;
  legacyCountryCode?: string;
};

/**
 * Country values are ISO codes in current data. Historical rows may contain a
 * dial prefix such as +86; the select cannot represent it, but an untouched
 * value must not be silently cleared.
 */
export function toCountryFieldValue(raw: unknown): LegacyValue<string> {
  const original = typeof raw === "string" ? raw.trim() : "";
  const normalized = normalizeIsoCountryCode(original);
  return {
    value: normalized,
    legacyRaw: original && !normalized ? original : undefined,
  };
}

/** Split an E.164 phone for the read-only self-service contact display. */
export function toPhoneFieldValue(rawCountry: unknown, rawPhone: unknown): ProfilePhoneValue {
  const country = toCountryFieldValue(rawCountry);
  const storedPhone = typeof rawPhone === "string" ? rawPhone : "";
  const dialCode = toDialCode(country.value);
  return {
    countryCode: country.value,
    legacyCountryCode: country.legacyRaw,
    localPhone:
      dialCode && storedPhone.startsWith(dialCode)
        ? storedPhone.slice(dialCode.length)
        : storedPhone,
  };
}

/**
 * Birthday may be an API date string, a Dayjs instance, empty, or a legacy
 * unparseable string. Invalid raw values are preserved separately so a form
 * can render them read-only instead of coercing them to an empty DatePicker.
 */
export function toBirthdayFieldValue(raw: unknown): LegacyValue<string | Dayjs | undefined> {
  if (raw && typeof raw === "object" && typeof (raw as Dayjs).isValid === "function") {
    const value = raw as Dayjs;
    return value.isValid() ? { value } : { value: undefined };
  }
  const original = typeof raw === "string" ? raw.trim() : "";
  if (!original) return { value: "" };
  const parsed = dayjs(original, "YYYY-MM-DD", true);
  return parsed.isValid() ? { value: parsed } : { value: undefined, legacyRaw: original };
}

export function formatBirthdayForAPI(value: unknown): string {
  if (value && typeof value === "object" && typeof (value as Dayjs).format === "function") {
    return (value as Dayjs).format("YYYY-MM-DD");
  }
  return typeof value === "string" ? value : "";
}

/**
 * Decide whether an unrepresentable legacy value must be omitted from a
 * partial update. `touched` is tracked by the form adapter; explicit clearing
 * or correction is always submitted.
 */
export function shouldPreserveLegacyValue(
  legacyRaw: string | undefined,
  touched: boolean,
): boolean {
  return Boolean(legacyRaw) && !touched;
}

export type ProfileOption = { label: string; value: string };
export type ProfileOptionTranslator = (key: string, options?: Record<string, unknown>) => string;

/**
 * 自助 `/account` 与管理用户详情共用同一组资料选项，避免两处对同一存储字段
 * 给出不同可选值（此前自助语言只有 en/zh/ja/ko，管理端写入的 zh-CN/zh-TW 等
 * 在自助 Select 中无法匹配；性别也缺少 unknown）。
 */
export function getProfileGenderOptions(t: ProfileOptionTranslator): ProfileOption[] {
  return [
    { label: t("resource:user.genderMale"), value: "male" },
    { label: t("resource:user.genderFemale"), value: "female" },
    { label: t("resource:user.genderOther"), value: "other" },
    { label: t("resource:user.genderUnknown"), value: "unknown" },
  ];
}

export function getProfileLanguageOptions(t: ProfileOptionTranslator): ProfileOption[] {
  return [
    { label: t("resource:user.langEnglish"), value: "en" },
    { label: t("resource:user.langChineseSimplified"), value: "zh-CN" },
    { label: t("resource:user.langChineseTraditional"), value: "zh-TW" },
    { label: t("resource:user.langJapanese"), value: "ja" },
    { label: t("resource:user.langKorean"), value: "ko" },
    { label: t("resource:user.langFrench"), value: "fr" },
    { label: t("resource:user.langGerman"), value: "de" },
    { label: t("resource:user.langSpanish"), value: "es" },
  ];
}

/**
 * 历史资料可能保存 `zh`（i18n 旧口径）或不在当前清单中的语言代码。Select 对
 * 未知 value 会直接显示原始代码且无法再次选中；追加一个只读兼容选项，保证
 * 回显完整，操作者可显式切换到规范值。
 */
export function withLegacyProfileOption(
  options: ProfileOption[],
  currentValue: unknown,
  legacyLabel: (value: string) => string = (value) => value,
): ProfileOption[] {
  if (typeof currentValue !== "string" || !currentValue) return options;
  if (options.some((option) => option.value === currentValue)) return options;
  return [...options, { label: legacyLabel(currentValue), value: currentValue }];
}
