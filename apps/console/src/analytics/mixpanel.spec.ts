import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  DEVICE_ID_STORAGE_KEY,
  DEVICE_USER_STORAGE_KEY,
  MIXPANEL_ENDPOINT,
  postToMixpanel,
} from "./mixpanel";

const fetchMock = vi.fn<typeof fetch>(async () => new Response());

function sentEvent(call = 0): { event: string; properties: Record<string, unknown> } {
  const body = fetchMock.mock.calls[call]?.[1]?.body;
  if (!(body instanceof URLSearchParams)) throw new Error(`no event was sent in call ${call}`);
  return JSON.parse(body.get("data") ?? "")[0];
}

beforeEach(() => {
  fetchMock.mockClear();
  vi.stubGlobal("fetch", fetchMock);
  localStorage.clear();
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("postToMixpanel", () => {
  it("posts one event, without a preflight, a cookie or a location", () => {
    postToMixpanel("development", "viewed_page", { page: "/users", view: "list" });

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] ?? [];
    expect(url).toBe(`${MIXPANEL_ENDPOINT}?ip=0`);
    expect(init).toMatchObject({
      method: "POST",
      credentials: "omit",
      // No `Referer` naming the console's origin, a self-hosted server's address.
      referrerPolicy: "no-referrer",
      keepalive: true,
    });
    expect(init?.body).toBeInstanceOf(URLSearchParams);

    const { event, properties } = sentEvent();
    expect(event).toBe("viewed_page");
    expect(properties).toMatchObject({ page: "/users", view: "list" });
  });

  it("keeps production and development in projects of their own", () => {
    postToMixpanel("production", "viewed_page", { page: "/users" });
    postToMixpanel("development", "viewed_page", { page: "/users" });

    expect(sentEvent(0).properties.token).toBeTruthy();
    expect(sentEvent(1).properties.token).toBeTruthy();
    expect(sentEvent(0).properties.token).not.toBe(sentEvent(1).properties.token);
  });

  it("keeps one random id for the browser and a new one for each event", () => {
    postToMixpanel("development", "viewed_page", { page: "/users" });
    postToMixpanel("development", "viewed_page", { page: "/teams" });

    const first = sentEvent(0).properties;
    const second = sentEvent(1).properties;
    expect(first.distinct_id).toBe(localStorage.getItem(DEVICE_ID_STORAGE_KEY));
    expect(second.distinct_id).toBe(first.distinct_id);
    expect(first.$device_id).toBe(first.distinct_id);
    expect(second.$insert_id).not.toBe(first.$insert_id);
  });

  it("names nobody, and keys the event by the browser, while no one is signed in", () => {
    postToMixpanel("development", "viewed_page", { page: "/login" });

    const { properties } = sentEvent();
    expect(properties.distinct_id).toBe(properties.$device_id);
    expect(properties).not.toHaveProperty("$user_id");
  });

  it("keys an event that carries a user hash by it, and sends no property of that name", () => {
    postToMixpanel("development", "viewed_page", { page: "/users", user_hash: "abc123" });

    const { properties } = sentEvent();
    expect(properties.$user_id).toBe("abc123");
    expect(properties.distinct_id).toBe("abc123");
    expect(properties.$device_id).toBe(localStorage.getItem(DEVICE_ID_STORAGE_KEY));
    expect(properties).not.toHaveProperty("user_hash");
  });

  it("keeps the browser's id from the sign-in page into the session", () => {
    postToMixpanel("development", "viewed_page", { page: "/login" });
    postToMixpanel("development", "viewed_page", { page: "/users", user_hash: "ada" });
    postToMixpanel("development", "viewed_page", { page: "/teams", user_hash: "ada" });

    expect(sentEvent(1).properties.$device_id).toBe(sentEvent(0).properties.$device_id);
    expect(sentEvent(2).properties.$device_id).toBe(sentEvent(0).properties.$device_id);
    expect(localStorage.getItem(DEVICE_USER_STORAGE_KEY)).toBe("ada");
  });

  it("mints a new id for the browser once the person signs out", () => {
    postToMixpanel("development", "viewed_page", { page: "/users", user_hash: "ada" });
    postToMixpanel("development", "viewed_page", { page: "/login" });
    postToMixpanel("development", "viewed_page", { page: "/users", user_hash: "grace" });

    const [ada, signedOut, grace] = [0, 1, 2].map((call) => sentEvent(call).properties);
    expect(signedOut?.$device_id).not.toBe(ada?.$device_id);
    // The next person's sign-in page is theirs, not the last person's.
    expect(grace?.$device_id).toBe(signedOut?.$device_id);
  });

  it("mints a new id for the browser when another person is signed in", () => {
    postToMixpanel("development", "viewed_page", { page: "/users", user_hash: "ada" });
    postToMixpanel("development", "viewed_page", { page: "/users", user_hash: "grace" });

    expect(sentEvent(1).properties.$device_id).not.toBe(sentEvent(0).properties.$device_id);
    expect(localStorage.getItem(DEVICE_USER_STORAGE_KEY)).toBe("grace");
  });

  it("never throws: not without storage, and not when the request fails", () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("blocked");
    });
    fetchMock.mockRejectedValueOnce(new Error("offline"));

    expect(() => postToMixpanel("development", "viewed_page", { page: "/users" })).not.toThrow();
    expect(() => postToMixpanel("development", "viewed_page", { page: "/teams" })).not.toThrow();
    // Without storage the page still reads as one visitor.
    expect(sentEvent(1).properties.distinct_id).toBe(sentEvent(0).properties.distinct_id);
  });

  it("sends from a page not served securely, where the browser has no randomUUID", () => {
    const getRandomValues = crypto.getRandomValues.bind(crypto);
    vi.stubGlobal("crypto", { getRandomValues });

    postToMixpanel("development", "viewed_page", { page: "/users" });

    const { properties } = sentEvent();
    expect(properties.distinct_id).toBe(localStorage.getItem(DEVICE_ID_STORAGE_KEY));
    expect(properties.distinct_id).toMatch(/^[0-9a-f]{32}$/);
    expect(properties.$insert_id).toMatch(/^[0-9a-f]{32}$/);
  });
});
