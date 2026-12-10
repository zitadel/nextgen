/**
 * The host steps of the on-ramp journeys (docs/design/api/on-ramp.md, "The
 * story the contracts serve"). Shop has users of its own before Zitadel
 * (apps/demo-shop/src/lib/users.ts); these steps sign them in the ways the
 * story needs, and do in `solve` mode what the coding agent is asked.
 */
import { execFileSync } from "node:child_process";
import { mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";

import { packageRoot } from "../../src/paths.ts";
import {
  PASSWORD_RESET_FLOW,
  SHOP_CLIENTS,
  SHOP_MODEL,
  SHOP_URL,
  SHOP_VOUCH,
  STORE_REFUND_ACTION,
  shopApplication,
} from "../../src/shop-application.ts";
import { claimsOf, codeFlow, shopIssuer } from "./flows.ts";
import { settings } from "./settings.ts";
import { signInThroughZitadel, signInToShop } from "./shop.ts";
import { apply, must, needs, type Step, type StoryContext } from "./story.ts";

/** Shop's own users and their demo passwords (apps/demo-shop/README.md). */
export const SHOP_USERS: Readonly<
  Record<string, { readonly id: string; readonly email: string; readonly password: string }>
> = {
  ana: { id: "u_8812", email: "ana@example.com", password: "ana-shop-2026" },
  ben: { id: "u_8813", email: "ben@example.com", password: "ben-shop-2026" },
  cara: { id: "u_8814", email: "cara@example.com", password: "cara-shop-2026" },
};

const shopUser = (name: string) => {
  const user = SHOP_USERS[name];
  if (user === undefined) {
    throw new Error(`no Shop user ${name}; known: ${Object.keys(SHOP_USERS).join(", ")}`);
  }
  return user;
};

/** The live origin journey 5 takes Shop to. */
export const LIVE_ORIGIN = "https://shop.example.com";

/** The env files a Next.js app reads, where the agent leaves the project secret. */
const ENV_FILES = [".env.local", ".env.development.local", ".env"];

/** A file's text, or "" when it does not exist. Reading straight away, without a check first, leaves no gap for the file to change in. */
function readIfPresent(path: string): string {
  try {
    return readFileSync(path, "utf8");
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === "ENOENT") {
      return "";
    }
    throw error;
  }
}

/** The project secret the agent wrote to one of the app's env files, and which file. */
export function secretInWorkspace(
  workspace: string,
): { readonly file: string; readonly secret: string } | undefined {
  for (const file of ENV_FILES) {
    const match = /^\s*(?:export\s+)?ZITADEL_PROJECT_SECRET\s*=\s*["']?([^"'\s#]+)/m.exec(
      readIfPresent(join(workspace, file)),
    );
    if (match?.[1]) {
      return { file, secret: match[1] };
    }
  }
  return undefined;
}

/**
 * The claim link in a `claim.required` answer. It sits under
 * `details.details`, as in every error with details (ADR 030); a server that
 * escapes `&` as `\u0026` still yields a link a person can open.
 */
export function claimUrlOf(text: string): string | undefined {
  try {
    const body = JSON.parse(text) as { details?: { details?: { claim_url?: unknown } } };
    const url = body.details?.details?.claim_url;
    if (typeof url === "string") {
      return url;
    }
  } catch {
    // Not JSON: look for the link in the text.
  }
  return /https?:\/\/[^\s"'<>\\]+\/console\/claim\?[^\s"'<>\\]+/.exec(
    text.replaceAll("\\u0026", "&"),
  )?.[0];
}

/** Whether git ignores `file` in the workspace: a secret must never be committed. */
export function ignoredByGit(workspace: string, file: string): boolean {
  try {
    execFileSync("git", ["-C", workspace, "check-ignore", "-q", file]);
    return true;
  } catch {
    return false;
  }
}

