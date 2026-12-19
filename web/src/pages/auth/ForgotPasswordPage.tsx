import { App, Button, Form, Input, Steps, Typography } from "antd";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useNavigate, useSearchParams } from "react-router-dom";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { DEFAULT_PASSWORD_POLICY } from "@/shared/api/iam/auth";
import { resetPassword, type ResetPasswordPayload } from "@/shared/api/iam/auth-signup";
import { loadOwnedApplicationDetail } from "@/shared/lib/auth-application-loader";
import { sendVerificationCode } from "@/shared/lib/auth-verification-shim";
import {
  applyServerFieldErrors,
  serverErrorMessage,
  serverFieldLeaf,
} from "@/shared/lib/server-error";
import { CountryCodeSelect } from "@/shared/ui/CountryCodeSelect";
import { toE164 } from "@/shared/ui/country-data";
import { CaptchaChallengeModal } from "@/shared/ui/CaptchaChallengeModal";
import { SendCodeInput } from "@/shared/ui/SendCodeInput";
import { useCaptchaSendGate, type CaptchaAnswer } from "@/shared/hooks/useCaptchaSendGate";
import { isHttpError } from "@/shared/api/http";

// 仅用于区分「应用 UUID」和「应用名/slug」；不能限定版本号，因为仓库的应用
// 主键是 UUIDv7（如 01a0ea76-…-7000-…），限定 v1–v5 会把合法 ID 误判为名称。
const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** 手机找回时验证发码与重置必须使用同一 E.164 标识；用户名/邮箱不转换。 */
export function normalizePasswordResetUsername(identifier: string, countryCode?: string): string {
  const value = identifier.trim();
  if (value.includes("@")) return value;
  // 与页面的手机判定一致：不含 @ 的标识可能是用户名。只有确实能按手机号
  // 解析时才转换，避免把普通用户名强行加上国际区号。
  return toE164(countryCode ?? "", value) || value;
}

