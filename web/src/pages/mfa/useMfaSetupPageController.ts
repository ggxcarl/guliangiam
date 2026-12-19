import { useCallback, useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useSearchParams } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { App, Form } from "antd";
import {
  enableUserMfaSetup,
  getUser,
  getUserOptions,
  initiateUserMfaSetup,
  sendUserMfaSetupCode,
  verifyUserMfaSetup,
} from "@/shared/api/iam/user";
import { getOrganizationIdentityBySlug } from "@/shared/api/iam/organization";
import { getProvidersPaginated } from "@/shared/api/iam/provider-extended";
import { useCaptchaSendGate, type CaptchaAnswer } from "@/shared/hooks/useCaptchaSendGate";
import {
  buildCompletedMfaSetupLoginUrl,
  consumePendingMfaSetup,
  storePendingMfaSetup,
} from "@/shared/lib/auth-mfa-setup";
import { normalizeIsoCountryCode, toE164 } from "@/shared/ui/country-data";
import type { MfaPropsItem } from "@/shared/types/domain";
import { queryKeys } from "@/shared/api/query-keys";
import { isHttpError } from "@/shared/api/http";
import {
  applyServerFieldErrors,
  buildServerFieldResolver,
  localizedError,
} from "@/shared/lib/server-error";

export type SetupFormValues = {
  owner: string;
  name: string;
  mfaType: string;
  providerId?: string;
  passcode?: string;
  dest?: string;
  countryCode?: string;
  rememberInHours?: number;
};

export type InitiatedState = {
  secret?: string;
  url?: string;
  recoveryCodes?: string[];
  countryCode?: string;
};

export const MFA_TYPE_VALUES = ["app", "email", "sms", "radius"] as const;

