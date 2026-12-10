import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";

import { afterEach, describe, expect, expectTypeOf, it } from "vitest";

import type { ListEvents200EventsItem } from "../generated/model";
import type { paging } from "../generated/paging";
import {
  createZitadelApi,
  type ItemOf,
  ZitadelClient,
  type ZitadelApiHooks,
  type ZitadelClientSettings,
} from "./api-factory";

type Paging = typeof paging;

/**
 * A convenience client over a client made from `settings`, with `hooks`.
 */
function apiFor({ onResponse, onError, ...settings }: ZitadelClientSettings & ZitadelApiHooks) {
  return createZitadelApi(new ZitadelClient(settings), {
    onResponse,
    onError,
  });
}

const servers: Server[] = [];

afterEach(async () => {
  await Promise.all(servers.splice(0).map((s) => new Promise((done) => s.close(done))));
});

/** Answers `GET /events` two pages deep, recording each request's URL and bearer. */
async function events(): Promise<{ base: string; requests: string[][] }> {
  const requests: string[][] = [];
  const server = createServer((req, res) => {
    const url = new URL(req.url ?? "/", "http://localhost");
    requests.push([url.pathname + url.search, req.headers.authorization ?? ""]);
    const second = url.searchParams.get("page_token") === "t1";
    res.setHeader("content-type", "application/json");
    res.end(
      JSON.stringify({
        events: [{ id: second ? "evt_2" : "evt_1" }],
        ...(second ? {} : { next_page_token: "t1" }),
      }),
    );
  });
  servers.push(server);
  await new Promise<void>((done) => server.listen(0, "127.0.0.1", done));
  return { base: `http://127.0.0.1:${(server.address() as AddressInfo).port}`, requests };
}

/**
 * Answers any paged request two pages deep, its list under `field`, reading the
 * cursor from the query or the JSON body; records each request's path and body.
 */
async function twoPages(field: string): Promise<{ base: string; requests: unknown[][] }> {
  const requests: unknown[][] = [];
  const server = createServer((req, res) => {
    let text = "";
    req.on("data", (chunk) => {
      text += chunk;
    });
    req.on("end", () => {
      const url = new URL(req.url ?? "/", "http://localhost");
      const body: unknown = text === "" ? undefined : JSON.parse(text);
      requests.push([url.pathname + url.search, body]);
      const second = url.search.includes("page_token=t1") || text.includes('"page_token":"t1"');
      res.setHeader("content-type", "application/json");
      res.end(JSON.stringify({ [field]: [], ...(second ? {} : { next_page_token: "t1" }) }));
    });
  });
  servers.push(server);
  await new Promise<void>((done) => server.listen(0, "127.0.0.1", done));
  return { base: `http://127.0.0.1:${(server.address() as AddressInfo).port}`, requests };
}

/** Answers any request, recording the `User-Agent` each one carried. */
async function agents(): Promise<{ base: string; seen: (string | undefined)[] }> {
  const seen: (string | undefined)[] = [];
  const server = createServer((req, res) => {
    seen.push(req.headers["user-agent"]);
    res.setHeader("content-type", "application/json");
    res.end(JSON.stringify({ events: [] }));
  });
  servers.push(server);
  await new Promise<void>((done) => server.listen(0, "127.0.0.1", done));
  return { base: `http://127.0.0.1:${(server.address() as AddressInfo).port}`, seen };
}

