import dayjs from "dayjs";
import { describe, expect, it } from "vitest";
import {
  formatBirthdayForAPI,
  shouldPreserveLegacyValue,
  toBirthdayFieldValue,
  toCountryFieldValue,
  toPhoneFieldValue,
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
