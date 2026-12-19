import { useState } from "react";
import {
  Alert,
  App,
  Button,
  Input,
  Modal,
  Popconfirm,
  Space,
  Switch,
  Table,
  Tag,
  Typography,
} from "antd";
import { MobileOutlined, SafetyCertificateOutlined } from "@ant-design/icons";
import { QRCodeSVG } from "qrcode.react";
import { useTranslation } from "react-i18next";
import type { UseMutationResult } from "@tanstack/react-query";
import type {
  InitiateUserMfaSetupPayload,
  UserMfaMethod,
  UserMfaSetupInitiateResult,
} from "@/shared/api/iam/user-types";
import { FormSection } from "@/shared/ui/FormSection";
import { ProviderSelect } from "@/shared/ui/ProviderSelect";
import { StepUpConfirmModal } from "@/shared/ui/StepUpConfirmModal";

export type MfaDisableVariables = { methodType: string; stepUpChallengeId?: string };

type AccountMfaSectionProps = {
  mfaMethods: UserMfaMethod[];
  preferredMfa: string | undefined;
  /** Current account id; binds the step-up scope to this account. */
  userId?: string;
  radiusProviderOptions?: { id: string; displayName: string }[];
  radiusProvidersLoading?: boolean;
  mfaSetupMutation: UseMutationResult<
    UserMfaSetupInitiateResult,
    Error,
    InitiateUserMfaSetupPayload
  >;
  mfaVerifyMutation: UseMutationResult<
    void,
    Error,
    { mfaType: string; passcode: string; secret?: string; dest?: string }
  >;
  mfaEnableMutation: UseMutationResult<
    void,
    Error,
    { mfaType: string; secret?: string; dest?: string; passcode: string; recoveryCodes: string[] }
  >;
  mfaDisableMutation: UseMutationResult<void, Error, MfaDisableVariables>;
  setPreferredMfaMutation: UseMutationResult<void, Error, string>;
};

type SetupStep = "configure" | "scan" | "verify" | "recovery";

/** TOTP 绑定弹窗内容 — 扫码阶段 */
function renderScanStep({
  url,
  secret,
  scanLabel,
  secretLabel,
}: {
  url: string;
  secret?: string;
  scanLabel: string;
  secretLabel: string;
}) {
  return (
    <div style={{ textAlign: "center" }}>
      <Typography.Paragraph>{scanLabel}</Typography.Paragraph>
      <div
        style={{
          display: "inline-block",
          padding: 16,
          background: "#fff",
          border: "1px solid #f0f0f0",
          borderRadius: 8,
        }}
      >
        <QRCodeSVG value={url} size={200} title={scanLabel} />
      </div>
      <Typography.Paragraph style={{ marginTop: 12 }}>
        <Typography.Text type="secondary">{secretLabel}</Typography.Text>
      </Typography.Paragraph>
      <Typography.Text copyable code>
        {secret ?? ""}
      </Typography.Text>
    </div>
  );
}

