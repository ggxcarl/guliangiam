/**
 * StepUpConfirmModal — one-time re-authentication gate for destructive MFA
 * replacement (SEC-INFO-004 / OPEN-API-108 MFA slice).
 *
 * Flow:
 *   1. on open, POST /auth/step-up/begin with scope
 *      `mfa.replace_methods:<targetUserId>` (session-bound, 5 min TTL);
 *   2. the actor proves the session with either a TOTP passcode or a Passkey
 *      assertion (reusing /auth/webauthn/authentication/begin);
 *   3. POST /auth/step-up/finish marks the step-up challenge approved;
 *   4. onConfirmed(challengeId) hands the proof to the caller, which MUST echo
 *      the same challengeId on the MFA replacement PUT. The server consumes it
 *      atomically with the write, so it cannot be replayed.
 *
 * The actor is the current session user (admin on behalf of a target account in
 * the console, or the account owner in /account); the target account only
 * appears in the operation scope.
 */
import { KeyOutlined, SafetyCertificateOutlined } from "@ant-design/icons";
import { useQuery } from "@tanstack/react-query";
import { Alert, Button, Input, Modal, Space, Typography } from "antd";
import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import { getAuthAccountContext } from "@/shared/api/iam/auth";
import { beginStepUp, finishStepUp, mfaReplaceMethodsScope } from "@/shared/api/iam/auth-step-up";
import { webAuthnAuthenticationBegin } from "@/shared/api/iam/auth-webauthn";
import { serverErrorMessage } from "@/shared/lib/server-error";

type StepUpConfirmModalProps = {
  open: boolean;
  /** Account whose MFA methods are about to be replaced (scope binding). */
  targetUserId: string;
  /** Optional actor org slug for Passkey begin; defaults to session context. */
  organizationSlug?: string;
  /** Optional actor username for Passkey begin; defaults to session context. */
  username?: string;
  title?: string;
  description?: string;
  onCancel: () => void;
  /** Called exactly once after the step-up challenge is approved. */
  onConfirmed: (challengeId: string) => void;
};

function base64UrlDecode(value: string): ArrayBuffer {
  const normalized = value
    .replace(/-/g, "+")
    .replace(/_/g, "/")
    .padEnd(value.length + ((4 - (value.length % 4)) % 4), "=");
  const binary = atob(normalized);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);
  return bytes.buffer;
}

