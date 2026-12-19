import { describe, expect, it } from "vitest";
import {
  canCreateAnyProvider,
  canCreateProviderCategory,
  canDeleteProviderSource,
  canWriteProviderSource,
  firstPermittedCreateCategory,
  resolveProviderCreatePermission,
} from "./provider-source-access";

function checkerFor(actions: string[], resources: string[] = []) {
  const actionSet = new Set(actions);
  const resourceSet = new Set(resources);
  return {
    hasAction: (action: string) => actionSet.has(action),
    hasResource: (resource: string) => resourceSet.size === 0 || resourceSet.has(resource),
  };
}

const ALL_RESOURCES = [
  "providers",
  "captcha-providers",
  "notification-providers",
  "face-id-providers",
];

describe("provider source permission matrix", () => {
  it.each([
    ["unified", "provider:write", "providers"],
    ["captcha", "captcha-provider:write", "captcha-providers"],
    ["notification", "notification-provider:write", "notification-providers"],
    ["face-id", "face-id-provider:write", "face-id-providers"],
  ] as const)("maps %s edit to its dedicated guard", (source, action, resource) => {
    const permission = canWriteProviderSource(checkerFor([action], [resource]), source);
    expect(permission).toBe(true);
    expect(canWriteProviderSource(checkerFor([action], ALL_RESOURCES), source)).toBe(true);
  });

  it.each([
    ["unified", "provider:delete"],
    ["captcha", "captcha-provider:delete"],
    ["notification", "notification-provider:delete"],
    ["face-id", "face-id-provider:delete"],
  ] as const)("maps %s delete to %s", (source, action) => {
    expect(canDeleteProviderSource(checkerFor([action], ALL_RESOURCES), source)).toBe(true);
    expect(canDeleteProviderSource(checkerFor([], ALL_RESOURCES), source)).toBe(false);
  });

  it.each([
    ["unified", "provider:write"],
    ["captcha", "captcha-provider:write"],
    ["notification", "notification-provider:write"],
    ["face-id", "face-id-provider:write"],
  ] as const)(
    "requires the delete action for %s: write alone must not reveal delete (UI-016)",
    (source, action) => {
      expect(canDeleteProviderSource(checkerFor([action], ALL_RESOURCES), source)).toBe(false);
    },
  );

  it("uses the dedicated create guard unless Notification explicitly targets unified Push MFA", () => {
    expect(resolveProviderCreatePermission("Captcha")).toMatchObject({
      action: "captcha-provider:write",
    });
    expect(resolveProviderCreatePermission("FaceId")).toMatchObject({
      action: "face-id-provider:write",
    });
    expect(resolveProviderCreatePermission("FaceId", "unified")).toMatchObject({
      action: "face-id-provider:write",
    });
    expect(resolveProviderCreatePermission("Notification")).toMatchObject({
      action: "notification-provider:write",
    });
    expect(resolveProviderCreatePermission("Notification", "unified")).toMatchObject({
      action: "provider:write",
    });
    expect(resolveProviderCreatePermission("IDVerification")).toMatchObject({
      action: "provider:write",
    });
  });

  it("canCreateAny is true for any one of the four write permissions", () => {
    for (const action of [
      "provider:write",
      "captcha-provider:write",
      "notification-provider:write",
      "face-id-provider:write",
    ]) {
      expect(canCreateAnyProvider(checkerFor([action], ALL_RESOURCES))).toBe(true);
    }
    expect(canCreateAnyProvider(checkerFor([], ALL_RESOURCES))).toBe(false);
  });

  it("chooses a permitted initial category and rejects direct category access", () => {
    const captchaOnly = checkerFor(["captcha-provider:write"], ALL_RESOURCES);
    expect(firstPermittedCreateCategory(captchaOnly)).toEqual({
      category: "Captcha",
      source: "dedicated",
    });
    expect(canCreateProviderCategory(captchaOnly, "Captcha")).toBe(true);
    expect(canCreateProviderCategory(captchaOnly, "Notification")).toBe(false);
    expect(canCreateProviderCategory(captchaOnly, "OAuth")).toBe(false);
  });

  it("prefers unified OAuth for a unified writer and returns null without any create permission", () => {
    expect(firstPermittedCreateCategory(checkerFor(["provider:write"], ALL_RESOURCES))).toEqual({
      category: "OAuth",
      source: "unified",
    });
    expect(firstPermittedCreateCategory(checkerFor([], ALL_RESOURCES))).toBeNull();
    expect(resolveProviderCreatePermission(undefined)).toMatchObject({
      action: "provider:write",
    });
  });
});
