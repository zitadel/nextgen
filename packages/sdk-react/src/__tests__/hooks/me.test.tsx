import { it } from "@zitadel/api-mock/vitest-browser";
import { act, fireEvent, render, renderHook } from "@testing-library/react";
import type { GetMyUser200 } from "@zitadel/api/generated/model";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { HttpResponse, http } from "msw";
import { describe, expect, vi } from "vitest";

import {
  useMyAccessTokens,
  useMyConsents,
  useMyPasskeys,
  useMyProfile,
  useMySessions,
  useMyUserSchema,
  useMySessionDetails,
  useMyIdentityLinks,
  useMyPasswordState,
  useMyTeams,
} from "../../index";

configureZitadel({ projectId: "react-me", proxyPath: "/__nextgen" });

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
  const { status, data, refresh } = useMyProfile();
  return (
    <div>
      <span>{status}</span>
      <span>{data?.id ?? "none"}</span>
      <button
        type="button"
        onClick={() => {
          void refresh();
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

    const { findByText, unmount } = render(<Profile />);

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
    const { findByText, getByRole, queryByText, unmount } = render(<Profile />);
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
    const { result, unmount } = renderHook(() => useMyProfile());
    expect(typeof result.current.update).toBe("function");
    unmount();
  });

  it("useMySessions returns signOut()", ({ worker }) => {
    worker.use(http.get("*/users/me/sessions", () => HttpResponse.json({ sessions: [] })));
    const { result, unmount } = renderHook(() => useMySessions());
    expect(typeof result.current.signOut).toBe("function");
    unmount();
  });

  it("useMyPasskeys returns add(), rename() and remove()", ({ worker }) => {
    worker.use(http.get("*/users/me/passkeys", () => HttpResponse.json({ passkeys: [] })));
    const { result, unmount } = renderHook(() => useMyPasskeys());
    expect(typeof result.current.add).toBe("function");
    expect(typeof result.current.rename).toBe("function");
    expect(typeof result.current.remove).toBe("function");
    unmount();
  });

  it("useMyConsents returns remove() next to refresh", ({ worker }) => {
    worker.use(http.get("*/users/me/consents", () => HttpResponse.json({ consents: [] })));
    const { result, unmount } = renderHook(() => useMyConsents());
    expect(typeof result.current.remove).toBe("function");
    expect(typeof result.current.refresh).toBe("function");
    unmount();
  });

  it("useMyAccessTokens returns remove()", ({ worker }) => {
    worker.use(
      http.get("*/platform/users/me/personal_access_tokens", () =>
        HttpResponse.json({ personal_access_tokens: [] }),
      ),
    );
    const { result, unmount } = renderHook(() => useMyAccessTokens());
    expect(typeof result.current.remove).toBe("function");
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
    const { result, unmount } = renderHook(() => useMyConsents());
    await vi.waitFor(() => {
      expect(result.current.status).toBe("ready");
    });
    const before = reads;

    await act(async () => {
      await result.current.remove("consent-1");
    });

    expect(reads).toBe(before + 1);
    unmount();
  });
});
