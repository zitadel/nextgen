import type { AddProjectDomain201 } from "@zitadel/api/generated/model";
import { HttpResponse, http } from "msw";
import { describe, expect } from "vitest";

import { WORDINGS } from "@/cli/core/advice";
import { it } from "@tests/fixtures";
import { aProjectDirectory } from "@tests/helpers/platform-project";
import {
  cliVersion,
  expectedPublicCliCommand,
  parseJson,
  runCliForTest,
} from "@tests/helpers/run-cli";

/** The server the command is pointed at, which the test's msw server answers. */
const SERVER = "https://api.zitadel.example";

const DOMAIN = "dom_01KWH9D4R2V7F0N9WD3P2E4YM8";
const HOSTNAME = "auth.acme.com";
const DOMAINS = `${SERVER}/api/v1/projects/proj_unit/domains`;
const VERIFY = `${DOMAINS}/${DOMAIN}/verify`;

/** The TXT record that proves {@link HOSTNAME}. */
const RECORD = {
  type: "TXT",
  name: "_zitadel-challenge.auth.acme.com",
  value: "zitadel-domain-verification=00112233445566778899aabbccddeeff",
} as const;

/** The domain as the API answers it before its record was found. */
const PENDING: AddProjectDomain201 = {
  id: DOMAIN,
  hostname: HOSTNAME,
  status: "pending",
  dns_records: [RECORD],
  login_url: null,
  issuer: null,
  created_at: "2026-12-25T21:00:00Z",
};

/** The domain as the API answers it once verified. */
const VERIFIED: AddProjectDomain201 = {
  ...PENDING,
  status: "verified",
  login_url: `https://${HOSTNAME}/login`,
  issuer: `https://${HOSTNAME}`,
  verified_at: "2026-12-25T21:05:00Z",
};

/** The name the server gives the project, with nothing to prove. */
const GIVEN: AddProjectDomain201 = {
  ...VERIFIED,
  hostname: "unit.eu1.projects.example",
  dns_records: [],
  login_url: "https://unit.eu1.projects.example/login",
  issuer: "https://unit.eu1.projects.example",
};

/** The server's refusal of a domain whose record DNS does not hold. */
const NOT_PROVEN = {
  code: "dom.not_proven",
  message: "DNS does not hold it",
  details: { details: RECORD },
};

/** The server's refusal of a hostname another project proved. */
const TAKEN = { code: "dom.taken", message: "domain: another project has verified this hostname" };

/** What a command in a new project's directory is run with, and that directory. */
async function aRun(...command: string[]): Promise<{ cwd: string; argv: string[] }> {
  const cwd = await aProjectDirectory("zitadel-domain-", { id: "proj_unit", secret: "sk_unit" });
  return { cwd, argv: ["domain", ...command, "--cwd", cwd, "--server", SERVER] };
}

/** `command` as a run in `cwd` suggests it. */
function suggested(command: string, cwd: string): string {
  return expectedPublicCliCommand(`${command} --server ${SERVER} --cwd ${cwd}`);
}

/** The envelope of a run of `command` that succeeded with `data`. */
function succeeded(command: string, data: object) {
  return {
    cli_version: cliVersion.version,
    command,
    source: SERVER,
    status: "ok",
    data,
    warnings: [],
  };
}

/** The envelope of a run of `command` that was refused with `refusal`. */
function refused(command: string, refusal: object) {
  return { status: "error", cli_version: cliVersion.version, command, source: SERVER, ...refusal };
}

