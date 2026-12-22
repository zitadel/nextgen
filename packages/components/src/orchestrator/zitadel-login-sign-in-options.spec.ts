import { clearBranding, setupMockHandlers, type MockHandle } from "@zitadel/api-mock";
import { configureZitadel, _resetConfigForTesting } from "@zitadel/api/config";
import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";

import "./zitadel-login.js";
import type { ZitadelLogin } from "./zitadel-login.js";

/**
 * The sign-in options a login page is opened with: `signIn()` and the server guards put
 * `account_name`, `flow_purpose` and `team_id` on its URL, and the `account-name`, `flow-purpose`
 * and `team-id` attributes set the same things. The mock API plays the server and records the flow
 * the page starts.
 */

const API = "https://flow.test.invalid";

let mock: MockHandle = setupMockHandlers();
const server = setupServer(...mock.handlers);

let element: ZitadelLogin;

beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterAll(() => server.close());

beforeEach(() => {
  _resetConfigForTesting();
  mock = setupMockHandlers();
  server.resetHandlers(...mock.handlers);
  clearBranding();
  element = document.createElement("zitadel-login");
  element.project = configureZitadel({ proxyPath: API, projectId: "demo-project" });
});

afterEach(() => {
  element.remove();
  history.replaceState(null, "", "/");
});

/** Opens the login page at `path` and returns the body of the flow it starts. */
async function open(path: string): Promise<unknown> {
  history.replaceState(null, "", path);
  document.body.appendChild(element);
  await vi.waitFor(() => expect(mock.getCaptured().length).toBeGreaterThan(0));
  const first = mock.getCaptured()[0];
  return first?.kind === "createFlow" ? first.body : undefined;
}

describe("the sign-in options in the page's query", () => {
  it("start the flow with the purpose, the account name and the team", async () => {
    const body = await open(
      "/login?account_name=ada%40example.com&flow_purpose=register&team_id=team-1",
    );

    expect(body).toEqual({
      purpose: "register",
      hint: { login_name: "ada@example.com", team_id: "team-1" },
    });
  });

  it("add nothing to the flow when the query has none", async () => {
    expect(await open("/login?next=%2Fprojects")).toEqual({ purpose: "login" });
  });

  it("send only the hint that is present", async () => {
    expect(await open("/login?team_id=team-1")).toEqual({
      purpose: "login",
      hint: { team_id: "team-1" },
    });
  });

  it("ignore a purpose that is not a known one", async () => {
    expect(await open("/login?flow_purpose=enroll&team_id=team-1")).toEqual({
      purpose: "login",
      hint: { team_id: "team-1" },
    });
  });

  it("ignore an account name with a control character", async () => {
    expect(await open("/login?account_name=ada%0A")).toEqual({ purpose: "login" });
  });

  it("ignore an account name of more than 254 characters", async () => {
    expect(await open(`/login?account_name=${"a".repeat(255)}`)).toEqual({ purpose: "login" });
  });
});

