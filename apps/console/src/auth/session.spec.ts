import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  _resetSessionForTesting,
  fetchSession,
  invalidateSessionCache,
  sanitizeNextPath,
  sessionPage,
  signOut,
} from "./session";
import { csrf } from "@/api/zitadel";
import { _resetRuntimeForTesting, _setRuntimeForTesting } from "@/runtime/runtime";
import { makeTestSession } from "@/test/session.fixture";
import { server } from "@/test/msw";
import { projectOf } from "@/test/project-of";

beforeEach(() => {
  _resetSessionForTesting();
  // The session's path names the console's project, as the server's runtime
  // document gives it.
  _setRuntimeForTesting({ mode: "standalone", console_project_id: "proj_test" });
  vi.spyOn(sessionPage, "reload").mockImplementation(() => undefined);
});
afterEach(() => {
  csrf.forget();
  _resetRuntimeForTesting();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

/**
 * Answers GET /sessions/me with `user_id`, with a 401 when it is null, or with
 * a 502 for "unreachable".
 */
function stubSession(userId: string | null | "unreachable") {
  server.use(
    http.get("*/projects/:project_id/sessions/me", () => {
      if (userId === "unreachable") return HttpResponse.text("bad gateway", { status: 502 });
      return userId
        ? HttpResponse.json(makeTestSession({ user_id: userId }))
        : HttpResponse.json({ code: "auth.unauthorized", message: "no" }, { status: 401 });
    }),
  );
}

/** Answers GET /sessions/me with a session built from `overrides`. */
function stubSessionBody(overrides: Parameters<typeof makeTestSession>[0]) {
  server.use(
    http.get("*/projects/:project_id/sessions/me", () =>
      HttpResponse.json(makeTestSession(overrides)),
    ),
  );
}

/** Answers GET /sessions/me/csrf with `respond`; reports how often it was asked. */
function stubCsrf(respond: () => Response | Promise<Response>) {
  let calls = 0;
  server.use(
    http.get("*/projects/:project_id/sessions/me/csrf", () => {
      calls++;
      return respond();
    }),
  );
  return () => calls;
}

const token = (value: string) => () => HttpResponse.json({ csrf_token: value });

/** The session, once the token read it started has landed too. */
async function fetchSessionSettled() {
  const session = await fetchSession();
  await csrf.settled();
  return session;
}
const failing = () => HttpResponse.json({ code: "internal", message: "no" }, { status: 500 });

/** What the console's fetch does on a 403 auth.csrf_invalid: ask for a token to retry with. */
function rejectWrite(): Promise<string | undefined> {
  return csrf.refresh();
}

describe("fetchSession", () => {
  it("returns the session and sets the CSRF token", async () => {
    stubSession("user_a");
    stubCsrf(token("tok"));

    expect(await fetchSessionSettled()).toMatchObject({ state: "active" });
    await vi.waitFor(() => expect(csrf.token).toBe("tok"));
  });

  // The token is a round trip of its own, and only a write needs it: the
  // screen's reads must not wait behind it.
  it("answers before the token read lands", async () => {
    stubSession("user_a");
    let release: (() => void) | undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    stubCsrf(async () => {
      await held;
      return HttpResponse.json({ csrf_token: "tok" });
    });

    expect(await fetchSession()).toMatchObject({ state: "active" });
    expect(csrf.token).toBeUndefined();
    release?.();
    await vi.waitFor(() => expect(csrf.token).toBe("tok"));
  });

  // A read that started for one session and lands after it ended would arm
  // the next person's writes with the last one's token.
  it("does not keep a token that lands after the session was dropped", async () => {
    stubSession("user_a");
    let release: (() => void) | undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    const calls = stubCsrf(async () => {
      await held;
      return HttpResponse.json({ csrf_token: "tok_old" });
    });

    await fetchSession();
    await vi.waitFor(() => expect(calls()).toBe(1));
    invalidateSessionCache();
    release?.();
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(csrf.token).toBeUndefined();
  });

  // Only the session decides whether someone is signed in: an old server
  // without /sessions/me/csrf, a proxy that does not forward it, or a transient
  // failure of just that read must not bounce a signed-in user to /login.
  it("keeps the user signed in when only the token read fails", async () => {
    stubSession("user_a");
    stubCsrf(failing);

    expect(await fetchSessionSettled()).toMatchObject({ state: "active" });
    expect(csrf.token).toBeUndefined();
  });

  // A signed-out check (/login, the claim page, the 401 boundary) never asks
  // for a token it is certain not to get.
  it("reports no session on a 401, without asking for a token", async () => {
    stubSession(null);
    const calls = stubCsrf(failing);

    expect(await fetchSessionSettled()).toBeNull();
    expect(calls()).toBe(0);
  });

  // The token is stable for the life of a cookie: re-validating the session
  // after the cache window does not read it again, so a failing read there
  // cannot wipe a token that works.
  it("reads the token once, not on every re-validation", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    stubSession("user_a");
    const calls = stubCsrf(token("tok"));
    await fetchSessionSettled();

    vi.setSystemTime(Date.now() + 60_000);
    stubCsrf(failing);
    await fetchSessionSettled();

    expect(calls()).toBe(1);
    expect(csrf.token).toBe("tok");
  });

  // Another tab signed in as someone else. Loading their token here would arm
  // this page's open forms to write as them, so the page starts over instead.
  it("starts over, without loading the new person's token, when someone else is signed in", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    stubSession("user_a");
    stubCsrf(token("tok_a"));
    await fetchSessionSettled();

    vi.setSystemTime(Date.now() + 60_000);
    stubSession("user_b");
    const calls = stubCsrf(token("tok_b"));
    // It never settles: answering null would send the guard to /login while
    // the reload is pending.
    let settled = false;
    void fetchSession().then(() => {
      settled = true;
    });

    await vi.waitFor(() => expect(sessionPage.reload).toHaveBeenCalledOnce());
    expect(settled).toBe(false);
    expect(calls()).toBe(0);
    expect(csrf.token).toBeUndefined();
  });

  // The person belongs to the document, so losing the session does not clear
  // it: the same person signing in again carries on, and anyone else means a
  // fresh document.
  describe.each([
    ["a 401", () => stubSession(null)],
    ["an anonymous session", () => stubSessionBody({ user_id: undefined })],
    ["an expired session", () => stubSessionBody({ user_id: "user_a", state: "expired" })],
  ] as const)("after %s", (_, loseSession) => {
    async function signInThenLose() {
      vi.useFakeTimers({ toFake: ["Date"] });
      stubSession("user_a");
      stubCsrf(token("tok_a"));
      await fetchSessionSettled();

      vi.setSystemTime(Date.now() + 60_000);
      loseSession();
      expect(await fetchSessionSettled()).toBeNull();
      // The token belonged to the lost session.
      expect(csrf.token).toBeUndefined();
    }

    it("carries on when the same person signs in again", async () => {
      await signInThenLose();
      stubSession("user_a");
      stubCsrf(token("tok_a2"));

      expect(await fetchSessionSettled()).toMatchObject({ user_id: "user_a" });
      await vi.waitFor(() => expect(csrf.token).toBe("tok_a2"));
      expect(sessionPage.reload).not.toHaveBeenCalled();
    });

    it("starts over when someone else signs in", async () => {
      await signInThenLose();
      stubSession("user_b");
      const calls = stubCsrf(token("tok_b"));

      void fetchSession();
      await vi.waitFor(() => expect(sessionPage.reload).toHaveBeenCalledOnce());
      expect(calls()).toBe(0);
      expect(csrf.token).toBeUndefined();
    });
  });

  // The 401 boundary drops the cache to read the session afresh; that must not
  // drop the person with it, or the boundary would adopt someone else in place.
  it("starts over after a cache drop when someone else is signed in", async () => {
    stubSession("user_a");
    stubCsrf(token("tok_a"));
    await fetchSessionSettled();

    invalidateSessionCache();
    stubSession("user_b");
    void fetchSession();

    await vi.waitFor(() => expect(sessionPage.reload).toHaveBeenCalledOnce());
    expect(csrf.token).toBeUndefined();
  });

  it("waits out a short Retry-After and reads the session once more", async () => {
    let calls = 0;
    server.use(
      http.get("*/projects/:project_id/sessions/me", () => {
        calls++;
        return calls === 1
          ? HttpResponse.json(
              { code: "unavailable", message: "The service is starting. Try again shortly." },
              { status: 503, headers: { "retry-after": "0" } },
            )
          : HttpResponse.json(makeTestSession({ user_id: "user_a" }));
      }),
    );
    stubCsrf(token("tok_a"));

    expect(await fetchSessionSettled()).toMatchObject({ user_id: "user_a" });
    expect(calls).toBe(2);
  });

  it("reads a region's refusal as an error, not as signed out", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    stubSession("user_a");
    stubCsrf(token("tok_a"));
    await fetchSessionSettled();

    vi.setSystemTime(Date.now() + 60_000);
    server.use(
      http.get("*/projects/:project_id/sessions/me", () =>
        HttpResponse.json(
          { code: "auth.csrf_invalid", message: "origin", details: { reason: "cell.origin" } },
          { status: 403 },
        ),
      ),
    );
    await expect(fetchSessionSettled()).rejects.toMatchObject({ status: 403 });
    expect(csrf.token).toBe("tok_a");
  });

  it("keeps the person when the session cannot be read", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    stubSession("user_a");
    stubCsrf(token("tok_a"));
    await fetchSessionSettled();

    vi.setSystemTime(Date.now() + 60_000);
    stubSession("unreachable");
    // An outage is not a sign-out: the read rejects rather than answering null.
    await expect(fetchSessionSettled()).rejects.toMatchObject({ status: 502 });
    expect(csrf.token).toBe("tok_a");

    stubSession("user_b");
    void fetchSession();
    await vi.waitFor(() => expect(sessionPage.reload).toHaveBeenCalledOnce());
  });
});

