import { Modal, Spin, Typography } from "antd";
import { useTranslation } from "react-i18next";
import { CaptchaChallengeField } from "@/shared/ui/CaptchaChallengeField";
import type { CaptchaSendGate } from "@/shared/hooks/useCaptchaSendGate";

type CaptchaChallengeModalProps = {
  gate: CaptchaSendGate;
  /** Extra context shown above the challenge, e.g. the destination address. */
  hint?: string;
  /**
   * Override the confirm button label. The default is the code-send wording;
   * non-send gates (e.g. the sign-up submit gate) must pass their own label so
   * the button describes the action that actually runs after confirmation.
   */
  okText?: string;
};

/**
 * Human check presented as a modal in front of a verification-code send. The
 * caller stores the pending send in `gate.requestSend`, so nothing reaches the
 * SMS/email provider until the answer is confirmed here and the server accepts it.
 */
export function CaptchaChallengeModal({ gate, hint, okText }: CaptchaChallengeModalProps) {
  const { t } = useTranslation("auth");

  return (
    <Modal
      open={gate.open}
      title={t("captchaGateTitle")}
      okText={okText ?? t("captchaGateConfirm")}
      onOk={() =>
        void gate
          .confirm()
          // 投递失败由门内重新出题并保留弹框，错误文案已在调用方提示，不再外抛。
          .catch(() => undefined)
      }
      onCancel={gate.cancel}
      confirmLoading={gate.busy}
      okButtonProps={{ disabled: !gate.token }}
      destroyOnHidden
    >
      <Typography.Paragraph type="secondary">{hint ?? t("captchaGateHint")}</Typography.Paragraph>
      {gate.state ? (
        <CaptchaChallengeField
          state={gate.state}
          seed={gate.seed}
          token={gate.token}
          onChange={gate.setToken}
          reload={gate.reload}
        />
      ) : (
        <Spin />
      )}
    </Modal>
  );
}
