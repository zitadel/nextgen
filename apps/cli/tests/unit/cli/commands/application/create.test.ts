import { mkdir, readFile, rm, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { afterEach, describe, expect } from "vitest";

import ApplicationCreate from "@/cli/commands/application/create";
import { it } from "@tests/fixtures";
import { parseFlag } from "@tests/helpers/inputs";
import { answering } from "@tests/helpers/keyboard";
import { aProjectDirectory } from "@tests/helpers/platform-project";
import { parseJson, printing, runCommand } from "@tests/helpers/run-cli";
import { asTerminal } from "@tests/fixtures/terminal";

/** A project directory with ZITADEL_ISSUER set for the OAuth AS URL. */
async function anApp(dirs: string[]): Promise<string> {
  const cwd = await aProjectDirectory("zitadel-application-create-", {
    id: "proj_unit",
    secret: "sk_unit",
  });
  await writeFile(join(cwd, ".env.local"), "ZITADEL_ISSUER=http://localhost:3000\n");
  dirs.push(cwd);
  return cwd;
}

/** Flag bag for a non-interactive web create. */
function webFlags(cwd: string, ...extra: string[]): string[] {
  return [
    "--name",
    "Acme Dashboard",
    "--preset",
    "web",
    "--redirect-uri",
    "http://localhost:3000/auth/callback",
    ...extra,
    "--json",
    "--cwd",
    cwd,
  ];
}

/** Runs create against the command class and returns parsed JSON stdout. */
async function createJson(cwd: string, ...extra: string[]): Promise<unknown> {
  const { stdout } = await printing(() => {
    return runCommand(ApplicationCreate, "application:create", webFlags(cwd, ...extra));
  });
  return parseJson(stdout);
}

/** Runs create and returns the error envelope from stdout when it refuses. */
async function createRefusal(cwd: string, flags: string[]): Promise<unknown> {
  const { stdout } = await printing(async () => {
    try {
      await runCommand(ApplicationCreate, "application:create", [...flags, "--json", "--cwd", cwd]);
    } catch {
      // Command exits non-zero; stdout still holds the JSON envelope.
    }
  });
  return parseJson(stdout);
}

/** A valid declared application body for a slug-collision fixture. */
function declaredAppBody(slug: string, name: string): string {
  return `${JSON.stringify({
    $schema: "../meta/application.json",
    slug,
    name,
    clients: [
      {
        slug: "web",
        type: "confidential",
        client_id: "already-there",
        secret: "${{ EXISTING_SECRET }}",
        grant_types: ["authorization_code"],
        redirect_uris: ["http://localhost:3000/callback"],
      },
    ],
  })}\n`;
}

const dirs: string[] = [];

afterEach(async () => {
  for (const dir of dirs.splice(0)) {
    await rm(dir, { recursive: true, force: true });
  }
});

describe("application create flags", () => {
  it("takes a name, trimmed", async () => {
    await expect(
      parseFlag(ApplicationCreate.flags.name, "  Acme Dashboard ", "name"),
    ).resolves.toBe("Acme Dashboard");
  });

  it("refuses a blank name", async () => {
    await expect(parseFlag(ApplicationCreate.flags.name, "   ", "name")).rejects.toMatchObject({
      code: "E_VALIDATION",
    });
  });

  it("takes a redirect URI", async () => {
    await expect(
      parseFlag(
        ApplicationCreate.flags["redirect-uri"],
        "http://localhost:3000/auth/callback",
        "redirect-uri",
      ),
    ).resolves.toBe("http://localhost:3000/auth/callback");
  });

  it("takes http on 127.0.0.0/8, not only 127.0.0.1", async () => {
    await expect(
      parseFlag(
        ApplicationCreate.flags["redirect-uri"],
        "http://127.0.0.2:3000/cb",
        "redirect-uri",
      ),
    ).resolves.toBe("http://127.0.0.2:3000/cb");
  });

  it("takes http on a *.localhost name", async () => {
    await expect(
      parseFlag(
        ApplicationCreate.flags["redirect-uri"],
        "http://app.localhost:3000/auth/callback",
        "redirect-uri",
      ),
    ).resolves.toBe("http://app.localhost:3000/auth/callback");
  });

  it("keeps the typed redirect string (no WHATWG href rewrite)", async () => {
    await expect(
      parseFlag(
        ApplicationCreate.flags["redirect-uri"],
        "http://localhost:3000/auth/callback?",
        "redirect-uri",
      ),
    ).resolves.toBe("http://localhost:3000/auth/callback?");
  });

  it("refuses a redirect URI with a fragment", async () => {
    await expect(
      parseFlag(
        ApplicationCreate.flags["redirect-uri"],
        "http://localhost:3000/cb#x",
        "redirect-uri",
      ),
    ).rejects.toMatchObject({ code: "E_VALIDATION" });
  });

  it("refuses a non-loopback http redirect URI", async () => {
    await expect(
      parseFlag(
        ApplicationCreate.flags["redirect-uri"],
        "http://evil.com/callback",
        "redirect-uri",
      ),
    ).rejects.toMatchObject({ code: "E_VALIDATION" });
  });

  it("does not expose --application-env-file", () => {
    expect(ApplicationCreate.flags).not.toHaveProperty("application-env-file");
    expect(ApplicationCreate.flags).not.toHaveProperty("applicationEnvFile");
  });

  it("does not take --server", () => {
    expect(ApplicationCreate.flags).not.toHaveProperty("server");
  });
});

describe("application create --non-interactive", () => {
  it("declares a web application locally and returns next_commands in order", async () => {
    const cwd = await anApp(dirs);

    const envelope = (await createJson(cwd)) as {
      status: string;
      data: {
        path: string;
        client: { id: string; secret_variable: string; type: string };
        oauth_issuer: string;
        oauth_enabled: boolean;
        next_commands?: string[];
      };
    };

    expect(envelope).toMatchObject({
      status: "ok",
      data: {
        path: ".zitadel/applications/acme-dashboard.json",
        application: { name: "Acme Dashboard", slug: "acme-dashboard" },
        client: {
          slug: "web",
          preset: "web",
          type: "confidential",
          secret_variable: "ACME_DASHBOARD_WEB_CLIENT_SECRET",
        },
        oauth_issuer: "http://localhost:3000/__nextgen/oauth/proj_unit",
        redirect_uris: ["http://localhost:3000/auth/callback"],
        oauth_enabled: true,
      },
    });
    expect(envelope.data.client.id).toMatch(
      /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i,
    );
    const next = envelope.data.next_commands ?? [];
    expect(next[0]).toContain("variable set");
    expect(next[0]).toContain("--secret");
    expect(next[1]).toContain("deploy");
    expect(next[1]).toContain("--dry-run");
    expect(next[2]).toContain("deploy");
    expect(next[2]).toMatch(/-m|--message/);

    const written = JSON.parse(
      await readFile(join(cwd, ".zitadel/applications/acme-dashboard.json"), "utf8"),
    ) as {
      slug: string;
      clients: { client_id: string; secret: string; type: string }[];
    };
    expect(written.slug).toBe("acme-dashboard");
    expect(written.clients[0]).toMatchObject({
      slug: "web",
      type: "confidential",
      client_id: envelope.data.client.id,
      secret: "${{ ACME_DASHBOARD_WEB_CLIENT_SECRET }}",
      grant_types: ["authorization_code"],
      redirect_uris: ["http://localhost:3000/auth/callback"],
    });

    const oauth = JSON.parse(await readFile(join(cwd, ".zitadel/oauth/oauth.json"), "utf8")) as {
      enabled: boolean;
    };
    expect(oauth.enabled).toBe(true);
  });

  it("lists every missing required flag at once", async () => {
    const cwd = await anApp(dirs);

    expect(await createRefusal(cwd, ["--non-interactive"])).toMatchObject({
      code: "E_VALIDATION",
      message: expect.stringContaining("--name"),
    });
  });

  it("refuses --preset spa as coming soon before asking for a name", async () => {
    const cwd = await anApp(dirs);
    const talk = answering();

    const refusal = await asTerminal(async () => {
      return createRefusal(cwd, ["--preset", "spa"]);
    });

    expect(refusal).toMatchObject({
      code: "E_VALIDATION",
      message: expect.stringMatching(/coming soon/i),
    });
    expect(String((refusal as { message?: string }).message ?? "")).not.toMatch(/\.$/);
    expect(talk.asked()).toEqual([]);
  });

  it("refuses --preset native as coming soon", async () => {
    const cwd = await anApp(dirs);

    expect(
      await createRefusal(cwd, [
        "--name",
        "Acme Tunes",
        "--preset",
        "native",
        "--redirect-uri",
        "http://127.0.0.1/callback",
      ]),
    ).toMatchObject({
      code: "E_VALIDATION",
      message: expect.stringMatching(/coming soon/i),
    });
  });

  it("refuses --origin with --preset web", async () => {
    const cwd = await anApp(dirs);

    expect(
      await createRefusal(cwd, [
        "--name",
        "Acme",
        "--preset",
        "web",
        "--redirect-uri",
        "http://localhost:3000/callback",
        "--origin",
        "http://localhost:3000",
      ]),
    ).toMatchObject({
      code: "E_VALIDATION",
      message: expect.stringContaining("--origin is not used"),
    });
  });

  it("refuses when the declared slug file already exists", async () => {
    const cwd = await anApp(dirs);
    await mkdir(join(cwd, ".zitadel/applications"), { recursive: true });
    await writeFile(
      join(cwd, ".zitadel/applications/acme-dashboard.json"),
      declaredAppBody("acme-dashboard", "Existing"),
    );

    expect(
      await createRefusal(cwd, [
        "--name",
        "Acme Dashboard",
        "--preset",
        "web",
        "--redirect-uri",
        "http://localhost:3000/auth/callback",
      ]),
    ).toMatchObject({
      code: "E_VALIDATION",
      message: expect.stringMatching(/already has a declared application/i),
    });
  });

  it("refuses when a body slug collides under a different filename", async () => {
    const cwd = await anApp(dirs);
    await mkdir(join(cwd, ".zitadel/applications"), { recursive: true });
    await writeFile(
      join(cwd, ".zitadel/applications/legacy-name.json"),
      declaredAppBody("acme-dashboard", "Existing"),
    );

    expect(
      await createRefusal(cwd, [
        "--name",
        "Acme Dashboard",
        "--preset",
        "web",
        "--redirect-uri",
        "http://localhost:3000/auth/callback",
      ]),
    ).toMatchObject({
      code: "E_VALIDATION",
      message: expect.stringMatching(/legacy-name\.json/i),
    });
  });

  it("refuses a dry-run when ZITADEL_ISSUER is missing", async () => {
    const cwd = await aProjectDirectory("zitadel-application-create-no-issuer-", {
      id: "proj_unit",
      secret: "sk_unit",
    });
    dirs.push(cwd);

    expect(
      await createRefusal(cwd, [
        "--name",
        "Acme Dashboard",
        "--preset",
        "web",
        "--redirect-uri",
        "http://localhost:3000/auth/callback",
        "--dry-run",
      ]),
    ).toMatchObject({
      code: "E_VALIDATION",
      message: expect.stringContaining("ZITADEL_ISSUER"),
    });
  });

  it("refuses a dry-run when oauth settings are broken", async () => {
    const cwd = await anApp(dirs);
    await mkdir(join(cwd, ".zitadel/oauth"), { recursive: true });
    await writeFile(join(cwd, ".zitadel/oauth/oauth.json"), "{ not valid json\n");

    expect(
      await createRefusal(cwd, [
        "--name",
        "Acme Dashboard",
        "--preset",
        "web",
        "--redirect-uri",
        "http://localhost:3000/auth/callback",
        "--dry-run",
      ]),
    ).toMatchObject({
      code: expect.stringMatching(/E_/),
    });
  });

  it("refuses a dry-run when a second oauth settings file is present", async () => {
    const cwd = await anApp(dirs);
    await mkdir(join(cwd, ".zitadel/oauth"), { recursive: true });
    await writeFile(
      join(cwd, ".zitadel/oauth/oauth.json"),
      `${JSON.stringify({ $schema: "../meta/oauth-settings.json", enabled: true })}\n`,
    );
    await writeFile(
      join(cwd, ".zitadel/oauth/extra.json"),
      `${JSON.stringify({ $schema: "../meta/oauth-settings.json", enabled: true })}\n`,
    );

    expect(
      await createRefusal(cwd, [
        "--name",
        "Acme Dashboard",
        "--preset",
        "web",
        "--redirect-uri",
        "http://localhost:3000/auth/callback",
        "--dry-run",
      ]),
    ).toMatchObject({
      message: expect.stringMatching(/at most one|holds/i),
    });
  });

  it("writes nothing on --dry-run and omits client_id", async () => {
    const cwd = await anApp(dirs);

    const envelope = (await createJson(cwd, "--dry-run")) as {
      data: {
        body: {
          application: { clients: { client_id?: string; secret?: string }[] };
        };
      };
    };

    expect(envelope.data.body.application.clients[0]?.client_id).toBeUndefined();
    expect(envelope.data.body.application.clients[0]?.secret).toBeUndefined();

    await expect(
      readFile(join(cwd, ".zitadel/applications/acme-dashboard.json")),
    ).rejects.toThrow();
  });

  it("stores a *.localhost redirect as typed", async () => {
    const cwd = await anApp(dirs);

    const { stdout } = await printing(() => {
      return runCommand(ApplicationCreate, "application:create", [
        "--name",
        "Acme Dashboard",
        "--preset",
        "web",
        "--redirect-uri",
        "http://app.localhost:3000/auth/callback",
        "--json",
        "--cwd",
        cwd,
      ]);
    });
    const envelope = parseJson(stdout) as { data: { redirect_uris: string[] } };

    expect(envelope.data.redirect_uris).toEqual(["http://app.localhost:3000/auth/callback"]);
  });
});

describe("application create, run by a person", () => {
  it("asks name, preset, redirect — not env file", async () => {
    const cwd = await anApp(dirs);
    const talk = answering(
      "Acme Dashboard",
      "Website with a backend",
      "http://localhost:3000/auth/callback",
      false,
    );

    await asTerminal(() => {
      return runCommand(ApplicationCreate, "application:create", ["--cwd", cwd]);
    });

    expect(talk.asked()).toEqual([
      "What's your product called?",
      "What are you connecting first?",
      "What is your app's sign-in callback URL?",
      "Add another redirect URI?",
    ]);
    expect(talk.asked()).not.toContain("Write credentials to a .env file?");

    const written = JSON.parse(
      await readFile(join(cwd, ".zitadel/applications/acme-dashboard.json"), "utf8"),
    ) as { slug: string };
    expect(written.slug).toBe("acme-dashboard");
  });

  it("maps Help me choose (browser + secret) to web", async () => {
    const cwd = await anApp(dirs);
    answering(
      "Acme Dashboard",
      "Help me choose",
      "Browser",
      "Yes",
      "http://localhost:3000/auth/callback",
      false,
    );

    await asTerminal(() => {
      return runCommand(ApplicationCreate, "application:create", ["--cwd", cwd]);
    });

    const written = JSON.parse(
      await readFile(join(cwd, ".zitadel/applications/acme-dashboard.json"), "utf8"),
    ) as { clients: { slug: string; type: string }[] };
    expect(written.clients[0]).toMatchObject({ slug: "web", type: "confidential" });
  });

  it("filters an already-chosen redirect from the next suggestion list", async () => {
    const cwd = await anApp(dirs);
    const first = "http://localhost:3000/auth/callback";
    const second = "http://localhost:3000/api/auth/callback/zitadel";
    const talk = answering("Acme Dashboard", "Website with a backend", first, true, second, false);

    await asTerminal(() => {
      return runCommand(ApplicationCreate, "application:create", ["--cwd", cwd]);
    });

    const redirectAsks = talk
      .asked()
      .map((question, index) => {
        return { question, choices: talk.options()[index] ?? [] };
      })
      .filter((entry) => {
        return entry.question === "What is your app's sign-in callback URL?";
      });
    expect(redirectAsks).toHaveLength(2);
    expect(redirectAsks[0]?.choices).toContain(first);
    expect(redirectAsks[1]?.choices).not.toContain(first);
    expect(redirectAsks[1]?.choices).toContain(second);
    expect(redirectAsks[1]?.choices).toContain("Custom…");

    const written = JSON.parse(
      await readFile(join(cwd, ".zitadel/applications/acme-dashboard.json"), "utf8"),
    ) as { clients: { redirect_uris: string[] }[] };
    expect(written.clients[0]?.redirect_uris).toEqual([first, second]);
  });

  it("accepts a Custom… redirect", async () => {
    const cwd = await anApp(dirs);
    const custom = "https://app.example.com/auth/callback";
    const talk = answering("Acme Dashboard", "Website with a backend", "Custom…", custom, false);

    await asTerminal(() => {
      return runCommand(ApplicationCreate, "application:create", ["--cwd", cwd]);
    });

    const redirectAsk = talk
      .asked()
      .map((question, index) => {
        return { question, choices: talk.options()[index] ?? [] };
      })
      .find((entry) => {
        return entry.question === "What is your app's sign-in callback URL?";
      });
    expect(redirectAsk?.choices).toContain("Custom…");

    const written = JSON.parse(
      await readFile(join(cwd, ".zitadel/applications/acme-dashboard.json"), "utf8"),
    ) as { clients: { redirect_uris: string[] }[] };
    expect(written.clients[0]?.redirect_uris).toEqual([custom]);
  });

});