export function useMfaSetupPageController() {
  const { message } = App.useApp();
  const { t } = useTranslation("auth");
  const { t: tc } = useTranslation("common");
  const { t: tr } = useTranslation("resource");
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [searchParams] = useSearchParams();
  const [form] = Form.useForm<SetupFormValues>();
  const [initiated, setInitiated] = useState<InitiatedState | null>(null);
  const [verifiedRecoveryCodes, setVerifiedRecoveryCodes] = useState<string[]>([]);
  const [verifiedCountryCode, setVerifiedCountryCode] = useState("");
  const [showFullSecret, setShowFullSecret] = useState(false);
  const [showFullInitiatedSecret, setShowFullInitiatedSecret] = useState(false);

  const owner = searchParams.get("owner") ?? "";
  const name = searchParams.get("name") ?? "";
  const mfaTypeFromQuery = searchParams.get("mfaType") ?? "app";
  const returnTo = searchParams.get("returnTo") ?? "";
  const mfaType = Form.useWatch("mfaType", form) ?? mfaTypeFromQuery;

  const organizationIdentityQuery = useQuery({
    queryKey: ["organization", "auth", "identity", owner],
    queryFn: () => getOrganizationIdentityBySlug(owner),
    enabled: owner !== "",
  });

  const userIdentityQuery = useQuery({
    queryKey: ["user", "auth", "identity", organizationIdentityQuery.data?.id ?? "", name],
    queryFn: async () => {
      // 服务端 keyword 过滤精确定位，避免组织用户超过 50 条时找不到目标。
      const users = await getUserOptions(organizationIdentityQuery.data!.id, name);
      return users.find((user) => user.username === name) ?? null;
    },
    enabled:
      name !== "" &&
      organizationIdentityQuery.data !== null &&
      organizationIdentityQuery.data !== undefined,
  });

  const detailQuery = useQuery({
    queryKey: ["user", "auth", userIdentityQuery.data?.id ?? ""],
    queryFn: () => getUser(userIdentityQuery.data!.id, organizationIdentityQuery.data!.id),
    enabled: userIdentityQuery.data !== null && userIdentityQuery.data !== undefined,
  });

  const radiusProvidersQuery = useQuery({
    queryKey: ["providers", "mfa-setup", "radius", organizationIdentityQuery.data?.id ?? ""],
    queryFn: async () => {
      const items = [];
      let page = 1;
      let total: number;
      do {
        const result = await getProvidersPaginated({
          organizationId: organizationIdentityQuery.data!.id,
          category: "MFA",
          providerType: "radius",
          page,
          pageSize: 100,
        });
        items.push(...result.items);
        total = result.total;
        page += 1;
      } while (items.length < total && page <= 10000);
      return { items };
    },
    enabled: mfaType === "radius" && Boolean(organizationIdentityQuery.data?.id),
  });

  const radiusProviderOptions = useMemo(
    () =>
      (radiusProvidersQuery.data?.items ?? [])
        .filter((provider) => provider.enabled)
        .map(({ id, displayName }) => ({ id, displayName })),
    [radiusProvidersQuery.data],
  );

  const currentMfa = useMemo<MfaPropsItem | null>(() => {
    if (!detailQuery.data) return null;
    return (detailQuery.data.mfaSetupSummary.find((item) => item.mfaType === mfaType) ??
      null) as MfaPropsItem | null;
  }, [detailQuery.data, mfaType]);

  const profileContacts = useMemo(
    () =>
      (detailQuery.data?.profile ?? {}) as {
        email?: string;
        phone?: string;
        countryCode?: string;
      },
    [detailQuery.data?.profile],
  );

  useEffect(() => {
    // 档案里的邮箱/手机号只是预填：管理员可改成实际接收方，已填写的值不被覆盖，
    // 否则每次刷新详情都会把输入清空。
    const profileDestination = String(
      (mfaTypeFromQuery === "email" ? profileContacts.email : profileContacts.phone) ?? "",
    ).trim();
    form.setFieldsValue({
      owner,
      name,
      mfaType: mfaTypeFromQuery,
      dest: String(form.getFieldValue("dest") ?? "").trim() || profileDestination,
      // The form stores ISO alpha-2; legacy dial values (`+86`/`86`) stay empty
      // so the admin re-selects a country rather than being guessed one.
      countryCode:
        normalizeIsoCountryCode(
          typeof profileContacts.countryCode === "string" ? profileContacts.countryCode : "",
        ) ||
        normalizeIsoCountryCode(currentMfa?.countryCode) ||
        "",
      rememberInHours: Number(currentMfa?.mfaRememberInHours ?? 0),
    });
  }, [
    profileContacts,
    currentMfa?.countryCode,
    currentMfa?.mfaRememberInHours,
    form,
    mfaTypeFromQuery,
    name,
    owner,
  ]);

  const resetSetupState = () => {
    setInitiated(null);
    setVerifiedRecoveryCodes([]);
    setVerifiedCountryCode("");
  };

  const initiateMutation = useMutation({
    mutationFn: async (values: SetupFormValues) => {
      if (!userIdentityQuery.data) throw new Error(tr("mfa.userNotResolved"));
      return initiateUserMfaSetup(
        userIdentityQuery.data.id,
        {
          mfaType: values.mfaType,
          ...(values.mfaType === "radius" ? { providerId: values.providerId } : {}),
        },
        organizationIdentityQuery.data?.id,
      );
    },
    onSuccess: (result) => {
      setInitiated({
        secret: result.secret ?? "",
        url: result.url ?? "",
        recoveryCodes: result.recoveryCodes ?? [],
        countryCode:
          normalizeIsoCountryCode(result.countryCode) ||
          normalizeIsoCountryCode(form.getFieldValue("countryCode")),
      });
      setVerifiedRecoveryCodes([]);
      message.success(tr("mfa.initiated"));
    },
    onError: (error) => {
      if (isHttpError(error)) {
        applyServerFieldErrors(form, error, buildServerFieldResolver<SetupFormValues>(form), tr);
      }
      message.error(localizedError(error, tr, "mfa.initFailed"));
    },
  });

  const smsDestination = (values: SetupFormValues) => {
    const countryCode = normalizeIsoCountryCode(values.countryCode);
    const dest =
      values.mfaType === "sms" ? toE164(countryCode, values.dest ?? "") : (values.dest ?? "");
    if (values.mfaType === "sms" && !dest) {
      throw new Error(tc("form.invalidPhone"));
    }
    return { countryCode, dest };
  };

  // SMS/Email 的验证码由服务端下发后才存在可匹配的 verification_codes 行；
  // 仪式里没有发送入口时，这两类因子无法注册。
  //
  // 接收方不能取 initiate.secret：后端的 email/sms Initiate 只返回 MfaType
  // （internal/app/users/mfa_util.go:102-104、:121-123），secret 恒为空串，
  // 早先按「initiate 记下了接收方」取值会让按钮必然失败在 422 之前。
  // 可信来源只有管理端填写的 dest；留空时回退到用户档案里的邮箱/手机号。
  const codeRecipient = () => {
    const typed = String(form.getFieldValue("dest") ?? "").trim();
    if (typed) return typed;
    return String(
      (mfaType === "email" ? profileContacts.email : profileContacts.phone) ?? "",
    ).trim();
  };

  // 发码端点无需会话即可访问，服务端 EnforceCaptchaForCodeDelivery 对它是强制门：
  // 客户端必须同步出题，否则「点发送 → 422」而不是先拿到可答的图形码。force=true
  // 让未配置 provider 的组织也走内置 default 出题，与服务端语义一致。
  // 出题时机放在点击之后（弹框内），页面挂载时不预取图片。
  const setupOrganizationId = organizationIdentityQuery.data?.id ?? "";
  const captcha = useCaptchaSendGate(setupOrganizationId, {
    enabled: Boolean(setupOrganizationId),
    force: true,
  });

  const sendCodeMutation = useMutation({
    mutationFn: async (answer?: CaptchaAnswer) => {
      const organizationId = organizationIdentityQuery.data?.id;
      const userId = userIdentityQuery.data?.id;
      if (!organizationId || !userId) throw new Error(tr("mfa.userNotResolved"));
      const dest = codeRecipient();
      if (!dest) throw new Error(tr("mfa.codeRecipientMissing"));
      if (captcha.required && !answer?.token) throw new Error(tr("mfa.captchaRequired"));
      return sendUserMfaSetupCode(
        userId,
        {
          mfaType: mfaType === "email" ? "email" : "sms",
          dest,
          countryCode:
            initiated?.countryCode ||
            normalizeIsoCountryCode(form.getFieldValue("countryCode")) ||
            "",
          captchaToken: answer?.token ?? "",
          captchaId: answer?.captchaId ?? "",
        },
        organizationId,
      );
    },
    onSuccess: () => {
      message.success(t("codeSent"));
    },
    onError: (error) => {
      // 服务端的最小发送间隔直接驱动按钮倒计时：429 说明这次根本没打到服务商，
      // 再弹一张题也只是让人重复白答，所以收起弹框、只留倒计时。
      if (isHttpError(error) && error.status === 429 && error.retryAfterSeconds) {
        captcha.startCooldown(error.retryAfterSeconds);
        captcha.cancel();
      }
      message.error(localizedError(error, t, "sendCodeFailed"));
    },
  });

  const requestSendCode = useCallback(() => {
    void captcha
      .requestSend((answer) => sendCodeMutation.mutateAsync(answer))
      .catch(() => undefined);
  }, [captcha, sendCodeMutation]);

  const verifyMutation = useMutation({
    mutationFn: async (values: SetupFormValues) => {
      if (!userIdentityQuery.data) throw new Error(tr("mfa.userNotResolved"));
      const { countryCode, dest } = smsDestination(values);
      return verifyUserMfaSetup(
        userIdentityQuery.data.id,
        {
          mfaType: values.mfaType,
          passcode: values.passcode ?? "",
          secret: initiated?.secret ?? "",
          dest,
          countryCode,
        },
        organizationIdentityQuery.data?.id,
      );
    },
    onSuccess: (_result, values) => {
      setVerifiedCountryCode(smsDestination(values).countryCode);
      setVerifiedRecoveryCodes(initiated?.recoveryCodes ?? []);
      message.success(tr("mfa.verifySuccess"));
    },
    onError: (error) => {
      if (isHttpError(error)) {
        applyServerFieldErrors(form, error, buildServerFieldResolver<SetupFormValues>(form), tr);
      }
      message.error(localizedError(error, tr, "mfa.verifyFailed"));
    },
  });

  const enableMutation = useMutation({
    mutationFn: async (values: SetupFormValues) => {
      if (!userIdentityQuery.data) throw new Error(tr("mfa.userNotResolved"));
      const { dest } = smsDestination(values);
      const setupCountryCode = normalizeIsoCountryCode(values.countryCode) || verifiedCountryCode;
      return enableUserMfaSetup(
        userIdentityQuery.data.id,
        {
          mfaType: values.mfaType,
          secret: initiated?.secret ?? "",
          recoveryCodes: verifiedRecoveryCodes,
          passcode: values.passcode ?? "",
          dest,
          countryCode: setupCountryCode,
        },
        organizationIdentityQuery.data?.id,
      );
    },
    onSuccess: async (_, values) => {
      await queryClient.invalidateQueries({ queryKey: queryKeys.session.all });
      await queryClient.invalidateQueries({
        queryKey: ["user", "auth", userIdentityQuery.data?.id ?? ""],
      });
      await queryClient.invalidateQueries({ queryKey: queryKeys.users.all });
      message.success(tr("mfa.enabled"));

      const pendingSetup = consumePendingMfaSetup({ owner, username: name });
      if (pendingSetup) {
        storePendingMfaSetup({
          ...pendingSetup,
          target: values.dest ?? pendingSetup.target ?? "",
          countryCode:
            normalizeIsoCountryCode(values.countryCode) ||
            verifiedCountryCode ||
            pendingSetup.countryCode ||
            "",
        });
        navigate(buildCompletedMfaSetupLoginUrl(pendingSetup), { replace: true });
        return;
      }
      if (returnTo && returnTo.startsWith("/") && !returnTo.startsWith("//")) {
        navigate(returnTo, { replace: true });
        return;
      }
      navigate(owner && name ? `/users/${owner}/${name}` : "/", { replace: true });
    },
    onError: (error) => {
      if (isHttpError(error)) {
        applyServerFieldErrors(form, error, buildServerFieldResolver<SetupFormValues>(form), tr);
      }
      message.error(localizedError(error, tr, "mfa.enableFailed"));
    },
  });

  const MFA_TYPE_OPTIONS = MFA_TYPE_VALUES.map((value) => {
    const keyMap: Record<string, string> = {
      app: "mfaSetup.typeAuthenticatorApp",
      email: "mfaSetup.typeEmail",
      sms: "mfaSetup.typeSms",
      radius: "mfaSetup.typeRadius",
    };
    return { label: t(keyMap[value]), value };
  });

  const currentStep = verifiedRecoveryCodes.length > 0 ? 2 : initiated ? 1 : 0;
  const showDestField =
    mfaType === "email" || mfaType === "sms" || mfaType === "radius" || mfaType === "push";
  const showCountryCodeField = mfaType === "sms";
  const showSendCodeField = mfaType === "sms" || mfaType === "email";
  const showSecretInfo = mfaType === "app" || Boolean(initiated?.secret) || Boolean(initiated?.url);

  return {
    owner,
    name,
    returnTo,
    t,
    tc,
    tr,
    navigate,
    form,
    // State
    initiated,
    setInitiated,
    verifiedRecoveryCodes,
    setVerifiedRecoveryCodes,
    showFullSecret,
    setShowFullSecret,
    showFullInitiatedSecret,
    setShowFullInitiatedSecret,
    // Queries
    organizationIdentityQuery,
    userIdentityQuery,
    detailQuery,
    radiusProvidersQuery,
    radiusProviderOptions,
    currentMfa,
    // Mutations
    initiateMutation,
    sendCodeMutation,
    verifyMutation,
    enableMutation,
    // 发码前的人机校验弹框（服务端强制，不可关）+ 发送倒计时
    captcha,
    requestSendCode,
    // Options + derived
    mfaType,
    currentStep,
    showDestField,
    showCountryCodeField,
    showSendCodeField,
    showSecretInfo,
    MFA_TYPE_OPTIONS,
    resetSetupState,
  };
}
