import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { trackEvent } from "@/addon/analytics";
import {
  captureInvitationToken,
  holdInvitationTokenFor,
  readInvitationToken,
} from "@/features/invitations/token";
import { makeTestSession } from "@/test/session.fixture";
import { server } from "@/test/msw";
import { _setRuntimeForTesting } from "../../runtime/runtime";
import { createAppRouter } from "../../router";

/**
 * The invitation page (root ADR 086 §3, #2856): what a link opens. Same
 * module-boundary mocks as `claim.spec`: the auth module because the page
 * checks the session itself, the widget because `/login` mounts it.
 */
const fetchSession = vi.fn();
const signOut = vi.fn();

vi.mock("@/auth/session", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/auth/session")>();
  return {
    ...actual,
    fetchSession: (...args: []) => fetchSession(...args),
    signOut: (...args: []) => signOut(...args),
  };
});

vi.mock("@zitadel/sdk-react", () => ({
  ZitadelLogin: (props: { postSignInUrl?: string }) => (
    <div data-testid="zitadel-login" data-post-sign-in-url={props.postSignInUrl} />
  ),
}));

vi.mock("@/addon/analytics", () => ({ trackEvent: vi.fn() }));

const API = "*/api/v1";
const TOKEN = "tok_secret";
const IN_TWO_DAYS = new Date(Date.now() + 49 * 60 * 60 * 1000).toISOString();

function lookup(overrides: Record<string, unknown> = {}) {
  return {
    project_id: "proj_acme",
    project_name: "acme-app",
    type: "project_member",
    project_member: { relation: "editor" },
    created_by: "user_admin",
    created_by_type: "human",
    expires_at: IN_TWO_DAYS,
    status: "pending",
    ...overrides,
  };
}

/** The invitation as accept and decline return it. */
function finished(status: "accepted" | "rejected") {
  return {
    id: "inv_1",
    project_id: "proj_acme",
    type: "project_member",
    project_member: { relation: "editor" },
    metadata: null,
    status,
    created_at: "2026-11-04T10:00:00Z",
    expires_at: IN_TWO_DAYS,
    journey_id: "journey_1",
  };
}

const NOT_FOUND = () =>
  HttpResponse.json(
    { code: "inv.not_found", message: "This invitation is no longer available." },
    { status: 404 },
  );

/** `POST /invitations/lookup`, recording each token it was asked about. */
function stubLookup(answer: () => Response = () => HttpResponse.json(lookup())) {
  const tokens: unknown[] = [];
  server.use(
    http.post(`${API}/platform/invitations/lookup`, async ({ request }) => {
      tokens.push(((await request.json()) as { token?: unknown }).token);
      return answer();
    }),
  );
  return tokens;
}

/** `POST /invitations/{verb}`, recording each token it was sent. */
function stubVerb(verb: "accept" | "reject", answer: () => Response) {
  const tokens: unknown[] = [];
  server.use(
    http.post(`${API}/platform/invitations/${verb}`, async ({ request }) => {
      tokens.push(((await request.json()) as { token?: unknown }).token);
      return answer();
    }),
  );
  return tokens;
}

/** Opens the page as the link does: the token was captured before the app booted. */
async function openLink(token: string | null = TOKEN) {
  if (token) {
    captureInvitationToken(
      { pathname: "/invitations/accept", search: "", hash: `#token=${token}` },
      { state: null, replaceState: () => undefined },
    );
  }
  const router = createAppRouter({
    history: createMemoryHistory({ initialEntries: ["/invitations/accept"] }),
  });
  render(<RouterProvider router={router} />);
  return router;
}

/**
 * The sign-in widget ends in a full navigation back to the page: a new
 * document, with the tab's storage as it was left.
 */
async function signInAgain() {
  cleanup();
  return openLink(null);
}

beforeEach(() => {
  window.sessionStorage.clear();
  fetchSession.mockReset();
  fetchSession.mockResolvedValue(makeTestSession());
  signOut.mockReset();
  // Signing out ends the session the next guard reads.
  signOut.mockImplementation(async () => fetchSession.mockResolvedValue(null));
  vi.mocked(trackEvent).mockClear();
  _setRuntimeForTesting({ mode: "standalone", console_project_id: "proj_platform" });
});

