import { useEffect } from "react";
import type { QueryClient } from "@tanstack/react-query";

import { queryKeys } from "@/shared/api/query-keys";

export const PROFILE_SYNC_STORAGE_KEY = "guliangiam:profile-sync:v1";

const PROFILE_SYNC_VERSION = 1;
let eventSequence = 0;

type ProfileSyncEvent = {
  v: number;
  userId: string;
  eventId: string;
};

type TouchedForm = {
  isFieldsTouched: () => boolean;
};

type SnapshotForm = {
  getTouchedFields?: () => string[];
  setFields: (fields: { name: string; touched: false }[]) => void;
};

export function clearTouchedFields(form: SnapshotForm, names: string[]): void {
  const allowed = new Set(names);
  const touchedNames = (form.getTouchedFields?.() ?? names).filter((name) => allowed.has(name));
  if (touchedNames.length > 0) {
    form.setFields(touchedNames.map((name) => ({ name, touched: false })));
  }
}

/**
 * Clears touched metadata only for submitted fields whose current value still
 * matches the submission. Edits made while the request was pending stay dirty
 * and therefore keep the next external snapshot from replacing them.
 */
export function clearSubmittedTouchedFields(
  form: SnapshotForm & { getFieldValue: (name: string) => unknown },
  values: Record<string, unknown>,
): void {
  const unchangedNames = Object.keys(values).filter((name) => {
    const current = form.getFieldValue(name);
    try {
      return JSON.stringify(current) === JSON.stringify(values[name]);
    } catch {
      return Object.is(current, values[name]);
    }
  });
  clearTouchedFields(form, unchangedNames);
}

type PreserveFormRef = {
  current: boolean;
};

type ExternalSyncRef = {
  current: boolean;
};

export function publishProfileSync(userId: string | undefined): void {
  if (!userId || typeof window === "undefined") return;
  eventSequence += 1;
  const event: ProfileSyncEvent = {
    v: PROFILE_SYNC_VERSION,
    userId,
    eventId: `${Date.now()}:${eventSequence}`,
  };
  try {
    // storage events are delivered to other documents, not the writer. The
    // event id makes consecutive saves distinguishable even in one millisecond.
    window.localStorage.setItem(PROFILE_SYNC_STORAGE_KEY, JSON.stringify(event));
  } catch {
    // Same-tab cache invalidation has already happened. Storage can be blocked
    // by privacy policy; cross-tab refresh is an enhancement, not a write gate.
  }
}

function parseProfileSyncEvent(raw: string | null): ProfileSyncEvent | null {
  if (!raw) return null;
  try {
    const value = JSON.parse(raw) as Partial<ProfileSyncEvent>;
    if (
      value.v !== PROFILE_SYNC_VERSION ||
      typeof value.userId !== "string" ||
      !value.userId ||
      typeof value.eventId !== "string"
    ) {
      return null;
    }
    return value as ProfileSyncEvent;
  } catch {
    return null;
  }
}

export function subscribeProfileSync(userId: string | undefined, onChange: () => void): () => void {
  if (!userId || typeof window === "undefined") return () => undefined;

  const onStorage = (event: StorageEvent) => {
    if (event.key !== PROFILE_SYNC_STORAGE_KEY) return;
    const payload = parseProfileSyncEvent(event.newValue);
    if (!payload || payload.userId !== userId) return;
    onChange();
  };

  window.addEventListener("storage", onStorage);
  return () => window.removeEventListener("storage", onStorage);
}

export function invalidateProfileIdentityCaches(
  queryClient: QueryClient,
  options: { includeSession: boolean },
): Promise<void> {
  const invalidations: Promise<unknown>[] = [
    queryClient.invalidateQueries({ queryKey: ["user"] }),
    queryClient.invalidateQueries({ queryKey: ["users"] }),
  ];
  if (options.includeSession) {
    invalidations.push(
      queryClient.invalidateQueries({ queryKey: ["auth", "account"] }),
      queryClient.invalidateQueries({ queryKey: queryKeys.session.all }),
      queryClient.invalidateQueries({ queryKey: ["session", "current"] }),
    );
  }
  return Promise.all(invalidations).then(() => undefined);
}

/**
 * Refreshes identity projections after another tab saves the same user.
 * Dirty forms are preserved: React Query may update lists and the top bar, but
 * the page-specific effect must skip replaying the snapshot into its form.
 * Optimistic-lock conflicts remain the authority for stale revisions; this
 * channel never auto-merges values or retries the save automatically.
 */
export function useProfileIdentitySync({
  userId,
  queryClient,
  form,
  preserveFormRef,
  externalSyncRef,
  onExternalChange,
  includeSession,
}: {
  userId: string | undefined;
  queryClient: QueryClient;
  form: TouchedForm;
  preserveFormRef?: PreserveFormRef;
  externalSyncRef?: ExternalSyncRef;
  onExternalChange?: () => void;
  includeSession: boolean;
}): void {
  useEffect(() => {
    return subscribeProfileSync(userId, () => {
      if (preserveFormRef) preserveFormRef.current = form.isFieldsTouched();
      if (externalSyncRef) externalSyncRef.current = true;
      onExternalChange?.();
      void invalidateProfileIdentityCaches(queryClient, { includeSession });
    });
  }, [
    userId,
    queryClient,
    form,
    preserveFormRef,
    externalSyncRef,
    onExternalChange,
    includeSession,
  ]);
}