// On localhost the console and the apps share one cookie jar, so the cookie may
// hold an app's session. It signs no one in to the console.
describe("fetchSession, held to the console's project", () => {
  beforeEach(() => {
    _setRuntimeForTesting({ mode: "standalone", console_project_id: "proj_platform" });
  });

  it("names the console's project in the session read", async () => {
    const urls: string[] = [];
    server.use(
      http.get("*/projects/:project_id/sessions/me", ({ request }) => {
        urls.push(request.url);
        return HttpResponse.json(makeTestSession({ project_id: "proj_platform" }));
      }),
    );
    stubCsrf(token("tok"));

    expect(await fetchSessionSettled()).toMatchObject({ project_id: "proj_platform" });
    expect(projectOf(urls[0] ?? "")).toBe("proj_platform");
  });

  it.each([
    [
      "the server refuses it",
      () =>
        HttpResponse.json(
          { code: "sess.project_mismatch", message: "different project" },
          { status: 403 },
        ),
    ],
    [
      "an older server answers for it",
      () => HttpResponse.json(makeTestSession({ project_id: "proj_app" })),
    ],
  ])("reports no session for an app's session when %s", async (_label, respond) => {
    server.use(http.get("*/projects/:project_id/sessions/me", respond));
    const calls = stubCsrf(failing);

    expect(await fetchSessionSettled()).toBeNull();
    expect(calls()).toBe(0);
  });

  it("names the console's project in the token read", async () => {
    stubSessionBody({ project_id: "proj_platform" });
    const urls: string[] = [];
    server.use(
      http.get("*/projects/:project_id/sessions/me/csrf", ({ request }) => {
        urls.push(request.url);
        return HttpResponse.json({ csrf_token: "tok" });
      }),
    );

    await fetchSessionSettled();
    await vi.waitFor(() => expect(csrf.token).toBe("tok"));
    expect(projectOf(urls[0] ?? "")).toBe("proj_platform");
  });

  // The server refuses to revoke an app's session the cookie holds, so signing
  // out of the console never signs anyone out of the app.
  it("names the console's project in the sign-out, and takes its refusal as signed out", async () => {
    const urls: string[] = [];
    server.use(
      http.delete("*/projects/:project_id/sessions/me", ({ request }) => {
        urls.push(request.url);
        return HttpResponse.json(
          { code: "sess.project_mismatch", message: "different project" },
          { status: 403 },
        );
      }),
    );

    await expect(signOut()).resolves.toBeUndefined();
    expect(projectOf(urls[0] ?? "")).toBe("proj_platform");
  });
});

