/**
 * The real Claude run of an ID-JAG (contracts §2 and §10): Claude, signed in
 * to a customer's Claude Team or Enterprise org, reaches Shop's MCP server
 * with an identity assertion its org signs ("Claude-issued" auto-connect).
 * Nothing in it is a test the harness can judge alone: a person adds Shop as
 * a connector in Claude and asks for their orders. This script prepares the
 * project for that and then shows what the server saw.
 *
 *   node src/claude-issued.ts setup   # project, Shop's application, team, members, trusted issuer
 *   node src/claude-issued.ts trust   # the trusted issuer again, after its approval
 *   node src/claude-issued.ts watch   # the token, delegation and decision events as they happen
 *
 * `setup` reads:
 *
 * - `ZITADEL_URL`: the server, such as the MVP branch's preview.
 * - `SHOP_URL`: where Shop runs, as Claude reaches it.
 * - `CLAUDE_ISSUER`: the org's issuer URL from Claude's admin settings.
 * - `CLAUDE_MEMBERS`: the emails of the Claude users who may connect, comma separated.
 * - `PROJECT_SECRET`, optional: a project to reuse; without it a new one is created.
 * - `VERCEL_PROJECT` and `VERCEL_SCOPE`, optional: set Shop's variables on that
 *   Vercel project's preview of `VERCEL_BRANCH` with the Vercel CLI.
 *
 * It writes what `watch` needs, the project's secret and the clients' secrets
 * among it, to `out/claude-issued.json` (ignored by git), never elsewhere.
 */
import { execFileSync } from "node:child_process";
import { randomBytes } from "node:crypto";
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";

import { packageRoot } from "./paths.ts";
import { SHOP_CLIENTS, shopApplication } from "./shop-application.ts";
import { createZitadel, type Zitadel } from "./zitadel.ts";

const STATE = join(packageRoot, "out", "claude-issued.json");

export interface ClaudeIssuedState {
  readonly zitadelUrl: string;
  readonly shopUrl: string;
  readonly projectId: string;
  readonly projectSecret: string;
  readonly teamId: string;
  readonly issuer: string;
  readonly clients: Readonly<Record<keyof typeof SHOP_CLIENTS, { id: string; secret: string }>>;
  /** The claim challenge last started; its status says whether the project is claimed. */
  readonly claimChallengeId?: string;
}

/** An event as listEvents answers it, cut to what the run looks at. */
export interface WatchedEvent {
  readonly id: string;
  readonly event_type: string;
  readonly occurred_at?: string;
  readonly created_at?: string;
  readonly user_id?: string | null;
  readonly client_id?: string | null;
  readonly delegation_type?: string | null;
  readonly operation_id?: string | null;
  readonly status_class?: string | null;
  readonly payload?: Record<string, unknown> | null;
}

/** Event types a Claude-issued connection leaves, or that say why it failed. */
export const WATCHED = /^(auth\.token\.|auth\.check\.failed|authz\.|team\.trusted_issuer\.)/;

const PAYLOAD_KEYS = [
  "grant_type",
  "client_id",
  "resource",
  "scopes",
  "scope",
  "delegation_id",
  "issuer",
  "action",
  "decision",
  "rule",
  "reason",
  "code",
  "error",
] as const;

/** One line per event: when, what, who, and the payload fields that tell an ID-JAG apart. */
export function describeEvent(event: WatchedEvent): string {
  const at = (event.occurred_at ?? event.created_at ?? "").replace(/\.\d+Z$/, "Z");
  const parts: string[] = [at, event.event_type];
  if (event.user_id) parts.push(`user=${event.user_id}`);
  if (event.client_id) parts.push(`client=${event.client_id}`);
  if (event.delegation_type) parts.push(`delegation_type=${event.delegation_type}`);
  const payload = event.payload ?? {};
  for (const key of PAYLOAD_KEYS) {
    const value = payload[key];
    if (value === undefined || value === null || value === "") continue;
    parts.push(`${key}=${Array.isArray(value) ? value.join(" ") : String(value)}`);
  }
  return parts.join("  ");
}

const required = (name: string): string => {
  const value = process.env[name]?.trim();
  if (!value) {
    throw new Error(`${name} is not set; see the top of src/claude-issued.ts`);
  }
  return value;
};

const trimSlash = (url: string): string => url.replace(/\/+$/, "");

async function must(
  zitadel: Zitadel,
  secret: string,
  tool: string,
  args: Record<string, unknown> = {},
): Promise<Record<string, unknown>> {
  const answer = await zitadel.call(secret, tool, args);
  if (!answer.ok) {
    throw new Error(`${tool} failed: ${answer.text.slice(0, 500)}`);
  }
  return (answer.json ?? {}) as Record<string, unknown>;
}

/**
 * A project created with a project secret alone is nobody's: its events are
 * not shown until its owner claims it in the browser, which `watch` needs.
 * Setup does not wait for it.
 */
