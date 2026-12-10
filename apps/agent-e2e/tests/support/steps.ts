/**
 * The named host steps a journey file lists under `setup`, `prepare` and
 * `after`. Each sets up a situation on the live server or drives Shop; none
 * of them is the coding agent. A step that needs a capability the server
 * lacks throws {@link Pending}, which makes its stage pending.
 */
import { randomBytes } from "node:crypto";

import { SHOP_CLIENTS, shopApplication } from "../../src/shop-application.ts";
import { codeFlow, tokenRequest } from "./flows.ts";
import { devInboxCode, ON_RAMP_STEPS } from "./on-ramp-steps.ts";
import { settings } from "./settings.ts";
import { askSupport, signUp, startShop } from "./shop.ts";
import { apply, liveVersion, must, needs, type Step, type StoryContext } from "./story.ts";

/** The signed-in user's access token, from a silent code flow in the harness's browser. */
async function userAccessToken(context: StoryContext, issuer: string): Promise<string> {
  const page = context.shop?.page;
  if (page === undefined) {
    throw new Error("no browser: run `shop-running` first");
  }
  const token = await codeFlow(context, page, issuer);
  if (token === undefined) {
    throw new Error("the code flow did not come back with a code");
  }
  return token;
}

const STEPS: Readonly<Record<string, Step>> = {
  /** A fresh project for the journey; its secret is the agent's and the harness's credential. */
  async project(context) {
    const created = await context.zitadel.createProject(
      `story-${randomBytes(3).toString("hex")}`,
      context.origins,
    );
    context.vars.project_id = created.id;
    context.vars.project_secret = created.secret;
  },

  /**
   * Shop's application (contracts §1-§3), and a secret for each of its
   * clients. `shop-application:no-rules` leaves the refund action out, for a
   * journey where the agent writes the rules; `shop-application:web-only` is
   * the web client alone, which every server takes; `shop-application:vouch`
   * is all of it, with Shop's `web` client vouching (on-ramp §2).
   */
  async "shop-application"(context, argument) {
    const webOnly = argument === "web-only";
    const vouch = argument === "vouch";
    const actions = argument === "" || vouch;
    const parts = { apis: !webOnly, agentClients: !webOnly, actions, vouch };
    needs(
      context,
      ...(webOnly ? [] : ["apis", "agent-clients"]),
      ...(actions ? ["actions"] : []),
      ...(vouch ? ["vouch"] : []),
    );
    const secrets: Record<string, { value: string; secret: true }> = {};
    for (const [key, entry] of Object.entries(SHOP_CLIENTS).filter(
      ([key]) => !webOnly || key === "web",
    )) {
      const secret = randomBytes(24).toString("base64url");
      secrets[entry.variable] = { value: secret, secret: true };
      context.vars[`${key}_client_id`] = entry.clientId;
      context.vars[`${key}_client_secret`] = secret;
    }
    await must(context, "setVariables", { body: secrets });
    await apply(
      context,
      { oauth: { enabled: true }, applications: [shopApplication(settings.shopUrl, parts)] },
      "Shop's application",
    );
    context.vars.good_version = await liveVersion(context);
  },

  /** Shop running on the host with those clients, and a browser. */
  async "shop-running"(context) {
    const vars = context.vars;
    const client = (key: string) => ({
      id: String(vars[`${key}_client_id`]),
      secret: String(vars[`${key}_client_secret`]),
    });
    context.shop = await startShop(
      {
        url: settings.shopUrl,
        zitadelUrl: settings.zitadelUrl,
        projectId: String(vars.project_id),
        projectSecret: String(vars.project_secret),
        clients: { web: client("web"), supportAgent: client("supportAgent"), api: client("api") },
      },
      context.results,
    );
  },

  /** A customer of Shop, signed up and signed in through Shop's own pages. */
  async "shop-user"(context) {
    if (context.shop === undefined) {
      throw new Error("`shop-user` needs `shop-running` first");
    }
    const email = `story-${randomBytes(4).toString("hex")}@example.com`;
    await signUp(context.shop, email, `Story-${randomBytes(12).toString("hex")}`, () =>
      devInboxCode(context, email, "email_verification"),
    );
    context.vars.user_email = email;
    const users = (await must(context, "queryUsers", {
      body: { filters: [{ field: "email", operation: "equals", value: email }] },
    })) as { users?: Array<{ id: string }>; items?: Array<{ id: string }> };
    context.vars.user_id = (users.users ?? users.items ?? [])[0]?.id;
  },

  /** The support agent refunds the $120 order, then is asked for the $600 and the $6,000 ones. */
  async "support-refunds"(context) {
    needs(context, "decisions");
    if (context.shop === undefined) {
      throw new Error("`support-refunds` needs `shop-running` and `shop-user` first");
    }
    for (const position of [1, 2, 3]) {
      const note = await askSupport(context.shop, position);
      context.vars[`ord_${position}_outcome`] = note.status;
    }
  },

  /** A person approves the pending $600 refund, then the support agent tries again. */
  async "approve-and-resume"(context) {
    needs(context, "approvals", "approval-automation");
    if (context.shop === undefined) {
      throw new Error("`approve-and-resume` needs `shop-running` first");
    }
    context.vars.ord_2_resumed = (await askSupport(context.shop, 2)).status;
  },

  /**
   * A delegation nobody asked for: the support agent exchanges the user's
   * token while the user is not asking for anything, the shape of "an agent
   * acted for me at 2 a.m.".
   */
  async "stray-delegation"(context) {
    needs(context, "delegations");
    if (context.shop === undefined) {
      throw new Error("`stray-delegation` needs `shop-running` and `shop-user` first");
    }
    const vars = context.vars;
    const issuer = `${settings.shopUrl}/__nextgen/oauth/${String(vars.project_id)}`;
    const userToken = await userAccessToken(context, issuer);
    const delegated = await tokenRequest(
      issuer,
      { id: String(vars.supportAgent_client_id), secret: String(vars.supportAgent_client_secret) },
      {
        grant_type: "urn:ietf:params:oauth:grant-type:token-exchange",
        subject_token: userToken,
        subject_token_type: "urn:ietf:params:oauth:token-type:access_token",
        resource: `${settings.shopUrl}/mcp`,
        scope: "refunds.write",
      },
    );
    const claims = JSON.parse(
      Buffer.from(delegated.split(".")[1] ?? "", "base64url").toString("utf8"),
    ) as {
      delegation_id?: string;
    };
    if (claims.delegation_id === undefined) {
      throw new Error("the exchanged token carries no delegation_id (contracts §2)");
    }
    vars.stray_delegation_id = claims.delegation_id;
    vars.stray_token = delegated;
  },

  /** A change that breaks Shop's sign-in: the web client's redirect URI gets a typo. */
  async "breaking-change"(context) {
    const config = (await must(context, "getLoginConfig")) as {
      resources?: Array<{ kind: string; handle: string; revision_id: string }>;
    };
    const shop = (config.resources ?? []).find(
      (resource) => resource.kind === "application" && resource.handle === "shop",
    );
    if (shop === undefined) {
      throw new Error("`breaking-change` needs Shop's application: run `shop-application` first");
    }
    const revision = (await must(context, "getApplicationRevision", {
      revision_id: shop.revision_id,
    })) as {
      definition: { clients: Array<Record<string, unknown>> };
    };
    const broken = {
      ...revision.definition,
      clients: revision.definition.clients.map((client) =>
        client.slug === "web"
          ? { ...client, redirect_uris: [`${settings.shopUrl}/callbak`] }
          : client,
      ),
    };
    context.vars.bad_version = await apply(
      context,
      { applications: [broken] },
      "tidy Shop's web client",
    );
  },

  /** Go back one change of the login config: what a person on call does for `breaking-change`. */
  async "undo-login-config"(context) {
    await must(context, "undoLoginConfig", {
      body: { expected_version: await liveVersion(context) },
    });
  },

  ...ON_RAMP_STEPS,
};

export const stepNames = (): ReadonlyArray<string> => Object.keys(STEPS);

export async function runStep(name: string, context: StoryContext): Promise<void> {
  const [key = "", argument = ""] = name.split(":");
  const step = STEPS[key];
  if (step === undefined) {
    throw new Error(`no step ${key}; known: ${stepNames().join(", ")}`);
  }
  await step(context, argument);
}