describe("CSRF rejection", () => {
  it("hands back a fresh token when the same person is still signed in", async () => {
    stubSession("user_a");
    stubCsrf(failing);
    await fetchSessionSettled();
    expect(csrf.token).toBeUndefined();

    stubCsrf(token("tok"));
    // The token comes back, so customFetch retries the write once with it.
    expect(await rejectWrite()).toBe("tok");

    expect(csrf.token).toBe("tok");
    expect(sessionPage.reload).not.toHaveBeenCalled();
  });

  // Another tab signed in as someone else: the refused write is not replayed
  // under that session, and the page, which still shows the first person,
  // starts over with everything cached for them dropped.
  it("starts over when someone else is signed in now", async () => {
    stubSession("user_a");
    stubCsrf(token("tok_a"));
    await fetchSessionSettled();

    stubSession("user_b");
    stubCsrf(token("tok_b"));
    // Nothing to retry with: the write is not replayed as user_b.
    expect(await rejectWrite()).toBeUndefined();

    expect(sessionPage.reload).toHaveBeenCalledOnce();
    expect(csrf.token).toBeUndefined();
  });

  it("starts over when nobody is signed in any more", async () => {
    stubSession("user_a");
    stubCsrf(token("tok_a"));
    await fetchSessionSettled();

    stubSession(null);
    expect(await rejectWrite()).toBeUndefined();

    expect(sessionPage.reload).toHaveBeenCalledOnce();
    expect(csrf.token).toBeUndefined();
  });

  // A network blip on the re-check must not cost the person their page: the
  // write stays refused for them to retry, and nothing else changes.
  it("keeps the page when the session cannot be read", async () => {
    stubSession("user_a");
    stubCsrf(token("tok_a"));
    await fetchSessionSettled();

    stubSession("unreachable");
    expect(await rejectWrite()).toBeUndefined();

    expect(sessionPage.reload).not.toHaveBeenCalled();
    expect(csrf.token).toBe("tok_a");
  });

  // Only the server's project-mismatch answer means another project's session.
  // Any other 403 on the re-check (a proxy, a firewall) is an unreadable
  // session, which must not cost the person their page.
  it("keeps the page when the re-check is refused for another reason", async () => {
    _setRuntimeForTesting({ mode: "standalone", console_project_id: "proj_test" });
    stubSession("user_a");
    stubCsrf(token("tok_a"));
    await fetchSessionSettled();

    server.use(
      http.get("*/projects/:project_id/sessions/me", () =>
        HttpResponse.text("<html>Forbidden</html>", { status: 403 }),
      ),
    );
    expect(await rejectWrite()).toBeUndefined();

    expect(sessionPage.reload).not.toHaveBeenCalled();
    expect(csrf.token).toBe("tok_a");
  });

  // Without a recorded person there is nothing to compare the session to, so
  // no token is handed back and nothing is retried.
  it("does not retry when this page has no person yet", async () => {
    stubSession("user_b");
    stubCsrf(token("tok_b"));

    expect(await rejectWrite()).toBeUndefined();
    expect(csrf.token).toBeUndefined();
    expect(sessionPage.reload).not.toHaveBeenCalled();
  });

  // A navigation's fetchSession can see the other person first and start over
  // while the re-check is still reading: the page reloads once, not twice.
  it("leaves a start-over that happened meanwhile alone", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    stubSession("user_a");
    stubCsrf(token("tok_a"));
    await fetchSessionSettled();

    vi.setSystemTime(Date.now() + 60_000);
    let answer!: () => void;
    const held = new Promise<void>((resolve) => (answer = resolve));
    let reads = 0;
    server.use(
      http.get("*/projects/:project_id/sessions/me", async () => {
        // The re-check's read is held until fetchSession has started over.
        if (reads++ === 0) await held;
        return HttpResponse.json(makeTestSession({ user_id: "user_b" }));
      }),
    );
    stubCsrf(token("tok_b"));

    const rejected = rejectWrite();
    void fetchSession();
    await vi.waitFor(() => expect(sessionPage.reload).toHaveBeenCalledOnce());
    answer();

    expect(await rejected).toBeUndefined();
    expect(sessionPage.reload).toHaveBeenCalledOnce();
    expect(csrf.token).toBeUndefined();
  });
});