async function claim(zitadel: Zitadel, secret: string, projectId: string): Promise<string> {
  const started = await zitadel.http(secret, "POST", `/projects/${projectId}/claim/init`, {});
  const { claim_url: url, challenge_id: challengeId } = started.json as {
    claim_url?: string;
    challenge_id?: string;
  };
  if (started.status >= 300 || url === undefined || challengeId === undefined) {
    throw new Error(
      `createProjectClaim answered ${started.status}: ${JSON.stringify(started.json)}`,
    );
  }
  console.log(`Claim the project before \`watch\`, signed in as its owner: ${url}`);
  return challengeId;
}

/**
 * Whether the project is claimed; `watch` sees no events before. The status is
 * read through a challenge this secret started: a claim made through any
 * challenge reports `completed`, also past the challenge's expiry.
 */
async function claimed(zitadel: Zitadel, state: ClaudeIssuedState): Promise<boolean> {
  if (state.claimChallengeId === undefined) {
    return false;
  }
  const status = await zitadel.http(
    state.projectSecret,
    "GET",
    `/projects/${state.projectId}/claim/status?challenge_id=${encodeURIComponent(state.claimChallengeId)}`,
  );
  return status.status === 200 && (status.json as { status?: string }).status === "completed";
}

const writeState = (state: ClaudeIssuedState): void => {
  mkdirSync(join(packageRoot, "out"), { recursive: true });
  writeFileSync(STATE, `${JSON.stringify(state, null, 2)}\n`, { mode: 0o600 });
};

async function setup(): Promise<void> {
  const zitadelUrl = trimSlash(required("ZITADEL_URL"));
  const shopUrl = trimSlash(required("SHOP_URL"));
  const issuer = required("CLAUDE_ISSUER");
  const members = required("CLAUDE_MEMBERS")
    .split(",")
    .map((email) => email.trim())
    .filter(Boolean);
  const zitadel = createZitadel(zitadelUrl);

  let secret = process.env.PROJECT_SECRET?.trim() ?? "";
  let projectId: string;
  let claimChallengeId: string | undefined;
  if (secret === "") {
    const created = await zitadel.createProject(`claude-issued-${randomBytes(3).toString("hex")}`, [
      shopUrl,
    ]);
    secret = created.secret;
    projectId = created.id;
    console.log(`project ${projectId} created for ${shopUrl}`);
    claimChallengeId = await claim(zitadel, secret, projectId);
  } else {
    projectId = String((await must(zitadel, secret, "getProject")).id ?? "");
    console.log(`project ${projectId} reused`);
  }

  // Shop's clients: a secret each, as secret variables, before the config names them.
  const clients = Object.fromEntries(
    Object.entries(SHOP_CLIENTS).map(([key, entry]) => [
      key,
      { id: entry.clientId, secret: randomBytes(24).toString("base64url") },
    ]),
  ) as unknown as ClaudeIssuedState["clients"];
  await must(zitadel, secret, "setVariables", {
    body: Object.fromEntries(
      Object.entries(SHOP_CLIENTS).map(([key, entry]) => [
        entry.variable,
        { value: clients[key as keyof typeof SHOP_CLIENTS].secret, secret: true },
      ]),
    ),
  });
  const live = await must(zitadel, secret, "getLoginConfig");
  // The MCP API is `third_party: true` in shopApplication: a public client such as Claude may ask only for such an API.
  await must(zitadel, secret, "applyLoginConfig", {
    body: {
      expected_version: String(live.version ?? ""),
      message: "Shop's application, for Claude's ID-JAG",
      // Without `oauth.enabled` the project has no authorization server for Claude to find.
      set: { oauth: { enabled: true }, applications: [shopApplication(shopUrl)] },
    },
  });
  console.log(`Shop's application applied; its MCP API is ${shopUrl}/mcp`);

  const team = await must(zitadel, secret, "createTeam", { body: { name: "Claude" } });
  const teamId = String(team.id);
  const schemas = (await must(zitadel, secret, "listSchemas")) as {
    schemas?: Array<{ id: string }>;
  };
  const schema = schemas.schemas?.[0]?.id;
  if (schema === undefined) {
    throw new Error("the project has no user schema");
  }
  for (const email of members) {
    const user = await must(zitadel, secret, "createUser", {
      team_id: teamId,
      body: { schema, attributes: { email } },
    });
    await must(zitadel, secret, "createTeamMembership", {
      team_id: teamId,
      body: { user_id: String(user.id) },
    });
    console.log(`member ${email} (${String(user.id)}) added to team ${teamId}`);
  }

  const state: ClaudeIssuedState = {
    zitadelUrl,
    shopUrl,
    projectId,
    projectSecret: secret,
    teamId,
    issuer,
    clients,
    ...(claimChallengeId === undefined ? {} : { claimChallengeId }),
  };
  writeState(state);
  await trust(state);

  const shopEnv: Record<string, string> = {
    SHOP_URL: shopUrl,
    ZITADEL_URL: zitadelUrl,
    NEXT_PUBLIC_ZITADEL_PROJECT_ID: projectId,
    // The sdk-next proxy adds it to the widget's session exchange, which answers 401 without it.
    ZITADEL_PROJECT_SECRET: secret,
    SHOP_WEB_CLIENT_ID: clients.web.id,
    SHOP_WEB_CLIENT_SECRET: clients.web.secret,
    SHOP_SUPPORT_AGENT_CLIENT_ID: clients.supportAgent.id,
    SHOP_SUPPORT_AGENT_CLIENT_SECRET: clients.supportAgent.secret,
    SHOP_API_CLIENT_ID: clients.api.id,
    SHOP_API_CLIENT_SECRET: clients.api.secret,
  };
  const vercelProject = process.env.VERCEL_PROJECT?.trim();
  if (vercelProject) {
    const branch = required("VERCEL_BRANCH");
    const scope = process.env.VERCEL_SCOPE?.trim() || "zitadel";
    for (const [name, value] of Object.entries(shopEnv)) {
      execFileSync(
        "vercel",
        [
          "env",
          "add",
          name,
          "preview",
          branch,
          "--force",
          // A NEXT_PUBLIC_ value ships to every visitor, so Vercel refuses it as sensitive.
          ...(name.endsWith("_SECRET") ? ["--sensitive"] : []),
          "--project",
          vercelProject,
          "--scope",
          scope,
        ],
        { input: value, stdio: ["pipe", "ignore", "inherit"] },
      );
    }
    console.log(
      `Shop's variables set on ${vercelProject}'s preview of ${branch}; redeploy it so the build reads them`,
    );
  } else {
    console.log(`Shop's variables (also in ${STATE}): ${Object.keys(shopEnv).join(", ")}`);
  }

  console.log(`
Next, in Claude's admin settings: add ${shopUrl}/mcp as a custom connector, with
Auto-connect set to Claude-issued. If Claude asks for a tenant, it is ${teamId}.
Then run \`node src/claude-issued.ts watch\` and ask Claude for your Shop orders.`);
}

