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
 * 新建态草稿必须按入口隔离。统一新建路由 `/providers/new` 承载所有提供商类别，
 * 若所有深链共用 `providers:new` 一个草稿键，上次编辑 Notification 留下的草稿
 * 会在 FaceId/Captcha 深链硬加载时恢复并覆盖 URL 预置类别。
 *
 * 无 category 的统一入口使用 `new:unified`；显式深链按 category（及 source）
 * 分键，避免 dedicated/unified 通知形态互相污染。
 */
export function providerCreateDraftScope(search: URLSearchParams): string {
  const category = search.get("category");
  if (!category) return "new:unified";
  const source = search.get("source");
  return source ? `new:${category}:${source}` : `new:${category}`;
}

/**
 * 统一新建页的标题必须随当前类别变化。此前固定使用 `provider.newProvider`
 * （“新建 身份提供商”），导致 FaceId/Captcha/Notification 深链与手动切换后
 * 标题仍称“身份提供商”。复用各专用控制台已存在且多语言齐备的标题 key；
 * 其余类别（OAuth/SAML/Email/…）回退到通用 provider.newProvider。
 */
export function providerCreateTitleKey(category: string | undefined | null): string {
  switch (category) {
    case "FaceId":
      return "faceId.newProvider";
    case "Captcha":
      return "captcha.newProvider";
    case "Notification":
      return "notification.newProvider";
    default:
      return "provider.newProvider";
  }
}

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
    // Captcha 类型选项的首项是 UI 值 "Default"（经 captchaUITypeToKind 映射为
    // 后端枚举 "default"）；通用播种的 "Custom" 不在 captchaProviderType 枚举内，
    // 不预置会让默认新建路径提交 422。
    if (category === "Captcha") reset.providerType = "Default";
    if (category === "Notification") {
      reset.providerType = reset.notificationSource === "unified" ? "DingTalk" : "email";
    }
  }
  return reset as ProviderCreateCategoryReset;
}
