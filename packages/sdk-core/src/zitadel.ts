/**
 * Zitadel as a person who signed in to it calls it: who they are, their teams and projects, and the
 * code that runs when they sign up. Console is built with it.
 *
 * It covers the people, teams and projects of Zitadel itself, the ones Console shows. The users of
 * your own app live inside one of those projects: `signup` sets what they are asked for when they
 * sign up to it, `signIn` signs them in from a login page of your own, and `audit` says who did what.
 *
 * @module
 */
import {
  createPlatformTeam,
  createProject,
  getMyPlatformUser,
  listMyPlatformTeams,
} from "@zitadel/api/generated/endpoints/zitadelNextGen";
import { TeamNotFirstError } from "@zitadel/api/generated/errors";
import { ZitadelClient } from "@zitadel/api/runtime/client";

import { type SignInInput, type SignInResult, signInOnServer } from "./app-sign-in.js";
import { type AuditEntry, listAudit } from "./audit.js";
import {
  getSignupRules,
  type SignupChange,
  type SignupRules,
  updateSignupRules,
} from "./signup-rules.js";

export type { SignInInput, SignInNextAction, SignInResult } from "./app-sign-in.js";
export type { AuditEntry } from "./audit.js";
export type { SignupChange, SignupField, SignupRules } from "./signup-rules.js";

/**
 * The person who is signed in.
 */
export interface ZitadelPerson {
  /**
   * The person's user id.
   */
  id: string;
  /**
   * What to call them: their display name, else what they sign in with, such as their email
   * address. Never empty.
   */
  name: string;
}

/**
 * A team the person is on.
 */
export interface ZitadelTeam {
  /**
   * The team's id.
   */
  id: string;
  /**
   * The team's name. Two teams may have the same one.
   */
  name: string;
  /**
   * The person's role on the team, left out while they hold none. An `admin` gives the team its
   * projects, members and roles.
   */
  role?: "admin" | "editor" | "viewer";
}

/**
 * A project a team owns.
 */
export interface ZitadelOwnedProject {
  /**
   * The project's id.
   */
  id: string;
  /**
   * The project's name.
   */
  name: string;
}

/**
 * Where to find Zitadel, and who is calling.
 */
export interface ZitadelOptions {
  /**
   * The Zitadel server, such as `https://auth.example.com`. In a browser it may be the path your
   * app proxies Zitadel under, or `""` when the server serves the page itself.
   */
  url: string;
  /**
   * The person's access token. For `signIn`, `signup` and `audit` it may be the project secret,
   * on your server only. Left out, `fetch` signs the calls: Zitadel's own console sends its
   * session cookie and CSRF token there.
   */
  token?: string;
  /**
   * The `fetch` to send every request through. Left out, the runtime's own.
   */
  fetch?: typeof fetch;
}

/**
 * Zitadel, called as the signed-in person. Every method rejects with the API's error when the
 * server refuses, and with a network error when it cannot be reached.
 */
export interface Zitadel {
  /**
   * Reads who is signed in.
   *
   * @returns The person.
   */
  me(): Promise<ZitadelPerson>;
  /**
   * The person's teams.
   */
  teams: {
    /**
     * Lists the teams the person is on.
     *
     * @returns The teams, ordered by name.
     */
    list(): Promise<ZitadelTeam[]>;
    /**
     * Creates a team. The person becomes its first member and its admin.
     *
     * @param team - Its name. With `onlyIfNone`, it is created only when the person was never on a
     *   team, and otherwise refused with `team.not_first`. {@link onSignup} sets it for you.
     * @returns The new team.
     */
    create(team: { name: string; onlyIfNone?: boolean }): Promise<ZitadelTeam>;
  };
  /**
   * The projects of the person's teams.
   */
  projects: {
    /**
     * Creates a project that a team owns. The person must be an admin of the team.
     *
     * @param project - Its name and the team that owns it.
     * @returns The new project.
     */
    create(project: { name: string; team: Pick<ZitadelTeam, "id"> }): Promise<ZitadelOwnedProject>;
  };
  /**
   * What signing up to a project takes: what the form asks for, and the password rules. The project
   * needs a first `zitadel deploy`.
   */
  signup: {
    /**
     * Reads the rules that are live.
     *
     * @param project - The project people sign up to.
     * @returns Everything the sign-up form asks for, and the password rules.
     */
    get(project: Pick<ZitadelOwnedProject, "id">): Promise<SignupRules>;
    /**
     * Changes the rules and makes them live at once, on the project's primary origins. Everything
     * the change doesn't name stays. People who signed up before are not asked again.
     *
     * It adds to a change someone else makes at the same time. Only when others keep being faster is
     * it refused, with a `DepConflictError`.
     *
     * @param project - The project people sign up to. The person must be an admin of it.
     * @param change - What to change.
     *
     * @example
     * ```ts
     * await zitadel.signup.update(project, {
     *   ask: { company_name: { type: "string", required: true } },
     *   password: { minLength: 12 },
     * });
     * ```
     */
    update(project: Pick<ZitadelOwnedProject, "id">, change: SignupChange): Promise<void>;
  };
  /**
   * Who did what in a project, and which way they came in: Console, the CLI, an agent over MCP, or
   * the API. It holds the changes and what someone was refused, not the sign-ins.
   */
  audit: {
    /**
     * Lists what happened, newest first.
     *
     * @param project - The project it happened in.
     * @param options - `limit` is how many entries to read, 50 when left out.
     * @returns The entries.
     *
     * @example
     * ```ts
     * for (const { who, via, action, denied } of await zitadel.audit.list(project)) {
     *   console.log(`${who} ${denied ? "was refused" : "did"} ${action} via ${via}`);
     * }
     * ```
     */
    list(
      project: Pick<ZitadelOwnedProject, "id">,
      options?: { limit?: number },
    ): Promise<AuditEntry[]>;
  };
  /**
   * Signs a person in to a project from a login page you draw yourself. Call it on your server, with
   * the project secret as `token`.
   *
   * A wrong password and an unknown person are both refused with the code `sign_in.refused`.
   *
   * @param project - The project whose users sign in.
   * @param input - What the person entered.
   * @returns The session, or what the project asks for next.
   *
   * @example
   * ```ts
   * const result = await zitadel.signIn(project, { origin, identifier: email, password });
   * if (result.done) {
   *   setSessionCookie(result.sessionToken);
   * }
   * ```
   */
  signIn(project: Pick<ZitadelOwnedProject, "id">, input: SignInInput): Promise<SignInResult>;
}

