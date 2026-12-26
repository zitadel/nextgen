import { ZitadelSecret } from "../../src/credential/credential.ts";
import { ZitadelProjectId } from "../../src/identifier/identifiers.ts";
import { ZitadelHostedSession } from "../../src/session/hosted.ts";

const secret = ZitadelSecret.from("p".repeat(32));
const projectId = ZitadelProjectId.from("proj-1");

function hosted(answers: Record<string, () => Response>) {
  const seen: Request[] = [];
  const source = new ZitadelHostedSession({
    projectId,
    projectSecret: secret,
    clock: { now: () => new Date("2026-01-01T00:00:00Z") },
    fetch: (input, init) => {
      const request = new Request(input, init);
      seen.push(request);
      const key = `${request.method} ${new URL(request.url).pathname.split("/proj-1/")[1]}`;
      return Promise.resolve(answers[key]?.() ?? new Response(null, { status: 404 }));
    },
  }).forServer("https://zitadel.example.com", false);
  return { source, seen };
}

const me = {
  session_id: "s1",
  project_id: "proj-1",
  user_id: "u1",
  expires_at: "2026-01-01T01:00:00Z",
};
const request = new Request("https://app.example.com/", {
  headers: { cookie: "__Host-zitadel_session_proj-1=token" },
});

describe("ZitadelHostedSession", () => {
  it("asks ZITADEL about the session of the cookie", async () => {
    const { source, seen } = hosted({ "GET sessions/me": () => Response.json(me) });
    const session = await source.load(request);
    expect(session?.userId).toBe("u1");
    expect(session?.accessToken().reveal()).toBe("token");
    expect(seen[0]?.headers.get("cookie")).toBe("__Host-zitadel_session=token");
  });

  it.each([
    ["another project", { ...me, project_id: "other" }],
    ["no user", { ...me, user_id: "" }],
    ["an ended session", { ...me, expires_at: "2025-01-01T00:00:00Z" }],
  ])("has no session for %s", async (_name, answer) => {
    const { source } = hosted({ "GET sessions/me": () => Response.json(answer) });
    await expect(source.load(request)).resolves.toBeUndefined();
  });

  it("has no session for 401 and without a cookie", async () => {
    const { source, seen } = hosted({
      "GET sessions/me": () => new Response(null, { status: 401 }),
    });
    await expect(source.load(request)).resolves.toBeUndefined();
    await expect(source.load(new Request("https://app.example.com/"))).resolves.toBeUndefined();
    expect(seen).toHaveLength(1);
  });

  it("gives server_unavailable for an error of ZITADEL", async () => {
    const { source } = hosted({ "GET sessions/me": () => new Response(null, { status: 500 }) });
    await expect(source.load(request)).rejects.toMatchObject({ code: "server_unavailable" });
  });

  it("ends the session with the proof against forgery and clears the cookie", async () => {
    const { source, seen } = hosted({
      "GET sessions/me": () => Response.json(me),
      "GET sessions/me/csrf": () => Response.json({ csrf_token: "c1" }),
      "DELETE sessions/me": () => new Response(null, { status: 204 }),
    });
    const session = await source.load(request);
    const cookies = await source.end(session as never);
    expect(cookies[0]).toContain("__Host-zitadel_session_proj-1=; Path=/; Max-Age=0");
    expect(seen.at(-1)?.headers.get("x-zitadel-csrf")).toBe("c1");
    await expect(source.save()).resolves.toEqual([]);
  });

  it("drops the prefix over http", () => {
    const { source } = hosted({});
    expect(source.forServer("http://localhost", true).cookieName).toBe("zitadel_session_proj-1");
  });
});
