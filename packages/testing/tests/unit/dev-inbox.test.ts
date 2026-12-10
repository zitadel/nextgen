import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";

import { connectZitadel } from "../../src/index";
import type { InstanceHandle } from "../../src/types";

const BASE = "http://zitadel-testing.invalid";

const handle: InstanceHandle = {
  baseUrl: BASE,
  projectId: "proj_1",
  projectSecret: "secret_1",
  schemaId: "sch_1",
};

interface Message {
  to: string;
  template: "email_verification" | "password_reset" | "invitation";
  code?: string;
  created_at: string;
}

let pages: Message[][] = [];
let queries: URLSearchParams[] = [];

const server = setupServer(
  http.get(`${BASE}/api/v1/dev_inbox/messages`, ({ request }) => {
    queries.push(new URL(request.url).searchParams);
    // Each poll reads the next page; the last one repeats.
    const messages = pages.length > 1 ? (pages.shift() ?? []) : (pages[0] ?? []);
    return HttpResponse.json({ messages });
  }),
);

beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  server.resetHandlers();
  pages = [];
  queries = [];
});
afterAll(() => server.close());

const at = (iso: string) => `2026-12-10T13:${iso}Z`;

describe("devInboxCode", () => {
  it("returns the newest matching code for the address, ignoring case", async () => {
    pages = [
      [
        {
          to: "other@example.com",
          template: "email_verification",
          code: "999999",
          created_at: at("05:00"),
        },
        {
          to: "Ada@Example.com",
          template: "email_verification",
          code: "222222",
          created_at: at("04:00"),
        },
        {
          to: "ada@example.com",
          template: "email_verification",
          code: "111111",
          created_at: at("03:00"),
        },
      ],
    ];
    const zitadel = connectZitadel(handle);
    await expect(zitadel.devInboxCode("ada@example.com")).resolves.toBe("222222");
    expect(queries[0]?.get("project_id")).toBe("proj_1");
  });

  it("filters by template and by time", async () => {
    pages = [
      [
        { to: "ada@example.com", template: "invitation", created_at: at("06:00") },
        {
          to: "ada@example.com",
          template: "email_verification",
          code: "333333",
          created_at: at("05:00"),
        },
        {
          to: "ada@example.com",
          template: "password_reset",
          code: "444444",
          created_at: at("04:00"),
        },
        {
          to: "ada@example.com",
          template: "password_reset",
          code: "555555",
          created_at: at("01:00"),
        },
      ],
    ];
    const zitadel = connectZitadel(handle);
    await expect(
      zitadel.devInboxCode("ada@example.com", { template: "password_reset" }),
    ).resolves.toBe("444444");
    await expect(
      zitadel.devInboxCode("ada@example.com", {
        template: "password_reset",
        after: new Date(at("04:30")),
        timeoutMs: 0,
      }),
    ).rejects.toThrow("no code for ada@example.com in the dev inbox of project proj_1");
  });

  it("polls until the message arrives", async () => {
    pages = [
      [],
      [
        {
          to: "ada@example.com",
          template: "password_reset",
          code: "666666",
          created_at: at("07:00"),
        },
      ],
    ];
    const zitadel = connectZitadel(handle);
    await expect(
      zitadel.devInboxCode("ada@example.com", { template: "password_reset" }),
    ).resolves.toBe("666666");
    expect(queries).toHaveLength(2);
  });
});
