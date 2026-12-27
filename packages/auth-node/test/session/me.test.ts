import { readFileSync } from "node:fs";
import { ZitadelSecret } from "../../src/credential/credential.ts";
import { ZitadelProjectId } from "../../src/identifier/identifier.ts";
import type { ZitadelMe } from "../../src/session/me.ts";
import { ZitadelHostedSession } from "../../src/session/sources.ts";

const { meReads } = JSON.parse(
  readFileSync(new URL("../../../auth-testdata/vectors/hosted.json", import.meta.url), "utf8"),
) as { readonly meReads: Record<keyof ZitadelMe, string> };

// The reads of a signed-in user. The server answers each with the status.
async function reads(status = { code: 200 }) {
  const calls: string[] = [];
  const source = new ZitadelHostedSession({
    projectId: ZitadelProjectId.from("abc"),
    projectSecret: ZitadelSecret.from("x"),
    fetch: async (input, init) => {
      const sent = new Request(input, init);
      const { pathname, search } = new URL(sent.url);
      calls.push(`${sent.method} ${pathname}${search} ${sent.headers.get("cookie")}`);
      const body = { session_id: "s", project_id: "abc", user_id: "ada" };
      return Response.json(body, { status: status.code });
    },
  }).forServer("https://zitadel.example.com", false);
  const session = await source.load(
    new Request("https://app.example.com/", {
      headers: { cookie: "__Host-zitadel_session_abc=tok" },
    }),
  );
  calls.length = 0;
  return { me: source.me(session) as ZitadelMe, calls };
}

describe("MeReadVectors", () => {
  it.each(Object.entries(meReads))("reads %s", async (name, path) => {
    const { me, calls } = await reads();
    await expect(me[name as keyof ZitadelMe]()).resolves.toHaveProperty("user_id", "ada");
    expect(calls).toEqual([`GET ${path} __Host-zitadel_session=tok`]);
  });
});

describe("MeSendsTheQueryAndTheNamedProject", () => {
  it("names the other project in the path", async () => {
    const { me, calls } = await reads();
    await me.sessions({ limit: "2", project_id: "other" });
    expect(calls[0]).toContain("GET /api/v1/projects/other/users/me/sessions?limit=2 ");
  });
});

describe("MeFailsWhenTheServerRefuses", () => {
  it.each([
    [401, "server_refused"],
    [502, "server_unavailable"],
  ])("maps %i to %s", async (code, want) => {
    const status = { code: 200 };
    const { me } = await reads(status);
    status.code = code;
    await expect(me.profile()).rejects.toMatchObject({ code: want });
  });
});

describe("MeNeedsASession", () => {
  it("has no reads without one", () => {
    const source = new ZitadelHostedSession({
      projectId: ZitadelProjectId.from("abc"),
      projectSecret: ZitadelSecret.from("x"),
      fetch,
    });
    expect(source.me(undefined)).toBeUndefined();
  });
});