describe("a purpose of the URL that the project cannot start", () => {
  const refuseReauth = () => {
    server.use(
      http.post("*/flows", async ({ request }) => {
        const body = (await request.clone().json()) as { purpose?: string };
        if (body.purpose !== "reauth") {
          return undefined;
        }
        return HttpResponse.json(
          { code: "flowdef.not_found", message: "flow definition: not found" },
          { status: 404 },
        );
      }),
    );
  };

  it("starts the page's own purpose instead of failing the page", async () => {
    refuseReauth();

    expect(await open("/login?flow_purpose=reauth&team_id=team-1")).toEqual({
      purpose: "login",
      hint: { team_id: "team-1" },
    });
  });

  it("fails the page without a second request when the URL names the page's own purpose", async () => {
    let starts = 0;
    server.use(
      http.post("*/flows", () => {
        starts += 1;
        return HttpResponse.json(
          { code: "flowdef.not_found", message: "not found" },
          { status: 404 },
        );
      }),
    );
    history.replaceState(null, "", "/login?flow_purpose=login");
    document.body.appendChild(element);

    await vi.waitFor(() => expect(element.shadowRoot?.querySelector("zl-alert")).not.toBeNull());
    expect(starts).toBe(1);
  });

  it("fails the page without a second request on a server error", async () => {
    let starts = 0;
    server.use(
      http.post("*/flows", () => {
        starts += 1;
        return HttpResponse.json({ code: "internal", message: "failed" }, { status: 500 });
      }),
    );
    history.replaceState(null, "", "/login?flow_purpose=reauth");
    document.body.appendChild(element);

    await vi.waitFor(() => expect(element.shadowRoot?.querySelector("zl-alert")).not.toBeNull());
    expect(starts).toBe(1);
  });

  it.each([401, 403, 429])("does not start another flow on a %s", async (status) => {
    let starts = 0;
    server.use(
      http.post("*/flows", () => {
        starts += 1;
        return HttpResponse.json({ code: "refused", message: "refused" }, { status });
      }),
    );
    history.replaceState(null, "", "/login?flow_purpose=reauth");
    document.body.appendChild(element);

    await vi.waitFor(() => expect(element.shadowRoot?.querySelector("zl-alert")).not.toBeNull());
    expect(starts).toBe(1);
  });

  it("still fails the page when the attribute asked for it", async () => {
    refuseReauth();
    element.setAttribute("flow-purpose", "reauth");
    history.replaceState(null, "", "/login");
    document.body.appendChild(element);

    await vi.waitFor(() => expect(element.shadowRoot?.querySelector("zl-alert")).not.toBeNull());
    expect(mock.getCaptured()).toEqual([]);
  });
});

describe("the sign-in option attributes", () => {
  it("start the flow with the purpose, the account name and the team", async () => {
    element.setAttribute("flow-purpose", "recovery");
    element.setAttribute("account-name", "ada@example.com");
    element.setAttribute("team-id", "team-1");

    expect(await open("/login")).toEqual({
      purpose: "recovery",
      hint: { login_name: "ada@example.com", team_id: "team-1" },
    });
  });

  it("are sent as they are, without a check", async () => {
    element.setAttribute("flow-purpose", "enroll");

    expect(await open("/login")).toEqual({ purpose: "enroll" });
  });

  it("drop an account name or team id that is not acceptable, and use the page's query", async () => {
    element.setAttribute("account-name", "ada\n");
    element.setAttribute("team-id", "t".repeat(200));

    expect(await open("/login?account_name=bob%40example.com&team_id=team-2")).toEqual({
      purpose: "login",
      hint: { login_name: "bob@example.com", team_id: "team-2" },
    });
  });

  it("win over the page's query", async () => {
    element.setAttribute("flow-purpose", "recovery");
    element.setAttribute("account-name", "ada@example.com");
    element.setAttribute("team-id", "team-1");

    expect(
      await open("/login?flow_purpose=register&account_name=bob%40example.com&team_id=team-2"),
    ).toEqual({
      purpose: "recovery",
      hint: { login_name: "ada@example.com", team_id: "team-1" },
    });
  });
});

describe("the purpose attribute", () => {
  it("still sets the purpose of the flow", async () => {
    element.setAttribute("purpose", "reauth");

    expect(await open("/login")).toEqual({ purpose: "reauth" });
  });

  it("wins over the page's query like flow-purpose does", async () => {
    element.setAttribute("purpose", "reauth");

    expect(await open("/login?flow_purpose=register")).toEqual({ purpose: "reauth" });
  });

  it("set to login wins over the page's flow_purpose", async () => {
    element.setAttribute("purpose", "login");

    expect(await open("/login?flow_purpose=register")).toEqual({ purpose: "login" });
  });

  it("lets the page's flow_purpose decide when it is unset", async () => {
    expect(await open("/login?flow_purpose=register")).toEqual({ purpose: "register" });
  });

  it("yields to flow-purpose when both are set", async () => {
    element.setAttribute("purpose", "reauth");
    element.setAttribute("flow-purpose", "recovery");

    expect(await open("/login")).toEqual({ purpose: "recovery" });
  });
});
