import { mkdir, readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";

import {
  completeClaimChallenge,
  expireClaimChallenge,
  expireClaimWindow,
  snapshotPlatformStore,
} from "@zitadel/api-mock/platform";
import { HttpResponse, http, passthrough } from "msw";
import { beforeEach, describe, expect, vi } from "vitest";

import { cliPackageRoot } from "@tests/helpers/oclif-build";
import { it, type Serve } from "@tests/fixtures";

import { LocalRuntime, type RuntimeMetadata } from "@/lib/server";
import Claim from "@/cli/commands/claim";
import { usePlatformServer } from "@tests/helpers/platform-project";
import { parseJson, pressCtrlC, runCliForTest } from "@tests/helpers/run-cli";
import { answering } from "@tests/helpers/keyboard";
import { asTerminal } from "@tests/fixtures/terminal";

import { aBinaryRecord } from "@tests/helpers/runtime-record";

/**
 * `zitadel claim` against the api-mock, which is the only working claim
 * backend until the server handler lands. The browser leg is driven directly
 * through the mock's `completeClaimChallenge` mutator: the real
 * `claim/complete` route is cookie-authenticated and Express-only, so it is
 * not reachable through msw handlers.
 */
const SERVER = "https://preview.zitadel.com";
const { server } = usePlatformServer();
type Project = { id: string; project_secret: string };

/**
 * Seeds a project through the mock's own create endpoint (msw intercepts the
 * fetch), then lays down the `.zitadel/secret` a real `setup` would have
 * written. Going through the API rather than poking the store keeps the
 * project secret and the store in agreement, which `claim/init` checks.
 */
/**
 * Creates a project through the mock's own create endpoint (msw intercepts the
 * fetch) so its secret and the store agree — `claim/init` checks that.
 */
async function createProjectOnMock(): Promise<Project> {
  const response = await fetch(`${SERVER}/api/v1/projects`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ name: "demo", origins: [] }),
  });
  const project = (await response.json()) as Project;
  // Fail loudly rather than writing `undefined` into the secret: a renamed
  // wire field would otherwise surface as an unrelated "missing required
  // fields" error from deep inside the command under test.
  if (typeof project.project_secret !== "string") {
    throw new Error(`mock POST /projects returned no project_secret: ${JSON.stringify(project)}`);
  }
  return project;
}

/**
 * Makes a directory a project of the mock's: creates the project there and writes the secret a
 * `setup` would have.
 *
 * @param cwd - The directory.
 * @param overrides - Fields of the secret to set, or to replace.
 * @returns The project the mock made.
 */
async function makeProject(cwd: string, overrides: Record<string, unknown> = {}): Promise<Project> {
  const project = await createProjectOnMock();

  await mkdir(join(cwd, ".zitadel"), { recursive: true });
  await writeSecret(cwd, {
    project_id: project.id,
    project_secret: project.project_secret,
    preview_secret: "sk_preview_test",
    primary_origins: [],
    preview_origins: [],
    created_at: "2026-01-01T00:00:00.000Z",
    ...overrides,
  });
  return project;
}

async function writeSecret(cwd: string, secret: Record<string, unknown>): Promise<void> {
  await writeFile(join(cwd, ".zitadel/secret"), JSON.stringify(secret), { mode: 0o600 });
}

async function readSecret(cwd: string): Promise<Record<string, unknown>> {
  return JSON.parse(await readFile(join(cwd, ".zitadel/secret"), "utf8")) as Record<
    string,
    unknown
  >;
}

function claim(cwd: string, extra: string[] = []) {
  return runCliForTest(["claim", "--cwd", cwd, "--json", "--server", SERVER, ...extra]);
}

/**
 * Waits for the CLI's `claim/init` to reach the mock, then plays the browser
 * leg. The challenge id only exists inside the store — the CLI keeps the
 * response body to itself — so the store snapshot is how a test learns it.
 */
async function onChallengeMinted(act: (challengeId: string) => void): Promise<void> {
  // Generous: the first run in a file loads the CLI cold, which on a loaded
  // machine can take seconds before the request goes out.
  const deadline = Date.now() + 15_000;
  while (Date.now() < deadline) {
    const [challengeId] = snapshotPlatformStore().claimChallengeIds;
    if (challengeId) {
      act(challengeId);
      return;
    }
    await new Promise((resolve) => setTimeout(resolve, 25));
  }
  throw new Error("claim/init was never called");
}

