import { it } from "@zitadel/api-mock/vitest-browser";
import { fireEvent, render } from "@solidjs/testing-library";
import type { GetMyUser200 } from "@zitadel/api/generated/model";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { HttpResponse, http } from "msw";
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
} from "../../index";

configureZitadel({ projectId: "solid-me", proxyPath: "/__nextgen" });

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

function Profile() {
  const profile = useMyProfile();
  return (
    <div>
      <span>{profile.status}</span>
      <span>{profile.data?.id ?? "none"}</span>
      <button
        type="button"
        onClick={() => {
          void profile.refresh();
        }}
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

    const { findByText, unmount } = render(() => <Profile />);

    expect(await findByText("loading")).toBeTruthy();
    release();
    expect(await findByText("ada-lovelace")).toBeTruthy();
    unmount();
  });

  it("renders the error and drops the profile when the API answers 401", async ({ worker }) => {
    worker.use(
      http.get("*/users/me", () => {
        return HttpResponse.json(PROFILE);
      }),
    );
    const { findByText, getByRole, queryByText, unmount } = render(() => <Profile />);
    expect(await findByText("ada-lovelace")).toBeTruthy();

    worker.use(
      http.get("*/users/me", () => {
        return HttpResponse.json(
          { code: "auth.unauthorized", message: "no session cookie" },
          { status: 401 },
        );
      }),
    );
    fireEvent.click(getByRole("button", { name: "Refresh" }));

    expect(await findByText("error")).toBeTruthy();
    expect(queryByText("ada-lovelace")).toBeNull();
    unmount();
  });
});

describe("action hooks", () => {
  it("useMyProfile returns update()", ({ worker }) => {
    worker.use(http.get("*/users/me", () => HttpResponse.json(PROFILE)));
    const seen: { hook?: ReturnType<typeof useMyProfile> } = {};
    function Probe() {
      seen.hook = useMyProfile();
      return <span>probe</span>;
    }
    const { unmount } = render(() => <Probe />);
    expect(typeof seen.hook?.update).toBe("function");
    unmount();
  });

  it("useMySessions returns signOut()", ({ worker }) => {
    worker.use(http.get("*/users/me/sessions", () => HttpResponse.json({ sessions: [] })));
    const seen: { hook?: ReturnType<typeof useMySessions> } = {};
    function Probe() {
      seen.hook = useMySessions();
      return <span>probe</span>;
    }
    const { unmount } = render(() => <Probe />);
    expect(typeof seen.hook?.signOut).toBe("function");
    unmount();
  });

  it("useMyPasskeys returns rename() and remove()", ({ worker }) => {
    worker.use(http.get("*/users/me/passkeys", () => HttpResponse.json({ passkeys: [] })));
    const seen: { hook?: ReturnType<typeof useMyPasskeys> } = {};
    function Probe() {
      seen.hook = useMyPasskeys();
      return <span>probe</span>;
    }
    const { unmount } = render(() => <Probe />);
    expect(typeof seen.hook?.rename).toBe("function");
    expect(typeof seen.hook?.remove).toBe("function");
    unmount();
  });

  it("useMyConsents returns remove() next to refresh", ({ worker }) => {
    worker.use(http.get("*/users/me/consents", () => HttpResponse.json({ consents: [] })));
    const seen: { hook?: ReturnType<typeof useMyConsents> } = {};
    function Probe() {
      seen.hook = useMyConsents();
      return <span>probe</span>;
    }
    const { unmount } = render(() => <Probe />);
    expect(typeof seen.hook?.remove).toBe("function");
    expect(typeof seen.hook?.refresh).toBe("function");
    unmount();
  });

  it("useMyAccessTokens returns remove()", ({ worker }) => {
    worker.use(
      http.get("*/platform/users/me/personal_access_tokens", () =>
        HttpResponse.json({ personal_access_tokens: [] }),
      ),
    );
    const seen: { hook?: ReturnType<typeof useMyAccessTokens> } = {};
    function Probe() {
      seen.hook = useMyAccessTokens();
      return <span>probe</span>;
    }
    const { unmount } = render(() => <Probe />);
    expect(typeof seen.hook?.remove).toBe("function");
    unmount();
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
    function Probe() {
      seen.hook = useMyConsents();
      return <span>probe</span>;
    }
    const { unmount } = render(() => <Probe />);
    await vi.waitFor(() => {
      expect(seen.hook?.status).toBe("ready");
    });
    const before = reads;

    await seen.hook?.remove("consent-1");

    expect(reads).toBe(before + 1);
    unmount();
  });
});