/**
 * Trust the org's issuer for the team. It lets people in, so the server asks a
 * project admin first (contracts §4): approve it, then run `trust` again.
 */
async function trust(state: ClaudeIssuedState = readState()): Promise<void> {
  const answer = await createZitadel(state.zitadelUrl).http(
    state.projectSecret,
    "PUT",
    `/teams/${state.teamId}/trusted_issuer?project_id=${state.projectId}`,
    { issuer: state.issuer, enabled: true },
  );
  console.log(`setTeamTrustedIssuer answered ${answer.status}: ${JSON.stringify(answer.json)}`);
  if (answer.status >= 300) {
    console.log(
      "If it names an approval, approve it as a project admin, then run `node src/claude-issued.ts trust`.",
    );
  }
}

const readState = (): ClaudeIssuedState =>
  JSON.parse(readFileSync(STATE, "utf8")) as ClaudeIssuedState;

async function watch(): Promise<void> {
  const state = readState();
  const zitadel = createZitadel(state.zitadelUrl);
  const seen = new Set<string>();
  let after = new Date(Date.now() - 60_000).toISOString();
  if (!(await claimed(zitadel, state))) {
    writeState({
      ...state,
      claimChallengeId: await claim(zitadel, state.projectSecret, state.projectId),
    });
    throw new Error(
      "the project is not claimed yet, so its events are hidden: claim it, then watch again",
    );
  }
  console.log(`watching ${state.projectId} for Claude's first call (Ctrl-C ends it)`);
  for (;;) {
    const page = await zitadel.http(
      state.projectSecret,
      "GET",
      `/events?project_id=${state.projectId}&created_after=${encodeURIComponent(after)}&limit=100`,
    );
    if (page.status !== 200) {
      throw new Error(`listEvents answered ${page.status}: ${JSON.stringify(page.json)}`);
    }
    const events = ((page.json as { events?: WatchedEvent[] }).events ?? [])
      .filter((event) => !seen.has(event.id))
      .sort((a, b) => String(a.created_at).localeCompare(String(b.created_at)));
    for (const event of events) {
      seen.add(event.id);
      if (event.created_at && event.created_at > after) after = event.created_at;
      if (WATCHED.test(event.event_type) || event.status_class?.match(/^[45]/)) {
        console.log(describeEvent(event));
      }
    }
    await new Promise((resolve) => setTimeout(resolve, 3_000));
  }
}

if (import.meta.url === `file://${process.argv[1]}`) {
  const command = process.argv[2];
  const commands: Record<string, () => Promise<void>> = { setup, trust: () => trust(), watch };
  const run = command === undefined ? undefined : commands[command];
  if (run === undefined) {
    console.error("usage: node src/claude-issued.ts setup|trust|watch");
    process.exit(2);
  }
  run().catch((error: unknown) => {
    console.error(error instanceof Error ? error.message : error);
    process.exit(1);
  });
}
