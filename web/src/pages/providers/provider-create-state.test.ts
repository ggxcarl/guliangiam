import { describe, expect, it } from "vitest";

import { DEDICATED_CHANNEL_FIELDS } from "./provider-create-adapters";
import { buildProviderCategoryReset, CATEGORY_CONFIG_FIELDS } from "./provider-create-state";

describe("buildProviderCategoryReset", () => {
  it.each(CATEGORY_CONFIG_FIELDS)("clears shared stale field %s", (field) => {
    const reset = buildProviderCategoryReset("Captcha", {
      isNew: true,
      canUseDedicatedNotification: true,
    });
    expect(reset[field]).toBe("");
  });

  it.each(DEDICATED_CHANNEL_FIELDS)("clears dedicated stale field %s", (field) => {
    const reset = buildProviderCategoryReset("Captcha", {
      isNew: true,
      canUseDedicatedNotification: true,
    });
    expect(reset[field]).toBe("");
  });

  it("resets collection values and selects the FaceId dedicated type", () => {
    const reset = buildProviderCategoryReset("FaceId", {
      isNew: true,
      canUseDedicatedNotification: true,
    });
    expect(reset.scopes).toEqual([]);
    expect(reset.port).toBe(0);
    expect(reset.providerType).toBe("aliyun");
  });

  it("selects dedicated Notification defaults when permitted", () => {
    const reset = buildProviderCategoryReset("Notification", {
      isNew: true,
      canUseDedicatedNotification: true,
    });
    expect(reset.notificationSource).toBe("dedicated");
    expect(reset.providerType).toBe("email");
  });

  it("falls back to unified Push MFA defaults without dedicated permission", () => {
    const reset = buildProviderCategoryReset("Notification", {
      isNew: true,
      canUseDedicatedNotification: false,
    });
    expect(reset.notificationSource).toBe("unified");
    expect(reset.providerType).toBe("DingTalk");
  });

  it("does not assign create-only source/type defaults while editing", () => {
    const reset = buildProviderCategoryReset("OAuth", {
      isNew: false,
      canUseDedicatedNotification: true,
    });
    expect(reset.notificationSource).toBeUndefined();
    expect(reset.providerType).toBeUndefined();
  });
});
