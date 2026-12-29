/**
 * Zitadel as a person who signed in to it calls it: who they are, their teams and projects, and the
 * code that runs when they sign up. Console signs people up with it.
 *
 * It covers the people, teams and projects of Zitadel itself, the ones Console shows. The users of
 * your own app live inside one of those projects, and are not signed up with it.
 *
 * @module
 */
import {
  createPlatformTeam,
  createProject,
  getMyPlatformSessionCsrfToken,
  getMyPlatformUser,
  listMyPlatformTeams,
} from "@zitadel/api/generated/endpoints/zitadelNextGen";
import { TeamNotFirstError } from "@zitadel/api/generated/errors";
import { ZitadelClient } from "@zitadel/api/runtime/client";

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
   * The person's access token. Left out, the browser's session cookie signs the calls.
   */
  token?: string;
  /**
   * The `fetch` to send every request through, for an app that adds a header to each. Left out,
   * the runtime's own.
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
  // A write signed by the session cookie also carries the session's CSRF token.
  const write = async (): Promise<RequestInit> => {
    if (token !== undefined) {
      return init;
    }
    const { csrf_token } = await getMyPlatformSessionCsrfToken(client, init);
    return { ...init, headers: { "X-Zitadel-CSRF": csrf_token } };
  };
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
        const team = await createPlatformTeam(client, body, await write());
        return { id: team.id, name: team.name, role: "admin" };
      },
    },
    projects: {
      async create({ name, team }) {
        const project = await createProject(client, { name, team_id: team.id }, await write());
        return { id: project.id, name: project.name };
      },
    },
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
    let first = true;
    const teams: Zitadel["teams"] = {
      ...zitadel.teams,
      create(team) {
        const onlyIfNone = first || team.onlyIfNone;
        first = false;
        return zitadel.teams.create({ ...team, onlyIfNone });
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