describe("invitation page", () => {
  it("sends a signed-out visitor to sign in, with the path and never the token", async () => {
    fetchSession.mockResolvedValue(null);
    const router = await openLink();

    const widget = await screen.findByTestId("zitadel-login");
    expect(router.state.resolvedLocation?.pathname).toBe("/login");
    expect(router.state.resolvedLocation?.search).toEqual({ next: "/invitations/accept" });
    expect(widget.dataset.postSignInUrl).toBe("/invitations/accept");
    expect(router.state.resolvedLocation?.href).not.toContain(TOKEN);
    // Kept for the page the sign-in comes back to.
    expect(readInvitationToken()).toBe(TOKEN);
  });

  it("shows what the invitation is for", async () => {
    const tokens = stubLookup();
    await openLink();

    expect(
      await screen.findByRole("heading", { name: "You're invited to join acme-app" }),
    ).toBeInTheDocument();
    expect(screen.getByText("You'll join as an editor. Expires in 2 days.")).toBeInTheDocument();
    expect(tokens).toEqual([TOKEN]);
  });

  it("names the account that would join", async () => {
    stubLookup();
    await openLink();
    await screen.findByRole("heading", { name: "You're invited to join acme-app" });
    expect(screen.getByText("test.user@example.com")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Use another account" })).toBeInTheDocument();
  });

  it("signs out for another account and keeps the link for them", async () => {
    const tokens = stubLookup();
    const router = await openLink();

    await userEvent.click(await screen.findByRole("button", { name: "Use another account" }));

    const widget = await screen.findByTestId("zitadel-login");
    expect(signOut).toHaveBeenCalledOnce();
    expect(router.state.resolvedLocation?.search).toEqual({ next: "/invitations/accept" });
    expect(widget.dataset.postSignInUrl).toBe("/invitations/accept");

    // The other account signs in and comes back to the same invitation.
    fetchSession.mockResolvedValue(
      makeTestSession({
        user_id: "user_other",
        user: {
          user_id: "user_other",
          identifier: "other@example.com",
          identifier_property: "email",
        },
      }),
    );
    await signInAgain();
    expect(
      await screen.findByRole("heading", { name: "You're invited to join acme-app" }),
    ).toBeInTheDocument();
    expect(screen.getByText("other@example.com")).toBeInTheDocument();
    expect(tokens).toEqual([TOKEN, TOKEN]);
  });

  it("says so when the sign-out failed, and keeps the link with the account", async () => {
    stubLookup();
    // The revoke failed: `signOut` swallows that, and the session is still there.
    signOut.mockImplementation(async () => undefined);
    const router = await openLink();

    await userEvent.click(await screen.findByRole("button", { name: "Use another account" }));

    expect(await screen.findByText("Could not sign out. Try again.")).toBeInTheDocument();
    expect(router.state.resolvedLocation?.pathname).toBe("/invitations/accept");
    expect(screen.getByRole("button", { name: "Join project" })).toBeEnabled();
    // Still the first account's: another one arriving is not shown it.
    expect(holdInvitationTokenFor("user_other")).toBeUndefined();
  });

  it("holds joining while the account is being switched, and the reverse", async () => {
    stubLookup();
    let finishSignOut: () => void = () => undefined;
    signOut.mockImplementation(() => new Promise<void>((resolve) => (finishSignOut = resolve)));
    await openLink();

    await userEvent.click(await screen.findByRole("button", { name: "Use another account" }));
    expect(screen.getByRole("button", { name: "Join project" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Decline invitation" })).toBeDisabled();
    finishSignOut();
    await waitFor(() => expect(screen.getByRole("button", { name: "Join project" })).toBeEnabled());

    let finishAccept: () => void = () => undefined;
    stubVerb("accept", () => NOT_FOUND());
    server.use(
      http.post(`${API}/platform/invitations/accept`, async () => {
        await new Promise<void>((resolve) => (finishAccept = resolve));
        return NOT_FOUND();
      }),
    );
    await userEvent.click(screen.getByRole("button", { name: "Join project" }));
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Use another account" })).toBeDisabled(),
    );
    finishAccept();
    await screen.findByRole("heading", { name: "Invitation unavailable" });
    expect(screen.getByRole("button", { name: "Use another account" })).toBeEnabled();
  });

  it("drops the link for someone who signs in after the session it was shown to ended", async () => {
    const tokens = stubLookup();
    await openLink();
    await screen.findByRole("heading", { name: "You're invited to join acme-app" });

    // The session expired; nobody pressed a button. Someone else signs in on
    // the tab and is sent back to the page the first person left.
    fetchSession.mockResolvedValue(makeTestSession({ user_id: "user_other" }));
    await signInAgain();

    expect(
      await screen.findByRole("heading", { name: "Invitation unavailable" }),
    ).toBeInTheDocument();
    expect(readInvitationToken()).toBeUndefined();
    expect(tokens).toEqual([TOKEN]);
  });

  it("names the inviter the lookup resolved, without reading anyone by id", async () => {
    // MSW fails the test if the page asks for a user: no such read is stubbed.
    stubLookup(() =>
      HttpResponse.json(
        lookup({
          inviter: {
            user_id: "user_admin",
            identifier: "alex@example.com",
            display: "Alex Morgan",
          },
        }),
      ),
    );
    await openLink();
    expect(await screen.findByText("Invited by Alex Morgan")).toBeInTheDocument();
  });

  it("falls back to the inviter's identifier, then their id", async () => {
    stubLookup(() =>
      HttpResponse.json(
        lookup({ inviter: { user_id: "user_admin", identifier: "alex@example.com" } }),
      ),
    );
    await openLink();
    expect(await screen.findByText("Invited by alex@example.com")).toBeInTheDocument();
  });

  it("leaves the inviter out for an invitation a project secret created", async () => {
    stubLookup(() => HttpResponse.json(lookup({ created_by: null, inviter: null })));
    await openLink();
    await screen.findByRole("heading", { name: "You're invited to join acme-app" });
    expect(screen.queryByText(/Invited by/)).not.toBeInTheDocument();
  });

  it("joins the project, clears the token and lands on Projects", async () => {
    stubLookup();
    const accepted = stubVerb("accept", () => HttpResponse.json(finished("accepted")));
    server.use(
      http.post(`${API}/platform/projects/query`, () =>
        HttpResponse.json({ projects: [], next_page_token: null }),
      ),
    );
    const router = await openLink();

    await userEvent.click(await screen.findByRole("button", { name: "Join project" }));

    expect(await screen.findByText("You joined acme-app")).toBeInTheDocument();
    await waitFor(() => expect(router.state.resolvedLocation?.pathname).toBe("/projects"));
    expect(accepted).toEqual([TOKEN]);
    expect(readInvitationToken()).toBeUndefined();
    expect(trackEvent).toHaveBeenCalledExactlyOnceWith("invitation_accepted", {
      role: "project_editor",
      invitation_journey_id: "journey_1",
    });
  });

  it("declines, clears the token and says so", async () => {
    stubLookup();
    const rejected = stubVerb("reject", () => HttpResponse.json(finished("rejected")));
    await openLink();

    await userEvent.click(await screen.findByRole("button", { name: "Decline invitation" }));

    expect(await screen.findByRole("heading", { name: "Invitation declined" })).toBeInTheDocument();
    expect(screen.getByText("You haven't joined acme-app.")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Go to projects" })).toBeInTheDocument();
    expect(rejected).toEqual([TOKEN]);
    expect(readInvitationToken()).toBeUndefined();
    expect(trackEvent).toHaveBeenCalledExactlyOnceWith("invitation_rejected", {
      role: "project_editor",
      invitation_journey_id: "journey_1",
    });
  });

  it("has one message for a token the server does not know, and forgets it", async () => {
    stubLookup(NOT_FOUND);
    await openLink();

    expect(
      await screen.findByRole("heading", { name: "Invitation unavailable" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Join project" })).not.toBeInTheDocument();
    expect(readInvitationToken()).toBeUndefined();
  });

  it("says the same for an invitation that is finished", async () => {
    stubLookup(() => HttpResponse.json(lookup({ status: "accepted" })));
    await openLink();

    expect(
      await screen.findByRole("heading", { name: "Invitation unavailable" }),
    ).toBeInTheDocument();
    expect(readInvitationToken()).toBeUndefined();
  });

  it("says the same without asking when there is no token", async () => {
    // MSW fails the test if a lookup goes out: none is stubbed.
    await openLink(null);
    expect(
      await screen.findByRole("heading", { name: "Invitation unavailable" }),
    ).toBeInTheDocument();
  });

  it("keeps the token when the lookup fails for another reason", async () => {
    stubLookup(() =>
      HttpResponse.json(
        { code: "not_implemented", message: "This operation is not implemented yet." },
        { status: 501 },
      ),
    );
    await openLink();

    expect(await screen.findByText("This operation is not implemented yet.")).toBeInTheDocument();
    // Reopening the link, or reloading, tries again.
    expect(readInvitationToken()).toBe(TOKEN);
  });

  it("shows why an accept was refused and keeps the invitation open", async () => {
    stubLookup();
    stubVerb("accept", () =>
      HttpResponse.json(
        // The server's own wording, which starts in lower case.
        { code: "inv.self_accept", message: "the inviter cannot accept their own invitation" },
        { status: 409 },
      ),
    );
    await openLink();

    await userEvent.click(await screen.findByRole("button", { name: "Join project" }));

    // Shown as the start of a sentence; the rest is the server's.
    expect(
      await screen.findByText("The inviter cannot accept their own invitation"),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Join project" })).toBeEnabled();
    expect(readInvitationToken()).toBe(TOKEN);
    expect(trackEvent).not.toHaveBeenCalled();
  });

  it("tells someone who already has access so, and offers neither answer", async () => {
    // MSW fails the test if an accept or a decline goes out: none is stubbed.
    stubLookup(() => HttpResponse.json(lookup({ membership: { relation: "admin" } })));
    await openLink();

    expect(
      await screen.findByRole("heading", { name: "You already have access" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "You already have admin access to acme-app. To change your role, ask a project admin.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Join project" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Decline invitation" })).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Go to projects" })).toBeInTheDocument();
    // The link is still good for the person it was meant for.
    expect(screen.getByRole("button", { name: "Use another account" })).toBeEnabled();
    expect(readInvitationToken()).toBe(TOKEN);
  });

  it.each([
    ["accept", "Join project"],
    ["reject", "Decline invitation"],
  ] as const)(
    "says the same when the %s is refused for access given since",
    async (verb, button) => {
      stubLookup(() => HttpResponse.json(lookup({ membership: null })));
      stubVerb(verb, () =>
        HttpResponse.json(
          {
            code: "inv.already_member",
            message: "you already have access to this project",
            details: { details: { relation: "viewer" } },
          },
          { status: 409 },
        ),
      );
      await openLink();

      await userEvent.click(await screen.findByRole("button", { name: button }));

      expect(
        await screen.findByText(
          "You already have viewer access to acme-app. To change your role, ask a project admin.",
        ),
      ).toBeInTheDocument();
      expect(screen.queryByRole("button", { name: "Join project" })).not.toBeInTheDocument();
      expect(screen.queryByRole("button", { name: "Decline invitation" })).not.toBeInTheDocument();
      expect(readInvitationToken()).toBe(TOKEN);
      expect(trackEvent).not.toHaveBeenCalled();
    },
  );

  it("turns unavailable when the inviter no longer administers the project", async () => {
    stubLookup();
    stubVerb("accept", () =>
      HttpResponse.json(
        {
          code: "inv.inviter_not_admin",
          message: "the inviter no longer administers the project",
        },
        { status: 409 },
      ),
    );
    await openLink();

    await userEvent.click(await screen.findByRole("button", { name: "Join project" }));

    // No retry and no other account makes this link work again.
    expect(
      await screen.findByRole("heading", { name: "Invitation unavailable" }),
    ).toBeInTheDocument();
    expect(readInvitationToken()).toBeUndefined();
  });

  it("turns unavailable when the invitation finished while the page was open", async () => {
    stubLookup();
    stubVerb("accept", NOT_FOUND);
    await openLink();

    await userEvent.click(await screen.findByRole("button", { name: "Join project" }));

    expect(
      await screen.findByRole("heading", { name: "Invitation unavailable" }),
    ).toBeInTheDocument();
    expect(readInvitationToken()).toBeUndefined();
  });
});
