import {
  Alert,
  App,
  Button,
  Form,
  Input,
  Modal,
  Popconfirm,
  Select,
  Space,
  Switch,
  Table,
  Tag,
  Tooltip,
  Typography,
} from "antd";
import { DeleteOutlined, EditOutlined } from "@ant-design/icons";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { FormSection } from "@/shared/ui/FormSection";
import { StepUpConfirmModal } from "@/shared/ui/StepUpConfirmModal";
import WebAuthnCredentialsTab from "./WebAuthnCredentialsTab";
import { listUserTrustedDevices, revokeUserTrustedDevice } from "@/shared/api/iam/user";
import { serverErrorMessage } from "@/shared/lib/server-error";
import { formatDateTime } from "./types";
import {
  isDestructiveMfaReplacement,
  mfaTypeLabelKey,
  resolveAddableMfaTypes,
} from "./user-mfa-methods";
import type { MfaSetupType, OrgMfaItem } from "./user-mfa-methods";
import type { UserDetail } from "./types";
import type { TrustedDeviceItem, UserMfaMethod } from "@/shared/api/iam/user";

export type UserMfaUpdateItem = {
  methodType: string;
  enabled: boolean;
  displayName?: string;
};

interface UserMfaTabProps {
  user: UserDetail | undefined;
  /**
   * Full replacement list. Destructive changes (remove/disable a verified
   * factor) are only emitted after the step-up modal completes, carrying the
   * one-time consumed challengeId as the second argument.
   */
  onUpdateMfaMethods: (methods: UserMfaUpdateItem[], stepUpChallengeId?: string) => void;
  onSetPreferredMfa: (mfaType: string) => void;
  /** users:write：无写权限时所有写入口只读化，而不是等后端 403。 */
  canWrite?: boolean;
  /** MFA 方法替换请求进行中：禁用所有开关，避免基于旧快照的快速连点丢失上一次修改。 */
  mfaPending?: boolean;
  /** 组织管理侧配置的 MFA 方法（organization.settings.mfaItems）：可注册类型的唯一来源。 */
  organizationMethods?: readonly OrgMfaItem[];
  /** 选定类型后进入注册仪式；路由由页面编排，本组件只负责取值。 */
  onAddMfaMethod?: (mfaType: MfaSetupType) => void;
}

