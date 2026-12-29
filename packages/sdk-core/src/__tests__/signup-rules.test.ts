import { DepConflictError } from "@zitadel/api/generated/errors";
import { it as mockIt } from "@zitadel/api-mock/vitest";
import { HttpResponse, http } from "msw";
import { describe, expect } from "vitest";

import { createZitadel } from "../zitadel.js";

const SERVER = "http://zitadel.test";
const PROJECT = `${SERVER}/api/v1/projects/proj_1`;

const FLOW = {
  name: "default-login",
  user_schema: "human-user",
  purposes: { login: "identifier", register: "register" },
  steps: [
    { name: "identifier", fields: ["email"] },
    { name: "register", fields: ["email"] },
    { name: "done", complete: "show" },
  ],
};
const SCHEMA = {
  $id: "https://zitadel.test/human-user.json",
  objectType: "human-user",
  kind: "user-schema",
  "x-identifier": "email",
  properties: { email: { type: "string", format: "email", "x-unique": "project" } },
  required: ["email"],
};

/** A server with one deployed project, recording every write it takes. */
function serve({ deployed = true, conflict = false } = {}) {
  const writes: Record<string, unknown>[] = [];
  const pointers = [
    { kind: "flow_definition", handle: "default-login", revision_id: "flow_1" },
    { kind: "schema", handle: "human-user", revision_id: "sch_1" },
    { kind: "policy", handle: "password", revision_id: "polrev_1" },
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
      http.get(`${PROJECT}/flow_definitions/flow_1`, () =>
        HttpResponse.json({ id: "flow_1", flow_definition: FLOW }),
      ),
      http.get(`${PROJECT}/schemas/sch_1`, () =>
        HttpResponse.json({ id: "sch_1", schema: SCHEMA, metadata: {} }),
      ),
      http.get(`${PROJECT}/policies/revisions/polrev_1`, () =>
        HttpResponse.json({ policy: "password", config: { min_length: 15, history_depth: 4 } }),
      ),
      http.post(`${PROJECT}/releases/build`, async ({ request }) => {
        writes.push((await request.json()) as Record<string, unknown>);
        return HttpResponse.json({ id: "rel_2", pointers }, { status: 201 });
      }),
      http.post(`${PROJECT}/deployments`, async ({ request }) => {
        writes.push((await request.json()) as Record<string, unknown>);
        return conflict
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
        base_release_id: "rel_1",
        message: "Change what sign-up asks for",
        bundle: {
          flow_definitions: [
            {
              ...FLOW,
              steps: [
                FLOW.steps[0],
                { name: "register", fields: ["email", "company_name"] },
                FLOW.steps[2],
              ],
            },
          ],
          schemas: [
            {
              ...schema,
              properties: { ...schema.properties, company_name: { type: "string" } },
              required: ["email", "company_name"],
            },
          ],
          policies: [{ policy: "password", config: { min_length: 12, history_depth: 4 } }],
        },
      },
      { release_id: "rel_2", targets: "primary", expected_deployment_id: "dep_1" },
    ]);
  });

  mockIt("sends the password rules alone when only they change", async ({ server }) => {
    const { handlers, writes } = serve();
    server.use(...handlers);

    await zitadel.signup.update(project, { password: { minLength: 12 } });
    expect(Object.keys(writes[0]?.bundle as object)).toEqual(["policies"]);

    await zitadel.signup.update(project, {});
    expect(writes).toHaveLength(2);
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
    expect(writes[0]).toMatchObject({
      bundle: {
        schemas: [
          {
            properties: { email: { type: "string", title: "Work email", "x-unique": "project" } },
            required: ["email"],
          },
        ],
      },
    });
  });

  mockIt("rejects when another change was faster, or nothing is deployed", async ({ server }) => {
    server.use(...serve({ conflict: true }).handlers);
    await expect(
      zitadel.signup.update(project, { password: { minLength: 12 } }),
    ).rejects.toBeInstanceOf(DepConflictError);

    server.use(...serve({ deployed: false }).handlers);
    await expect(zitadel.signup.get(project)).rejects.toThrow("Nothing is deployed");
  });
});
