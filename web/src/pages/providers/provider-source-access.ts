import type { UnifiedProviderSource } from "@/shared/api/iam/provider-extended";

export type ProviderPermission = {
  action: string;
  resource: string;
};

export type ProviderCreateCategory = "Captcha" | "Notification" | "FaceId";

export const UNIFIED_PROVIDER_WRITE: ProviderPermission = {
  action: "provider:write",
  resource: "providers",
};

const SOURCE_WRITE: Record<UnifiedProviderSource, ProviderPermission> = {
  unified: UNIFIED_PROVIDER_WRITE,
  captcha: { action: "captcha-provider:write", resource: "captcha-providers" },
  notification: {
    action: "notification-provider:write",
    resource: "notification-providers",
  },
  "face-id": { action: "face-id-provider:write", resource: "face-id-providers" },
};

const SOURCE_DELETE: Record<UnifiedProviderSource, ProviderPermission> = {
  unified: { action: "provider:delete", resource: "providers" },
  // Dedicated DELETE routes are enforced by the PEP with the method-derived
  // delete action (UI-016 L6): an editor holding only :write receives 403
  // while operator (*:delete) and admin succeed. Gate the UI on :delete so
  // users do not see a destructive action the API will reject.
  captcha: { action: "captcha-provider:delete", resource: "captcha-providers" },
  notification: {
    action: "notification-provider:delete",
    resource: "notification-providers",
  },
  "face-id": { action: "face-id-provider:delete", resource: "face-id-providers" },
};

export function providerSourceWritePermission(source: UnifiedProviderSource): ProviderPermission {
  return SOURCE_WRITE[source];
}

export function providerSourceDeletePermission(source: UnifiedProviderSource): ProviderPermission {
  return SOURCE_DELETE[source];
}

type PermissionChecker = {
  hasAction: (action: string) => boolean;
  hasResource: (resource: string) => boolean;
};

export function hasProviderPermission(
  checker: PermissionChecker,
  permission: ProviderPermission,
): boolean {
  return checker.hasAction(permission.action) && checker.hasResource(permission.resource);
}

export function canWriteProviderSource(
  checker: PermissionChecker,
  source: UnifiedProviderSource,
): boolean {
  return hasProviderPermission(checker, providerSourceWritePermission(source));
}

export function canDeleteProviderSource(
  checker: PermissionChecker,
  source: UnifiedProviderSource,
): boolean {
  return hasProviderPermission(checker, providerSourceDeletePermission(source));
}

export type ProviderCreateSource = "unified" | "dedicated";

/**
 * Resolve the write guard for a create URL. `source=unified` is retained for
 * Notification-category rows that back Push MFA; the default Notification
 * create belongs to the dedicated outbound notification console.
 */
export function resolveProviderCreatePermission(
  category: string | null | undefined,
  source?: string | null,
): ProviderPermission {
  if (!category) {
    // The no-category entry chooses the first permitted category in the
    // initialization effect. Content-level checks refine it immediately.
    return UNIFIED_PROVIDER_WRITE;
  }
  if (category === "Captcha") return SOURCE_WRITE.captcha;
  // New FaceId rows always belong to the dedicated API. Historical unified
  // FaceId rows are edited through their own detail routes, not /new.
  if (category === "FaceId") return SOURCE_WRITE["face-id"];
  if (category === "Notification" && source !== "unified") {
    return SOURCE_WRITE.notification;
  }
  return UNIFIED_PROVIDER_WRITE;
}

export function canCreateProviderCategory(
  checker: PermissionChecker,
  category: string | null | undefined,
  source?: string | null,
): boolean {
  return hasProviderPermission(checker, resolveProviderCreatePermission(category, source));
}

export function canCreateUnifiedProvider(checker: PermissionChecker): boolean {
  return hasProviderPermission(checker, UNIFIED_PROVIDER_WRITE);
}

export function canCreateAnyProvider(checker: PermissionChecker): boolean {
  return (
    canCreateUnifiedProvider(checker) ||
    canCreateProviderCategory(checker, "Captcha") ||
    canCreateProviderCategory(checker, "Notification") ||
    canCreateProviderCategory(checker, "Notification", "unified") ||
    canCreateProviderCategory(checker, "FaceId")
  );
}

/** First category for a minimal-permission operator entering /providers/new. */
export function firstPermittedCreateCategory(
  checker: PermissionChecker,
): { category: string; source?: ProviderCreateSource } | null {
  if (canCreateUnifiedProvider(checker)) {
    return { category: "OAuth", source: "unified" };
  }
  for (const category of ["Captcha", "Notification", "FaceId"] as const) {
    if (canCreateProviderCategory(checker, category)) {
      return { category, source: "dedicated" };
    }
  }
  return null;
}
