import { act, renderHook } from "@testing-library/react";
import { QueryClient } from "@tanstack/react-query";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  PROFILE_SYNC_STORAGE_KEY,
  publishProfileSync,
  subscribeProfileSync,
  useProfileIdentitySync,
} from "./profile-sync";

function storagePayload(userId: string, eventId = "event-1") {
  return JSON.stringify({ v: 1, userId, eventId });
}

function dispatchProfileStorage(raw: string | null, key = PROFILE_SYNC_STORAGE_KEY) {
  window.dispatchEvent(new StorageEvent("storage", { key, newValue: raw }));
}

describe("profile cross-tab sync", () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("publishes only the user id and a unique event envelope", () => {
    publishProfileSync("user-1");
    publishProfileSync("user-1");
    const first = JSON.parse(window.localStorage.getItem(PROFILE_SYNC_STORAGE_KEY) ?? "{}");
    expect(first).toMatchObject({ v: 1, userId: "user-1" });
    expect(first.eventId).toEqual(expect.any(String));

    const eventIds = new Set([first.eventId]);
    // Capture the second write through the storage setter without relying on
    // jsdom delivering same-document storage events.
    const setter = vi.spyOn(Storage.prototype, "setItem");
    publishProfileSync("user-1");
    const secondRaw = setter.mock.calls.at(-1)?.[1];
    const second = JSON.parse(secondRaw ?? "{}");
    eventIds.add(second.eventId);
    expect(eventIds.size).toBe(2);
    expect(first).not.toHaveProperty("displayName");
    expect(first).not.toHaveProperty("email");
  });

  it("subscribes only to valid events for the requested user", () => {
    const onChange = vi.fn<() => void>();
    const unsubscribe = subscribeProfileSync("user-1", onChange);

    dispatchProfileStorage(storagePayload("user-2"));
    dispatchProfileStorage("not-json");
    dispatchProfileStorage(JSON.stringify({ v: 2, userId: "user-1", eventId: "x" }));
    dispatchProfileStorage(storagePayload("user-1"), "unrelated-key");
    expect(onChange).not.toHaveBeenCalled();

    dispatchProfileStorage(storagePayload("user-1"));
    expect(onChange).toHaveBeenCalledTimes(1);
    unsubscribe();
    dispatchProfileStorage(storagePayload("user-1", "event-2"));
    expect(onChange).toHaveBeenCalledTimes(1);
  });

  it("invalidates identity caches and preserves a dirty form", async () => {
    const queryClient = new QueryClient();
    const invalidateSpy = vi
      .spyOn(queryClient, "invalidateQueries")
      .mockResolvedValue(undefined as never);
    const form = { isFieldsTouched: vi.fn<() => boolean>(() => true) };
    const preserve = { current: false };

    renderHook(() =>
      useProfileIdentitySync({
        userId: "user-1",
        queryClient,
        form,
        preserveFormRef: preserve,
        includeSession: true,
      }),
    );

    await act(async () => {
      dispatchProfileStorage(storagePayload("user-1"));
      await Promise.resolve();
    });

    expect(preserve.current).toBe(true);
    for (const queryKey of [
      ["user"],
      ["users"],
      ["auth", "account"],
      ["session"],
      ["session", "current"],
    ]) {
      expect(invalidateSpy).toHaveBeenCalledWith({ queryKey });
    }
    queryClient.clear();
  });

  it("clears touched metadata without changing field values", async () => {
    const { clearTouchedFields } = await import("./profile-sync");
    const form = {
      setFields: vi.fn<(fields: { name: string; touched: false }[]) => void>(),
    };

    clearTouchedFields(form, ["displayName", "email"]);

    expect(form.setFields).toHaveBeenCalledWith([
      { name: "displayName", touched: false },
      { name: "email", touched: false },
    ]);
  });

  it("does not preserve a clean form and can exclude session projections", async () => {
    const queryClient = new QueryClient();
    const invalidateSpy = vi
      .spyOn(queryClient, "invalidateQueries")
      .mockResolvedValue(undefined as never);
    const form = { isFieldsTouched: vi.fn<() => boolean>(() => false) };
    const preserve = { current: false };

    renderHook(() =>
      useProfileIdentitySync({
        userId: "user-1",
        queryClient,
        form,
        preserveFormRef: preserve,
        includeSession: false,
      }),
    );

    await act(async () => {
      dispatchProfileStorage(storagePayload("user-1"));
      await Promise.resolve();
    });

    expect(preserve.current).toBe(false);
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ["user"] });
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ["users"] });
    expect(invalidateSpy).not.toHaveBeenCalledWith({ queryKey: ["auth", "account"] });
    expect(invalidateSpy).not.toHaveBeenCalledWith({ queryKey: ["session"] });
    queryClient.clear();
  });
});