describe("domain add", () => {
  it("sends the hostname to the project's domains", async ({ server }) => {
    const bodies: unknown[] = [];
    server.use(
      http.post(DOMAINS, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(PENDING, { status: 201 });
      }),
    );
    const { argv } = await aRun("add", HOSTNAME, "--json");

    await runCliForTest(argv);

    expect(bodies).toEqual([{ hostname: HOSTNAME }]);
  });

  it("answers the record to create and suggests to verify", async ({ server }) => {
    server.use(http.post(DOMAINS, () => HttpResponse.json(PENDING, { status: 201 })));
    const { cwd, argv } = await aRun("add", HOSTNAME, "--json");

    const result = await runCliForTest(argv);

    expect(parseJson(result.stdout)).toEqual(
      succeeded("domain:add", {
        title: `Added ${HOSTNAME}`,
        ...PENDING,
        next_commands: [suggested(`domain verify ${DOMAIN}`, cwd)],
      }),
    );
  });

  it("asks for the server's name for the project when it names none", async ({ server }) => {
    const bodies: unknown[] = [];
    server.use(
      http.post(DOMAINS, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(GIVEN, { status: 201 });
      }),
    );
    const { argv } = await aRun("add", "--json");

    const result = await runCliForTest(argv);

    expect(bodies).toEqual([{}]);
    expect(parseJson(result.stdout)).toEqual({
      ...succeeded("domain:add", { title: `${GIVEN.hostname} is verified`, ...GIVEN }),
      warnings: [expect.stringContaining("passkey")],
    });
  });

  it("prints the record on one line for a person", async ({ server }) => {
    server.use(http.post(DOMAINS, () => HttpResponse.json(PENDING, { status: 201 })));
    const { argv } = await aRun("add", HOSTNAME);

    const result = await runCliForTest(argv);

    expect(result.stdout.split("\n")).toContain(`${RECORD.type}  ${RECORD.name}  ${RECORD.value}`);
  });

  it("suggests nothing for a domain that is verified", async ({ server }) => {
    server.use(http.post(DOMAINS, () => HttpResponse.json(VERIFIED, { status: 201 })));
    const { argv } = await aRun("add", HOSTNAME, "--json");

    const result = await runCliForTest(argv);

    expect(parseJson(result.stdout)).toEqual(
      succeeded("domain:add", { title: `${HOSTNAME} is verified`, ...VERIFIED }),
    );
  });

  it("says on a dry run that the server gives the name", async () => {
    const { cwd, argv } = await aRun("add", "--dry-run", "--json");

    const result = await runCliForTest(argv);

    expect(parseJson(result.stdout)).toEqual(
      succeeded("domain:add", {
        dry_run: true,
        title: "Would add domain with the name the server gives the project (dry run)",
        verb: "add",
        topic: "domain",
        next_commands: [suggested("domain add", cwd)],
      }),
    );
  });

  it("sends nothing on a dry run", async () => {
    const { cwd, argv } = await aRun("add", HOSTNAME, "--dry-run", "--json");

    const result = await runCliForTest(argv);

    expect(parseJson(result.stdout)).toEqual(
      succeeded("domain:add", {
        dry_run: true,
        title: `Would add domain ${HOSTNAME} (dry run)`,
        verb: "add",
        topic: "domain",
        id: HOSTNAME,
        next_commands: [suggested(`domain add ${HOSTNAME}`, cwd)],
      }),
    );
  });
});

