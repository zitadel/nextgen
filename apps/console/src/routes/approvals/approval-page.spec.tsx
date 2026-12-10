import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { browser } from "@/features/approvals/api";
import { server } from "@/test/msw";
import { _setRuntimeForTesting } from "../../runtime/runtime";
import { createAppRouter } from "../../router";

vi.mock("@zitadel/sdk-react", () => ({ ZitadelLogin: () => <div data-testid="zitadel-login" /> }));
vi.mock("@/addon/analytics", () => ({ trackEvent: vi.fn() }));

/**
 * The approval page (agent-authority.md §4): the approver signs in afresh on
 * the approval's issuer with the page's built-in client, and answers with
 * that token alone.
 */
const API = "*/api/v1";
const ISSUER = "https://shop.example/__nextgen/oauth/proj_shop";
const CLIENT_ID = "https://zitadel.example/console/approvals/client.json";
const CALLBACK = "https://zitadel.example/console/approvals/callback";
const TOKEN_ENDPOINT = `${ISSUER}/token`;

function approval(id: string, overrides: Record<string, unknown> = {}) {
  return {
    approval_id: id,
    decision_id: "dec_1",
    status: "pending",
    api: "https://shop.example/mcp",
    action: "refund.create",
    rule: "medium",
    context: { amount: 600, currency: "USD", order_id: "ord_42" },
    caller: {
      user_id: "user_ann",
      client_id: "shop-support-agent",
      act: { sub: "shop-support-agent" },
    },
    asked_by: {},
    required: 1,
    given: 0,
    answers: [],
    expires_at: "2026-12-11T10:00:00Z",
    ...overrides,
  };
}

/** `getApprovalSignIn`: open approvals name the issuer, others answer 404. */
function stubSignIn(open: boolean) {
  server.use(
    http.get(`${API}/approvals/:id/sign_in`, () =>
      open
        ? HttpResponse.json({ issuer: ISSUER, client_id: CLIENT_ID })
        : HttpResponse.json(
            { code: "apv.not_found", message: "approval: not found" },
            { status: 404 },
          ),
    ),
    // RFC 8414 §3.1: the well-known path sits between origin and path.
    http.get(
      "https://shop.example/.well-known/oauth-authorization-server/__nextgen/oauth/proj_shop",
      () =>
        HttpResponse.json({
          authorization_endpoint: `${ISSUER}/authorize`,
          token_endpoint: TOKEN_ENDPOINT,
        }),
    ),
  );
}

async function open(path: string) {
  const router = createAppRouter({ history: createMemoryHistory({ initialEntries: [path] }) });
  render(<RouterProvider router={router} />);
  return router;
}

/** Clicks "Sign in to review" and returns where the page sent the browser. */
async function signIn(): Promise<URL> {
  const leave = vi.spyOn(browser, "leave").mockImplementation(() => undefined);
  await userEvent.click(await screen.findByRole("button", { name: "Sign in to review" }));
  await waitFor(() => expect(leave).toHaveBeenCalledOnce());
  const [url] = leave.mock.calls[0] ?? [""];
  return new URL(url);
}

beforeEach(() => {
  window.sessionStorage.clear();
  vi.restoreAllMocks();
  _setRuntimeForTesting({ mode: "standalone", console_project_id: "proj_platform" });
});

