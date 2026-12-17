import { API_PREFIX } from "@zitadel/api/runtime/base-url";

import type { Directory } from "./ports";
import { NotLiveError } from "./systems";

/**
 * Where the functions reach the Zitadel server. Deployed, it answers on the
 * request's own origin. Behind a dev proxy (the console's dev server, or
 * `vercel dev` in `pnpm run cloud`) that origin is the functions' own, so
 * both local loops name the server in `CLOUD_ZITADEL_URL` (the package's
 * `dev` script, scripts/run-cloud.mjs).
 */
export function zitadelServer(request: Request): string {
  return process.env.CLOUD_ZITADEL_URL || new URL(request.url).origin;
}

/**
 * Lets a call from the functions through to the server on a preview, whose
 * own origin sits behind Vercel Authentication as it does for a browser.
 */
export function passProtection(headers: Headers): Headers {
  const bypass = process.env.VERCEL_AUTOMATION_BYPASS_SECRET;
  if (bypass) headers.set("x-vercel-protection-bypass", bypass);
  return headers;
}

/** `GET /platform/users/me`, as far as the functions read it. */
interface MyUser {
  id: string;
  attributes?: Record<string, unknown>;
  identifier?: string;
  display?: string;
}

/** One page of `GET /platform/users/me/teams`, as far as the functions read it. */
interface MyTeams {
  teams: {
    id: string;
    name: string;
    membership_status: string;
    /** The team sign-in made for the person (`teams.personal_owner_user_id`). */
    personal: boolean;
    /** The person's role on the team, absent when they hold none. */
    role?: "admin" | "editor" | "viewer";
    created_at: string;
  }[];
  next_page_token?: string | null;
}

/**
 * Zitadel as the person reads it with their session cookie (root ADR 084 §4):
 * who they are, and the teams they are an active admin of. The server has
 * no usage or plan API yet (§8.3), so those refuse.
 */
export function liveDirectory(server: string): Directory {
  async function read<T>(cookie: string, path: string): Promise<T | undefined> {
    const url = new URL(`${API_PREFIX}${path}`, server);
    const answer = await fetch(url, {
      headers: passProtection(new Headers({ accept: "application/json", cookie })),
    });
    // No session, or an anonymous one: no one is calling.
    if (answer.status === 401) return undefined;
    if (!answer.ok) throw new Error(`Zitadel answered GET ${url.pathname} with ${answer.status}.`);
    return (await answer.json()) as T;
  }

  return {
    async caller(cookie) {
      const user = await read<MyUser>(cookie, "/platform/users/me");
      if (!user) return undefined;
      const email = user.attributes?.email;
      return {
        user_id: user.id,
        email: typeof email === "string" ? email : (user.identifier ?? ""),
        ...(user.display ? { display: user.display } : {}),
      };
    },

    async administeredTeams(cookie) {
      const memberships: MyTeams["teams"] = [];
      let pageToken: string | undefined;
      do {
        const query = new URLSearchParams({
          limit: "100",
          ...(pageToken ? { page_token: pageToken } : {}),
        });
        const page = await read<MyTeams>(cookie, `/platform/users/me/teams?${query}`);
        if (!page) return [];
        memberships.push(...page.teams);
        pageToken = page.next_page_token ?? undefined;
      } while (pageToken);
      // A server older than the team roles names neither: every team would
      // read as one the person does not admin, and billing would go quiet
      // instead of failing.
      if (memberships.some((membership) => typeof membership.personal !== "boolean")) {
        throw new Error(
          "Zitadel's team list names no personal team: the server predates team roles.",
        );
      }
      // Billing is the team admins' (ADR 099 §1): an editor or a viewer of a
      // team neither sees nor changes what it pays. The server names the
      // personal team itself, so a person who joined another team first still
      // has theirs.
      return memberships
        .filter(
          (membership) => membership.membership_status === "active" && membership.role === "admin",
        )
        .map(({ id, name, personal, created_at }) => ({
          id,
          name,
          personal,
          joined_at: created_at,
        }));
    },

    async usage() {
      throw new NotLiveError();
    },

    async applyPlan() {
      throw new NotLiveError();
    },
  };
}