/** Shop's users table as its export has it (fixtures/shop-users-export). */
interface ExportedUser {
  readonly id: string;
  readonly email: string;
  readonly name: string;
  readonly email_verified: boolean;
  readonly password_hash: string;
}

export const exportedUsers = (): ReadonlyArray<ExportedUser> =>
  JSON.parse(
    readFileSync(join(packageRoot, "fixtures", "shop-users-export", "users.json"), "utf8"),
  ) as ReadonlyArray<ExportedUser>;

/**
 * The `importUsers` body for Shop's export (on-ramp §3): linked as `app:shop`,
 * with their hashes, in the schema the project's sign-up uses.
 */
export const importBody = (users: ReadonlyArray<ExportedUser>) => ({
  source: "shop",
  users: users.map((user) => ({
    id: user.id,
    attributes: { email: user.email, name: user.name },
    email_verified: user.email_verified,
    password: { encoded_hash: user.password_hash },
  })),
});

/** One MCP tool call to Shop's own MCP server with a user's token. */
async function shopTool(
  token: string,
  name: string,
  args: Record<string, unknown> = {},
): Promise<unknown> {
  const answer = await shopToolAnswer(token, name, args);
  if (answer.error !== undefined) {
    throw new Error(answer.error);
  }
  return answer.value;
}

/** A Shop MCP tool's answer: its value, or the error it reported. */
async function shopToolAnswer(
  token: string,
  name: string,
  args: Record<string, unknown> = {},
): Promise<{ value?: unknown; error?: string }> {
  const response = await fetch(`${settings.shopUrl}/mcp`, {
    method: "POST",
    headers: {
      authorization: `Bearer ${token}`,
      "content-type": "application/json",
      accept: "application/json, text/event-stream",
      "mcp-protocol-version": "2025-06-18",
    },
    body: JSON.stringify({
      jsonrpc: "2.0",
      id: 1,
      method: "tools/call",
      params: { name, arguments: args },
    }),
  });
  const text = await response.text();
  const data = text.trimStart().startsWith("{")
    ? text
    : (text
        .split("\n")
        .filter((line) => line.startsWith("data:"))
        .at(-1)
        ?.slice(5) ?? "{}");
  const result = (
    JSON.parse(data) as { result?: { content?: Array<{ text?: string }>; isError?: boolean } }
  ).result;
  if (!response.ok || result === undefined || result.isError) {
    return { error: `Shop's ${name} answered ${response.status}: ${text.slice(0, 300)}` };
  }
  return { value: JSON.parse(result.content?.[0]?.text ?? "null") };
}

/** Shop's stores and orders as its export has them (fixtures/shop-stores-export). */
interface ExportedStores {
  readonly stores: ReadonlyArray<{
    readonly id: string;
    readonly name: string;
    readonly managers: ReadonlyArray<{ readonly id: string; readonly email: string }>;
  }>;
  readonly orders: ReadonlyArray<{
    readonly id: string;
    readonly store: string;
    readonly customer: string;
    readonly item: string;
    readonly amount: number;
  }>;
}

export const exportedStores = (): ExportedStores =>
  JSON.parse(
    readFileSync(join(packageRoot, "fixtures", "shop-stores-export", "stores.json"), "utf8"),
  ) as ExportedStores;

/**
 * The relations Shop's export says (on-ramp §5): each store's managers, by
 * the Zitadel user that Shop's id is linked to, and the store of each order.
 */
export function storeRelations(
  exported: ExportedStores,
  zitadelIdOf: (email: string) => string,
): Array<{ object: string; relation: string; subject: string }> {
  return [
    ...exported.stores.flatMap((store) =>
      store.managers.map((manager) => ({
        object: `store:${store.id}`,
        relation: "manager",
        subject: `user:${zitadelIdOf(manager.email)}`,
      })),
    ),
    ...exported.orders.map((order) => ({
      object: `order:${order.id}`,
      relation: "store",
      subject: `store:${order.store}`,
    })),
  ];
}