describe("claim", () => {
  it.for(["challenge", "ch_", "not-a-challenge"])(
    "refuses --challenge-id %j, which is not one the contract mints",
    async (given, { dir: cwd }) => {
      await makeProject(cwd);

      const res = await claim(cwd, ["--challenge-id", given]);

      expect(res.exitCode).toBe(3);
      const json = parseJson(res.stdout) as {
        code: string;
        message: string;
        next_commands: string[];
      };
      expect(json.code).toBe("E_VALIDATION");
      expect(json.message).toContain("starts with ch_");
      expect(json.next_commands).toEqual([expect.stringContaining("claim --no-wait")]);
    },
  );

  it("attaches the project to a team and records it in .zitadel/secret", async ({ dir: cwd }) => {
    const project = await makeProject(cwd);

    const [res] = await Promise.all([
      claim(cwd),
      onChallengeMinted((challengeId) => completeClaimChallenge(challengeId, project.id)),
    ]);

    expect(res.exitCode).toBe(0);
    const json = parseJson(res.stdout) as {
      status: string;
      data: {
        title: string;
        project_id: string;
        team_id: string;
        claimed_at: string;
        dashboard_url: string;
        next_actions: string[];
      };
    };
    expect(json.status).toBe("ok");
    expect(json.data.project_id).toBe(project.id);
    expect(json.data.team_id).toMatch(/^team-/);
    expect(json.data.dashboard_url).toContain(json.data.team_id);
    // The human output speaks permanence and points at the Console; the team
    // id stays available here in the envelope.
    expect(json.data.title).toBe("Your project is now permanent");
    expect(json.data.next_actions).toEqual([
      "Manage your project and collaborate in the Console:",
      json.data.dashboard_url,
    ]);

    const secret = await readSecret(cwd);
    expect(secret.team_id).toBe(json.data.team_id);
    expect(secret.claimed_at).toBe(json.data.claimed_at);
    // Claiming attaches ownership; it must not rotate the credentials the
    // running app is already using.
    expect(secret.project_secret).toBe(project.project_secret);
    expect(secret.preview_secret).toBe("sk_preview_test");
  });

  it("prints the link and the permanence outcome, without team wording", async ({
    dir: cwd,
    terminal,
  }) => {
    terminal.tty(true);
    const project = await makeProject(cwd);

    // No `--json`: the envelope silences the narration, and the point here is the
    // human-facing narration — the link on its own line, then the success
    // block in claim/permanence terms.
    const [res] = await Promise.all([
      runCliForTest(["claim", "--cwd", cwd, "--server", SERVER, "--no-open"]),
      onChallengeMinted((challengeId) => completeClaimChallenge(challengeId, project.id)),
    ]);

    expect(res.exitCode).toBe(0);
    const output = `${res.stdout}${res.stderr}`;
    expect(output).toContain("/claim/ch_");
    expect(output).toContain("Project claimed");
    expect(output).toContain("Your project is now permanent");
    expect(output).toContain("Manage your project and collaborate in the Console:");
    // The team stays in the envelope and the secret, not in the prose. The
    // mock's dashboard_url embeds the team id in its path, so assert on the
    // retired sentence rather than on the raw id.
    expect(output).not.toContain("attached to team");
  });

  it("skips without a network call when the secret already records a team", async ({
    dir: cwd,
  }) => {
    await mkdir(join(cwd, ".zitadel"), { recursive: true });
    await writeSecret(cwd, {
      project_id: "proj-local",
      project_secret: "sk_proj_local",
      preview_secret: "sk_preview_local",
      primary_origins: [],
      preview_origins: [],
      created_at: "2026-01-01T00:00:00.000Z",
      claimed_at: "2026-02-02T00:00:00.000Z",
      team_id: "team-local",
    });

    const res = await claim(cwd);

    expect(res.exitCode).toBe(0);
    const json = parseJson(res.stdout) as { status: string; reason: string; data: unknown };
    expect(json.status).toBe("skipped");
    expect(json.reason).toBe("already-claimed");
    expect(json.data).toMatchObject({ project_id: "proj-local", team_id: "team-local" });
    // The project was never created in the mock, so any request would have
    // 401'd. Reaching a clean skip proves nothing was sent.
    expect(snapshotPlatformStore().claimChallengeIds).toEqual([]);
  });

  it("reports the owning team when the platform says it is already claimed", async ({
    dir: cwd,
  }) => {
    const project = await makeProject(cwd);
    await Promise.all([
      claim(cwd),
      onChallengeMinted((challengeId) => completeClaimChallenge(challengeId, project.id)),
    ]);
    const claimed = await readSecret(cwd);

    // Drop the local record so the command has to learn it from the 409.
    const { claimed_at: _claimedAt, team_id: _teamId, ...withoutClaim } = claimed;
    await writeSecret(cwd, withoutClaim);

    const res = await claim(cwd);

    expect(res.exitCode).toBe(0);
    const json = parseJson(res.stdout) as {
      status: string;
      reason: string;
      data: { team_id: string; dashboard_url: string };
    };
    expect(json.status).toBe("skipped");
    expect(json.reason).toBe("already-claimed");
    expect(json.data.team_id).toBe(claimed.team_id);
    expect(json.data.dashboard_url).toContain(String(claimed.team_id));
  });

  it("records the owning team the platform named in the local secret", async ({ dir: cwd }) => {
    const project = await makeProject(cwd);
    await Promise.all([
      claim(cwd),
      onChallengeMinted((challengeId) => completeClaimChallenge(challengeId, project.id)),
    ]);
    const claimed = await readSecret(cwd);
    const { claimed_at: _claimedAt, team_id: _teamId, ...withoutClaim } = claimed;
    await writeSecret(cwd, withoutClaim);

    await claim(cwd);

    expect(await readSecret(cwd)).toMatchObject({
      team_id: claimed.team_id,
      claimed_at: claimed.claimed_at,
    });
  });

  it("reports when the platform says the project was claimed", async ({ dir: cwd }) => {
    const project = await makeProject(cwd);
    await Promise.all([
      claim(cwd),
      onChallengeMinted((challengeId) => completeClaimChallenge(challengeId, project.id)),
    ]);
    const claimed = await readSecret(cwd);
    const { claimed_at: _claimedAt, team_id: _teamId, ...withoutClaim } = claimed;
    await writeSecret(cwd, withoutClaim);

    const res = await claim(cwd);

    expect((parseJson(res.stdout) as { data: { claimed_at?: string } }).data.claimed_at).toBe(
      claimed.claimed_at,
    );
  });

  it("reports the team it recorded", async ({ dir: cwd }) => {
    const project = await makeProject(cwd);
    await Promise.all([
      claim(cwd),
      onChallengeMinted((challengeId) => completeClaimChallenge(challengeId, project.id)),
    ]);
    const { claimed_at: _claimedAt, team_id: _teamId, ...withoutClaim } = await readSecret(cwd);
    await writeSecret(cwd, withoutClaim);
    server.use(
      http.get("*/projects/:project_id/claim", () => {
        return HttpResponse.json({
          status: "claimed",
          team_id: "team-recorded",
          claimed_at: "2026-01-03T00:00:00Z",
        });
      }),
    );

    const res = await claim(cwd);

    expect((parseJson(res.stdout) as { data: { team_id: string } }).data.team_id).toBe(
      "team-recorded",
    );
  });

  it("leaves the local secret as it was when the claim cannot be read", async ({ dir: cwd }) => {
    const project = await makeProject(cwd);
    await Promise.all([
      claim(cwd),
      onChallengeMinted((challengeId) => completeClaimChallenge(challengeId, project.id)),
    ]);
    const { claimed_at: _claimedAt, team_id: _teamId, ...withoutClaim } = await readSecret(cwd);
    await writeSecret(cwd, withoutClaim);
    server.use(
      http.get("*/projects/:project_id/claim", () => {
        return HttpResponse.error();
      }),
    );

    await claim(cwd);

    expect(await readSecret(cwd)).toEqual(withoutClaim);
  });

  it("fails with actionable guidance when the link expires", async ({ dir: cwd }) => {
    await makeProject(cwd);

    const [res] = await Promise.all([
      claim(cwd),
      onChallengeMinted((challengeId) => expireClaimChallenge(challengeId)),
    ]);

    expect(res.exitCode).toBe(3);
    const json = parseJson(res.stdout) as {
      status: string;
      code: string;
      message: string;
      next_commands: string[];
    };
    expect(json.status).toBe("error");
    expect(json.code).toBe("E_VALIDATION");
    expect(json.message).toContain("expired");
    expect(json.next_commands.some((command) => command.includes("claim"))).toBe(true);

    // A failed claim must leave the secret exactly as it was.
    const secret = await readSecret(cwd);
    expect(secret.claimed_at).toBeUndefined();
    expect(secret.team_id).toBeUndefined();
  });

  it("explains a closed claim window without suggesting a retry", async ({ dir: cwd }) => {
    const project = await makeProject(cwd);
    expireClaimWindow(project.id);

    const res = await claim(cwd);

    expect(res.exitCode).toBe(3);
    const json = parseJson(res.stdout) as {
      status: string;
      code: string;
      message: string;
      next_commands?: string[];
    };
    expect(json.status).toBe("error");
    expect(json.code).toBe("E_VALIDATION");
    expect(json.message).toContain("14 days");
    expect(json.message).toContain("no longer be claimed");
    // The retryable expiry suggests `claim` again; a closed window must not,
    // because a fresh link cannot reopen it.
    expect((json.next_commands ?? []).some((command) => command.includes("claim"))).toBe(false);

    const secret = await readSecret(cwd);
    expect(secret.claimed_at).toBeUndefined();
    expect(secret.team_id).toBeUndefined();
  });

  // A challenge minted in the window's last minutes outlives it: the poll
  // must then surface the same non-retryable refusal as init, not the
  // "start a new link" advice a fresh challenge cannot honor.
  it("maps a window that closes mid-poll to the non-retryable explanation", async ({
    dir: cwd,
  }) => {
    const project = await makeProject(cwd);

    const [res] = await Promise.all([
      claim(cwd),
      onChallengeMinted(() => expireClaimWindow(project.id)),
    ]);

    expect(res.exitCode).toBe(3);
    const json = parseJson(res.stdout) as {
      status: string;
      code: string;
      message: string;
      next_commands?: string[];
    };
    expect(json.status).toBe("error");
    expect(json.code).toBe("E_VALIDATION");
    expect(json.message).toContain("14 days");
    expect(json.message).toContain("no longer be claimed");
    expect((json.next_commands ?? []).some((command) => command.includes("claim"))).toBe(false);

    const secret = await readSecret(cwd);
    expect(secret.claimed_at).toBeUndefined();
    expect(secret.team_id).toBeUndefined();
  });

  it("keeps waiting after the platform rate-limits a status check", async ({ dir: cwd }) => {
    const project = await makeProject(cwd);
    const rateLimited = vi.fn(() => new HttpResponse(null, { status: 429 }));
    server.use(http.get("*/projects/:project_id/claim/status", rateLimited, { once: true }));

    const [res] = await Promise.all([
      claim(cwd),
      onChallengeMinted((challengeId) => completeClaimChallenge(challengeId, project.id)),
    ]);

    expect(rateLimited).toHaveBeenCalledOnce();
    expect(res.exitCode).toBe(0);
    expect((await readSecret(cwd)).team_id).toMatch(/^team-/);
  });

  it("stops waiting at --timeout and leaves the secret untouched", async ({ dir: cwd }) => {
    await makeProject(cwd);

    const res = await claim(cwd, ["--timeout", "2"]);

    expect(res.exitCode).toBe(3);
    const json = parseJson(res.stdout) as { status: string; code: string; message: string };
    expect(json.status).toBe("error");
    expect(json.code).toBe("E_VALIDATION");
    expect(json.message).toContain("Stopped waiting");
    expect((await readSecret(cwd)).team_id).toBeUndefined();
  });

  it("never asks for the status of a link that has already expired", async ({ dir: cwd }) => {
    await makeProject(cwd);
    const statusChecks = vi.fn(() =>
      HttpResponse.json({
        status: "completed",
        team_id: "team-late",
        claimed_at: "2026-03-03T00:00:00.000Z",
        dashboard_url: "https://example.test/teams/team-late",
      }),
    );
    server.use(
      http.post("*/projects/:project_id/claim/init", () =>
        HttpResponse.json(
          {
            claim_url: "https://example.test/claim/ch_expired",
            challenge_id: "ch_expired",
            expires_at: new Date(Date.now() - 1_000).toISOString(),
          },
          { status: 201 },
        ),
      ),
      http.get("*/projects/:project_id/claim/status", statusChecks),
    );

    const res = await claim(cwd);

    expect(statusChecks).not.toHaveBeenCalled();
    expect(res.exitCode).toBe(3);
    expect((parseJson(res.stdout) as { message: string }).message).toContain("Stopped waiting");
    expect((await readSecret(cwd)).team_id).toBeUndefined();
  });

  it("stops at once when interrupted while it waits to ask again", async ({ dir: cwd }) => {
    vi.spyOn(process, "exit").mockImplementation((() => undefined) as never);
    await makeProject(cwd);
    const statusChecks = vi.fn(() => new HttpResponse(null, { status: 429 }));
    server.use(http.get("*/projects/:project_id/claim/status", statusChecks));

    const running = claim(cwd);
    await vi.waitFor(() => expect(statusChecks).toHaveBeenCalledOnce(), { timeout: 30_000 });
    pressCtrlC();
    const res = await running;

    expect(res.exitCode).toBe(130);
    expect((parseJson(res.stdout) as { code: string }).code).toBe("E_CANCELLED");
    expect(statusChecks).toHaveBeenCalledOnce();
    expect((await readSecret(cwd)).team_id).toBeUndefined();
  });

  it("waits longer between each status check that is answered with 429, up to five seconds", async ({
    dir: cwd,
    clock,
  }) => {
    clock.only("setTimeout", "clearTimeout", "Date");
    vi.spyOn(process, "exit").mockImplementation((() => undefined) as never);
    await makeProject(cwd);
    const askedAt: number[] = [];
    server.use(
      http.get("*/projects/:project_id/claim/status", () => {
        askedAt.push(Date.now());
        return new HttpResponse(null, { status: 429 });
      }),
    );

    const running = claim(cwd, ["--timeout", "60"]);
    while (askedAt.length < 7) {
      await new Promise<void>((resolve) => {
        setImmediate(resolve);
      });
      if (clock.pending() > 0) {
        await clock.next();
      }
    }
    vi.useRealTimers();
    pressCtrlC();
    await running;

    const gaps = askedAt.slice(1).map((at, index) => {
      return at - (askedAt[index] as number);
    });
    expect(gaps).toEqual([1000, 1500, 2250, 3375, 5000, 5000]);
  });

  it("mutates neither the platform nor the secret under --dry-run", async ({ dir: cwd }) => {
    await makeProject(cwd);

    const res = await claim(cwd, ["--dry-run"]);

    expect(res.exitCode).toBe(0);
    const json = parseJson(res.stdout) as { status: string; data: unknown };
    expect(json.status).toBe("ok");
    expect(json.data).toMatchObject({
      dry_run: true,
      project_id: expect.stringMatching(/^proj-/),
    });

    // The whole point: no challenge was minted, so a developer who wandered
    // into the browser could not have claimed the project behind this run's
    // back and left the local file disagreeing with the platform.
    expect(snapshotPlatformStore().claimChallengeIds).toEqual([]);
    expect(snapshotPlatformStore().claims).toBe(0);
    expect((await readSecret(cwd)).team_id).toBeUndefined();
  });

  it("claims the project the resolved environment names, not the fallback secret", async ({
    dir: cwd,
  }) => {
    const fallback = await makeProject(cwd);
    const envProject = await createProjectOnMock();
    await writeFile(
      join(cwd, ".env.production.local"),
      [
        `ZITADEL_URL=${SERVER}`,
        `ZITADEL_PROJECT_ID=${envProject.id}`,
        `ZITADEL_PROJECT_SECRET=${envProject.project_secret}`,
        "",
      ].join("\n"),
      { mode: 0o600 },
    );

    const [res] = await Promise.all([
      claim(cwd, ["--env", "production"]),
      onChallengeMinted((challengeId) => completeClaimChallenge(challengeId, envProject.id)),
    ]);

    expect(res.exitCode).toBe(0);
    const json = parseJson(res.stdout) as { status: string; data: { project_id: string } };
    expect(json.status).toBe("ok");
    expect(json.data.project_id).toBe(envProject.id);
    // The fallback `.zitadel/secret` describes a different project, so it must
    // not be marked claimed — that would conflate the two environments.
    const secret = await readSecret(cwd);
    expect(secret.project_id).toBe(fallback.id);
    expect(secret.team_id).toBeUndefined();
    expect(secret.claimed_at).toBeUndefined();
  });

  it("asks for a missing project id on a terminal and keeps the answer", async ({ dir: cwd }) => {
    const envProject = await createProjectOnMock();
    await writeFile(
      join(cwd, ".env.production.local"),
      [`ZITADEL_URL=${SERVER}`, `ZITADEL_PROJECT_SECRET=${envProject.project_secret}`, ""].join(
        "\n",
      ),
      { mode: 0o600 },
    );

    // The built CLI bundles its own prompts, so a prompt can only be answered
    // by running the command from source, where `input` is the one module asked.
    const talk = answering(envProject.id);
    await Promise.all([
      asTerminal(() =>
        Claim.run(["--cwd", cwd, "--no-open", "--env", "production"], cliPackageRoot),
      ),
      onChallengeMinted((challengeId) => completeClaimChallenge(challengeId, envProject.id)),
    ]);

    expect(talk.asked()).toEqual([
      "What is the value of ZITADEL_PROJECT_ID for the production environment?",
    ]);

    expect(await readFile(join(cwd, ".env.production.local"), "utf8")).toContain(
      `ZITADEL_PROJECT_ID=${envProject.id}`,
    );
  });

  it("records the owning team after a prompted project id when already claimed", async ({
    dir: cwd,
  }) => {
    const project = await makeProject(cwd);
    await Promise.all([
      claim(cwd),
      onChallengeMinted((challengeId) => completeClaimChallenge(challengeId, project.id)),
    ]);
    const claimed = await readSecret(cwd);
    const { claimed_at: _claimedAt, team_id: _teamId, ...withoutClaim } = claimed;
    await writeSecret(cwd, withoutClaim);
    await writeFile(
      join(cwd, ".env.production.local"),
      [`ZITADEL_URL=${SERVER}`, `ZITADEL_PROJECT_SECRET=${project.project_secret}`, ""].join("\n"),
      { mode: 0o600 },
    );
    answering(project.id);

    await asTerminal(() =>
      Claim.run(["--cwd", cwd, "--no-open", "--env", "production"], cliPackageRoot),
    );

    expect(await readSecret(cwd)).toMatchObject({ team_id: claimed.team_id });
  });

  it("claims from an env file with no local secret present", async ({ dir: cwd }) => {
    const envProject = await createProjectOnMock();
    const file = join(cwd, "prod.env");
    await writeFile(
      file,
      [
        `ZITADEL_URL=${SERVER}`,
        `ZITADEL_PROJECT_ID=${envProject.id}`,
        `ZITADEL_PROJECT_SECRET=${envProject.project_secret}`,
        "",
      ].join("\n"),
    );

    const [res] = await Promise.all([
      runCliForTest(["claim", "--cwd", cwd, "--json", "--no-open", "--env-file", file]),
      onChallengeMinted((challengeId) => completeClaimChallenge(challengeId, envProject.id)),
    ]);

    expect(res.exitCode).toBe(0);
    const json = parseJson(res.stdout) as { status: string; data: { project_id: string } };
    expect(json.status).toBe("ok");
    expect(json.data.project_id).toBe(envProject.id);
  });

  describe("--no-wait", () => {
    type LinkEnvelope = {
      status: string;
      data: {
        title: string;
        project_id: string;
        claim_url: string;
        challenge_id: string;
        expires_at: string;
        next_actions: string[];
        next_commands: string[];
      };
    };

    it("returns the link and the command that waits for it, without waiting", async ({
      dir: cwd,
    }) => {
      const project = await makeProject(cwd);

      const res = await claim(cwd, ["--no-wait"]);

      expect(res.exitCode).toBe(0);
      const json = parseJson(res.stdout) as LinkEnvelope;
      expect(json.status).toBe("ok");
      expect(json.data.title).toBe("Open the link in a browser to make your project permanent");
      expect(json.data.project_id).toBe(project.id);
      expect(json.data.challenge_id).toMatch(/^ch_/);
      expect(json.data.claim_url).toContain(`/claim/${json.data.challenge_id}`);
      expect(Number.isNaN(Date.parse(json.data.expires_at))).toBe(false);
      expect(json.data.next_actions).toEqual(["Wait for the browser step to finish with:"]);
      // The resume keeps this run's server and directory, or it would wait on
      // the default project instead.
      expect(json.data.next_commands).toEqual([
        expect.stringContaining(
          `claim --challenge-id ${json.data.challenge_id} --server ${SERVER} --cwd `,
        ),
      ]);
    });

    it("claims nothing and leaves the secret untouched", async ({ dir: cwd }) => {
      await makeProject(cwd);

      await claim(cwd, ["--no-wait"]);

      expect(snapshotPlatformStore().claims).toBe(0);
      const secret = await readSecret(cwd);
      expect(secret.team_id).toBeUndefined();
      expect(secret.claimed_at).toBeUndefined();
    });

    it("prints the link and the resume command for a person", async ({ dir: cwd }) => {
      await makeProject(cwd);

      const res = await runCliForTest(["claim", "--cwd", cwd, "--server", SERVER, "--no-wait"]);

      expect(res.exitCode).toBe(0);
      expect(res.stdout).toContain("/claim/ch_");
      expect(res.stdout).toContain("Wait for the browser step to finish with:");
      expect(res.stdout).toContain("claim --challenge-id ch_");
    });

    it("refuses --timeout, which a run that does not wait cannot honour", async ({ dir: cwd }) => {
      await makeProject(cwd);

      const res = await claim(cwd, ["--no-wait", "--timeout", "5"]);

      expect(res.exitCode).not.toBe(0);
      expect(snapshotPlatformStore().claimChallengeIds).toEqual([]);
    });

    it("previews a link under --dry-run and suggests the same mode for real", async ({
      dir: cwd,
    }) => {
      await makeProject(cwd);

      const res = await claim(cwd, ["--no-wait", "--dry-run"]);

      const json = parseJson(res.stdout) as {
        status: string;
        data: { would: string; next_commands: string[] };
      };
      expect(json.status).toBe("ok");
      expect(json.data.would).toBe("Create a link to claim this project.");
      expect(json.data.next_commands).toEqual([expect.stringContaining("claim --no-wait")]);
    });
  });

  describe("--challenge-id", () => {
    async function handOutLink(cwd: string): Promise<string> {
      const res = await claim(cwd, ["--no-wait"]);
      return (parseJson(res.stdout) as { data: { challenge_id: string } }).data.challenge_id;
    }

    it("waits on a handed-out link and records the claim", async ({ dir: cwd }) => {
      const project = await makeProject(cwd);
      const challengeId = await handOutLink(cwd);
      completeClaimChallenge(challengeId, project.id);

      const res = await claim(cwd, ["--challenge-id", challengeId]);

      expect(res.exitCode).toBe(0);
      const json = parseJson(res.stdout) as {
        status: string;
        data: { title: string; team_id: string; claimed_at: string };
      };
      expect(json.status).toBe("ok");
      expect(json.data.title).toBe("Your project is now permanent");
      const secret = await readSecret(cwd);
      expect(secret.team_id).toBe(json.data.team_id);
      expect(secret.claimed_at).toBe(json.data.claimed_at);
    });

    it("mints no second link", async ({ dir: cwd }) => {
      const project = await makeProject(cwd);
      const challengeId = await handOutLink(cwd);
      completeClaimChallenge(challengeId, project.id);

      await claim(cwd, ["--challenge-id", challengeId]);

      expect(snapshotPlatformStore().claimChallengeIds).toEqual([challengeId]);
    });

    it("suggests a new link that does not wait when the handed-out one expires", async ({
      dir: cwd,
    }) => {
      await makeProject(cwd);
      const challengeId = await handOutLink(cwd);
      expireClaimChallenge(challengeId);

      const res = await claim(cwd, ["--challenge-id", challengeId]);

      expect(res.exitCode).toBe(3);
      const json = parseJson(res.stdout) as { code: string; next_commands: string[] };
      expect(json.code).toBe("E_VALIDATION");
      expect(json.next_commands).toEqual([expect.stringContaining("claim --no-wait")]);
    });

    it("reports a link the platform never minted for this project as not found", async ({
      dir: cwd,
    }) => {
      await makeProject(cwd);

      const res = await claim(cwd, ["--challenge-id", "ch_neverminted"]);

      expect(res.exitCode).toBe(4);
      const json = parseJson(res.stdout) as {
        code: string;
        message: string;
        next_commands: string[];
      };
      expect(json.code).toBe("E_NOT_FOUND");
      expect(json.message).toBe("This project has no claim link with that challenge id.");
      expect(json.next_commands).toEqual([expect.stringContaining("claim --no-wait")]);
    });

    it("refuses an id that is not a challenge id before connecting", async ({ dir: cwd }) => {
      // No project is set up here, so reaching the server would fail on the
      // missing project id instead: the refusal has to come first.
      const res = await claim(cwd, ["--challenge-id", "ch_x;whoami"]);

      expect(res.exitCode).toBe(3);
      const json = parseJson(res.stdout) as { code: string; message: string };
      expect(json.code).toBe("E_VALIDATION");
      expect(json.message).toContain("--challenge-id");
    });
  });

  describe("--server local", () => {
    // These talk to a real socket on an ephemeral port. msw's platform
    // handlers match any origin, so they would otherwise swallow the stub's
    // claim routes and `onUnhandledRequest: "error"` would reject `/readyz`.
    beforeEach(() => {
      server.use(http.all(/^http:\/\/localhost:\d+\//, () => passthrough()));
    });

    it("points at `zitadel start` when no local runtime is reachable", async ({ dir: cwd }) => {
      await makeProject(cwd);
      await LocalRuntime.write(cwd, runtimeFor(cwd, "http://localhost:9"));

      const res = await runCliForTest(["claim", "--cwd", cwd, "--json", "--server", "local"]);

      expect(res.exitCode).toBe(4);
      const json = parseJson(res.stdout) as { status: string; code: string };
      expect(json.status).toBe("error");
      expect(json.code).toBe("E_LOCAL_SERVER_NOT_RUNNING");
    });

    it("claims against the resolved local server", async ({ serve, dir: cwd }) => {
      await makeProject(cwd);
      const serverUrl = await startClaimServer(serve);
      await LocalRuntime.write(cwd, runtimeFor(cwd, serverUrl));

      const res = await runCliForTest([
        "claim",
        "--cwd",
        cwd,
        "--json",
        "--server",
        "local",
        "--no-open",
      ]);

      expect(res.exitCode).toBe(0);
      const json = parseJson(res.stdout) as { status: string; source: string; data: unknown };
      expect(json.status).toBe("ok");
      expect(json.source).toBe(serverUrl);
      expect(json.data).toMatchObject({ team_id: "team-local-stub" });
      expect((await readSecret(cwd)).team_id).toBe("team-local-stub");
    });

    // No `--json` in the next two: the warning is narration, and the
    // envelope silences it.
    it("warns when a local server advertises a remote claim page", async ({ serve, dir: cwd }) => {
      await makeProject(cwd);
      const serverUrl = await startClaimServer(
        serve,
        "https://preview.zitadel.com/ui/console/claim?challenge_id=ch_localstub",
      );
      await LocalRuntime.write(cwd, runtimeFor(cwd, serverUrl));

      const res = await runCliForTest(["claim", "--cwd", cwd, "--server", "local", "--no-open"]);

      expect(res.exitCode).toBe(0);
      expect(`${res.stdout}${res.stderr}`).toContain("NEXTGEN_SERVER_PUBLIC_BASE");
    });

    it("spells out an escape sequence in the claim link it prints", async ({ serve, dir: cwd }) => {
      await makeProject(cwd);
      const serverUrl = await startClaimServer(
        serve,
        "http://localhost/claim/ch_localstub\u001b[2Jwiped",
      );
      await LocalRuntime.write(cwd, runtimeFor(cwd, serverUrl));

      const res = await runCliForTest(["claim", "--cwd", cwd, "--server", "local", "--no-open"]);

      expect(res.exitCode).toBe(0);
      expect(`${res.stdout}${res.stderr}`).toContain("ch_localstub\\x1b[2Jwiped");
      expect(`${res.stdout}${res.stderr}`).not.toContain("\u001b");
    });

    it("does not warn when the claim page is on the local server itself", async ({
      serve,
      dir: cwd,
    }) => {
      await makeProject(cwd);
      const serverUrl = await startClaimServer(serve);
      await LocalRuntime.write(cwd, runtimeFor(cwd, serverUrl));

      const res = await runCliForTest(["claim", "--cwd", cwd, "--server", "local", "--no-open"]);

      expect(res.exitCode).toBe(0);
      expect(`${res.stdout}${res.stderr}`).not.toContain("advertised a claim page");
    });
  });
});

/**
 * A minimal stand-in for a local Zitadel server: enough of `/readyz` for
 * `resolveLocalServer` to accept it, and a claim pair that completes on the
 * first poll. msw is bypassed here because the request goes to localhost with
 * a port only known at runtime; a real socket is simpler than reshaping the
 * handlers.
 */
function startClaimServer(
  serve: Serve,
  claimUrl = "http://localhost/claim/ch_localstub",
): Promise<string> {
  return serve((req, res) => {
    const url = req.url ?? "";
    if (url === "/readyz") {
      res.writeHead(200).end("ok");
      return;
    }
    if (url.endsWith("/claim/init")) {
      res.writeHead(201, { "content-type": "application/json" }).end(
        JSON.stringify({
          claim_url: claimUrl,
          challenge_id: "ch_localstub",
          expires_at: new Date(Date.now() + 600_000).toISOString(),
        }),
      );
      return;
    }
    if (url.includes("/claim/status")) {
      res.writeHead(200, { "content-type": "application/json" }).end(
        JSON.stringify({
          status: "completed",
          team_id: "team-local-stub",
          claimed_at: "2026-03-03T00:00:00.000Z",
          dashboard_url: "http://localhost/teams/team-local-stub",
        }),
      );
      return;
    }
    res.writeHead(404).end();
  });
}

/** A runtime record of a server that is running: this process, answering at `serverUrl`. */
function runtimeFor(cwd: string, serverUrl: string): RuntimeMetadata {
  return aBinaryRecord({
    pid: process.pid,
    command: process.execPath,
    log_path: LocalRuntime.paths(cwd).logFile,
    port: Number(new URL(serverUrl).port),
    server_url: serverUrl,
    data_dir: LocalRuntime.paths(cwd).dataDir,
  });
}