export default function UserMfaTab({
  user,
  onUpdateMfaMethods,
  onSetPreferredMfa,
  canWrite = true,
  mfaPending = false,
  organizationMethods,
  onAddMfaMethod,
}: UserMfaTabProps) {
  const { t } = useTranslation();
  const [renameTarget, setRenameTarget] = useState<UserMfaMethod | null>(null);
  const [renameForm] = Form.useForm<{ displayName: string }>();
  const [addType, setAddType] = useState<MfaSetupType | null>(null);
  // Pending destructive replacement awaiting a completed step-up ceremony.
  const [stepUpPending, setStepUpPending] = useState<{ methods: UserMfaUpdateItem[] } | null>(null);

  // Single exit for every MFA replacement: non-destructive edits (rename,
  // re-enable) go straight through; removals/disables of verified factors must
  // pass the one-time step-up modal before the PUT is issued.
  const commitMethods = (methods: UserMfaUpdateItem[]) => {
    const current = user?.mfaMethods ?? [];
    if (user?.id && isDestructiveMfaReplacement(current, methods)) {
      setStepUpPending({ methods });
      return;
    }
    onUpdateMfaMethods(methods);
  };

  // 首选因子只能从「已启用且已验证」的方法中选择；后端同样拒绝其它类型。
  const verifiedMethods = (user?.mfaMethods ?? []).filter((m) => m.enabled && m.verified);
  // 选项直接来自已验证的行，而不是硬编码类型表：后端按 methodType 原值比对
  // （internal/app/users/update_preferred_mfa.go），漏掉的类型（如 radius）会让
  // 已绑定的因子永远无法被设为首选。
  const preferredOptions = Array.from(
    new Set(verifiedMethods.map((m) => String(m.methodType ?? ""))),
  )
    .filter(Boolean)
    .map((methodType) => {
      const labelKey = mfaTypeLabelKey(methodType);
      return { value: methodType, label: labelKey ? t(labelKey) : methodType };
    });

  // 未验证的因子不算已绑定：只有重走注册仪式才能把它救活。
  const addableTypes = resolveAddableMfaTypes(
    organizationMethods,
    (user?.mfaMethods ?? []).filter((m) => m.verified).map((m) => m.methodType),
  );
  const addOptions = addableTypes.map((value) => {
    const labelKey = mfaTypeLabelKey(value);
    return { value, label: labelKey ? t(labelKey) : value };
  });

  const typeLabel = (methodType: string) => {
    const labelKey = mfaTypeLabelKey(methodType);
    return labelKey ? t(labelKey) : methodType;
  };

  const submitRename = async () => {
    const values = await renameForm.validateFields();
    const methods = (user?.mfaMethods ?? []).map((m: UserMfaMethod) => ({
      methodType: m.methodType,
      enabled: m.enabled,
      displayName: m.methodType === renameTarget?.methodType ? values.displayName : m.displayName,
    }));
    commitMethods(methods);
    setRenameTarget(null);
  };

  return (
    <Space orientation="vertical" style={{ width: "100%" }} size="large">
      {/* ─── 1. MFA 方法配置 ─── */}
      <FormSection
        title={t("resource:user.mfaSection")}
        extra={
          <Space>
            <Typography.Text type="secondary">{t("resource:user.preferredMfa")}:</Typography.Text>
            <Select
              value={user?.preferredMfaType || undefined}
              options={preferredOptions}
              aria-label={t("resource:user.preferredMfa")}
              placeholder={t("resource:user.mfaPreferredUnavailable")}
              size="small"
              style={{ width: 160 }}
              disabled={!canWrite || mfaPending || preferredOptions.length === 0}
              onChange={(value) => onSetPreferredMfa(value)}
            />
          </Space>
        }
      >
        <Table
          dataSource={(user?.mfaMethods ?? []).map((m: UserMfaMethod, i: number) => ({
            ...m,
            _idx: i,
          }))}
          columns={[
            {
              title: t("resource:user.mfaType", "Type"),
              dataIndex: "methodType",
              key: "methodType",
              render: (v: string) => typeLabel(v),
            },
            {
              title: t("enabled", "Enabled"),
              dataIndex: "enabled",
              key: "enabled",
              render: (v: boolean, record: UserMfaMethod) => (
                <Tooltip
                  title={!record.verified && !v ? t("resource:user.mfaVerifyFirst") : undefined}
                >
                  <Switch
                    size="small"
                    checked={v}
                    disabled={!canWrite || mfaPending || (!record.verified && !v)}
                    onChange={(checked) => {
                      // 按 methodType 定位目标行，避免依赖表格渲染索引。
                      const targetType = record.methodType;
                      const methods = (user?.mfaMethods ?? []).map((m: UserMfaMethod) => ({
                        methodType: m.methodType,
                        enabled: m.methodType === targetType ? checked : m.enabled,
                        displayName: m.displayName,
                      }));
                      commitMethods(methods);
                    }}
                  />
                </Tooltip>
              ),
            },
            {
              title: t("verified", "Verified"),
              dataIndex: "verified",
              key: "verified",
              render: (v: boolean) =>
                v ? <Tag color="green">{t("yes")}</Tag> : <Tag>{t("no")}</Tag>,
            },
            { title: t("displayName"), dataIndex: "displayName", key: "displayName" },
            {
              title: "",
              key: "edit",
              width: 64,
              render: (_: unknown, record: UserMfaMethod) =>
                canWrite ? (
                  <Tooltip title={t("common:edit", { defaultValue: "Edit" })}>
                    <Button
                      type="text"
                      size="small"
                      icon={<EditOutlined />}
                      disabled={mfaPending}
                      onClick={() => {
                        renameForm.setFieldsValue({
                          displayName: record.displayName ?? record.methodType,
                        });
                        setRenameTarget(record);
                      }}
                    />
                  </Tooltip>
                ) : null,
            },
            {
              title: "",
              key: "delete",
              width: 64,
              render: (_: unknown, record: UserMfaMethod) =>
                canWrite ? (
                  <Popconfirm
                    title={t("resource:user.mfaDeleteConfirm")}
                    okButtonProps={{ danger: true }}
                    disabled={mfaPending}
                    onConfirm={() =>
                      commitMethods(
                        (user?.mfaMethods ?? [])
                          .filter((m: UserMfaMethod) => m.methodType !== record.methodType)
                          .map((m: UserMfaMethod) => ({
                            methodType: m.methodType,
                            enabled: m.enabled,
                            displayName: m.displayName,
                          })),
                      )
                    }
                  >
                    <Tooltip title={t("resource:user.deleteMfaMethod")}>
                      <Button
                        type="text"
                        size="small"
                        danger
                        aria-label={`${t("resource:user.deleteMfaMethod")} ${String(record.methodType ?? "")}`}
                        disabled={mfaPending}
                        icon={<DeleteOutlined />}
                      />
                    </Tooltip>
                  </Popconfirm>
                ) : null,
            },
            {
              title: t("resource:user.lastUsed", "Last Used"),
              dataIndex: "lastUsedAt",
              key: "lastUsedAt",
              render: (v: string) => formatDateTime(v),
            },
            {
              title: "",
              key: "preferred",
              width: 100,
              render: (_: unknown, record: UserMfaMethod) => (
                <Button
                  size="small"
                  type={user?.preferredMfaType === record.methodType ? "primary" : "default"}
                  disabled={!canWrite || mfaPending || !record.enabled || !record.verified}
                  onClick={() => onSetPreferredMfa(String(record.methodType))}
                >
                  {t("resource:user.setPreferred", "Set Preferred")}
                </Button>
              ),
            },
          ]}
          pagination={false}
          size="small"
          rowKey="_idx"
        />
        {/* 因子必须先经注册仪式验证，直接往列表里加一行会被后端 422 拒绝；
            可注册范围由组织管理的 MFA 方法清单给出，这里只选类型并交页面跳转。 */}
        {onAddMfaMethod && addOptions.length > 0 ? (
          <Space wrap style={{ marginTop: 12 }}>
            <Select
              aria-label={t("resource:user.addMfaMethodLabel")}
              placeholder={t("resource:user.addMfaMethodLabel")}
              value={addType ?? undefined}
              options={addOptions}
              size="small"
              style={{ width: 180 }}
              disabled={!canWrite || mfaPending}
              onChange={(value) => setAddType(value as MfaSetupType)}
            />
            <Button
              size="small"
              type="primary"
              disabled={!canWrite || mfaPending || !addType}
              onClick={() => addType && onAddMfaMethod(addType)}
            >
              {t("resource:user.addMfaMethod")}
            </Button>
          </Space>
        ) : (
          <Typography.Text type="secondary" style={{ display: "block", marginTop: 12 }}>
            {t("resource:user.mfaNoAddableMethod")}
          </Typography.Text>
        )}
      </FormSection>

      {/* ─── 2. 通行密钥 / WebAuthn ─── */}
      <FormSection title={t("resource:user.webauthnCredentials", "Passkeys / WebAuthn")}>
        {user?.id ? (
          <WebAuthnCredentialsTab userId={user.id} organizationId={user.organizationId} />
        ) : (
          <Typography.Text type="secondary">
            {t("resource:user.noWebauthn", "No WebAuthn credentials registered")}
          </Typography.Text>
        )}
      </FormSection>

      {/* ─── 3. 受信设备 ─── */}
      <TrustedDevicesFormSection
        userId={user?.id}
        organizationId={user?.organizationId}
        canWrite={canWrite}
      />

      {/* ─── 重命名 Modal ─── */}
      <Modal
        forceRender
        open={!!renameTarget}
        title={t("resource:user.editMfaDisplayName", "Edit MFA display name")}
        onCancel={() => setRenameTarget(null)}
        onOk={submitRename}
        confirmLoading={mfaPending}
        okText={t("common:save", { defaultValue: "Save" })}
        cancelText={t("common:cancel", { defaultValue: "Cancel" })}
      >
        <Form form={renameForm} layout="vertical">
          <Form.Item
            label={t("displayName", { defaultValue: "Display name" })}
            name="displayName"
            rules={[{ required: true, whitespace: true }]}
          >
            <Input />
          </Form.Item>
        </Form>
      </Modal>

      {/* ─── 破坏性 MFA 变更的一次性 step-up 确认 ─── */}
      <StepUpConfirmModal
        open={!!stepUpPending}
        targetUserId={user?.id ?? ""}
        onCancel={() => setStepUpPending(null)}
        onConfirmed={(challengeId) => {
          if (stepUpPending) onUpdateMfaMethods(stepUpPending.methods, challengeId);
          setStepUpPending(null);
        }}
      />
    </Space>
  );
}