function base64UrlEncode(buffer: ArrayBuffer | null): string {
  if (!buffer) return "";
  const bytes = new Uint8Array(buffer);
  let binary = "";
  for (let i = 0; i < bytes.length; i += 1) binary += String.fromCharCode(bytes[i]);
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

export function StepUpConfirmModal({
  open,
  targetUserId,
  organizationSlug,
  username,
  title,
  description,
  onCancel,
  onConfirmed,
}: StepUpConfirmModalProps) {
  const { t } = useTranslation();
  const scope = mfaReplaceMethodsScope(targetUserId);

  const [passcode, setPasscode] = useState("");
  const [totpLoading, setTotpLoading] = useState(false);
  const [passkeyLoading, setPasskeyLoading] = useState(false);
  const [finishError, setFinishError] = useState<string | null>(null);
  const confirmedRef = useRef(false);

  // Bump a session nonce on every closed→open transition so the begin query
  // gets a fresh key (never a reused/stale challenge) and local input resets.
  // This render-phase adjustment is the React-endorsed prop-change pattern.
  const [wasOpen, setWasOpen] = useState(open);
  const [sessionNonce, setSessionNonce] = useState(0);
  if (open !== wasOpen) {
    setWasOpen(open);
    if (open) {
      setSessionNonce((value) => value + 1);
      setPasscode("");
      setFinishError(null);
    }
  }

  // One outstanding begin per open session; TanStack Query owns loading/error
  // state and refetch, avoiding manual setState-in-effect cascades.
  const beginQuery = useQuery({
    queryKey: ["auth-step-up-begin", scope, sessionNonce],
    queryFn: () => beginStepUp(scope),
    enabled: open && targetUserId.trim().length > 0,
    staleTime: 0,
    refetchOnWindowFocus: false,
  });
  const challenge = beginQuery.data ?? null;
  const beginLoading = beginQuery.isFetching;
  const beginError = !targetUserId.trim()
    ? t("common:loadFailed")
    : beginQuery.error
      ? serverErrorMessage(beginQuery.error, t, "common:loadFailed")
      : null;

  // The one-shot confirmation guard must reset per session; mutating a ref
  // during render is forbidden by the repo's react-hooks lint, so do it in an
  // effect (no state update → no cascaded render).
  useEffect(() => {
    if (open) confirmedRef.current = false;
    // sessionNonce only bumps on the same closed→open transition, so `open`
    // alone is the sufficient trigger.
  }, [open]);

  const busy = totpLoading || passkeyLoading;

  const handleConfirmed = useCallback(
    (challengeId: string) => {
      if (confirmedRef.current) return;
      confirmedRef.current = true;
      onConfirmed(challengeId);
    },
    [onConfirmed],
  );

  const submitTotp = async () => {
    const code = passcode.trim();
    if (!challenge || code.length !== 6) {
      setFinishError(t("resource:account.mfaEnterCode"));
      return;
    }
    setTotpLoading(true);
    setFinishError(null);
    try {
      await finishStepUp({
        challengeId: challenge.challengeId,
        operationScope: scope,
        passcode: code,
      });
      handleConfirmed(challenge.challengeId);
    } catch (error) {
      setFinishError(serverErrorMessage(error, t, "resource:account.mfaVerifyFailed"));
      setPasscode("");
    } finally {
      setTotpLoading(false);
    }
  };

  const submitPasskey = async () => {
    if (!challenge) return;
    setPasskeyLoading(true);
    setFinishError(null);
    try {
      let slug = organizationSlug?.trim();
      let actorUsername = username?.trim();
      if (!slug || !actorUsername) {
        const context = await getAuthAccountContext();
        slug = slug || context.account.owner;
        actorUsername = actorUsername || context.account.name;
      }
      if (!slug || !actorUsername) {
        throw new Error(t("common:loadFailed"));
      }

      const begin = await webAuthnAuthenticationBegin(slug, actorUsername);
      const publicKey: PublicKeyCredentialRequestOptions = {
        challenge: base64UrlDecode(begin.challenge),
        rpId: begin.rpId,
        timeout: begin.timeout,
        userVerification: begin.userVerification,
        allowCredentials: begin.allowedCredentialIds?.map((id) => ({
          id: base64UrlDecode(id),
          type: "public-key" as const,
        })),
      };
      const credential = await navigator.credentials?.get({ publicKey });
      if (!credential) {
        // Null result means the ceremony was dismissed; map to AbortError so
        // the catch presents the existing localized "cancelled" copy.
        throw new DOMException("Passkey assertion returned no credential", "AbortError");
      }
      const assertion = credential as PublicKeyCredential & {
        response: AuthenticatorAssertionResponse;
      };
      await finishStepUp({
        challengeId: challenge.challengeId,
        operationScope: scope,
        webauthnChallengeId: begin.challengeId,
        challenge: begin.challenge,
        credentialId: assertion.id,
        signature: base64UrlEncode(assertion.response.signature),
        authenticatorData: base64UrlEncode(assertion.response.authenticatorData),
        clientDataJSON: base64UrlEncode(assertion.response.clientDataJSON),
      });
      handleConfirmed(challenge.challengeId);
    } catch (error) {
      // The operator dismissing the browser/OS prompt is not a verification
      // failure worth a red alert; acknowledge it softly.
      const name = (error as { name?: string } | null)?.name;
      if (name === "NotAllowedError" || name === "AbortError") {
        setFinishError(t("auth:passkey.authenticationCancelled"));
      } else {
        setFinishError(serverErrorMessage(error, t, "common:saveFailed"));
      }
    } finally {
      setPasskeyLoading(false);
    }
  };

  return (
    <Modal
      open={open}
      title={
        <Space>
          <SafetyCertificateOutlined />
          {title ?? t("common:verifyIdentification")}
        </Space>
      }
      onCancel={onCancel}
      closable={!busy}
      mask={{ closable: false }}
      footer={
        <Space>
          <Button onClick={onCancel} disabled={busy}>
            {t("common:cancel")}
          </Button>
          <Button
            type="primary"
            icon={<KeyOutlined />}
            loading={totpLoading}
            disabled={!challenge || beginLoading || passkeyLoading || passcode.trim().length !== 6}
            onClick={submitTotp}
          >
            {t("auth:verifyCode.title")}
          </Button>
        </Space>
      }
      destroyOnHidden
    >
      <Space orientation="vertical" style={{ width: "100%" }} size="middle">
        <Typography.Paragraph style={{ marginBottom: 0 }}>
          {/* 复用禁用 MFA 的既有确认文案：语义即“该操作会降低账户安全等级”，14 语言齐备。 */}
          {description ?? t("common:disableMfaConfirm")}
        </Typography.Paragraph>

        {beginError ? (
          <Alert
            type="error"
            showIcon
            title={beginError}
            action={
              <Button size="small" onClick={() => void beginQuery.refetch()} loading={beginLoading}>
                {t("common:retry")}
              </Button>
            }
          />
        ) : null}
        {beginLoading ? (
          <Typography.Text type="secondary">{t("common:loading")}</Typography.Text>
        ) : null}

        <Input
          size="large"
          aria-label={t("resource:mfa.placeholder.passcode")}
          placeholder="000000"
          value={passcode}
          maxLength={6}
          inputMode="numeric"
          autoComplete="one-time-code"
          disabled={!challenge || busy}
          onChange={(event) => setPasscode(event.target.value.replace(/\D/g, "").slice(0, 6))}
          onPressEnter={submitTotp}
          style={{ textAlign: "center", fontSize: 24, letterSpacing: 8 }}
        />

        {finishError ? <Alert type="error" showIcon title={finishError} /> : null}

        <Button
          block
          icon={<SafetyCertificateOutlined />}
          loading={passkeyLoading}
          disabled={!challenge || beginLoading || totpLoading}
          onClick={submitPasskey}
        >
          {t("resource:organization.mfaMethods.WebAuthn")}
        </Button>
      </Space>
    </Modal>
  );
}

export default StepUpConfirmModal;