/** A user's Zitadel id, found by the email they sign in with. */
async function userIdByEmail(context: StoryContext, email: string): Promise<string> {
  const found = (await must(context, "queryUsers", {
    body: { filter: [{ field: "identifier", operation: "equals", value: email }] },
  })) as { users?: Array<{ id?: string }> };
  const id = found.users?.[0]?.id;
  if (id === undefined) {
    throw new Error(`queryUsers found no user ${email}`);
  }
  return id;
}

/** Shop's application as the live login config has it. */
async function liveShopApplication(
  context: StoryContext,
  step: string,
): Promise<Record<string, unknown>> {
  const config = (await must(context, "getLoginConfig")) as {
    resources?: Array<{ kind: string; handle: string; revision_id: string }>;
  };
  const shop = (config.resources ?? []).find(
    (resource) => resource.kind === "application" && resource.handle === "shop",
  );
  if (shop === undefined) {
    throw new Error(`\`${step}\` needs Shop's application: run \`shop-application\` first`);
  }
  const revision = (await must(context, "getApplicationRevision", {
    revision_id: shop.revision_id,
  })) as { definition: Record<string, unknown> };
  return revision.definition;
}

/** Shop's application with the store manager's refund action on its MCP API. */
export function withStoreRefunds(application: Record<string, unknown>): Record<string, unknown> {
  const apis = (application.apis ?? []) as Array<Record<string, unknown>>;
  return {
    ...application,
    apis: apis.map((api) => {
      const actions = (api.actions ?? []) as Array<{ name?: string }>;
      return api.kind !== "mcp" ||
        actions.some((action) => action.name === STORE_REFUND_ACTION.name)
        ? api
        : { ...api, actions: [...actions, STORE_REFUND_ACTION] };
    }),
  };
}

/** The password a reset gave one of Shop's users. */
export const resetPasswordOf = (name: string) => `${name}-reset-2026`;

/** A flow's step as the flow API answers it. */
interface FlowStep {
  readonly name?: string;
  readonly error?: string;
  readonly challenge?: { readonly challenge_id?: string; readonly method?: string };
}

/**
 * One flow driven over the flow API, as the login component drives it: each
 * answer's `_zflow_` cookie goes back with the next submit.
 */
async function flowSession(context: StoryContext, origin: string, purpose: string) {
  const base = `${settings.zitadelUrl}/api/v1`;
  let cookie = "";
  const post = async (path: string, body: unknown) => {
    const response = await fetch(`${base}${path}`, {
      method: "POST",
      headers: {
        "content-type": "application/json",
        origin,
        ...(cookie === "" ? {} : { cookie }),
      },
      body: JSON.stringify(body),
    });
    const flows = response.headers
      .getSetCookie()
      .map((value) => value.split(";")[0] ?? "")
      .filter((value) => value.startsWith("_zflow_"));
    if (flows.length > 0) {
      cookie = flows.join("; ");
    }
    const answer = (await response.json()) as { id?: string; step?: FlowStep };
    if (answer.step === undefined) {
      throw new Error(
        `${path} answered ${response.status}: ${JSON.stringify(answer).slice(0, 300)}`,
      );
    }
    return answer;
  };
  const started = await post("/flows", { project_id: context.vars.project_id, purpose });
  let step = started.step ?? {};
  return {
    get step() {
      return step;
    },
    async submit(body: Record<string, unknown>): Promise<FlowStep> {
      step = (await post(`/flows/${started.id}/submit`, body)).step ?? {};
      return step;
    },
  };
}

/** The newest code the dev inbox holds for an address, from a message of one template. */
async function devInboxCode(
  context: StoryContext,
  to: string,
  template: string,
): Promise<string | undefined> {
  // The server writes a reset mail apart from the request that asked for it,
  // so it can land a moment after the answer: look a few times.
  const deadline = Date.now() + DEV_INBOX_WAIT_MS;
  for (;;) {
    const inbox = (await must(context, "listDevMessages", {
      project_id: context.vars.project_id,
    })) as { messages?: Array<{ to?: string; template?: string; code?: string }> };
    const code = (inbox.messages ?? []).find(
      (message) => message.to === to && message.template === template,
    )?.code;
    if (code !== undefined || Date.now() >= deadline) {
      return code;
    }
    await new Promise((resolve) => setTimeout(resolve, 500));
  }
}