describe("domain verify", () => {
  it("reports the verified domain", async ({ server }) => {
    server.use(http.post(VERIFY, () => HttpResponse.json(VERIFIED)));
    const { argv } = await aRun("verify", DOMAIN, "--json");

    const result = await runCliForTest(argv);

    expect(parseJson(result.stdout)).toEqual(
      succeeded("domain:verify", { title: `Verified ${HOSTNAME}`, ...VERIFIED }),
    );
  });

  it("names the login page and the issuer for a person", async ({ server }) => {
    server.use(http.post(VERIFY, () => HttpResponse.json(VERIFIED)));
    const { argv } = await aRun("verify", DOMAIN);

    const result = await runCliForTest(argv);

    expect(result.stdout).toMatch(/Login page +https:\/\/auth\.acme\.com\/login\n/);
    expect(result.stdout).toMatch(/OAuth issuer +https:\/\/auth\.acme\.com\n/);
  });

  it("says when the server serves no logins on custom domains", async ({ server }) => {
    const unserved = { ...VERIFIED, login_url: null, issuer: null };
    server.use(http.post(VERIFY, () => HttpResponse.json(unserved)));
    const { argv } = await aRun("verify", DOMAIN);

    const result = await runCliForTest(argv);

    expect(result.stdout).toContain("domains.hosted_login is off");
  });

  it("escapes the addresses a server answers", async ({ server }) => {
    const hostile = {
      ...VERIFIED,
      login_url: "https://a\u001b[2J/login",
      issuer: "https://a\u001b[2J",
    };
    server.use(http.post(VERIFY, () => HttpResponse.json(hostile)));
    const { argv } = await aRun("verify", DOMAIN);

    const result = await runCliForTest(argv);

    expect(result.stdout).toContain("/login");
    expect(result.stdout).not.toContain("\u001b[2J");
  });

  it("names the record that DNS does not hold, from the refusal alone", async ({ server }) => {
    server.use(http.post(VERIFY, () => HttpResponse.json(NOT_PROVEN, { status: 409 })));
    const { argv } = await aRun("verify", DOMAIN, "--json");

    const result = await runCliForTest(argv);

    expect(parseJson(result.stdout)).toEqual(
      refused("domain:verify", {
        code: "E_CONFLICT",
        message: `DNS does not hold the record ${RECORD.name} with its value`,
        hint: `Create a TXT record named ${RECORD.name} with the value ${RECORD.value}, then verify again. A new record can take a few minutes to be visible.`,
        details: { domain_id: DOMAIN, dns_records: [RECORD] },
      }),
    );
  });

  it.for([
    ["that another project proved the hostname", TAKEN],
    ["a refusal that names no record", { code: NOT_PROVEN.code, message: NOT_PROVEN.message }],
  ] as const)("passes on %s", async ([, body], { server }) => {
    server.use(http.post(VERIFY, () => HttpResponse.json(body, { status: 409 })));
    const { argv } = await aRun("verify", DOMAIN, "--json");

    const result = await runCliForTest(argv);

    expect(parseJson(result.stdout)).toEqual(
      refused("domain:verify", {
        code: "E_CONFLICT",
        message: body.message,
        details: { status: 409, url: VERIFY, body },
      }),
    );
  });

  it("refuses what is no domain id and suggests the list", async () => {
    const { cwd, argv } = await aRun("verify", HOSTNAME, "--json");

    const result = await runCliForTest(argv);

    expect(parseJson(result.stdout)).toEqual(
      refused("domain:verify", {
        code: "E_VALIDATION",
        message: "Invalid domain_id: must be one or more letters, digits, _ or -",
        hint: "List the domains to find one.",
        next_commands: [suggested("domain list", cwd)],
        details: { argument: "domain_id" },
      }),
    );
  });
});

describe("the registry's domain commands", () => {
  it("shows the DNS records of one domain", async ({ server }) => {
    server.use(http.get(`${DOMAINS}/${DOMAIN}`, () => HttpResponse.json(PENDING)));
    const { argv } = await aRun("get", DOMAIN);

    const result = await runCliForTest(argv);

    expect(result.stdout).toContain(RECORD.value);
  });

  it("shows the login of a domain that needs no DNS record", async ({ server }) => {
    const local = { ...VERIFIED, dns_records: [] };
    server.use(http.get(`${DOMAINS}/${DOMAIN}`, () => HttpResponse.json(local)));
    const { argv } = await aRun("get", DOMAIN);

    const result = await runCliForTest(argv);

    expect(result.stdout).toContain(`https://${HOSTNAME}/login`);
    expect(result.stdout).not.toContain("DNS records");
  });

  it("points a run that reached a project's domain to the API", async ({ server }) => {
    const elsewhere = {
      code: "req.wrong_host",
      message:
        "This hostname serves only the login of project proj_unit. The API is at https://x/api/v1.",
      details: { details: { project_id: "proj_unit", api_url: "https://x/api/v1" } },
    };
    server.use(http.get(DOMAINS, () => HttpResponse.json(elsewhere, { status: 404 })));
    const { argv } = await aRun("list", "--json");

    const result = await runCliForTest(argv);

    expect(parseJson(result.stdout)).toEqual(
      refused("domain:list", {
        code: "E_NOT_FOUND",
        message: elsewhere.message,
        hint: WORDINGS["backend-wrong-host"]?.hint,
        details: { status: 404, url: DOMAINS, body: elsewhere },
      }),
    );
  });

  it("lists the project's domains", async ({ server }) => {
    server.use(http.get(DOMAINS, () => HttpResponse.json({ domains: [VERIFIED] })));
    const { argv } = await aRun("list");

    const result = await runCliForTest(argv);

    expect(result.stdout).toContain(HOSTNAME);
  });
});
