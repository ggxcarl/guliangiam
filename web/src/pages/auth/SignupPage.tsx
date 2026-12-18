import { Alert, Button, Form, Input } from "antd";
import { Trans } from "react-i18next";
import { useSignupPageController } from "./useSignupPageController";
import { SignupFormItems } from "./SignupFormItems";
import { SignupAgreementModal } from "./SignupAgreementModal";
import { CaptchaChallengeModal } from "@/shared/ui/CaptchaChallengeModal";
import { BrandLogoHeader } from "./BrandLogoHeader";
import { LoginShellLayout } from "./LoginShellLayout";
import { FormHeading } from "./LoginAuxiliaryLayout";

export default function SignupPage() {
  const {
    t,
    ta,
    navigate,
    form,
    agreedToTerms,
    setAgreedToTerms,
    agreementModalOpen,
    setAgreementModalOpen,
    passwordValue,
    organizationSlug,
    isOAuthFlow,
    application,
    signupMutation,
    signupItems,
    invitationCode,
    invitationInfo,
    invitationChecking,
    invitationInvalid,
    handleFormFinish,
    handleFormFinishFailed,
    handleRegisterClick,
    handleAgreeAndContinue,
    handleSendVerificationCode,
    sendVerificationCodeDisabled,
    sendGate,
    submitGate,
    outerBackground,
    formPositionStyles,
    isSplitLayout,
    customSignupHtml,
    signupDisabled,
  } = useSignupPageController();

  return (
    <LoginShellLayout
      application={application ?? null}
      customSigninHtml={customSignupHtml}
      outerBackground={outerBackground}
      formPositionStyles={formPositionStyles}
      isSplitLayout={isSplitLayout}
    >
      <BrandLogoHeader
        logoAlt={application?.displayName || application?.name || organizationSlug}
        logoUrl={application?.logo}
        signinItems={application?.signinItems}
      />
      <FormHeading
        title={t("auth:createAccount")}
        description={
          <Trans
            i18nKey="auth:registerInOrg"
            values={{ org: organizationSlug }}
            components={{ org: <strong /> }}
          />
        }
        visible
      />

      {signupDisabled ? (
        <Alert type="warning" showIcon title={ta("signupDisabled")} />
      ) : (
        <>
          {invitationCode ? (
            <Alert
              style={{ marginBottom: 16 }}
              type={invitationInvalid ? "error" : invitationChecking ? "info" : "success"}
              showIcon
              title={
                invitationInvalid
                  ? ta("invitationInvalidOnSignup", "Invitation code is invalid or expired")
                  : invitationChecking
                    ? ta("invitationChecking", "Checking invitation code…")
                    : ta("invitationValidOnSignup", "Invitation accepted: {{email}}", {
                        email: invitationInfo?.email ?? "",
                      })
              }
            />
          ) : null}

          <Form
            form={form}
            layout="vertical"
            scrollToFirstError={{ focus: true, block: "center" }}
            onFinish={handleFormFinish}
            onFinishFailed={handleFormFinishFailed}
            autoComplete="off"
          >
            <Form.Item name="organizationSlug" initialValue={organizationSlug} hidden>
              <Input />
            </Form.Item>

            <SignupFormItems
              items={signupItems}
              passwordValue={passwordValue}
              showCaptcha={!application}
              agreedToTerms={agreedToTerms}
              onAgreedToTermsChange={setAgreedToTerms}
              onOpenAgreement={() => setAgreementModalOpen(true)}
              onSendVerificationCode={handleSendVerificationCode}
              sendVerificationCodeDisabled={sendVerificationCodeDisabled}
              sendVerificationCodeText={
                sendGate.canSend
                  ? t("auth:sendCode")
                  : t("auth:resendInSec", { seconds: sendGate.cooldownSeconds })
              }
              t={t}
            />

            {/* 人机校验改为点击后弹框：发码与注册提交各有一道门（token 单次有效，
                复用同一张题必然被服务端拒绝）。 */}

            <CaptchaChallengeModal gate={sendGate} />
            {/* UI-013：提交门不是发码门，确认键/说明必须表达「验证后提交注册」，
                避免复用发码文案让用户误以为还要发送/收取验证码。 */}
            <CaptchaChallengeModal
              gate={submitGate}
              okText={t("auth:signup")}
              hint={t("auth:captchaGateSubmitHint")}
            />
            <Form.Item>
              <Button
                type="primary"
                htmlType="submit"
                onClick={handleRegisterClick}
                loading={signupMutation.isPending}
                block
                disabled={signupMutation.isPending || invitationChecking || invitationInvalid}
              >
                {t("auth:signup")}
              </Button>
            </Form.Item>
          </Form>

          <SignupAgreementModal
            open={agreementModalOpen}
            termsOfUse={application?.termsOfUse}
            privacyPolicy={application?.privacyPolicy}
            onAgree={handleAgreeAndContinue}
            onCancel={() => setAgreementModalOpen(false)}
          />
        </>
      )}

      <div style={{ textAlign: "center" }}>
        {t("auth:alreadyHaveAccount")}{" "}
        <Button
          type="link"
          onClick={() =>
            navigate(isOAuthFlow ? `/login/oauth/authorize${location.search}` : "/login", {
              replace: true,
            })
          }
        >
          {t("auth:signIn")}
        </Button>
      </div>
    </LoginShellLayout>
  );
}
