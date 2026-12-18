import dayjs from "dayjs";
import { describe, expect, it } from "vitest";
import {
  formatBirthdayForAPI,
  getProfileGenderOptions,
  getProfileLanguageOptions,
  shouldPreserveLegacyValue,
  toBirthdayFieldValue,
  toCountryFieldValue,
  toPhoneFieldValue,
  withLegacyProfileOption,
} from "./profile-values";

describe("profile value compatibility", () => {
  it("normalizes ISO country codes and preserves legacy dial prefixes", () => {
    expect(toCountryFieldValue("cn")).toEqual({ value: "CN", legacyRaw: undefined });
    expect(toCountryFieldValue(" +86 ")).toEqual({ value: "", legacyRaw: "+86" });
    expect(toCountryFieldValue(null)).toEqual({ value: "", legacyRaw: undefined });
    expect(shouldPreserveLegacyValue("+86", false)).toBe(true);
    expect(shouldPreserveLegacyValue("+86", true)).toBe(false);
  });

  it("splits a matching E.164 phone and leaves legacy/unmatched values intact", () => {
    expect(toPhoneFieldValue("CN", "+8613800138000")).toEqual({
      countryCode: "CN",
      legacyCountryCode: undefined,
      localPhone: "13800138000",
    });
    expect(toPhoneFieldValue("+86", "+8613800138000")).toEqual({
      countryCode: "",
      legacyCountryCode: "+86",
      localPhone: "+8613800138000",
    });
    expect(toPhoneFieldValue("US", "13800138000").localPhone).toBe("13800138000");
  });

  it("handles empty, valid, Dayjs and invalid birthday values", () => {
    expect(toBirthdayFieldValue("").value).toBe("");
    const valid = toBirthdayFieldValue("2024-02-29");
    expect(dayjs.isDayjs(valid.value)).toBe(true);
    expect(valid.legacyRaw).toBeUndefined();
    expect(formatBirthdayForAPI(valid.value)).toBe("2024-02-29");

    const value = dayjs("2024-03-01");
    expect(toBirthdayFieldValue(value).value).toBe(value);
    expect(toBirthdayFieldValue("not-a-date")).toMatchObject({
      value: undefined,
      legacyRaw: "not-a-date",
    });
    expect(formatBirthdayForAPI(undefined)).toBe("");
  });
});

describe("shared profile select options", () => {
  const t = (key: string) => key;

  it("offers the same full language catalog for self-service and admin forms", () => {
    const values = getProfileLanguageOptions(t).map((option) => option.value);
    expect(values).toEqual(["en", "zh-CN", "zh-TW", "ja", "ko", "fr", "de", "es"]);
  });

  it("includes unknown gender so a stored value is never unrepresentable", () => {
    expect(getProfileGenderOptions(t).map((option) => option.value)).toEqual([
      "male",
      "female",
      "other",
      "unknown",
    ]);
  });

  it("appends legacy language values that are absent from the current catalog", () => {
    const options = getProfileLanguageOptions(t);
    const extended = withLegacyProfileOption(options, "zh");
    expect(extended.at(-1)).toEqual({ label: "zh", value: "zh" });
    expect(extended).toHaveLength(options.length + 1);
    // Existing canonical values and empty values do not add duplicates.
    expect(withLegacyProfileOption(options, "zh-CN")).toBe(options);
    expect(withLegacyProfileOption(options, "")).toBe(options);
    expect(withLegacyProfileOption(options, null)).toBe(options);
  });
});
