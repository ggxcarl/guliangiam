import { describe, it, expect, vi, afterEach } from "vitest";

import { performAppLogout, broadcastFrontChannelLogout } from "./logout-flow";

type FetchSsoLogout = () => Promise<{ logoutUrls?: unknown }>;
type DestroySession = () => Promise<unknown>;
type Broadcast = (urls: string[]) => Promise<void>;

describe("performAppLogout (FS-011 ordering)", () => {
  afterEach(() => {
    document.querySelectorAll("iframe").forEach((el) => el.remove());
    vi.restoreAllMocks();
  });

  it("fetches SSO logout URLs while the session is valid, then destroys the session and broadcasts", async () => {
    const order: string[] = [];
    const fetchSsoLogout = vi.fn<FetchSsoLogout>(async () => {
      order.push("sso");
      return { logoutUrls: ["https://rp.example.com/logout"] };
    });
    const destroySession = vi.fn<DestroySession>(async () => {
      order.push("logout");
    });
    const broadcast = vi.fn<Broadcast>(async (urls) => {
      order.push(`broadcast:${urls.join(",")}`);
    });

    const result = await performAppLogout({
      fetchSsoLogout,
      destroySession,
      broadcast,
    });

    expect(order).toEqual(["sso", "logout", "broadcast:https://rp.example.com/logout"]);
    expect(fetchSsoLogout).toHaveBeenCalledOnce();
    expect(destroySession).toHaveBeenCalledOnce();
    expect(broadcast).toHaveBeenCalledWith(["https://rp.example.com/logout"]);
    expect(result.logoutUrls).toEqual(["https://rp.example.com/logout"]);
  });

  it("destroys the local session even when SSO URL discovery fails", async () => {
    const fetchSsoLogout = vi.fn<FetchSsoLogout>(async () => {
      throw new Error("401 unauthorized");
    });
    const destroySession = vi.fn<DestroySession>(async () => undefined);
    const broadcast = vi.fn<Broadcast>(async () => undefined);

    const result = await performAppLogout({
      fetchSsoLogout,
      destroySession,
      broadcast,
    });

    expect(destroySession).toHaveBeenCalledOnce();
    expect(broadcast).not.toHaveBeenCalled();
    expect(result.logoutUrls).toEqual([]);
  });

  it("filters invalid URLs and skips broadcasting when the list is empty", async () => {
    const destroySession = vi.fn<DestroySession>(async () => undefined);
    const broadcast = vi.fn<Broadcast>(async () => undefined);

    const result = await performAppLogout({
      fetchSsoLogout: async () => ({
        logoutUrls: ["", 1, null, "https://rp.example.com/end"],
      }),
      destroySession,
      broadcast,
    });

    expect(result.logoutUrls).toEqual(["https://rp.example.com/end"]);
    expect(broadcast).toHaveBeenCalledOnce();
  });

  it("resolves when broadcasting rejects (best-effort) after session destruction", async () => {
    const destroySession = vi.fn<DestroySession>(async () => undefined);

    await expect(
      performAppLogout({
        fetchSsoLogout: async () => ({
          logoutUrls: ["https://rp.example.com/x"],
        }),
        destroySession,
        broadcast: async () => {
          throw new Error("iframe blocked");
        },
      }),
    ).resolves.toBeTruthy();

    expect(destroySession).toHaveBeenCalledOnce();
  });

  it("propagates destroySession failure to the caller", async () => {
    await expect(
      performAppLogout({
        fetchSsoLogout: async () => ({ logoutUrls: [] }),
        destroySession: async () => {
          throw new Error("network down");
        },
      }),
    ).rejects.toThrow("network down");
  });
});

describe("broadcastFrontChannelLogout", () => {
  afterEach(() => {
    document.querySelectorAll("iframe").forEach((el) => el.remove());
  });

  it("creates a hidden iframe per URL and removes each node on load", async () => {
    const done = broadcastFrontChannelLogout(
      ["https://a.example/logout", "https://b.example/logout"],
      { timeoutMs: 10_000 },
    );

    const iframes = Array.from(document.querySelectorAll("iframe"));
    expect(iframes).toHaveLength(2);
    expect(iframes.map((f) => f.getAttribute("src"))).toEqual([
      "https://a.example/logout",
      "https://b.example/logout",
    ]);
    expect(iframes.every((f) => f.style.display === "none")).toBe(true);

    iframes.forEach((f) => f.dispatchEvent(new Event("load")));
    await done;

    expect(document.querySelectorAll("iframe")).toHaveLength(0);
  });
});