export function AccountMfaSection({
  mfaMethods,
  preferredMfa,
  userId,
  radiusProviderOptions = [],
  radiusProvidersLoading = false,
  mfaSetupMutation,
  mfaVerifyMutation,
  mfaEnableMutation,
  mfaDisableMutation,
  setPreferredMfaMutation,
}: AccountMfaSectionProps) {
  const { t } = useTranslation("resource");
  const { t: tc } = useTranslation("common");
  const { modal } = App.useApp();

  // When set, the step-up modal is gating the removal of this method type.
  const [stepUpMethod, setStepUpMethod] = useState<string | null>(null);

  const [setupOpen, setSetupOpen] = useState(false);
  const [setupStep, setSetupStep] = useState<SetupStep>("scan");
  const [setupType, setSetupType] = useState<"totp" | "radius">("totp");
  const [radiusProviderId, setRadiusProviderId] = useState<string>();
  const [radiusUsername, setRadiusUsername] = useState("");
  const [radiusFormErrors, setRadiusFormErrors] = useState<{
    providerId?: string;
    username?: string;
  }>({});
  const [initiated, setInitiated] = useState<UserMfaSetupInitiateResult | null>(null);
  const [passcode, setPasscode] = useState("");
  const [verifyError, setVerifyError] = useState<string | null>(null);

  const resetSetupState = () => {
    setPasscode("");
    setVerifyError(null);
    setInitiated(null);
    setRadiusProviderId(undefined);
    setRadiusUsername("");
    setRadiusFormErrors({});
  };

  const handleSetupTotp = () => {
    resetSetupState();
    setSetupType("totp");
    setSetupStep("scan");
    setSetupOpen(true);
    mfaSetupMutation.mutate(
      { mfaType: "totp" },
      {
        onSuccess: (data) => {
          if (data?.url) setInitiated(data);
        },
      },
    );
  };

  const handleSetupRadius = () => {
    resetSetupState();
    setSetupType("radius");
    setSetupStep("configure");
    setSetupOpen(true);
  };

  const handleInitiateRadius = () => {
    const providerId = radiusProviderId?.trim();
    const username = radiusUsername.trim();
    const errors = {
      ...(!providerId ? { providerId: tc("required") } : {}),
      ...(!username ? { username: tc("required") } : {}),
    };
    setRadiusFormErrors(errors);
    if (!providerId || !username) return;
    setRadiusUsername(username);
    mfaSetupMutation.mutate(
      { mfaType: "radius", providerId },
      {
        onSuccess: (data) => {
          setInitiated(data);
          setSetupStep("verify");
        },
        onError: () => setSetupStep("configure"),
      },
    );
  };

  const handleVerify = () => {
    const submittedPasscode = setupType === "radius" ? passcode : passcode.trim();
    if (!submittedPasscode) {
      setVerifyError(t("account.mfaEnterCode"));
      return;
    }
    setVerifyError(null);
    mfaVerifyMutation.mutate(
      {
        mfaType: setupType,
        passcode: submittedPasscode,
        secret: initiated?.secret,
        ...(setupType === "radius" ? { dest: radiusUsername } : {}),
      },
      {
        onSuccess: () => {
          setSetupStep("recovery");
        },
        onError: () => {
          // error message already shown by mutation onError; keep modal open for retry
        },
      },
    );
  };

  const handleEnable = () => {
    const submittedPasscode = setupType === "radius" ? passcode : passcode.trim();
    if (!submittedPasscode) {
      setVerifyError(t("account.mfaEnterCode"));
      return;
    }
    setVerifyError(null);
    mfaEnableMutation.mutate(
      {
        mfaType: setupType,
        secret: initiated?.secret,
        ...(setupType === "radius" ? { dest: radiusUsername } : {}),
        passcode: submittedPasscode,
        recoveryCodes: initiated?.recoveryCodes ?? [],
      },
      {
        onSuccess: () => {
          setSetupOpen(false);
          setInitiated(null);
          setPasscode("");
        },
      },
    );
  };

  const handleCloseSetup = () => {
    if (mfaSetupMutation.isPending || mfaVerifyMutation.isPending || mfaEnableMutation.isPending)
      return;
    setSetupOpen(false);
    resetSetupState();
  };

  return (
    <FormSection title={t("account.mfaSection")}>
      {mfaMethods.length === 0 ? (
        <Alert type="info" title={t("account.noMfaEnabled")} />
      ) : (
        <Table
          size="small"
          pagination={false}
          dataSource={mfaMethods.map((m, i: number) => ({ key: i, ...m }))}
          columns={[
            {
              title: t("account.mfaType"),
              dataIndex: "methodType",
              render: (v: string) => <Tag icon={<SafetyCertificateOutlined />}>{v}</Tag>,
            },
            {
              title: t("account.mfaEnabled"),
              dataIndex: "enabled",
              render: (v: boolean, record: UserMfaMethod) => (
                <Switch
                  size="small"
                  checked={v}
                  onChange={(checked) => {
                    if (checked) {
                      // 仅对已支持绑定引导的方法重新 enrol，其他方法不得误入 TOTP。
                      if (record.methodType === "radius") {
                        handleSetupRadius();
                      } else if (record.methodType === "totp") {
                        handleSetupTotp();
                      }
                    } else {
                      // 关闭方向与 Actions 列的 Popconfirm 一致：先二次确认，
                      // 再通过一次性 step-up 重新认证，避免开关绕过确认与 AAL 要求。
                      modal.confirm({
                        title: t("common:disableMfaConfirm"),
                        okText: t("account.disable"),
                        cancelText: t("common:cancel"),
                        okButtonProps: { danger: true },
                        onOk: () => setStepUpMethod(record.methodType),
                      });
                    }
                  }}
                />
              ),
            },
            {
              title: t("account.mfaPreferred"),
              dataIndex: "methodType",
              render: (v: string) => (
                <Switch
                  size="small"
                  checked={v === preferredMfa}
                  onChange={(checked) => {
                    if (checked) {
                      setPreferredMfaMutation.mutate(v);
                    }
                    // 取消 preferred：后端需支持清空，这里暂不允许取消
                    // （preferred 必须指向一个已启用的方法）
                  }}
                />
              ),
            },
            {
              title: t("account.mfaActions"),
              dataIndex: "methodType",
              render: (v: string) => (
                <Popconfirm
                  title={t("common:disableMfaConfirm")}
                  onConfirm={() => setStepUpMethod(v)}
                  okText={t("account.disable")}
                  cancelText={t("common:cancel")}
                >
                  <Button size="small" danger loading={mfaDisableMutation.isPending}>
                    {t("account.disable")}
                  </Button>
                </Popconfirm>
              ),
            },
          ]}
        />
      )}
      <Space style={{ marginTop: 12 }}>
        <Button
          icon={<MobileOutlined />}
          onClick={handleSetupTotp}
          loading={mfaSetupMutation.isPending}
        >
          {t("account.setupTotp")}
        </Button>
        <Button icon={<SafetyCertificateOutlined />} onClick={handleSetupRadius}>
          {t("account.setupRadius")}
        </Button>
      </Space>

      <Modal
        title={t("account.mfaSetupTitle")}
        open={setupOpen}
        onCancel={handleCloseSetup}
        footer={null}
        width={480}
        mask={{ closable: false }}
        destroyOnHidden
      >
        {setupStep === "configure" ? (
          <Space orientation="vertical" style={{ width: "100%" }} size={16}>
            <div>
              <Typography.Paragraph style={{ marginBottom: 8 }}>
                <Typography.Text id="account-radius-provider-label">
                  {t("account.radiusProvider")}
                </Typography.Text>
              </Typography.Paragraph>
              <ProviderSelect
                aria-labelledby="account-radius-provider-label"
                providers={radiusProviderOptions}
                loading={radiusProvidersLoading}
                value={radiusProviderId}
                onChange={(value) => {
                  setRadiusProviderId(Array.isArray(value) ? value[0] : value);
                  setRadiusFormErrors((current) => ({ ...current, providerId: undefined }));
                }}
                placeholder={t("account.radiusProvider")}
                style={{ width: "100%" }}
              />
              {radiusFormErrors.providerId ? (
                <Typography.Text type="danger">{radiusFormErrors.providerId}</Typography.Text>
              ) : null}
            </div>
            <div>
              <Typography.Paragraph style={{ marginBottom: 8 }}>
                <Typography.Text id="account-radius-username-label">
                  {t("account.radiusUsername")}
                </Typography.Text>
              </Typography.Paragraph>
              <Input
                aria-labelledby="account-radius-username-label"
                placeholder={t("account.radiusUsername")}
                value={radiusUsername}
                status={radiusFormErrors.username ? "error" : undefined}
                onChange={(event) => {
                  setRadiusUsername(event.target.value);
                  setRadiusFormErrors((current) => ({ ...current, username: undefined }));
                }}
              />
              {radiusFormErrors.username ? (
                <Typography.Text type="danger">{radiusFormErrors.username}</Typography.Text>
              ) : null}
            </div>
            <Button
              type="primary"
              block
              loading={mfaSetupMutation.isPending}
              onClick={handleInitiateRadius}
            >
              {t("account.mfaNext")}
            </Button>
          </Space>
        ) : setupStep === "scan" && initiated?.url ? (
          renderScanStep({
            url: initiated.url,
            secret: initiated.secret,
            scanLabel: t("account.mfaScanQRCode"),
            secretLabel: t("account.mfaSecretLabel"),
          })
        ) : setupStep === "scan" ? (
          <div style={{ textAlign: "center", padding: "40px 0" }}>{t("account.mfaPreparing")}</div>
        ) : null}

        {setupStep === "verify" && (
          <Space orientation="vertical" style={{ width: "100%" }} size={16}>
            <Typography.Paragraph>{t("account.mfaEnterCode")}</Typography.Paragraph>
            <Input
              size="large"
              placeholder={setupType === "totp" ? "000000" : t("account.radiusPassword")}
              type={setupType === "totp" ? "text" : "password"}
              value={passcode}
              maxLength={setupType === "totp" ? 6 : undefined}
              inputMode={setupType === "totp" ? "numeric" : undefined}
              onChange={(e) => setPasscode(e.target.value)}
              onPressEnter={handleVerify}
              style={
                setupType === "totp"
                  ? { textAlign: "center", fontSize: 24, letterSpacing: 8 }
                  : undefined
              }
            />
            {verifyError ? <Typography.Text type="danger">{verifyError}</Typography.Text> : null}
            <Button
              type="primary"
              block
              loading={mfaVerifyMutation.isPending}
              onClick={handleVerify}
            >
              {t("account.mfaVerify")}
            </Button>
          </Space>
        )}

        {setupStep === "recovery" && (
          <Space orientation="vertical" style={{ width: "100%" }} size={16}>
            <Alert
              type="success"
              showIcon
              title={t("account.mfaRecoveryCodes")}
              description={t("account.mfaRecoveryCodesDesc")}
            />
            <div
              style={{
                background: "#f6f6f6",
                padding: 12,
                borderRadius: 6,
                fontFamily: "monospace",
                fontSize: 13,
                lineHeight: 1.8,
              }}
            >
              {(initiated?.recoveryCodes ?? []).map((code) => (
                <div key={code}>{code}</div>
              ))}
            </div>
            <Typography.Text copyable>
              {(initiated?.recoveryCodes ?? []).join("\n")}
            </Typography.Text>
            <Typography.Paragraph style={{ marginBottom: 0 }}>
              {t("account.mfaEnterCode")}
            </Typography.Paragraph>
            <Input
              size="large"
              placeholder={setupType === "totp" ? "000000" : t("account.radiusPassword")}
              type={setupType === "totp" ? "text" : "password"}
              value={passcode}
              maxLength={setupType === "totp" ? 6 : undefined}
              inputMode={setupType === "totp" ? "numeric" : undefined}
              onChange={(e) => setPasscode(e.target.value)}
              onPressEnter={handleEnable}
              style={
                setupType === "totp"
                  ? { textAlign: "center", fontSize: 24, letterSpacing: 8 }
                  : undefined
              }
            />
            {verifyError ? <Typography.Text type="danger">{verifyError}</Typography.Text> : null}
            <Button
              type="primary"
              block
              loading={mfaEnableMutation.isPending}
              onClick={handleEnable}
            >
              {t("account.mfaEnable")}
            </Button>
          </Space>
        )}

        {setupStep === "scan" && initiated?.url ? (
          <div style={{ marginTop: 16, textAlign: "right" }}>
            <Button type="primary" onClick={() => setSetupStep("verify")}>
              {t("account.mfaNext")}
            </Button>
          </div>
        ) : null}
      </Modal>

      <StepUpConfirmModal
        open={stepUpMethod !== null}
        targetUserId={userId ?? ""}
        onCancel={() => setStepUpMethod(null)}
        onConfirmed={(challengeId) => {
          if (stepUpMethod) {
            mfaDisableMutation.mutate({ methodType: stepUpMethod, stepUpChallengeId: challengeId });
          }
          setStepUpMethod(null);
        }}
      />
    </FormSection>
  );
}
