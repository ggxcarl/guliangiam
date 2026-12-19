import { useMutation } from "@tanstack/react-query";
import type { FormInstance } from "antd";
import { useTranslation } from "react-i18next";
import { sendVerificationCode } from "@/shared/lib/auth-verification-shim";
import { serverErrorMessage } from "@/shared/lib/server-error";
import { isHttpError } from "@/shared/api/http";
import type { CaptchaAnswer, CaptchaSendGate } from "@/shared/hooks/useCaptchaSendGate";
import { isVerificationCodeMethod, type LoginMethodKey } from "@/shared/lib/auth-signin-items";
import type { ApplicationItem } from "@/shared/types/domain";

type VerificationCodeFormValues = {
  organization: string;
  application: string;
  username: string;
  countryCode?: string;
  captchaToken?: string;
};

function getVerificationCodeTarget(username: string, loginMethod: LoginMethodKey) {
  if (loginMethod === "verificationCodeEmail") {
    return { type: "email" as const, dest: username };
  }

  if (loginMethod === "verificationCodePhone") {
    return { type: "phone" as const, dest: username };
  }

  if (username.includes("@")) {
    return { type: "email" as const, dest: username };
  }

  return { type: "phone" as const, dest: username };
}

type UseVerificationCodeFlowValues<TValues extends VerificationCodeFormValues> = {
  form: FormInstance<TValues>;
  loginMethod: LoginMethodKey;
  application: ApplicationItem | null;
  /** 发码弹框门：答案由门在确认后交出，服务端 429 的窗口也回写给门。 */
  sendGate: Pick<CaptchaSendGate, "required" | "startCooldown" | "cancel">;
  showSuccess: (message: string) => void;
  showError: (message: string) => void;
};

export function useVerificationCodeFlow<TValues extends VerificationCodeFormValues>(
  values: UseVerificationCodeFlowValues<TValues>,
) {
  const { application, form, loginMethod, sendGate, showError, showSuccess } = values;
  const { t } = useTranslation();

  return useMutation<unknown, Error, CaptchaAnswer>({
    mutationFn: async (answer) => {
      const fieldsToValidate = ["organization", "application", "username"];
      if (loginMethod === "verificationCodePhone") {
        fieldsToValidate.push("countryCode");
      }

      const formValues = await form.validateFields(fieldsToValidate);
      if (!isVerificationCodeMethod(loginMethod)) {
        throw new Error(t("verification.methodNotSupported"));
      }

      // 弹框确认才会带答案过来；缺答案说明这次投递没有过人机校验。
      if (sendGate.required && (!answer.token || !answer.captchaId)) {
        throw new Error(t("verification.inputImageCaptcha"));
      }

      const target = getVerificationCodeTarget(formValues.username, loginMethod);
      return sendVerificationCode({
        organizationId: formValues.organization,
        // 应用级提供商优先级：登录用户所在应用已绑定的短信/邮件提供商先于组织级。
        applicationId: application?.id ?? undefined,
        purpose: "login",
        dest: target.dest,
        type: target.type,
        countryCode: target.type === "phone" ? formValues.countryCode : undefined,
        invalidPhoneMessage: t("form.invalidPhone"),
        captchaToken: answer.token,
        captchaId: answer.captchaId,
      });
    },
    onSuccess: () => {
      showSuccess(t("verification.codeSent"));
    },
    onError: (error) => {
      // 服务端的最小发送间隔直接驱动按钮倒计时：429 说明这次根本没打到服务商，
      // 弹框收起，用户在窗口结束后再发。
      if (isHttpError(error) && error.status === 429 && error.retryAfterSeconds) {
        sendGate.startCooldown(error.retryAfterSeconds);
        sendGate.cancel();
      }
      showError(serverErrorMessage(error, t, "verification.codeSendFailed"));
    },
  });
}