describe("createZitadelClient", () => {
  it("keeps two clients' user agents apart while both are in flight", async () => {
    const one = await agents();
    const two = await agents();
    const first = apiFor({ baseUrl: one.base, userAgent: "zitadel-cli/first" });
    const second = apiFor({ baseUrl: two.base, userAgent: "zitadel-cli/second" });

    await Promise.all([
      first.listEvents({ project_id: "proj_1" }),
      second.listEvents({ project_id: "proj_2" }),
      first.listEvents({ project_id: "proj_3" }),
    ]);

    expect(one.seen).toEqual(["zitadel-cli/first", "zitadel-cli/first"]);
    expect(two.seen).toEqual(["zitadel-cli/second"]);
  });

  it("walks a paged function's pages with its own base URL and token", async () => {
    const { base, requests } = await events();
    const elsewhere = await events();
    const client = apiFor({ baseUrl: base, token: "secret" });
    const other = apiFor({ baseUrl: elsewhere.base, token: "other" });

    const ids = [];
    for await (const event of client.listEvents.items({
      project_id: "proj_1",
    })) {
      ids.push(event.id);
      // Another client's call between two pages must not redirect the next one.
      if (ids.length === 1) {
        await other.listEvents({
          project_id: "proj_2",
        });
      }
    }

    expect(ids).toEqual(["evt_1", "evt_2"]);
    expect(requests).toEqual([
      ["/api/v1/events?project_id=proj_1", "Bearer secret"],
      ["/api/v1/events?project_id=proj_1&page_token=t1", "Bearer secret"],
    ]);
    expect(elsewhere.requests).toEqual([["/api/v1/events?project_id=proj_2", "Bearer other"]]);
  });

  it("keeps two clients' walks apart while both are in flight", async () => {
    const one = await events();
    const two = await events();
    const first = apiFor({ baseUrl: one.base, token: "one" });
    const second = apiFor({ baseUrl: two.base, token: "two" });

    await Promise.all([
      first.listEvents.all({
        project_id: "proj_1",
      }),
      second.listEvents.all({
        project_id: "proj_2",
      }),
    ]);

    expect([one.requests, two.requests]).toEqual([
      [
        ["/api/v1/events?project_id=proj_1", "Bearer one"],
        ["/api/v1/events?project_id=proj_1&page_token=t1", "Bearer one"],
      ],
      [
        ["/api/v1/events?project_id=proj_2", "Bearer two"],
        ["/api/v1/events?project_id=proj_2&page_token=t1", "Bearer two"],
      ],
    ]);
  });

  it("types a paged function's items as the response's list entries", () => {
    const client = apiFor({ baseUrl: "http://127.0.0.1:1" });

    expectTypeOf(client.listEvents.all).returns.resolves.toEqualTypeOf<ListEvents200EventsItem[]>();
  });

  it("sends its user agent on every request", async () => {
    const seen: string[] = [];
    const server = createServer((req, res) => {
      seen.push(req.headers["user-agent"] ?? "");
      res.setHeader("content-type", "application/json");
      res.end(JSON.stringify({ events: [] }));
    });
    servers.push(server);
    await new Promise<void>((done) => server.listen(0, "127.0.0.1", done));
    const client = apiFor({
      baseUrl: `http://127.0.0.1:${(server.address() as AddressInfo).port}`,
      userAgent: "zitadel-cli/1.0.0",
    });

    await client.listEvents({
      project_id: "proj_1",
    });

    expect(seen).toEqual(["zitadel-cli/1.0.0"]);
  });

  it("applies its response hook to every page", async () => {
    const { base } = await events();
    const client = apiFor({
      baseUrl: base,
      onResponse: (body) => ({
        ...(body as object),
        events: (body as { events: { id: string }[] }).events.map((d) => ({
          id: d.id.toUpperCase(),
        })),
      }),
    });

    const listed = await client.listEvents.all({
      project_id: "proj_1",
    });

    expect(listed.map((event) => event.id)).toEqual(["EVT_1", "EVT_2"]);
  });

  it("applies its hooks when the global Promise has been replaced", async () => {
    const { base } = await events();
    const seen: unknown[] = [];
    const client = apiFor({
      baseUrl: base,
      onResponse: (body) => {
        seen.push(body);
        return body;
      },
    });
    const Native = globalThis.Promise;
    // As zone.js does: a subclass the engine's own promises are not instances of.
    globalThis.Promise = class extends Native<unknown> {} as PromiseConstructor;
    try {
      await client.listEvents({
        project_id: "proj_1",
      });
    } finally {
      globalThis.Promise = Native;
    }

    expect(seen).toHaveLength(1);
  });

  it("walks every page when its response hook reshapes them", async () => {
    const { base } = await events();
    const client = apiFor({
      baseUrl: base,
      onResponse: (body) => {
        const { next_page_token: nextPageToken, ...rest } = body as Record<string, unknown>;
        return { ...rest, nextPageToken };
      },
    });

    const listed = await client.listEvents.all({
      project_id: "proj_1",
    });

    expect(listed).toHaveLength(2);
  });

  it("hands its response hook's failures to its error hook", async () => {
    const { base } = await events();
    const client = apiFor({
      baseUrl: base,
      onResponse: () => {
        throw new Error("hook");
      },
      onError: () => {
        throw new Error("handled");
      },
    });

    const listed = client.listEvents({
      project_id: "proj_1",
    });

    await expect(listed).rejects.toThrow("handled");
  });

  it("hands every failure to its error hook", async () => {
    const client = apiFor({
      baseUrl: "http://127.0.0.1:1",
      onError: () => {
        throw new Error("handled");
      },
    });

    const listed = client.listEvents.all({
      project_id: "proj_1",
    });

    await expect(listed).rejects.toThrow("handled");
  });

  it("puts a later page's page_token in the query parameters after a path parameter", async () => {
    const { base, requests } = await twoPages("members");

    await apiFor({ baseUrl: base }).listProjectMembers.all("proj_1", { limit: 1 });

    expect(requests.map(([path]) => path)).toEqual([
      "/api/v1/projects/proj_1/members?limit=1",
      "/api/v1/projects/proj_1/members?limit=1&page_token=t1",
    ]);
  });

  it("puts a later page's page_token in query parameters the caller left off", async () => {
    const { base, requests } = await twoPages("members");

    await apiFor({ baseUrl: base }).listProjectMembers.all("proj_1");

    expect(requests.map(([path]) => path)).toEqual([
      "/api/v1/projects/proj_1/members",
      "/api/v1/projects/proj_1/members?page_token=t1",
    ]);
  });

  it("puts a later page's page_token in the body of a query", async () => {
    const { base, requests } = await twoPages("users");

    await apiFor({ baseUrl: base }).queryUsers.all({ limit: 1 });

    expect(requests.map(([, body]) => body)).toEqual([
      { limit: 1 },
      { limit: 1, page_token: "t1" },
    ]);
  });

  it("types every paged function's items", () => {
    // A list field the generated types lost or renamed fails here, naming the function.
    type Untyped = {
      // A missing field leaves the items `unknown`, a field that is not an array `never`.
      [K in keyof Paging]: [ItemOf<K>] extends [never] ? K : unknown extends ItemOf<K> ? K : never;
    }[keyof Paging];

    expectTypeOf<Untyped>().toBeNever();
  });

  it("leaves paging off a function that does not page", () => {
    const client = apiFor({ baseUrl: "http://127.0.0.1:1" });

    expect("items" in client.getEvent).toBe(false);
  });

  it("runs every operation against the client it was made with", () => {
    const client = new ZitadelClient({ baseUrl: "http://127.0.0.1:1" });

    expect(createZitadelApi(client).client).toBe(client);
  });

  it("cannot be changed", () => {
    const api = apiFor({ baseUrl: "http://127.0.0.1:1" });

    expect(Object.isFrozen(api)).toBe(true);
    expect(Object.isFrozen(api.listEvents)).toBe(true);
  });
});