describe("signOut", () => {
  /** Answers DELETE /sessions/me: 204 with the token `want`, else the CSRF refusal. */
  function stubRevoke(want: string) {
    const sent: (string | null)[] = [];
    server.use(
      http.delete("*/projects/:project_id/sessions/me", ({ request }) => {
        const csrf = request.headers.get("x-zitadel-csrf");
        sent.push(csrf);
        return csrf === want
          ? new HttpResponse(null, { status: 204 })
          : HttpResponse.json({ code: "auth.csrf_invalid", message: "csrf" }, { status: 403 });
      }),
    );
    return sent;
  }

  it("sends the session's CSRF token and drops the cached session after", async () => {
    stubSession("user_a");
    stubCsrf(token("tok"));
    await fetchSessionSettled();
    const sent = stubRevoke("tok");

    await signOut();

    expect(sent).toEqual(["tok"]);
    expect(csrf.token).toBeUndefined();
    stubSession(null);
    expect(await fetchSessionSettled()).toBeNull();
  });

  // No token yet (its read failed at load): the revoke is refused, the
  // re-check reads the session to hand back a token, and the retry signs out.
  // That re-check cached the session, so it must not outlive the sign-out, or
  // /login would read it and bounce straight back into the console.
  it("drops the session the refused token's re-check cached", async () => {
    stubSession("user_a");
    stubCsrf(failing);
    await fetchSessionSettled();
    expect(csrf.token).toBeUndefined();
    stubCsrf(token("tok"));
    const sent = stubRevoke("tok");

    await signOut();

    expect(sent).toEqual([null, "tok"]);
    stubSession(null);
    expect(await fetchSessionSettled()).toBeNull();
    expect(sessionPage.reload).not.toHaveBeenCalled();
  });
});

