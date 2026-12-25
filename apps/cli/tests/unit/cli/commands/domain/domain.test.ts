import { mkdir, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { HttpResponse, http } from "msw";
import { describe, expect } from "vitest";

import { it } from "@tests/fixtures";
import { parseJson, runCliForTest } from "@tests/helpers/run-cli";

const SERVER = "https://api.zitadel.example";
const DOMAIN = "dom_01KWH9D4R2V7F0N9WD3P2E4YM8";
const HOSTNAME = "auth.acme.com";
const RECORD = {
  type: "TXT",
  name: "_zitadel-challenge.auth.acme.com",
  value: "zitadel-domain-verification=00112233445566778899aabbccddeeff",
};
const DOMAINS = `${SERVER}/api/v1/projects/proj_test/domains`;

/** The domain as the API answers it before its record was found. */
const pending = {
  id: DOMAIN,
  hostname: HOSTNAME,
  status: "pending",
  dns_records: [RECORD],
  created_at: "2026-12-25T21:00:00Z",
};

/** The domain as the API answers it once verified. */
const verified = { ...pending, status: "verified", verified_at: "2026-12-25T21:05:00Z" };

/** Makes `cwd` the folder of the project `proj_test`. */
async function aProjectFolder(cwd: string): Promise<void> {
  await mkdir(join(cwd, ".zitadel"), { recursive: true });
  await writeFile(join(cwd, "zitadel.json"), JSON.stringify({ framework: { id: "next" } }));
  await writeFile(
    join(cwd, ".zitadel/secret"),
    JSON.stringify({
      project_id: "proj_test",
      project_secret: "sk_unit",
      preview_secret: "pk_unit",
      preview_origins: [],
      created_at: "2026-01-01T00:00:00.000Z",
    }),
  );
}

/** Runs `domain <argv>` in a project folder and reads its envelope. */
async function domain(cwd: string, ...argv: string[]) {
  await aProjectFolder(cwd);
  const { stdout, exitCode } = await runCliForTest([
    "domain",
    ...argv,
    "--cwd",
    cwd,
    "--server",
    SERVER,
    "--json",
  ]);
  return { exitCode, envelope: parseJson(stdout) as Record<string, unknown> };
}

describe("domain add", () => {
  it("adds the hostname and answers the record to create", async ({ dir, server }) => {
    const bodies: unknown[] = [];
    server.use(
      http.post(DOMAINS, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(pending, { status: 201 });
      }),
    );

    const { exitCode, envelope } = await domain(dir, "add", HOSTNAME);

    expect(exitCode).toBe(0);
    expect(bodies).toEqual([{ hostname: HOSTNAME }]);
    expect(envelope).toMatchObject({
      status: "ok",
      data: { id: DOMAIN, status: "pending", dns_records: [RECORD] },
    });
    expect(JSON.stringify(envelope)).toContain(`domain verify ${DOMAIN}`);
  });

  it("suggests nothing for a domain that is already verified", async ({ dir, server }) => {
    server.use(http.post(DOMAINS, () => HttpResponse.json(verified, { status: 201 })));

    const { envelope } = await domain(dir, "add", HOSTNAME);

    expect(envelope).toMatchObject({ data: { title: `${HOSTNAME} is already verified` } });
    expect(JSON.stringify(envelope)).not.toContain("domain verify");
  });

  it("sends nothing on a dry run", async ({ dir }) => {
    const { exitCode, envelope } = await domain(dir, "add", HOSTNAME, "--dry-run");

    expect(exitCode).toBe(0);
    expect(envelope).toMatchObject({ status: "ok" });
  });
});

describe("domain verify", () => {
  it("reports the verified domain", async ({ dir, server }) => {
    server.use(http.post(`${DOMAINS}/${DOMAIN}/verify`, () => HttpResponse.json(verified)));

    const { exitCode, envelope } = await domain(dir, "verify", DOMAIN);

    expect(exitCode).toBe(0);
    expect(envelope).toMatchObject({
      data: { title: `Verified ${HOSTNAME}`, status: "verified" },
    });
  });

  it("names the record that DNS does not hold yet", async ({ dir, server }) => {
    server.use(
      http.post(`${DOMAINS}/${DOMAIN}/verify`, () =>
        HttpResponse.json(
          { code: "dom.not_proven", message: "DNS does not hold the record", details: RECORD },
          { status: 409 },
        ),
      ),
      http.get(`${DOMAINS}/${DOMAIN}`, () => HttpResponse.json(pending)),
    );

    const { exitCode, envelope } = await domain(dir, "verify", DOMAIN);

    expect(exitCode).not.toBe(0);
    expect(envelope).toMatchObject({
      code: "E_CONFLICT",
      message: `DNS does not hold the record that proves ${HOSTNAME}`,
      hint: expect.stringContaining(RECORD.value),
      details: { domain_id: DOMAIN, dns_records: [RECORD] },
    });
  });

  it("passes on that another project proved the hostname", async ({ dir, server }) => {
    server.use(
      http.post(`${DOMAINS}/${DOMAIN}/verify`, () =>
        HttpResponse.json(
          { code: "dom.taken", message: "another project verified the hostname" },
          { status: 409 },
        ),
      ),
    );

    const { envelope } = await domain(dir, "verify", DOMAIN);

    expect(envelope).toMatchObject({
      code: "E_CONFLICT",
      message: expect.stringContaining("another project"),
    });
  });

  it("refuses what is no domain id", async ({ dir }) => {
    const { envelope } = await domain(dir, "verify", HOSTNAME);

    expect(envelope).toMatchObject({ code: "E_VALIDATION" });
  });
});

describe("the registry's domain commands", () => {
  it("shows the DNS records of one domain", async ({ dir, server }) => {
    server.use(http.get(`${DOMAINS}/${DOMAIN}`, () => HttpResponse.json(pending)));

    const { envelope } = await domain(dir, "get", DOMAIN);

    expect(JSON.stringify(envelope)).toContain(RECORD.value);
  });

  it("lists the project's domains", async ({ dir, server }) => {
    server.use(http.get(DOMAINS, () => HttpResponse.json({ domains: [verified] })));

    const { envelope } = await domain(dir, "list");

    expect(JSON.stringify(envelope)).toContain(HOSTNAME);
  });
});
