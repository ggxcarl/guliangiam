import { useCallback, useMemo, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useNavigate, useParams, useSearchParams } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { App, Form } from "antd";
import { signup, type SignupPayload } from "@/shared/api/iam/auth-signup";
import { verifyInvitation } from "@/shared/api/iam/invitation";
import { resolveEntryApplication } from "@/shared/api/iam/application";
import { sendVerificationCode } from "@/shared/lib/auth-verification-shim";
import {
  applyServerFieldErrors,
  serverErrorMessage,
  serverFieldLeaf,
} from "@/shared/lib/server-error";
import { getSignupItems } from "@/shared/lib/signup-field-config";
import {
  DEFAULT_APPLICATION_NAME,
  getFormPositionStyles,
  getIsSplitLayout,
  getOuterBackground,
} from "@/shared/lib/auth-signin-items";
import { useCaptchaSendGate, type CaptchaAnswer } from "@/shared/hooks/useCaptchaSendGate";
import { isHttpError } from "@/shared/api/http";
import { useBrandedDocument } from "@/shared/hooks/useBrandedDocument";
import { usePublishDiscoveredOrg } from "@/features/theme/discovered-org-store";

export { getDefaultSignupItems, getFieldConfig } from "@/shared/lib/signup-field-config";

export function getPasswordStrength(password: string): number {
  if (!password) return 0;
  let score = 0;
  if (password.length >= 8) score += 25;
  if (password.length >= 12) score += 10;
  if (/[a-z]/.test(password)) score += 15;
  if (/[A-Z]/.test(password)) score += 15;
  if (/\d/.test(password)) score += 15;
  if (/[^a-zA-Z0-9]/.test(password)) score += 20;
  return Math.min(100, score);
}
export function getPasswordStrengthColor(strength: number): string {
  if (strength < 30) return "var(--gl-color-error)";
  if (strength < 60) return "var(--gl-color-warning)";
  return "var(--gl-color-success)";
}

