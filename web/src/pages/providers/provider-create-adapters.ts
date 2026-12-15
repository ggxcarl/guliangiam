import type { ProviderFormValues } from "@/shared/hooks/useProviderDetail";
import { assembleCaptchaConfig } from "@/shared/ui/ProviderFields/captcha-constants";
import { captchaUITypeToKind } from "@/shared/hooks/useProviderCategories";
import type { NotificationProviderChannelValues } from "@/pages/notification-providers/NotificationProviderChannelFields";
import type { FaceIdProviderCreateValues } from "@/pages/face-id-providers/FaceIdProviderCreateFields";

export type ProviderCreateSource = "unified" | "dedicated";

export type UnifiedCreateFormValues = ProviderFormValues &
  NotificationProviderChannelValues &
  FaceIdProviderCreateValues & {
    /** Notification only: dedicated outbound channel vs unified Push MFA row. */
    notificationSource?: ProviderCreateSource;
  };

/**
 * Build the dedicated notification config map. Unlike the edit form's PATCH
 * merge, creation has no native config to preserve and must not leak fields
 * from a previously selected channel into the new provider.
 */
export function buildNotificationCreateConfig(
  providerType: string,
  values: NotificationProviderChannelValues,
): Record<string, unknown> | undefined {
  switch (providerType) {
    case "wecom_app":
      return { corp_id: values.corpId ?? "", agent_id: values.agentId ?? "" };
    case "wechat_official":
      return { app_id: values.appId ?? "", template_id: values.templateId ?? "" };
    case "email":
      return {
        host: values.smtpHost ?? "",
        port: values.smtpPort ?? "",
        from: values.fromAddress ?? "",
        username: values.smtpUsername ?? "",
      };
    case "sms":
      return {
        access_key_id: values.accessKeyId ?? "",
        sign_name: values.signName ?? "",
        template_code: values.templateCode ?? "",
      };
    default:
      return undefined;
  }
}

export type DedicatedCreateRequest =
  | {
      source: "captcha";
      payload: Record<string, unknown>;
    }
  | {
      source: "notification";
      payload: Record<string, unknown>;
    }
  | {
      source: "face-id";
      payload: Record<string, unknown>;
    };

export function buildDedicatedCreateRequest(
  values: UnifiedCreateFormValues,
): DedicatedCreateRequest | null {
  if (values.category === "Captcha") {
    const kind = captchaUITypeToKind(values.providerType);
    return {
      source: "captcha",
      payload: {
        organizationId: values.organizationId,
        name: values.name,
        providerType: kind,
        siteKey: values.clientId || undefined,
        secretKey: values.clientSecret || undefined,
        config: assembleCaptchaConfig(kind, values as unknown as Record<string, unknown>),
        isEnabled: values.state !== "disabled" && values.isEnabled !== false,
      },
    };
  }
  if (values.category === "Notification" && values.notificationSource === "dedicated") {
    return {
      source: "notification",
      payload: {
        organizationId: values.organizationId,
        name: values.name,
        providerType: values.providerType,
        webhookUrl: values.webhookUrl || undefined,
        accessToken: values.accessToken || undefined,
        config: buildNotificationCreateConfig(values.providerType, values),
        isEnabled: values.isEnabled ?? true,
      },
    };
  }
  if (values.category === "FaceId") {
    return {
      source: "face-id",
      payload: {
        organizationId: values.organizationId,
        name: values.name,
        providerType: values.providerType || "aliyun",
        accessKeyId: values.accessKeyId || undefined,
        accessKeySecret: values.accessKeySecret || undefined,
        endpoint: values.endpoint || undefined,
        isEnabled: values.isEnabled ?? true,
      },
    };
  }
  return null;
}

/**
 * Fields owned by dedicated create forms. Switching category/type removes
 * both visible controls and stale store values from subsequent requests.
 */
export const DEDICATED_CHANNEL_FIELDS = [
  "webhookUrl",
  "accessToken",
  "corpId",
  "agentId",
  "appId",
  "templateId",
  "smtpHost",
  "smtpPort",
  "fromAddress",
  "smtpUsername",
  "accessKeyId",
  "signName",
  "templateCode",
  "accessKeySecret",
  "endpoint",
] as const;
