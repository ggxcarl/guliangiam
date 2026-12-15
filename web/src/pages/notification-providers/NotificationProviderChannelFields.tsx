import { Form, Input, Switch } from "antd";
import { useTranslation } from "react-i18next";
import { ConditionalField } from "@/shared/ui/ConditionalField";
import { GlFormRow } from "@/shared/ui/GlForm";

/** Dedicated notification create/edit values owned by channel-specific controls. */
export type NotificationProviderChannelValues = {
  webhookUrl?: string;
  accessToken?: string;
  isEnabled?: boolean;
  corpId?: string;
  agentId?: string;
  appId?: string;
  templateId?: string;
  smtpHost?: string;
  smtpPort?: string;
  fromAddress?: string;
  smtpUsername?: string;
  accessKeyId?: string;
  signName?: string;
  templateCode?: string;
};

/**
 * Channel fields shared by the legacy deep link and the unified create page.
 * Organization/name/type stay in the common basic-information section.
 */
export function NotificationProviderChannelFields() {
  const { t: tc } = useTranslation("common");
  const { t: tr } = useTranslation("resource");

  return (
    <>
      <Form.Item name="webhookUrl">
        <GlFormRow label={tr("notificationProvider.webhookUrl")}>
          <Input placeholder={tr("notificationProvider.webhookUrlPlaceholder")} />
        </GlFormRow>
      </Form.Item>
      <ConditionalField
        dependencies={["providerType"]}
        when={(values) => values.providerType === "wecom_app"}
      >
        <Form.Item
          name="corpId"
          rules={[{ required: true, message: tr("notificationProvider.corpIdRequired") }]}
        >
          <GlFormRow label={tc("corpId", "企业微信 CorpID")} required>
            <Input placeholder="ww1234567890abcdef" />
          </GlFormRow>
        </Form.Item>
        <Form.Item
          name="agentId"
          rules={[{ required: true, message: tr("notificationProvider.agentIdRequired") }]}
        >
          <GlFormRow label={tc("agentId", "企业微信应用 AgentID")} required>
            <Input placeholder="1000002" />
          </GlFormRow>
        </Form.Item>
      </ConditionalField>
      <ConditionalField
        dependencies={["providerType"]}
        when={(values) => values.providerType === "wechat_official"}
      >
        <Form.Item
          name="appId"
          rules={[{ required: true, message: tr("notificationProvider.appIdRequired") }]}
        >
          <GlFormRow label={tc("appId")} required>
            <Input placeholder="wx1234567890abcdef" />
          </GlFormRow>
        </Form.Item>
        <Form.Item
          name="templateId"
          rules={[{ required: true, message: tr("notificationProvider.templateIdRequired") }]}
        >
          <GlFormRow label={tc("templateId")} required>
            <Input placeholder="-abc123..." />
          </GlFormRow>
        </Form.Item>
      </ConditionalField>
      <ConditionalField
        dependencies={["providerType"]}
        when={(values) => values.providerType === "email"}
      >
        <Form.Item
          name="smtpHost"
          rules={[{ required: true, message: tr("notificationProvider.smtpHostRequired") }]}
        >
          <GlFormRow label={tc("smtpHost", "SMTP 服务器")} required>
            <Input placeholder="smtp.example.com" />
          </GlFormRow>
        </Form.Item>
        <Form.Item name="smtpPort">
          <GlFormRow label={tc("smtpPort", "SMTP 端口")}>
            <Input placeholder="587" />
          </GlFormRow>
        </Form.Item>
        <Form.Item
          name="fromAddress"
          rules={[{ required: true, message: tr("notificationProvider.fromAddressRequired") }]}
        >
          <GlFormRow label={tc("fromAddress", "发件人地址")} required>
            <Input placeholder="noreply@example.com" />
          </GlFormRow>
        </Form.Item>
        <Form.Item name="smtpUsername">
          <GlFormRow label={tc("smtpUsername", "SMTP 用户名")}>
            <Input placeholder="noreply@example.com" />
          </GlFormRow>
        </Form.Item>
      </ConditionalField>
      <ConditionalField
        dependencies={["providerType"]}
        when={(values) => values.providerType === "sms"}
      >
        <Form.Item
          name="accessKeyId"
          rules={[{ required: true, message: tr("notificationProvider.accessKeyIdRequired") }]}
        >
          <GlFormRow label={tc("accessKeyId", "AccessKey ID")} required>
            <Input placeholder="LTAI..." />
          </GlFormRow>
        </Form.Item>
        <Form.Item
          name="signName"
          rules={[{ required: true, message: tr("notificationProvider.signNameRequired") }]}
        >
          <GlFormRow label={tc("signName", "短信签名")} required>
            <Input placeholder={tc("signName")} />
          </GlFormRow>
        </Form.Item>
        <Form.Item
          name="templateCode"
          rules={[{ required: true, message: tr("notificationProvider.templateCodeRequired") }]}
        >
          <GlFormRow label={tc("templateCode", "短信模板 Code")} required>
            <Input placeholder="SMS_123456789" />
          </GlFormRow>
        </Form.Item>
      </ConditionalField>
      <Form.Item name="accessToken">
        <GlFormRow
          label={tr("notificationProvider.accessToken")}
          help={tc(
            "notificationProviderSecretHint",
            "密钥字段：SMTP 密码 / 短信 AccessKey Secret / 企业微信应用 Secret 等",
          )}
        >
          <Input.Password placeholder={tc("accessToken")} />
        </GlFormRow>
      </Form.Item>
      <Form.Item name="isEnabled" valuePropName="checked" initialValue={true}>
        <GlFormRow label={tc("isEnabled")} inline>
          <Switch />
        </GlFormRow>
      </Form.Item>
    </>
  );
}