/**
 * 受信设备列表与撤销（FormSection 版本）。
 *
 * 数据源 GET /users/{id}/trusted-devices，撤销 DELETE 同源；
 * 撤销后下一次登录该设备不再跳过 MFA（登录流程每次从库读取受信设备，不受 principal 缓存影响）。
 */
function TrustedDevicesFormSection({
  userId,
  organizationId,
  canWrite,
}: {
  userId?: string;
  organizationId?: string;
  canWrite: boolean;
}) {
  const { t } = useTranslation();
  const { message } = App.useApp();
  const queryClient = useQueryClient();
  const queryKey = ["user", userId, "trusted-devices"] as const;
  const { data, isLoading, isError, error } = useQuery({
    queryKey,
    // 详情级端点要求可信租户：跨组织查看用户时必须显式携带所属组织。
    queryFn: () => listUserTrustedDevices(userId!, organizationId),
    enabled: !!userId,
  });
  const revoke = useMutation({
    mutationFn: (deviceId: string) => revokeUserTrustedDevice(userId!, deviceId, organizationId),
    onSuccess: () => {
      message.success(t("resource:user.trustedDeviceRevoked", "Trusted device revoked"));
      queryClient.invalidateQueries({ queryKey });
    },
    onError: (err) => message.error(serverErrorMessage(err, t, "common:loadFailed")),
  });

  return (
    <FormSection title={t("resource:user.trustedDevices", "Trusted Devices")}>
      {isError ? (
        <Alert type="error" showIcon title={serverErrorMessage(error, t, "common:loadFailed")} />
      ) : (
        <Table
          dataSource={data ?? []}
          loading={isLoading}
          rowKey="id"
          size="small"
          pagination={false}
          locale={{ emptyText: t("resource:user.noTrustedDevices", "No trusted devices") }}
          columns={[
            { title: "ID", dataIndex: "id", key: "id", ellipsis: true },
            {
              title: t("resource:user.trustedDeviceStatus", "Status"),
              dataIndex: "status",
              key: "status",
              render: (value: string) => (
                <Tag color={value === "active" ? "green" : value === "revoked" ? "red" : "default"}>
                  {value === "active"
                    ? t("resource:user.trustedDeviceStatusActive", "Active")
                    : value === "revoked"
                      ? t("resource:user.trustedDeviceStatusRevoked", "Revoked")
                      : t("resource:user.trustedDeviceStatusExpired", "Expired")}
                </Tag>
              ),
            },
            {
              title: t("resource:user.trustedDeviceLastSeen", "Last Seen"),
              dataIndex: "lastSeenAt",
              key: "lastSeenAt",
              render: (value: string) => formatDateTime(value),
            },
            {
              title: t("resource:user.trustedDeviceExpiresAt", "Expires At"),
              dataIndex: "expiresAt",
              key: "expiresAt",
              render: (value: string) => formatDateTime(value),
            },
            {
              title: "",
              key: "actions",
              width: 100,
              render: (_: unknown, record: TrustedDeviceItem) =>
                canWrite && record.status === "active" ? (
                  <Popconfirm
                    title={t(
                      "resource:user.trustedDeviceRevokeConfirm",
                      "Revoke this trusted device?",
                    )}
                    onConfirm={() => revoke.mutate(record.id)}
                  >
                    <Button
                      size="small"
                      danger
                      loading={revoke.isPending && revoke.variables === record.id}
                    >
                      {t("resource:user.trustedDeviceRevoke", "Revoke")}
                    </Button>
                  </Popconfirm>
                ) : null,
            },
          ]}
        />
      )}
    </FormSection>
  );
}