export default function ForgotPasswordPage() {
  const { t } = useTranslation("auth");
  const { message } = App.useApp();
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const [identifyForm] = Form.useForm();
  const [resetForm] = Form.useForm();
  const [step, setStep] = useState(0);
  const [username, setUsername] = useState("");

  const organizationSlug = searchParams.get("organization") || "built-in";
  // 登录页的忘记密码链接历史上携带的是应用名（如 app-built-in），而验证码
  // 发送接口的 applicationId 需要应用 UUID 才能命中应用级提供商；这里对非
  // UUID 做一次公开解析，解析失败则退回组织级提供商（不影响发码）。
  const applicationParam = searchParams.get("application") || undefined;
  const applicationIdFromUrl =
    applicationParam && UUID_PATTERN.test(applicationParam) ? applicationParam : undefined;
  const applicationLookup = useQuery({
    queryKey: ["forgot-password-application", organizationSlug, applicationParam],
    queryFn: () => loadOwnedApplicationDetail(organizationSlug, applicationParam as string),
    enabled: Boolean(applicationParam) && !applicationIdFromUrl,
    retry: false,
    staleTime: 5 * 60_000,
  });
  const applicationId = applicationIdFromUrl ?? applicationLookup.data?.id ?? undefined;
  // 找回流程的两步都依赖发码，服务端发码门禁不可关 → 客户端同步强制出题。
  // 发码与重置提交各用一道门：token 单次有效，复用同一张题必然被服务端拒绝。
  const sendGate = useCaptchaSendGate(organizationSlug, {
    enabled: Boolean(organizationSlug),
    force: true,
  });
  const submitGate = useCaptchaSendGate(organizationSlug, {
    enabled: Boolean(organizationSlug),
    force: true,
  });
  const identifyUsername = Form.useWatch<string | undefined>("username", identifyForm);
  // 不含 @ 的输入按手机号处理：本地号码必须配国家码才能合成 E.164。
  const isPhoneRecovery = Boolean(identifyUsername) && !identifyUsername!.includes("@");

  const resolveIdentifyField = (field: string) => {
    if (serverFieldLeaf(field) !== "username") return undefined;
    return { name: "username", label: t("forgotPassword.usernameOrEmail") };
  };

  const resolveResetField = (field: string) => {
    const leaf = serverFieldLeaf(field);
    if (leaf === "verificationCode") {
      return { name: "verificationCode", label: t("forgotPassword.verificationCode") };
    }
    if (leaf === "newPassword" || leaf === "password") {
      return { name: "newPassword", label: t("forgotPassword.newPassword") };
    }
    return undefined;
  };

  const sendCodeMutation = useMutation({
    mutationFn: async (values: {
      username: string;
      countryCode?: string;
      answer: CaptchaAnswer;
    }) => {
      const dest = values.username;
      const type = dest.includes("@") ? "email" : "phone";
      return sendVerificationCode({
        organizationId: organizationSlug,
        applicationId,
        purpose: "password_reset",
        dest,
        type,
        countryCode: values.countryCode,
        invalidPhoneMessage: t("enterValidPhone"),
        captchaToken: values.answer.token,
        captchaId: values.answer.captchaId,
      });
    },
    onSuccess: () => {
      message.success(t("forgotPassword.codeSentToContact"));
    },
    onError: (error) => {
      // 429 说明服务端已经记下了发送窗口：再弹一张题只是白答，收起弹框走倒计时。
      if (isHttpError(error) && error.status === 429 && error.retryAfterSeconds) {
        sendGate.startCooldown(error.retryAfterSeconds);
        sendGate.cancel();
      }
      if (step === 0 && applyServerFieldErrors(identifyForm, error, resolveIdentifyField, t)) {
        return;
      }
      message.error(serverErrorMessage(error, t, "sendCodeFailed"));
    },
  });

  const resetMutation = useMutation({
    mutationFn: (payload: ResetPasswordPayload) => resetPassword(payload),
    onSuccess: () => {
      message.success(t("forgotPassword.resetSuccess"));
      navigate("/login", { replace: true });
    },
    onError: (error) => {
      if (applyServerFieldErrors(resetForm, error, resolveResetField, t)) return;
      message.error(serverErrorMessage(error, t, "forgotPassword.resetFailed"));
    },
  });

  const requestSendCode = (values: { username: string; countryCode?: string }) => {
    setUsername(values.username);
    // 图形码在点击「下一步/发送验证码」后以弹框出现，确认通过才提交给服务商。
    return sendGate
      .requestSend(async (answer) => {
        await sendCodeMutation.mutateAsync({ ...values, answer });
        // 只有投递成功才进入第二步：否则用户会停在一个收不到验证码的表单上。
        setStep(1);
      })
      .catch(() => undefined);
  };

  const onIdentify = (values: { username: string; countryCode?: string }) => {
    void requestSendCode(values);
  };

  const handleResendCode = () => {
    if (!username) return Promise.resolve();
    return sendGate
      .requestSend((answer) =>
        sendCodeMutation.mutateAsync({
          username,
          countryCode: identifyForm.getFieldValue("countryCode") as string | undefined,
          answer,
        }),
      )
      .catch(() => undefined);
  };

  const onReset = (values: {
    verificationCode: string;
    newPassword: string;
    confirmPassword: string;
  }) => {
    if (values.newPassword !== values.confirmPassword) {
      resetForm.setFields([
        { name: "confirmPassword", errors: [t("forgotPassword.passwordMismatch")] },
      ]);
      return;
    }
    // 重置提交与发码分属两轮人机验证：发码时那张题的 token 已被服务端消费，
    // 复用必然得到 400，所以这里由独立的弹框门重新出题。
    void submitGate
      .requestSend((answer) =>
        resetMutation.mutateAsync({
          organizationSlug,
          username: normalizePasswordResetUsername(
            username,
            identifyForm.getFieldValue("countryCode") as string | undefined,
          ),
          verificationCode: values.verificationCode,
          newPassword: values.newPassword,
          captchaToken: answer.token,
          captchaId: answer.captchaId,
        }),
      )
      .catch(() => undefined);
  };

  // 未登录无法（也不应）探测管理端用户列表取脱敏联系方式；只给通用提示。
  const contactHint = t("forgotPassword.codeSentToDefault");

  return (
    <div className="gl-auth-background">
      <div className="gl-auth-panel" style={{ maxWidth: 480, minHeight: "auto" }}>
        <div className="gl-auth-form">
          <div>
            <h1 className="gl-auth-form__title">{t("forgotPassword.title")}</h1>
            <p className="gl-auth-form__subtitle">
              {t("forgotPassword.organization")} <strong>{organizationSlug}</strong>
            </p>
          </div>

          <Steps
            current={step}
            size="small"
            style={{ marginBottom: 24 }}
            items={[
              { title: t("forgotPassword.stepIdentify") },
              { title: t("forgotPassword.stepReset") },
            ]}
          />

          {step === 0 && (
            <Form form={identifyForm} layout="vertical" scrollToFirstError onFinish={onIdentify}>
              <Form.Item
                name="username"
                label={t("forgotPassword.usernameOrEmail")}
                rules={[{ required: true, message: t("auth:enterUsername") }]}
              >
                <Input
                  placeholder={t("forgotPassword.enterUsernameOrEmail")}
                  autoComplete="username"
                />
              </Form.Item>
              {isPhoneRecovery && (
                <Form.Item
                  name="countryCode"
                  label={t("countryCode")}
                  rules={[{ required: true, message: t("selectCountryCode") }]}
                >
                  <CountryCodeSelect ariaLabel={t("countryCode")} style={{ width: "100%" }} />
                </Form.Item>
              )}
              {/* 图形码改为点击后弹框，页面挂载时不再出题（见 CaptchaChallengeModal）。 */}
              <Form.Item>
                <Button
                  type="primary"
                  htmlType="submit"
                  loading={sendCodeMutation.isPending}
                  disabled={sendCodeMutation.isPending}
                  block
                >
                  {t("forgotPassword.sendVerificationCode")}
                </Button>
              </Form.Item>
            </Form>
          )}

          {step === 1 && (
            <>
              <Typography.Paragraph type="secondary" style={{ marginBottom: 16 }}>
                {contactHint}
              </Typography.Paragraph>
              <Form form={resetForm} layout="vertical" scrollToFirstError onFinish={onReset}>
                <Form.Item
                  name="verificationCode"
                  label={t("forgotPassword.verificationCode")}
                  rules={[{ required: true, message: t("auth:enterCode") }]}
                >
                  <SendCodeInput
                    onSendCode={handleResendCode}
                    // 投递倒计时由 sendGate 统一驱动，避免组件内第二套计时在弹框
                    // 刚打开（还没真发码）时就锁住按钮。
                    cooldown={0}
                    sendDisabled={!sendGate.canSend}
                    placeholder={t("forgotPassword.enterReceivedCode")}
                    sendButtonText={
                      sendGate.canSend
                        ? t("forgotPassword.resendCode")
                        : t("resendInSec", { seconds: sendGate.cooldownSeconds })
                    }
                    autoComplete="one-time-code"
                  />
                </Form.Item>
                <Form.Item
                  name="newPassword"
                  label={t("forgotPassword.newPassword")}
                  rules={[
                    { required: true, message: t("auth:enterNewPassword") },
                    {
                      validator: (_, value) =>
                        Array.from(value ?? "").length >= DEFAULT_PASSWORD_POLICY.minLength
                          ? Promise.resolve()
                          : Promise.reject(
                              new Error(
                                t("common:form.minLength", {
                                  min: DEFAULT_PASSWORD_POLICY.minLength,
                                }),
                              ),
                            ),
                    },
                  ]}
                >
                  <Input.Password autoComplete="new-password" />
                </Form.Item>
                <Form.Item
                  name="confirmPassword"
                  label={t("forgotPassword.confirmNewPassword")}
                  dependencies={["newPassword"]}
                  rules={[
                    { required: true, message: t("auth:enterConfirmPassword") },
                    ({ getFieldValue }) => ({
                      validator(_, value) {
                        if (!value || getFieldValue("newPassword") === value) {
                          return Promise.resolve();
                        }
                        return Promise.reject(new Error(t("forgotPassword.passwordMismatch")));
                      },
                    }),
                  ]}
                >
                  <Input.Password autoComplete="new-password" />
                </Form.Item>
                <Form.Item>
                  <Button
                    type="primary"
                    htmlType="submit"
                    loading={resetMutation.isPending}
                    disabled={resetMutation.isPending}
                    block
                  >
                    {t("forgotPassword.resetButton")}
                  </Button>
                </Form.Item>
              </Form>
            </>
          )}

          <CaptchaChallengeModal gate={sendGate} />
          <CaptchaChallengeModal gate={submitGate} />

          <div style={{ textAlign: "center" }}>
            {t("forgotPassword.rememberPassword")}{" "}
            <Button type="link" onClick={() => navigate("/login", { replace: true })}>
              {t("signIn")}
            </Button>
          </div>
        </div>
      </div>
    </div>
  );
}