/**
 * Connects to Zitadel as the signed-in person.
 *
 * @param options - Where Zitadel is and who is calling.
 * @returns The connection. Nothing is sent until a method is called.
 *
 * @example
 * ```ts
 * import { createZitadel } from "@zitadel/sdk-core/zitadel";
 *
 * const zitadel = createZitadel({ url: "https://auth.example.com", token });
 * const team = await zitadel.teams.create({ name: "Acme" });
 * ```
 */
export function createZitadel(options: ZitadelOptions): Zitadel {
  const { url, token, fetch } = options;
  const client = new ZitadelClient({ baseUrl: url, token, fetch });
  const init: RequestInit = token === undefined ? { credentials: "include" } : {};
  return {
    async me() {
      const { id, display, identifier } = await getMyPlatformUser(client, init);
      return { id, name: display || identifier || id };
    },
    teams: {
      async list() {
        const teams: ZitadelTeam[] = [];
        let page_token: string | undefined;
        do {
          const page = await listMyPlatformTeams(client, { limit: 100, page_token }, init);
          teams.push(...page.teams.map(({ id, name, role }) => ({ id, name, role })));
          page_token = page.next_page_token || undefined;
        } while (page_token);
        return teams;
      },
      async create({ name, onlyIfNone }) {
        const body = { name, only_if_none: onlyIfNone };
        const team = await createPlatformTeam(client, body, init);
        return { id: team.id, name: team.name, role: "admin" };
      },
    },
    projects: {
      async create({ name, team }) {
        const project = await createProject(client, { name, team_id: team.id }, init);
        return { id: project.id, name: project.name };
      },
    },
    signup: {
      get: ({ id }) => getSignupRules(client, id, init),
      update: ({ id }, change) => updateSignupRules(client, id, change, init),
    },
    audit: {
      list: ({ id }, { limit = 50 } = {}) => listAudit(client, id, limit, init),
    },
    signIn: ({ id }, input) => signInOnServer(client, id, input, init),
  };
}

/**
 * Says what happens when a person signs up. Call the function it returns after every sign-in: it
 * runs your code for a person who was never on a team, and does nothing for anyone else.
 *
 * It is safe to call twice, in two tabs or after a reload. The server lets only one first team
 * through, so create the person's team first: when another run was faster, your code stops there
 * and the function resolves with `undefined`.
 *
 * What your code did before it failed stays. A person whose team was made has signed up, so a
 * later step that failed is not run again.
 *
 * @param handler - Your code, given the person and Zitadel called as them. Its first
 *   `teams.create` is the sign-up's own.
 * @returns The function to call after sign-in. It resolves with what your code returned, or
 *   `undefined` for someone who had signed up already.
 *
 * @example
 * ```ts
 * import { createZitadel, onSignup } from "@zitadel/sdk-core/zitadel";
 *
 * const welcome = onSignup(async ({ person, zitadel }) => {
 *   const team = await zitadel.teams.create({ name: `${person.name}'s team` });
 *   const project = await zitadel.projects.create({ name: "My first project", team });
 *   return { team, project };
 * });
 *
 * // After every sign-in:
 * await welcome(zitadel);
 * ```
 */
export function onSignup<T>(
  handler: (signup: { person: ZitadelPerson; zitadel: Zitadel }) => Promise<T>,
): (zitadel: Zitadel) => Promise<T | undefined> {
  return async (zitadel) => {
    if ((await zitadel.teams.list()).length > 0) {
      return undefined;
    }
    const person = await zitadel.me();
    let signedUp = false;
    const teams: Zitadel["teams"] = {
      ...zitadel.teams,
      async create(team) {
        const created = await zitadel.teams.create({
          ...team,
          onlyIfNone: !signedUp || team.onlyIfNone,
        });
        signedUp = true;
        return created;
      },
    };
    try {
      return await handler({ person, zitadel: { ...zitadel, teams } });
    } catch (error) {
      if (error instanceof TeamNotFirstError) {
        return undefined;
      }
      throw error;
    }
  };
}