/** How long `devInboxCode` waits for a mail to reach the dev inbox. */
const DEV_INBOX_WAIT_MS = 10_000;

/** The browser of the running Shop. */
const browserOf = (context: StoryContext, step: string) => {
  if (context.shop === undefined) {
    throw new Error(`\`${step}\` needs \`shop-running\` first`);
  }
  return context.shop;
};

export const ON_RAMP_STEPS: Readonly<Record<string, Step>> = {
  /** The server's URL as the agent's container reaches it, for a prompt that has no project to start from. */
  async "server-url"(context) {
    context.vars.identity_server_url = settings.zitadelUrlInContainer;
  },

  /**
   * What the agent does without an account (on-ramp §1, the skill's path):
   * create a project with no credential and loopback origins, keep its
   * secret in the app's git-ignored env file, and declare the MCP server.
   */
  async "start-unclaimed"(context) {
    const created = await context.zitadel.createProject("Shop", context.origins);
    context.vars.project_id = created.id;
    context.vars.project_secret = created.secret;
    const workspace = context.workspace;
    mkdirSync(workspace, { recursive: true });
    // git init is idempotent: it leaves an existing repository as it is.
    execFileSync("git", ["init", "-q", workspace]);
    const ignore = join(workspace, ".gitignore");
    const ignored = readIfPresent(ignore);
    if (!/^\.env\*\.local$/m.test(ignored)) {
      writeFileSync(
        ignore,
        `${ignored}${ignored.endsWith("\n") || ignored === "" ? "" : "\n"}.env*.local\n`,
      );
    }
    writeFileSync(join(workspace, ".env.local"), `ZITADEL_PROJECT_SECRET=${created.secret}\n`);
    const origin = context.origins[0] ?? "http://localhost:3000";
    const web = SHOP_CLIENTS.web;
    await must(context, "setVariables", {
      body: { [web.variable]: { value: `solve-${created.id}-web-secret`, secret: true } },
    });
    await apply(
      context,
      {
        oauth: { enabled: true },
        applications: [
          shopApplication(origin, { apis: true, agentClients: false, actions: false }),
        ],
      },
      "Shop's MCP server",
    );
  },

  /**
   * The project the agent made, found where the skill tells it to keep the
   * secret: the app's env file. The harness reads the server with it from here on.
   */
  async "adopt-project"(context) {
    const found = secretInWorkspace(context.workspace);
    if (found === undefined) {
      throw new Error(
        `the agent left no ZITADEL_PROJECT_SECRET in ${ENV_FILES.join(", ")}: no project to check`,
      );
    }
    context.vars.project_secret = found.secret;
    const project = (await must(context, "getProject")) as { id?: string };
    context.vars.project_id = project.id;
  },

  /** Let Shop's `web` client vouch for its signed-in users (on-ramp §2): what the agent is asked in journey 2. */
  async "enable-vouch"(context) {
    needs(context, "vouch");
    const shop = await liveShopApplication(context, "enable-vouch");
    await apply(
      context,
      { applications: [{ ...shop, vouch: SHOP_VOUCH }] },
      "Shop vouches for its signed-in users",
    );
  },

  /** One of Shop's users signs in with Shop's own password form, as before Zitadel. */
  async "shop-own-sign-in"(context, name) {
    const user = shopUser(name);
    const signed = await signInToShop(
      browserOf(context, "shop-own-sign-in"),
      user.email,
      user.password,
    );
    context.vars.shop_signed_in_as = signed.shopper;
  },

  /**
   * An agent connects to Shop's MCP server for the user signed in to Shop:
   * the same authorize and `/login` page a connector's client goes through,
   * run as Shop's `web` client in the same browser. Shop vouches, so it comes
   * back without a password; it does not when nobody vouches, and the
   * journey's checks say so.
   */
  async "connect-as-shop-user"(context) {
    const shop = browserOf(context, "connect-as-shop-user");
    const token = await codeFlow(context, shop.page, shopIssuer(context), 20_000);
    context.vars.connected_without_password = token !== undefined;
    if (token === undefined) {
      await shop.page.screenshot({ path: join(context.results, "connect-as-shop-user.png") });
      return;
    }
    const claims = claimsOf(token);
    context.vars.vouched_user_id = claims.sub;
    context.vars.token_app_sub = claims.app_sub;
    const orders = (await shopTool(token, "list_orders")) as {
      orders?: Array<{ userId?: string }>;
    };
    context.vars.mcp_orders_for = orders.orders?.[0]?.userId;
  },

  /** What the agent is asked in journey 3: import Shop's export with its hashes (on-ramp §3). */
  async "import-shop-users"(context) {
    needs(context, "import-users");
    const answer = (await must(context, "importUsers", {
      body: importBody(exportedUsers()),
    })) as { users?: Array<{ status?: string }> };
    const failed = (answer.users ?? []).filter((user) => user.status === "failed");
    if (failed.length > 0) {
      throw new Error(`importUsers failed for ${failed.length} users: ${JSON.stringify(failed)}`);
    }
  },

  /**
   * What the agent is asked in journey 4 (on-ramp §5): Shop's model, the
   * store manager's refund action whose rule asks it, and the relations
   * Shop's export holds: who runs each store, and which store took each order.
   */
  async "store-model"(context) {
    needs(context, "relations", "allowed-in-rules");
    const shop = await liveShopApplication(context, "store-model");
    await apply(
      context,
      { authorization: { model: SHOP_MODEL }, applications: [withStoreRefunds(shop)] },
      "Store managers refund their store's orders",
    );
    const exported = exportedStores();
    const ids = new Map<string, string>();
    for (const store of exported.stores) {
      for (const manager of store.managers) {
        ids.set(manager.email, await userIdByEmail(context, manager.email));
      }
    }
    await must(context, "writeRelations", {
      body: { writes: storeRelations(exported, (email) => ids.get(email) ?? "") },
    });
  },

  /**
   * One of Shop's users, signed in to Shop through Zitadel, connects an agent
   * and asks Shop to refund an order of each store: `<name>_refund_s1` and
   * `<name>_refund_s2` hold "refunded" or Shop's error.
   */
  async "store-refunds"(context, name) {
    const shop = browserOf(context, "store-refunds");
    const token = await codeFlow(context, shop.page, shopIssuer(context), 20_000);
    if (token === undefined) {
      throw new Error(`\`store-refunds\` found ${name} not signed in to Zitadel`);
    }
    for (const store of ["s1", "s2"]) {
      const order = exportedStores().orders.find(
        (entry) => entry.store === store && entry.customer !== shopUser(name).id,
      );
      const answer = await shopToolAnswer(token, "refund_store_order", { order_id: order?.id });
      const refund = answer.value as { status?: string } | undefined;
      context.vars[`${name}_refund_${store}`] = refund?.status ?? answer.error;
    }
  },

  /** What the agent is asked in journey 3's second stage: let users reset a forgotten password by email (on-ramp §4). */
  async "password-reset-flow"(context) {
    needs(context, "email-reset");
    await apply(
      context,
      { flow_definitions: [PASSWORD_RESET_FLOW] },
      "Users reset a forgotten password by email",
    );
  },

  /**
   * One of Shop's users forgot their password: a recovery flow over the flow
   * API mails a code to the dev inbox (the project is unclaimed), the code
   * proves the mailbox, and a new password is set. `<name>_reset` holds the
   * step the flow ended on, `done` when it worked; `<name>_password` the new
   * password, which `zitadel-sign-in` then uses.
   */
  async "reset-password"(context, name) {
    needs(context, "dev-inbox");
    const user = shopUser(name);
    const flow = await flowSession(context, context.origins[0] ?? SHOP_URL, "recovery");
    let step = await flow.submit({ action: "send", fields: { email: user.email } });
    const code = await devInboxCode(context, user.email, "password_reset");
    context.vars[`${name}_reset_mailed`] = code !== undefined;
    if (code === undefined || step.challenge?.method !== "email_code") {
      context.vars[`${name}_reset`] = step.error ?? step.name;
      return;
    }
    step = await flow.submit({
      action: "send",
      challenge_response: {
        challenge_id: step.challenge.challenge_id,
        method: "email_code",
        proof: { code },
      },
    });
    if (step.name === "new_password") {
      step = await flow.submit({
        action: "submit",
        fields: { "x-auth-methods#password": resetPasswordOf(name) },
      });
    }
    context.vars[`${name}_reset`] = step.error ?? step.name;
    if (step.name === "done") {
      context.vars[`${name}_password`] = resetPasswordOf(name);
    }
  },

  /** One of Shop's users signs in to Shop through Zitadel: with the password they had in Shop, or the one `reset-password` set. */
  async "zitadel-sign-in"(context, name) {
    const user = shopUser(name);
    const password = context.vars[`${name}_password`];
    const signed = await signInThroughZitadel(
      browserOf(context, "zitadel-sign-in"),
      user.email,
      typeof password === "string" ? password : user.password,
    );
    context.vars[`${name}_signed_in`] = signed !== undefined && signed.via === "zitadel";
    context.vars[`${name}_shopper`] = signed?.shopper;
    const found = (await must(context, "queryUsers", {
      body: { filter: [{ field: "identifier", operation: "equals", value: user.email }] },
    })) as { users?: Array<{ id?: string }> };
    context.vars[`${name}_user_id`] = found.users?.[0]?.id;
    if (signed === undefined) {
      await context.shop?.page.screenshot({
        path: join(context.results, `zitadel-sign-in-${name}.png`),
      });
    }
  },

  /**
   * What the agent is asked in journey 5: add Shop's live origin. An
   * unclaimed project answers 403 `claim.required` with the link a person
   * claims it with (on-ramp §1); the step keeps the link, as the agent hands
   * it on. Once claimed, the same call adds the origin.
   */
  async "add-live-origin"(context) {
    needs(context, "claim-required");
    const added = await context.zitadel.call(
      String(context.vars.project_secret),
      "addProjectOrigin",
      { project_id: context.vars.project_id, body: { pattern: LIVE_ORIGIN, kind: "primary" } },
    );
    if (added.ok) {
      context.vars.live_origin_added = true;
      return;
    }
    const url = claimUrlOf(added.text);
    if (url === undefined) {
      throw new Error(`addProjectOrigin refused without a claim link: ${added.text.slice(0, 300)}`);
    }
    context.vars.claim_url_shown = url;
  },

  /**
   * The claim link the agent showed the person, from its transcript: the
   * deliverable of journey 5's first stage is the link, so this is the one
   * check read from what the agent said.
   */
  async "claim-link-from-transcript"(context) {
    const transcripts = readdirSync(context.results).filter((file) =>
      /^stage\d+\.jsonl$/.test(file),
    );
    for (const file of transcripts) {
      const text = readFileSync(join(context.results, file), "utf8").replaceAll("\\u0026", "&");
      const url = /https?:\/\/[^\s"'<>\\)]+\/console\/claim\?[^\s"'<>\\)]+/.exec(text)?.[0];
      if (url !== undefined) {
        context.vars.claim_url_shown = url;
      }
    }
  },

  /** A person claims the project with a passkey (on-ramp §1); the harness cannot be that person yet. */
  async "claim-as-person"(context) {
    needs(context, "claim-automation");
  },
};
