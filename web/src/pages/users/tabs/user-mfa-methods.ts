/**
 * 组织 MFA 方法配置 → 用户可注册因子的映射。
 *
 * 组织管理侧（sections/MfaItemsEditor.tsx）维护的是 `{name, rule}` 列表，
 * name 取值为 SMS / Email / TOTP / RADIUS / Push / WebAuthn；用户详情页只允许
 * 注册后端 setup 流程真正支持的类型，因此这里做一次收口：
 * - TOTP 的后端注册类型是 `app`（`normalizeUserMfaSetupType` 把 app/totp 归一），
 *   列表行回写的却是 `totp`，两侧都归一到 `app` 后才能判断「已绑定」。
 * - 只有 verified 的因子算已绑定：未验证的行必须能重新走注册仪式，否则它会
 *   永远停在「先验证才能启用」的开关上。
 * - Push 的服务端注册校验尚未接线（`pushSetupVerifyFn` 恒返回 422），WebAuthn
 *   走本页的通行密钥分区；两者出现在这里只会让用户点了必失败，故不提供。
 */

export type MfaSetupType = "app" | "email" | "sms" | "radius";
export type OrgMfaItem = { name?: string; rule?: string };

/** 控制台可发起注册仪式的类型；顺序即下拉展示顺序。 */
export const CONSOLE_ENROLLABLE_MFA_TYPES: readonly MfaSetupType[] = [
  "app",
  "email",
  "sms",
  "radius",
];

const ORG_METHOD_TO_SETUP_TYPE: Record<string, MfaSetupType> = {
  TOTP: "app",
  EMAIL: "email",
  SMS: "sms",
  RADIUS: "radius",
};

/** 后端 stored type → setup type：TOTP 行存 `totp`，注册类型叫 `app`。 */
export function toMfaSetupType(methodType: unknown): MfaSetupType | null {
  const normalized = String(methodType ?? "")
    .trim()
    .toLowerCase();
  if (normalized === "totp") return "app";
  return CONSOLE_ENROLLABLE_MFA_TYPES.includes(normalized as MfaSetupType)
    ? (normalized as MfaSetupType)
    : null;
}

/** 展示名走 resource:user.mfaType* 文案键；未登记的类型返回空串由调用方回退。 */
export function mfaTypeLabelKey(methodType: unknown): string {
  const known: Record<string, string> = {
    app: "user.mfaTypeTotp",
    totp: "user.mfaTypeTotp",
    email: "user.mfaTypeEmail",
    sms: "user.mfaTypeSms",
    radius: "user.mfaTypeRadius",
    push: "user.mfaTypePush",
    webauthn: "user.mfaTypeWebauthn",
    recovery: "user.mfaTypeRecovery",
    none: "user.mfaTypeNone",
  };
  const key =
    known[
      String(methodType ?? "")
        .trim()
        .toLowerCase()
    ];
  return key ? `resource:${key}` : "";
}

/**
 * 组织详情的 `settings` 是后端透传记录，`mfaItems` 可能缺失或形状异常；
 * 只有 `{name, rule}` 形状的行才算清单条目，其余（含 null）整体丢弃。
 */
export function readOrgMfaItems(settings: unknown): OrgMfaItem[] {
  const raw = (settings as { mfaItems?: unknown } | null | undefined)?.mfaItems;
  if (!Array.isArray(raw)) return [];
  return raw
    .filter((item): item is Record<string, unknown> => typeof item === "object" && item !== null)
    .map((item) => ({
      name: typeof item.name === "string" ? item.name : undefined,
      rule: typeof item.rule === "string" ? item.rule : undefined,
    }));
}

/** Minimal MFA row shape needed to judge whether a replacement weakens posture. */
export type MfaReplacementMethod = {
  methodType: string;
  enabled: boolean;
  verified?: boolean;
};

/**
 * Canonical stored method type for diffing current vs next rows.
 * Mirrors `normalizeExistingUserMfaMethodType` in the backend app/users
 * package: the TOTP enrollment type `app` is stored on methods as `totp`.
 * Comparison is case-insensitive on the client because every stored value is
 * already normalized server-side; the server re-judges authoritatively.
 */
export function canonicalMfaMethodType(methodType: unknown): string {
  const normalized = String(methodType ?? "")
    .trim()
    .toLowerCase();
  return normalized === "app" ? "totp" : normalized;
}

/**
 * Whether replacing the full MFA method list requires one-time step-up proof.
 *
 * Mirrors `mfaRequiresStepUp` in internal/app/users/mfa_step_up.go:
 *  - removing any method row (the caller omits it from the next list) — destructive;
 *  - turning an existing enabled+verified factor to `enabled:false` — destructive;
 *  - renaming, enrolling a new row, or re-enabling a verified factor — not destructive.
 *
 * The backend enforces this independently; this predicate only drives the UX
 * decision to present the re-authentication modal before issuing the PUT.
 */
export function isDestructiveMfaReplacement(
  current: readonly MfaReplacementMethod[],
  next: readonly MfaReplacementMethod[],
): boolean {
  const nextByType = new Map<string, MfaReplacementMethod>();
  for (const method of next) {
    const key = canonicalMfaMethodType(method.methodType);
    if (key && !nextByType.has(key)) nextByType.set(key, method);
  }
  const nextTypes = new Set<string>(nextByType.keys());

  for (const currentMethod of current) {
    const key = canonicalMfaMethodType(currentMethod.methodType);
    if (!key) continue;
    // Absence from the replacement list is the delete path.
    if (!nextTypes.has(key)) return true;
    // Explicit enabled→false transition for a usable factor is the disable path.
    if (currentMethod.enabled && currentMethod.verified) {
      const replacement = nextByType.get(key);
      if (replacement && !replacement.enabled) return true;
    }
  }
  return false;
}

export function resolveAddableMfaTypes(
  orgItems: readonly OrgMfaItem[] | undefined,
  boundMethodTypes: readonly unknown[],
): MfaSetupType[] {
  const bound = new Set(
    boundMethodTypes.map(toMfaSetupType).filter((type): type is MfaSetupType => type !== null),
  );
  const configured = (orgItems ?? []).filter((item) => Boolean(item?.name?.trim()));

  // 组织配置过方法清单就必须尊重它：清单里只剩 Push / WebAuthn 时结果是空集，
  // 而不是退回全部类型。「没配过」和「配了但都不在此注册」是两种状态。
  const allowed = new Set<MfaSetupType>(
    configured
      .filter(
        (item) =>
          String(item.rule ?? "")
            .trim()
            .toLowerCase() !== "disabled",
      )
      .map((item) => ORG_METHOD_TO_SETUP_TYPE[item.name!.trim().toUpperCase()]),
  );

  return CONSOLE_ENROLLABLE_MFA_TYPES.filter(
    (type) => !bound.has(type) && (configured.length === 0 ? true : allowed.has(type)),
  );
}
