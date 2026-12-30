import { DepConflictError } from "@zitadel/api/generated/errors";
import { it as mockIt } from "@zitadel/api-mock/vitest";
import { HttpResponse, http } from "msw";
import { describe, expect } from "vitest";

import { createZitadel } from "../zitadel.js";

const SERVER = "http://zitadel.test";
const PROJECT = `${SERVER}/api/v1/projects/proj_1`;

const SCHEMA = {
  $id: "https://zitadel.test/human-user.json",
  objectType: "human-user",
  kind: "user-schema",
  "x-identifier": "email",
  properties: { email: { type: "string", format: "email", "x-unique": "project" } },
  required: ["email"],
};

/** A server with one deployed project, recording every write it takes. */
function serve({ deployed = true, conflicts = 0, schema = {} } = {}) {
  const writes: { path: string; body: unknown }[] = [];
  const write = (path: string, answer: object) =>
    http.post(`${PROJECT}/${path}`, async ({ request }) => {
      writes.push({ path, body: await request.json() });
      return HttpResponse.json(answer, { status: 201 });
    });
  const pointers = [
    { kind: "schema", handle: "human-user", revision_id: "sch_1" },
    { kind: "policy", handle: "password", revision_id: "polrev_1" },
    { kind: "branding", handle: "default", revision_id: "brnd_1" },
  ];
  const preview = { id: "dep_0", kind: "preview", release: { id: "rel_0", pointers: [] } };
  const primary = { id: "dep_1", kind: "primary", release: { id: "rel_1", pointers } };
  return {
    writes,
    handlers: [
      http.get(`${PROJECT}/deployments`, ({ request }) => {
        const second = new URL(request.url).searchParams.has("page_token");
        return HttpResponse.json(
          second
            ? { deployments: deployed ? [primary] : [], next_page_token: null }
            : { deployments: [preview], next_page_token: "2" },
        );
      }),
      http.get(`${PROJECT}/schemas/sch_1`, () =>
        HttpResponse.json({ id: "sch_1", schema: { ...SCHEMA, ...schema }, metadata: {} }),
      ),
      http.get(`${PROJECT}/policies/revisions/polrev_1`, () =>
        HttpResponse.json({ policy: "password", config: { min_length: 15, history_depth: 4 } }),
      ),
      write("schemas", { id: "sch_2" }),
      write("policies", { revision_id: "polrev_2" }),
      write("releases", { id: "rel_2" }),
      http.post(`${PROJECT}/deployments`, async ({ request }) => {
        writes.push({ path: "deployments", body: await request.json() });
        return conflicts-- > 0
          ? HttpResponse.json({ code: "dep.conflict", message: "changed" }, { status: 409 })
          : HttpResponse.json({ id: "dep_2" }, { status: 201 });
      }),
    ],
  };
}

const zitadel = createZitadel({ url: SERVER, token: "token_ada" });
const project = { id: "proj_1" };

describe("signup", () => {
  mockIt("reads what sign-up asks for and the password rules", async ({ server }) => {
    server.use(...serve().handlers);

    expect(await zitadel.signup.get(project)).toEqual({
      ask: { email: { type: "string", format: "email", required: true } },
      password: { minLength: 15, historyDepth: 4 },
    });
  });

  mockIt("reads the listed fields first, then what else is required", async ({ server }) => {
    const properties = {
      ...SCHEMA.properties,
      nickname: { type: "string" },
      age: { type: "integer" },
      address: { type: "object" },
    };
    server.use(
      ...serve({
        schema: {
          properties,
          required: ["age", "email", "address"],
          "x-sign-up": ["nickname", "email", "address.zip"],
        },
      }).handlers,
    );

    const { ask } = await zitadel.signup.get(project);
    expect(Object.keys(ask)).toEqual(["nickname", "email", "age"]);
    expect(ask.nickname).toEqual({ type: "string", required: false });
    await expect(
      zitadel.signup.update(project, { ask: { "address.city": { type: "string" } } }),
    ).rejects.toThrow("inside an object");
  });

  mockIt("sends only what a change touches, on top of what is live", async ({ server }) => {
    const { handlers, writes } = serve();
    server.use(...handlers);

    await zitadel.signup.update(project, {
      ask: { company_name: { type: "string", required: true } },
      password: { minLength: 12 },
    });

    const { $id: _, ...schema } = SCHEMA;
    expect(writes).toEqual([
      {
        path: "schemas",
        body: {
          ...schema,
          properties: { ...schema.properties, company_name: { type: "string" } },
          required: ["email", "company_name"],
          "x-sign-up": ["email", "company_name"],
        },
      },
      {
        path: "policies",
        body: { policy: "password", config: { min_length: 12, history_depth: 4 } },
      },
      {
        path: "releases",
        body: {
          pointers: [
            { kind: "schema", revision_id: "sch_2" },
            { kind: "policy", revision_id: "polrev_2" },
            { kind: "branding", revision_id: "brnd_1" },
          ],
        },
      },
      {
        path: "deployments",
        body: { release_id: "rel_2", targets: "primary", expected_deployment_id: "dep_1" },
      },
    ]);
  });

  mockIt("sends the password rules alone when only they change", async ({ server }) => {
    const { handlers, writes } = serve();
    server.use(...handlers);

    await zitadel.signup.update(project, { password: { minLength: 12 } });
    expect(writes.map(({ path }) => path)).toEqual(["policies", "releases", "deployments"]);

    await zitadel.signup.update(project, {});
    expect(writes).toHaveLength(3);
  });

  mockIt("keeps asking for what people sign in with", async ({ server }) => {
    const { handlers, writes } = serve();
    server.use(...handlers);

    await expect(zitadel.signup.update(project, { ask: { email: null } })).rejects.toThrow(
      "people sign in with it",
    );
    expect(writes).toEqual([]);

    await zitadel.signup.update(project, {
      ask: { email: { type: "string", title: "Work email" } },
    });
    expect(writes[0]?.body).toMatchObject({
      properties: { email: { type: "string", title: "Work email", "x-unique": "project" } },
      required: ["email"],
    });
  });

  mockIt("starts over when another change was faster", async ({ server }) => {
    const { handlers, writes } = serve({ conflicts: 1 });
    server.use(...handlers);

    await zitadel.signup.update(project, { password: { minLength: 12 } });
    expect(writes.filter(({ path }) => path === "deployments")).toHaveLength(2);
  });

  mockIt("rejects when others stay faster, or nothing is deployed", async ({ server }) => {
    server.use(...serve({ conflicts: 3 }).handlers);
    await expect(
      zitadel.signup.update(project, { password: { minLength: 12 } }),
    ).rejects.toBeInstanceOf(DepConflictError);

    server.use(...serve({ deployed: false }).handlers);
    await expect(zitadel.signup.get(project)).rejects.toThrow("Nothing is deployed");
  });
});
