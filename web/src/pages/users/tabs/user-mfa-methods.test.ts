import { describe, expect, it } from "vitest";
import {
  CONSOLE_ENROLLABLE_MFA_TYPES,
  canonicalMfaMethodType,
  isDestructiveMfaReplacement,
  mfaTypeLabelKey,
  readOrgMfaItems,
  resolveAddableMfaTypes,
} from "./user-mfa-methods";

describe("resolveAddableMfaTypes", () => {
  // 组织管理里配置的 MFA 方法是控制台可注册范围的唯一来源。
  it("keeps org-enabled methods and drops disabled or already-bound ones", () => {
    expect(
      resolveAddableMfaTypes(
        [
          { name: "TOTP", rule: "Required" },
          { name: "SMS", rule: "Optional" },
          { name: "Email", rule: "Disabled" },
        ],
        ["totp"],
      ),
    ).toEqual(["sms"]);
  });

  // 后端把 TOTP 的注册类型记为 app，列表行存的是 totp；两侧必须按同一口径去重。
  it("treats a stored totp row as an already-bound authenticator app", () => {
    expect(resolveAddableMfaTypes([{ name: "TOTP", rule: "Optional" }], ["app"])).toEqual([]);
  });

  it("offers every console type when the org has not configured a method list", () => {
    expect(resolveAddableMfaTypes(undefined, [])).toEqual(CONSOLE_ENROLLABLE_MFA_TYPES);
    expect(resolveAddableMfaTypes([], ["email"])).toEqual(["app", "sms", "radius"]);
  });

  // Push 的服务端注册校验未实现、WebAuthn 走通行密钥分区，两者都不能出现在此。
  it("does not offer methods the console cannot enroll", () => {
    expect(
      resolveAddableMfaTypes(
        [
          { name: "Push", rule: "Required" },
          { name: "WebAuthn", rule: "Required" },
          { name: "RADIUS", rule: "Required" },
        ],
        [],
      ),
    ).toEqual(["radius"]);
  });

  it("ignores an unknown org method name instead of inventing a type", () => {
    expect(resolveAddableMfaTypes([{ name: "Fingerprint", rule: "Required" }], [])).toEqual([]);
  });

  it("tolerates malformed org rows", () => {
    expect(
      resolveAddableMfaTypes(
        [undefined, { name: " sms ", rule: "" }, { rule: "Required" }] as never,
        [],
      ),
    ).toEqual(["sms"]);
  });
});

describe("mfaTypeLabelKey", () => {
  // 键必须落在 resource 命名空间的 user.* 路径下，少一层前缀页面就会把裸键渲染给用户。
  it("maps stored and setup types to resource:user keys", () => {
    expect(mfaTypeLabelKey("radius")).toBe("resource:user.mfaTypeRadius");
    expect(mfaTypeLabelKey("push")).toBe("resource:user.mfaTypePush");
    expect(mfaTypeLabelKey("totp")).toBe("resource:user.mfaTypeTotp");
    expect(mfaTypeLabelKey("APP")).toBe("resource:user.mfaTypeTotp");
  });

  it("returns an empty key for an unlisted type so callers fall back to the raw value", () => {
    expect(mfaTypeLabelKey("passkey")).toBe("");
    expect(mfaTypeLabelKey(undefined)).toBe("");
  });
});

describe("readOrgMfaItems", () => {
  // settings 是后端透传记录：只认 {name, rule} 形状，其余一律视为「未配置」。
  it("reads the mfaItems list out of the organization settings record", () => {
    expect(
      readOrgMfaItems({
        mfaItems: [
          { name: "SMS", rule: "Required" },
          { name: "WebAuthn" },
          null,
          { rule: "Required" },
        ],
      }),
    ).toEqual([
      { name: "SMS", rule: "Required" },
      { name: "WebAuthn", rule: undefined },
      { name: undefined, rule: "Required" },
    ]);
  });

  it("yields an empty list when the org has no settings or a malformed list", () => {
    expect(readOrgMfaItems(undefined)).toEqual([]);
    expect(readOrgMfaItems({})).toEqual([]);
    expect(readOrgMfaItems({ mfaItems: "SMS" })).toEqual([]);
  });
});

describe("canonicalMfaMethodType", () => {
  it("normalizes whitespace, case and the app→totp enrollment alias", () => {
    expect(canonicalMfaMethodType("  TOTP ")).toBe("totp");
    expect(canonicalMfaMethodType("APP")).toBe("totp");
    expect(canonicalMfaMethodType(undefined)).toBe("");
  });
});

describe("isDestructiveMfaReplacement", () => {
  const totp = { methodType: "totp", enabled: true, verified: true };
  const sms = { methodType: "sms", enabled: true, verified: true };

  it("treats removing any current row as destructive, even unverified ones", () => {
    expect(isDestructiveMfaReplacement([totp, sms], [totp])).toBe(true);
    expect(
      isDestructiveMfaReplacement(
        [totp, { methodType: "email", enabled: false, verified: false }],
        [totp],
      ),
    ).toBe(true);
  });

  it("treats disabling an enabled+verified factor as destructive", () => {
    expect(
      isDestructiveMfaReplacement([totp], [{ methodType: "totp", enabled: false, verified: true }]),
    ).toBe(true);
  });

  it("does not gate renames, new enrollments or re-enabling a verified factor", () => {
    // 纯改名：enabled/verified 不变。
    expect(
      isDestructiveMfaReplacement(
        [totp],
        [{ methodType: "totp", enabled: true, verified: true, displayName: "Phone" }],
      ),
    ).toBe(false);
    // 新增因子。
    expect(isDestructiveMfaReplacement([totp], [totp, sms])).toBe(false);
    // 重新启用一个已验证但当前关闭的因子。
    expect(
      isDestructiveMfaReplacement(
        [{ methodType: "sms", enabled: false, verified: true }],
        [{ methodType: "sms", enabled: true, verified: true }],
      ),
    ).toBe(false);
  });

  it("does not treat disabling an unverified/disabled row as destructive", () => {
    expect(
      isDestructiveMfaReplacement(
        [{ methodType: "email", enabled: false, verified: false }],
        [{ methodType: "email", enabled: false, verified: false }],
      ),
    ).toBe(false);
  });

  it("matches the app enrollment alias against the stored totp row", () => {
    // 后端按 ID 优先、canonical methodType 兜底；前端无行 ID，至少保证别名口径一致。
    expect(
      isDestructiveMfaReplacement(
        [{ methodType: "app", enabled: true, verified: true }],
        [{ methodType: "totp", enabled: false, verified: true }],
      ),
    ).toBe(true);
  });
});
