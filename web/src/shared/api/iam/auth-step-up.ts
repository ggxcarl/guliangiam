/**
 * Session step-up (AAL2) client — POST /auth/step-up/{begin,finish}.
 *
 * A step-up challenge is bound server-side to the current session and an
 * operation scope. Destructive MFA replacement reuses scope
 * `mfa.replace_methods:<targetUserId>`; the issued challengeId is then presented
 * once to PUT .../mfa-methods and consumed atomically with the replacement.
 */
import { z } from "zod";

import { requestDocumentJson } from "../http";
import { AUTH_STEP_UP_BEGIN, AUTH_STEP_UP_FINISH } from "../paths";

const jsonHeaders = { "Content-Type": "application/json" };

export const MFA_REPLACE_METHODS_SCOPE_PREFIX = "mfa.replace_methods:";

/** Canonical operation scope for replacing one account's MFA methods. */
export function mfaReplaceMethodsScope(targetUserId: string): string {
  return `${MFA_REPLACE_METHODS_SCOPE_PREFIX}${String(targetUserId ?? "").trim()}`;
}

const stepUpBeginResultSchema = z.object({
  challengeId: z.string(),
  operationScope: z.string(),
  expiresAt: z.string(),
});
export type StepUpBeginResult = z.infer<typeof stepUpBeginResultSchema>;

export type StepUpFinishPayload = {
  challengeId: string;
  operationScope: string;
  /** TOTP branch. */
  passcode?: string;
  /** Passkey branch (assertion material from the WebAuthn ceremony). */
  webauthnChallengeId?: string;
  challenge?: string;
  credentialId?: string;
  signature?: string;
  authenticatorData?: string;
  clientDataJSON?: string;
};

const stepUpFinishResultSchema = z.object({
  assuranceLevel: z.string(),
  sessionId: z.string(),
  operationScope: z.string(),
  elevatedAt: z.string(),
});
export type StepUpFinishResult = z.infer<typeof stepUpFinishResultSchema>;

export async function beginStepUp(operationScope: string): Promise<StepUpBeginResult> {
  const response = await requestDocumentJson(AUTH_STEP_UP_BEGIN, {
    method: "POST",
    body: JSON.stringify({ operationScope }),
    headers: jsonHeaders,
  });
  return stepUpBeginResultSchema.parse(response);
}

export async function finishStepUp(payload: StepUpFinishPayload): Promise<StepUpFinishResult> {
  const response = await requestDocumentJson(AUTH_STEP_UP_FINISH, {
    method: "POST",
    body: JSON.stringify(payload),
    headers: jsonHeaders,
  });
  return stepUpFinishResultSchema.parse(response);
}