describe("sanitizeNextPath", () => {
  it.each([
    ["/", "/"],
    ["/users", "/users"],
    ["/users?tab=x", "/users?tab=x"],
    ["/users?project=proj_test#top", "/users?project=proj_test#top"],
    // Only where the browser goes is checked: a URL in the query stays the
    // screen's own business.
    ["/users?q=https://app.example", "/users?q=https://app.example"],
  ])("keeps %s", (next, path) => {
    expect(sanitizeNextPath(next)).toBe(path);
  });

  // The login screen joins the path with the deployment prefix, which a `..`
  // left in place would climb out of.
  it.each([
    ["/users/../schemas", "/schemas"],
    ["/../users", "/users"],
    ["/./users?tab=x", "/users?tab=x"],
  ])("collapses the dot segments in %s", (next, path) => {
    expect(sanitizeNextPath(next)).toBe(path);
  });

  it.each([
    ["no value", undefined],
    ["an empty value", ""],
    ["a path without a leading slash", "users"],
    ["an absolute URL", "https://evil.example/phish"],
    ["a protocol-relative URL", "//evil.example"],
    // Browsers read `\` as `/`.
    ["a backslash", "/\\evil.example"],
    ["a backslash further in", "/users/\\evil.example"],
    // Browsers drop tabs and newlines.
    ["a tab", "/\t/evil.example"],
    ["a newline", "/\n/evil.example"],
    ["a carriage return", "/\r/evil.example"],
    ["another control character", "/\u0000/evil.example"],
    ["DEL", "/\u007f/evil.example"],
    // Each of these collapses to //evil.example.
    ["a dot segment before //", "/.//evil.example"],
    ["a parent segment before //", "/users/..//evil.example"],
    ["an encoded dot segment before //", "/%2e//evil.example"],
  ])("refuses %s", (_, next) => {
    expect(sanitizeNextPath(next)).toBeUndefined();
  });
});
