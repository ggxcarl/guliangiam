import { Form, Input, Switch } from "antd";
import { useTranslation } from "react-i18next";
import { GlFormRow } from "@/shared/ui/GlForm";

export const FACE_ID_CREATE_TYPES = [
  { label: "Alibaba Cloud Facebody", value: "aliyun" },
  { label: "Local UniFace", value: "local_uniface" },
];

export type FaceIdProviderCreateValues = {
  accessKeyId?: string;
  accessKeySecret?: string;
  endpoint?: string;
  isEnabled?: boolean;
};

/** Face ID-specific create controls; shared with the unified provider wizard. */
export function FaceIdProviderCreateFields() {
  const { t: tr } = useTranslation("resource");

  return (
    <>
      <Form.Item name="accessKeyId">
        <GlFormRow label="AccessKey ID">
          <Input
            id="face-id-access-key-id"
            placeholder={tr("faceId.accessKeyId", "AccessKey ID")}
          />
        </GlFormRow>
      </Form.Item>
      <Form.Item name="accessKeySecret">
        <GlFormRow label="AccessKey Secret">
          <Input.Password
            id="face-id-access-key-secret"
            placeholder={tr("faceId.accessKeySecret", "AccessKey Secret")}
          />
        </GlFormRow>
      </Form.Item>
      <Form.Item name="endpoint">
        <GlFormRow label={tr("faceId.endpoint", "Endpoint")}>
          <Input
            id="face-id-endpoint"
            placeholder={tr("faceId.endpointPlaceholder", "e.g. facebody.cn-shanghai.aliyuncs.com")}
          />
        </GlFormRow>
      </Form.Item>
      <Form.Item name="isEnabled" valuePropName="checked" initialValue={true}>
        <GlFormRow label={tr("faceId.enabled", "Enabled")} inline>
          <Switch />
        </GlFormRow>
      </Form.Item>
    </>
  );
}
