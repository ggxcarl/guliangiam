import { DEDICATED_CHANNEL_FIELDS } from "./provider-create-adapters";

/**
 * Fields shared by several provider categories. Switching category must clear
 * values left by the previous dynamic form before a full-store submit.
 */
export const CATEGORY_CONFIG_FIELDS = [
  "subType",
  "method",
  "clientId",
  "clientSecret",
  "clientId2",
  "clientSecret2",
  "authUrl",
  "tokenUrl",
  "userInfoUrl",
  "callbackUrl",
  "signingAlg",
  "idpEntityId",
  "ssoUrl",
  "sloUrl",
  "metadata",
  "issuerUrl",
  "region",
  "host",
  "databaseType",
  "template",
  "customApi",
  "customHeader",
  "customBody",
  "admin",
  "password",
  "appId",
  "agentId",
  "contentType",
  "sender",
  "receiver",
  "providerUrl",
  "userMapping",
  "idvSceneId",
] as const;

export type ProviderCreateCategoryReset = Record<string, unknown> & {
  providerType: undefined;
  scopes: string[];
  port: number;
};

/**
 * Cross-category fields are not unmounted consistently by every dynamic
 * provider field. Clear the complete stale-value whitelist before rendering
 * the next category so getFieldsValue(true) cannot submit another category's
 * credentials or endpoint configuration.
 */
export function buildProviderCategoryReset(
  category: string,
  options: { isNew: boolean; canUseDedicatedNotification: boolean },
): ProviderCreateCategoryReset {
  const reset: Record<string, unknown> = { providerType: undefined };
  for (const field of CATEGORY_CONFIG_FIELDS) reset[field] = "";
  for (const field of DEDICATED_CHANNEL_FIELDS) reset[field] = "";
  reset.scopes = [];
  reset.port = 0;

  if (options.isNew) {
    reset.notificationSource =
      category === "Notification" && !options.canUseDedicatedNotification ? "unified" : "dedicated";
    if (category === "FaceId") reset.providerType = "aliyun";
    if (category === "Notification") {
      reset.providerType = reset.notificationSource === "unified" ? "DingTalk" : "email";
    }
  }
  return reset as ProviderCreateCategoryReset;
}