export function useSignupPageController() {
  const { t } = useTranslation();
  const { t: ta } = useTranslation("auth");
  const { message } = App.useApp();
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const { organizationName } = useParams<{ organizationName: string }>();
  const [form] = Form.useForm();
  const [agreedToTerms, setAgreedToTerms] = useState(false);
  const [agreementModalOpen, setAgreementModalOpen] = useState(false);
  const passwordValue = Form.useWatch("password", form) ?? "";
  const passwordStrength = getPasswordStrength(passwordValue);
  // 验证码收件人来自注册表单已填的 email/phone；两者皆空时禁用发码按钮。
  const emailValue = Form.useWatch("email", form) ?? "";
  const phoneValue = Form.useWatch("phone", form) ?? "";
  const canSendVerificationCode = Boolean(emailValue.trim() || phoneValue.trim());

  const organizationSlug =
    searchParams.get("organization") ||
    (organizationName ? decodeURIComponent(organizationName) : null) ||
    "built-in";
  const signupAppId = searchParams.get("application") || "";
  const isOAuthFlow = location.pathname.includes("/oauth/authorize");
  // 邀请链接可直达通用注册页：?code=<邀请码>，先 verify 预检再随注册请求携带。
  const invitationCode = searchParams.get("code") || "";

  const invitationQuery = useQuery({
    queryKey: ["invitation-verify", invitationCode],
    queryFn: () => verifyInvitation(invitationCode),
    enabled: Boolean(invitationCode),
    retry: false,
    staleTime: 30_000,
  });
  const invitationChecking = Boolean(invitationCode) && invitationQuery.isPending;
  const invitationInvalid = Boolean(invitationCode) && invitationQuery.isError;

  // 匿名公开发现：resolve 返回公开投影（含界面定制字段），管理面 by-ID 接口
  // 对未登录调用方 401。无 ?application= 时解析组织默认应用，定制同样生效；
  // 应用不存在时 resolveApplication 返回 null，页面回退平台默认样式与注册项。
  const { data: application } = useQuery({
    queryKey: ["signup-application", organizationSlug, signupAppId],
    queryFn: () =>
      resolveEntryApplication({
        pathSegment: organizationSlug,
        applicationName: signupAppId || DEFAULT_APPLICATION_NAME,
        // 只有 `/signup/{段}` 的路径段才可能是应用 slug；?organization= 回落是组织段形态。
        allowApplicationSlugEntry: Boolean(organizationName) && !searchParams.get("organization"),
      }),
    retry: false,
    staleTime: 30_000,
  });

  // `/signup/{应用slug}` 解析出的组织才是注册归属组织：发码、验证码与提交都要用它。
  const entryOrganizationSlug = application?.organizationSlug || organizationSlug;

  // 人机验证：注册页必然提供邮箱/手机号发码，而发码门禁在服务端不可关
  // （EnforceCaptchaForCodeDelivery）。因此这里强制出题：未配置的组织走内置
  // default provider，注册提交携带 token/captchaId 供后端 EnforceCaptcha 校验。
  // 两道门各自独立：发码与注册提交都会在服务端消费一次 token，复用同一张题必然被拒。
  const sendGate = useCaptchaSendGate(entryOrganizationSlug, {
    enabled: Boolean(entryOrganizationSlug),
    force: true,
  });
  const submitGate = useCaptchaSendGate(entryOrganizationSlug, {
    enabled: Boolean(entryOrganizationSlug),
    force: true,
  });

  // 组织主题匿名跟随：注册页与登录页同一链路（公开投影 theme）。
  usePublishDiscoveredOrg(entryOrganizationSlug);

  // 品牌同步：标签页图标/标题/自定义页头按应用写入，与登录页同一个 hook。
  useBrandedDocument(application);

  // 与预览帧同一个取值函数（signup-field-config#getSignupItems）：管理员配置即权威，
  // 空配置才回退默认项，避免出现「预览多字段/少字段」的确定性偏差。
  const signupItems = useMemo(
    () => getSignupItems({ signupItems: application?.signupItems }),
    [application],
  );

  // 与登录页同一套壳呈现规则（auth-signin-items 共享 helper），保证应用界面
  // 定制在登录/注册两页无缝一致。signupHtml 是注册页的整页覆盖入口。
  const outerBackground = getOuterBackground(application?.formBackgroundUrl);
  const formPositionStyles = getFormPositionStyles(application?.formOffset);
  const isSplitLayout = getIsSplitLayout(application?.formOffset);
  const customSignupHtml = application?.signupHtml ?? "";
  const signupDisabled = application?.enableSignup === false;

  const agreementItem = useMemo(
    () => signupItems.find((item) => item.name === "Agreement"),
    [signupItems],
  );
  const formItems = useMemo(
    () => signupItems.filter((item) => item.name !== "Agreement" && item.name !== "Captcha"),
    [signupItems],
  );

  // 人机验证是否出现由组织供应商与发码强制性共同裁决：注册页必然提供邮箱/手机号
  // 发码，而后端 EnforceCaptchaForCodeDelivery 对发码是强制门（内置 default provider
  // 无需配置即可出题）。应用「界面定制 → 注册项」把 Captcha 设为不可见因此不再能
  // 关掉这道题——隐藏出题入口只会让注册码流程整条 422。
  const captchaRequired = sendGate.required;

  const resolveSignupField = (field: string) => {
    const leaf = serverFieldLeaf(field);
    const targets: Record<string, { name: string; label: string }> = {
      username: { name: "username", label: ta("username") },
      email: { name: "email", label: ta("email") },
      phone: { name: "phone", label: ta("phone") },
      password: { name: "password", label: ta("password") },
      confirmPassword: { name: "confirmPassword", label: ta("confirmPassword") },
      verificationCode: { name: "verificationCode", label: ta("verificationCode") },
    };
    return targets[leaf];
  };

  const signupMutation = useMutation({
    mutationFn: (payload: SignupPayload) => signup(payload),
    onSuccess: () => {
      message.success(t("auth:signupSuccess"));
      if (isOAuthFlow) navigate(`/login/oauth/authorize${location.search}`, { replace: true });
      else navigate("/login", { replace: true });
    },
    onError: (error) => {
      if (applyServerFieldErrors(form, error, resolveSignupField, t)) return;
      message.error(serverErrorMessage(error, t, "auth:signupFailed"));
    },
  });

  // 注册验证码发码：与后端 resolveVerificationType 同序（email 优先，其次 phone），
  // 经 auth-verification-shim 走 POST /api/v1/auth/verification-code/send。错误就地
  // 提示并吞掉拒绝（与 ResetContactModal 一致），避免未处理 rejection；按钮在收件人
  // 为空时由 sendVerificationCodeDisabled 禁用。
  const handleSendVerificationCode = useCallback(() => {
    const email = ((form.getFieldValue("email") as string | undefined) ?? "").trim();
    const phone = ((form.getFieldValue("phone") as string | undefined) ?? "").trim();
    const countryCode = (form.getFieldValue("countryCode") as string | undefined) ?? "";
    const dest = email || phone;
    if (!dest) return;
    // 图形码在弹框里答完才提交发码：未确认（或取消）时请求根本不会到达服务商，
    // 因此不会白烧一次发送次数。
    void sendGate
      .requestSend(async (answer: CaptchaAnswer) => {
        try {
          await sendVerificationCode({
            organizationId: entryOrganizationSlug,
            applicationId: application?.id,
            purpose: "signup",
            dest,
            type: email ? "email" : "phone",
            countryCode: email ? undefined : countryCode,
            invalidPhoneMessage: t("auth:enterValidPhone"),
            captchaToken: answer.token,
            captchaId: answer.captchaId,
          });
          message.success(t("auth:codeSent"));
        } catch (error) {
          message.error(serverErrorMessage(error, t, "auth:sendCodeFailed"));
          // 服务端已经判定「发得太密」：再弹一张题也只是白答，收起弹框走倒计时。
          if (isHttpError(error) && error.status === 429 && error.retryAfterSeconds) {
            sendGate.startCooldown(error.retryAfterSeconds);
            sendGate.cancel();
            return;
          }
          // 其余失败说明这次提交没被服务商接受：抛回门内，重新出题让人再答一次。
          throw error;
        }
      })
      .catch(() => undefined);
  }, [application, entryOrganizationSlug, form, message, sendGate, t]);

  // 未勾选同意即点击注册时，先弹出《使用条款》《隐私政策》确认弹窗，而非直接提交。
  const isAgreed = () => form.getFieldValue("agreement") === true || agreedToTerms;

  const onFinish = (values: Record<string, string>) => {
    if (invitationChecking || invitationInvalid) return;
    if (signupMutation.isPending || submitGate.open || submitGate.busy) return;
    // onFinish 只处理已经过 Form 校验的提交；协议的前置拦截由页面入口
    // handleFormFinish / handleRegisterClick 负责，避免控制器直接调用时
    // 把「进入人机门」与「未同意协议」两种语义混在一起。
    // 注册提交同样先过人机门：提交动作被存进弹框，答完确认才真正打到 /signup。
    void submitGate
      .requestSend((answer: CaptchaAnswer) =>
        signupMutation.mutateAsync({
          organizationSlug: entryOrganizationSlug,
          username: values.username,
          password: values.password,
          email: values.email,
          phone: values.phone,
          signupAppId: application?.slug || signupAppId,
          verificationCode: values.verificationCode,
          invitationCode: invitationCode || undefined,
          captchaToken: answer.token,
          captchaId: answer.captchaId,
        }),
      )
      .catch(() => undefined);
  };

  // 无 Agreement 配置项时，勾选状态由独立 state 维护，Form 校验不会拦截；
  // 因此隐式提交在进入人机门前仍要检查同一协议状态。
  const handleFormFinish = (values: Record<string, string>) => {
    if (!isAgreed()) {
      setAgreementModalOpen(true);
      return;
    }
    onFinish(values);
  };

  // 有 Agreement 配置项时，键盘隐式提交先被必填规则截在 onFinishFailed。
  // 首个错误就是协议时，与点击注册一致地展示条款确认弹窗；其他字段错误
  // 仍交给 Form 的 scrollToFirstError，不用协议弹窗打断修正。
  const handleFormFinishFailed = ({
    errorFields,
  }: {
    errorFields: Array<{ name: Array<string | number> }>;
  }) => {
    if (errorFields[0]?.name[0] === "agreement" && !isAgreed()) {
      setAgreementModalOpen(true);
    }
  };

  // 按钮点击在原生 submit 前拦截未同意场景；无事件参数的调用（兼容控制器
  // 既有用法）仍直接触发校验提交。
  const handleRegisterClick = (event?: { preventDefault?: () => void }) => {
    if (
      invitationChecking ||
      invitationInvalid ||
      signupMutation.isPending ||
      submitGate.open ||
      submitGate.busy
    ) {
      event?.preventDefault?.();
      return;
    }
    event?.preventDefault?.();
    if (!isAgreed()) {
      setAgreementModalOpen(true);
      return;
    }
    // 点击路径只主动提交一次并取消浏览器默认 submit；Enter 等隐式提交
    // 不经过 onClick，仍由 Form onFinish/onFinishFailed 处理。
    form.submit();
  };

  const handleAgreeAndContinue = () => {
    form.setFieldValue("agreement", true);
    setAgreedToTerms(true);
    setAgreementModalOpen(false);
    // 先让 agreement store 同步，再走同一校验/提交流程；不能绕过 onFinish
    // 中新增的邀请状态、pending 与人机门防重入检查。
    form.submit();
  };

  const strengthLabel =
    passwordStrength < 30
      ? t("auth:passwordWeak")
      : passwordStrength < 60
        ? t("auth:passwordFair")
        : t("auth:passwordStrong");

  return {
    // i18n
    t,
    ta,
    navigate,
    form,
    // state
    agreedToTerms,
    setAgreedToTerms,
    agreementModalOpen,
    setAgreementModalOpen,
    passwordValue,
    passwordStrength,
    strengthLabel,
    // derived
    organizationSlug: entryOrganizationSlug,
    signupAppId,
    isOAuthFlow,
    application,
    signupItems,
    formItems,
    agreementItem,
    // shell presentation（与登录页共享规则）
    outerBackground,
    formPositionStyles,
    isSplitLayout,
    customSignupHtml,
    signupDisabled,
    // mutation
    signupMutation,
    // captcha：两道门各自驱动一个弹框
    captchaRequired,
    sendGate,
    submitGate,
    // invitation
    invitationCode,
    invitationInfo: invitationQuery.data,
    invitationChecking,
    invitationInvalid,
    // handler
    onFinish,
    handleFormFinish,
    handleFormFinishFailed,
    handleRegisterClick,
    handleAgreeAndContinue,
    handleSendVerificationCode,
    sendVerificationCodeDisabled: !canSendVerificationCode || !sendGate.canSend,
  };
}
