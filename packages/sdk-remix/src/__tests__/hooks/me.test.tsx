/** @jsxImportSource remix/component */
import { it } from "@zitadel/api-mock/vitest-browser";
import type { GetMyUser200 } from "@zitadel/api/generated/model";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { HttpResponse, http } from "msw";
import { on, type Handle } from "remix/component";
import { render } from "remix/component/test";
import { describe, expect, vi } from "vitest";

import {
  useMyProfile,
  useMyUserSchema,
  useMySessionDetails,
  useMySessions,
  useMyPasskeys,
  useMyIdentityLinks,
  useMyConsents,
  useMyPasswordState,
  useMyAccessTokens,
  useMyTeams,
} from "../../components";

configureZitadel({ projectId: "remix-me", proxyPath: "/__nextgen" });

const PROFILE: GetMyUser200 = {
  id: "ada-lovelace",
  schema: "schema_person",
  attributes: { name: "Ada Lovelace" },
  metadata: {
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
    status: "active",
  },
};

const HOOKS = {
  useMyProfile,
  useMyUserSchema,
  useMySessionDetails,
  useMySessions,
  useMyPasskeys,
  useMyIdentityLinks,
  useMyConsents,
  useMyPasswordState,
  useMyAccessTokens,
  useMyTeams,
};

/**
 * A component that reads the profile and renders its status, its id, and a button that refreshes it.
 *
 * @param handle - The component's handle.
 * @returns The render function.
 */
function Profile(handle: Handle) {
  const profile = useMyProfile(handle);
  return () => (
    <div>
      <span>{profile.status}</span>
      <span>{profile.data?.id ?? "none"}</span>
      <button
        type="button"
        mix={on("click", () => {
          void profile.refresh();
        })}
      >
        Refresh
      </button>
    </div>
  );
}

describe("self-scoped resource hooks", () => {
  it.each(Object.entries(HOOKS))("exports %s as a function", (_name, hook) => {
    expect(typeof hook).toBe("function");
  });
});

describe("useMyProfile()", () => {
  it("renders loading, then the profile the API answers", async ({ worker }) => {
    let release = (): void => {};
    const answered = new Promise<void>((resolve) => {
      release = resolve;
    });
    worker.use(
      http.get("*/users/me", async () => {
        await answered;
        return HttpResponse.json(PROFILE);
      }),
    );

    const { $$, cleanup } = render(<Profile />);

    await expect
      .poll(() => [...$$("span")].map((span) => span.textContent))
      .toEqual(["loading", "none"]);
    release();
    await expect
      .poll(() => [...$$("span")].map((span) => span.textContent))
      .toEqual(["ready", "ada-lovelace"]);
    cleanup();
  });

  it("renders the error and drops the profile when the API answers 401", async ({ worker }) => {
    worker.use(
      http.get("*/users/me", () => {
        return HttpResponse.json(PROFILE);
      }),
    );
    const { $$, $, act, cleanup } = render(<Profile />);
    await expect
      .poll(() => [...$$("span")].map((span) => span.textContent))
      .toEqual(["ready", "ada-lovelace"]);

    worker.use(
      http.get("*/users/me", () => {
        return HttpResponse.json(
          { code: "auth.unauthorized", message: "no session cookie" },
          { status: 401 },
        );
      }),
    );
    await act(() => {
      $("button")?.click();
    });

    await expect
      .poll(() => [...$$("span")].map((span) => span.textContent))
      .toEqual(["error", "none"]);
    cleanup();
  });
});

describe("action hooks", () => {
  it("useMyProfile returns update()", ({ worker }) => {
    worker.use(http.get("*/users/me", () => HttpResponse.json(PROFILE)));
    const seen: { hook?: ReturnType<typeof useMyProfile> } = {};
    function Probe(handle: Handle) {
      seen.hook = useMyProfile(handle);
      return () => <span>probe</span>;
    }
    const { cleanup } = render(<Probe />);
    expect(typeof seen.hook?.update).toBe("function");
    cleanup();
  });

  it("useMySessions returns signOut()", ({ worker }) => {
    worker.use(http.get("*/users/me/sessions", () => HttpResponse.json({ sessions: [] })));
    const seen: { hook?: ReturnType<typeof useMySessions> } = {};
    function Probe(handle: Handle) {
      seen.hook = useMySessions(handle);
      return () => <span>probe</span>;
    }
    const { cleanup } = render(<Probe />);
    expect(typeof seen.hook?.signOut).toBe("function");
    cleanup();
  });

  it("useMyPasskeys returns add(), rename() and remove()", ({ worker }) => {
    worker.use(http.get("*/users/me/passkeys", () => HttpResponse.json({ passkeys: [] })));
    const seen: { hook?: ReturnType<typeof useMyPasskeys> } = {};
    function Probe(handle: Handle) {
      seen.hook = useMyPasskeys(handle);
      return () => <span>probe</span>;
    }
    const { cleanup } = render(<Probe />);
    expect(typeof seen.hook?.add).toBe("function");
    expect(typeof seen.hook?.rename).toBe("function");
    expect(typeof seen.hook?.remove).toBe("function");
    cleanup();
  });

  it("useMyConsents returns remove() next to refresh", ({ worker }) => {
    worker.use(http.get("*/users/me/consents", () => HttpResponse.json({ consents: [] })));
    const seen: { hook?: ReturnType<typeof useMyConsents> } = {};
    function Probe(handle: Handle) {
      seen.hook = useMyConsents(handle);
      return () => <span>probe</span>;
    }
    const { cleanup } = render(<Probe />);
    expect(typeof seen.hook?.remove).toBe("function");
    expect(typeof seen.hook?.refresh).toBe("function");
    cleanup();
  });

  it("useMyAccessTokens returns remove()", ({ worker }) => {
    worker.use(http.get("*/platform/users/me/personal_access_tokens", () => HttpResponse.json({ personal_access_tokens: [] })));
    const seen: { hook?: ReturnType<typeof useMyAccessTokens> } = {};
    function Probe(handle: Handle) {
      seen.hook = useMyAccessTokens(handle);
      return () => <span>probe</span>;
    }
    const { cleanup } = render(<Probe />);
    expect(typeof seen.hook?.remove).toBe("function");
    cleanup();
  });

  it("useMyConsents remove() reads the list again", async ({ worker }) => {
    let reads = 0;
    worker.use(
      http.get("*/sessions/me/csrf", () => HttpResponse.json({ csrf_token: "csrf-1" })),
      http.get("*/users/me/consents", () => {
        reads += 1;
        return HttpResponse.json({ consents: [] });
      }),
      http.delete("*/users/me/consents/:id", () => new HttpResponse(null, { status: 204 })),
    );
    const seen: { hook?: ReturnType<typeof useMyConsents> } = {};
    function Probe(handle: Handle) {
      seen.hook = useMyConsents(handle);
      return () => <span>probe</span>;
    }
    const { cleanup } = render(<Probe />);
    await vi.waitFor(() => {
      expect(seen.hook?.status).toBe("ready");
    });
    const before = reads;

    await seen.hook?.remove("consent-1");

    expect(reads).toBe(before + 1);
    cleanup();
  });
});