describe("approval page", () => {
  it("says nothing waits for an unknown or answered approval", async () => {
    stubSignIn(false);
    await open("/approvals/apv_gone");
    expect(
      await screen.findByRole("heading", { name: "Approval unavailable" }),
    ).toBeInTheDocument();
  });

  it("signs the approver in afresh on the approval's issuer, with PKCE and no API", async () => {
    stubSignIn(true);
    await open("/approvals/apv_new");
    const to = await signIn();

    expect(to.origin + to.pathname).toBe(`${ISSUER}/authorize`);
    expect(to.searchParams.get("client_id")).toBe(CLIENT_ID);
    expect(to.searchParams.get("redirect_uri")).toBe(CALLBACK);
    expect(to.searchParams.get("max_age")).toBe("0");
    expect(to.searchParams.get("prompt")).toBe("login");
    expect(to.searchParams.get("code_challenge_method")).toBe("S256");
    expect(to.searchParams.get("code_challenge")).toMatch(/^[A-Za-z0-9_-]{43}$/);
    expect(to.searchParams.has("resource")).toBe(false);
  });

  it("redeems the code as a simple request, then shows what the agent asks and approves it", async () => {
    stubSignIn(true);
    await open("/approvals/apv_ok");
    const to = await signIn();
    cleanup();

    const redeemed: { type: string | null; headers: string[]; form: URLSearchParams }[] = [];
    const bearers: (string | null)[] = [];
    server.use(
      http.post(TOKEN_ENDPOINT, async ({ request }) => {
        redeemed.push({
          type: request.headers.get("content-type"),
          headers: [...request.headers.keys()],
          form: new URLSearchParams(await request.text()),
        });
        return HttpResponse.json({
          access_token: "tok_approver",
          token_type: "Bearer",
          expires_in: 300,
        });
      }),
      http.get(`${API}/approvals/apv_ok`, ({ request }) => {
        bearers.push(request.headers.get("authorization"));
        return HttpResponse.json(approval("apv_ok"));
      }),
      http.post(`${API}/approvals/apv_ok/approve`, ({ request }) => {
        bearers.push(request.headers.get("authorization"));
        return HttpResponse.json(approval("apv_ok", { status: "granted", given: 1 }));
      }),
    );

    const router = await open(
      `/approvals/callback?code=code_1&state=${to.searchParams.get("state")}`,
    );
    expect(
      await screen.findByRole("heading", { name: "Approve this action?" }),
    ).toBeInTheDocument();
    expect(router.state.resolvedLocation?.pathname).toBe("/approvals/apv_ok");

    expect(redeemed).toHaveLength(1);
    const [token] = redeemed;
    if (!token) throw new Error("the code was not redeemed");
    expect(token.type).toMatch(/^application\/x-www-form-urlencoded/);
    expect(token.headers.filter((h) => !["content-type", "accept"].includes(h))).toEqual([]);
    expect(Object.fromEntries(token.form)).toMatchObject({
      grant_type: "authorization_code",
      code: "code_1",
      client_id: CLIENT_ID,
      redirect_uri: CALLBACK,
    });
    expect(token.form.get("code_verifier")).toMatch(/^[A-Za-z0-9_-]{43,128}$/);

    expect(screen.getByText("refund.create")).toBeInTheDocument();
    expect(screen.getByText("600")).toBeInTheDocument();
    expect(screen.getByText("shop-support-agent for user_ann")).toBeInTheDocument();

    await userEvent.click(screen.getByRole("button", { name: "Approve" }));
    expect(
      await screen.findByRole("heading", { name: "Approved: the agent may go ahead once" }),
    ).toBeInTheDocument();
    expect(bearers).toEqual(["Bearer tok_approver", "Bearer tok_approver"]);
  });

  it("refuses a callback this browser did not start", async () => {
    await open("/approvals/callback?code=code_1&state=forged");
    expect(
      await screen.findByText("This sign-in was not started here. Open the approval link again."),
    ).toBeInTheDocument();
  });

  it("asks for a fresh sign-in when the answer needs a step-up", async () => {
    stubSignIn(true);
    await open("/approvals/apv_stale");
    const to = await signIn();
    cleanup();
    server.use(
      http.post(TOKEN_ENDPOINT, () => HttpResponse.json({ access_token: "tok_old" })),
      http.get(`${API}/approvals/apv_stale`, () => HttpResponse.json(approval("apv_stale"))),
      http.post(`${API}/approvals/apv_stale/approve`, () =>
        HttpResponse.json(
          { code: "apv.step_up_required", message: "approval: sign in again with a passkey" },
          { status: 403 },
        ),
      ),
    );
    await open(`/approvals/callback?code=c&state=${to.searchParams.get("state")}`);
    await userEvent.click(await screen.findByRole("button", { name: "Approve" }));
    expect(await screen.findByRole("button", { name: "Sign in to review" })).toBeInTheDocument();
  });
});
