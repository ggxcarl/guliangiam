import { describe, expect, it, vi } from "vitest";
import type { ApplicationItem, UserDetailItem } from "@/shared/types/domain";
import { submitPromptResponse } from "./auth-prompt-submit";

describe("submitPromptResponse redirect safety", () => {
  it("falls back to in-app login instead of assigning a dangerous redirect target", async () => {
    const assign = vi.fn<(url: string) => void>();
    const navigate = vi.fn<(to: string, options?: { replace?: boolean }) => void>();
    const search = `?${new URLSearchParams({
      redirectUri: "javascript:alert(document.domain)",
      code: "code-1",
      state: "state-1",
    }).toString()}`;

    await submitPromptResponse({
      application: { organization: "built-in", name: "demo" } as ApplicationItem,
      draftUser: {} as UserDetailItem,
      shouldUseRegionSubmit: false,
      shouldPromptRegion: false,
      search,
      navigate,
      showSuccess: vi.fn<(message: string) => void>(),
      loadStoredSigninUrlImpl: () => "",
      windowObject: { location: { assign } } as unknown as Window,
    });

    expect(assign).not.toHaveBeenCalled();
    expect(navigate).toHaveBeenCalledWith("/login?organization=built-in&application=demo", {
      replace: true,
    });
  });
});
