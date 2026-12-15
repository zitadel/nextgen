import type { ListUserIdentityLinks200, QueryUsersBody } from "@zitadel/api/generated/model";
import { Paging } from "@zitadel/api/runtime/paging";

import { ApiService, type Page, type PageOptions } from "@/lib/backend/api-service";
import { pagedFunctions, type ZitadelClient } from "@/lib/backend/client";
import { ConflictError, ForbiddenError, InvalidError, NotFoundError } from "@/lib/backend/errors";

/** What narrows a query of the project's users: its filters, sorts and page size. */
export type UserQuery = Readonly<QueryUsersBody>;

/** One user, as a query of them answers it. */
export type QueriedUser = Awaited<ReturnType<ZitadelClient["queryUsers"]>>["users"][number];

/** The provider accounts one user signs in with. */
export type IdentityLinks = ListUserIdentityLinks200["identity_links"];

/** A way to sign in that a user holds themselves: a password, a passkey, or a provider account. */
export type Credential = "password" | "passkey" | "sso";

/**
 * How many characters of a folded identifier the server searches by: it cuts
 * longer ones to this, so two identifiers that share it are tied.
 */
const SEARCHED_RUNES = 256;

/**
 * The users of the project the client's credential belongs to.
 *
 * @remarks
 * A Service Layer (Fowler, PoEAA) over the generated API client, which plays
 * the Gateway: a command says what should happen and never which endpoint
 * serves it. Bound to one project at construction, which every call's path
 * names.
 *
 * It offers `page` and no `list`: every caller reads users under a cap of its
 * own rather than draining them, because a project's users are unbounded.
 */
export class UserService extends ApiService {
  private readonly projectId: string;

  /**
   * Bind the service to a client and the project whose users it reads.
   *
   * @param client - The client every call goes through.
   * @param projectId - The project every call concerns.
   */
  constructor(client: ZitadelClient, projectId: string) {
    super(client);
    this.projectId = projectId;
  }

  /**
   * Read a page of the project's users.
   *
   * @param query - The filters, the page size and the cursor to continue from.
   * @param options - `all` to drain every page instead of reading one.
   * @returns The users read, and the cursor to the next page when one remains.
   */
  async page(query: UserQuery = {}, options: PageOptions = {}): Promise<Page<QueriedUser>> {
    const paging = new Paging(pagedFunctions.queryUsers);
    const pages = this.client.queryUsers.pages(this.projectId, query);
    const collected = await paging.collect(pages, {
      all: options.all === true,
    });
    return {
      items: collected.items,
      next: collected.next,
    };
  }

  /**
   * The user a team command names, by their identifier or their id. Someone
   * who may manage a team need not read its project's users: a team admin on
   * the platform reads none but their teams'. The server answers a user they
   * may not read as no user at all (`404` on the id, an empty search on the
   * identifier) and an older one with `403`, so an id that reads as neither is
   * taken as it is, and the team's own operation then says whether it is a
   * user and a member.
   *
   * @param reference - The user's identifier or id.
   * @returns The user's id, and their identifier when it could be read.
   * @throws NotFoundError when an identifier names no user the caller may read.
   * @throws InvalidError when the caller may not look users up by identifier.
   */
  async member(reference: string): Promise<Pick<QueriedUser, "id" | "identifier">> {
    const byId = /^user_[a-zA-Z0-9_-]+$/.test(reference);
    try {
      return await this.get(reference);
    } catch (error) {
      if (byId && (error instanceof NotFoundError || error instanceof ForbiddenError)) {
        return { id: reference, identifier: undefined };
      }
      if (error instanceof ForbiddenError) {
        throw new InvalidError(`You may not look up "${reference}" by identifier`, {
          hint: "Name the user by their id instead, which a team admin can act on without reading other users.",
          details: { reference },
          cause: error,
        });
      }
      if (error instanceof NotFoundError) {
        throw new NotFoundError(`No user named "${reference}" that you may read`, {
          hint: "Name the user by their id instead: a team admin acts on an id without reading other users. Run `user list` to see the users you may read.",
          status: error.status,
          details: { reference },
          cause: error,
        });
      }
      throw error;
    }
  }

  /**
   * Read the user a reference names: their id, or their identifier.
   *
   * @remarks
   * `user_…` is read as an id first, and a 404 reads as "that was an
   * identifier", so an identifier spelled like an id, `user_alice`, is still
   * found. The server finds an identifier only by its start, folding case as
   * sign-in does, and orders what it finds by the folded identifier, so the
   * first user it answers is the one whose identifier is the reference when
   * any is. That user is told from one whose identifier merely starts with it
   * by folding both in full, lower then upper then lower, so `STRASSE` and
   * `ẞ` are `straße` and `ß` as the server's Unicode folding has them. An
   * identifier is unique only within its schema, so the first two users are
   * read: when both are the reference, it names neither, as the server's own
   * lookup refuses it. A reference that folds to as many characters as the
   * server searches by is not looked up as an identifier: the server cuts
   * every identifier to that length, so other identifiers can come before a
   * second user of it and two users would read as one.
   *
   * @param reference - The user's id or identifier.
   * @returns The user.
   * @throws NotFoundError when the project holds no user of that id or
   * identifier.
   * @throws ConflictError when users of more than one schema have that
   * identifier.
   * @throws InvalidError when the reference is too long to look up as an
   * identifier and no user has it as their id.
   */
  async get(reference: string): Promise<QueriedUser> {
    if (/^user_[a-zA-Z0-9_-]+$/.test(reference)) {
      try {
        return await this.client.getUser(this.projectId, reference);
      } catch (error) {
        if (!(error instanceof NotFoundError) || error.status !== 404) {
          throw error;
        }
      }
    }
    const folded = reference.toLowerCase().toUpperCase().toLowerCase();
    if (Array.from(folded).length >= SEARCHED_RUNES) {
      throw new InvalidError(`"${reference}" is too long to find a user by`, {
        hint: "Name the user by their id instead. Run `user list` to find it.",
        details: {
          reference,
        },
      });
    }
    const first = await this.page({
      limit: 2,
      filter: [
        {
          field: "identifier",
          operation: "starts_with",
          value: reference,
        },
      ],
    });
    const [current, other] = first.items.filter((user) => {
      return user.identifier?.toLowerCase().toUpperCase().toLowerCase() === folded;
    });
    if (current !== undefined && other !== undefined) {
      throw new ConflictError(`More than one user is named "${reference}"`, {
        hint: "Name the user by their id instead. Run `user list` to find it.",
        details: {
          reference,
          users: [current.id, other.id],
        },
      });
    }
    if (current === undefined) {
      throw new NotFoundError(`No user named "${reference}"`, {
        hint: "Run `user list` to see the users this project has.",
      });
    }
    return current;
  }

  /**
   * Whether the project has any users yet.
   *
   * @returns True when at least one user exists.
   */
  async exists(): Promise<boolean> {
    const page = await this.client.queryUsers(this.projectId, {
      limit: 1,
    });
    return page.users.length > 0;
  }

  /**
   * Whether a user signs in through a provider account.
   *
   * @remarks
   * A user deleted since they were queried is answered as holding none, not as
   * a failure: the question is asked of a list read a moment earlier, so a name
   * that has since gone is an answer rather than something gone wrong.
   *
   * @param userId - The user to ask about.
   * @returns True when the user holds at least one provider account.
   */
  async hasIdentityLink(userId: string): Promise<boolean> {
    const links = await this.identityLinks(userId).catch((error: unknown): IdentityLinks => {
      if (error instanceof NotFoundError) {
        return [];
      }
      throw error;
    });
    return links.length > 0;
  }

  /**
   * Which of the asked credentials a user holds: a password, a passkey, or a
   * provider account (`sso`).
   *
   * @remarks
   * A user deleted since they were queried holds none, as for
   * {@link hasIdentityLink}.
   *
   * @param userId - The user to ask about.
   * @param asked - The credentials to read; the others are not requested.
   * @returns The asked credentials the user holds.
   */
  async credentials(userId: string, asked: readonly Credential[]): Promise<Set<Credential>> {
    const reads: Record<Credential, () => Promise<boolean>> = {
      password: async () => {
        return (await this.client.getUserPasswordState(this.projectId, userId)).set_at != null;
      },
      passkey: async () => {
        return (
          (await this.client.listUserPasskeys(this.projectId, userId, { limit: 1 })).passkeys
            .length > 0
        );
      },
      sso: async () => {
        return (await this.identityLinks(userId)).length > 0;
      },
    };
    const held = new Set<Credential>();
    // One read at a time: a caller asks this of many users at once.
    for (const credential of asked) {
      try {
        if (await reads[credential]()) {
          held.add(credential);
        }
      } catch (error) {
        // Gone mid-read: what was read before belonged to a user who no longer exists.
        if (error instanceof NotFoundError) {
          return new Set();
        }
        throw error;
      }
    }
    return held;
  }

  /**
   * The provider accounts a user signs in with.
   *
   * @param userId - The user to read.
   * @param limit - How many to read, where the caller only counts them.
   * @returns The links the user holds.
   * @throws NotFoundError when the project holds no such user.
   */
  async identityLinks(userId: string, limit = 1): Promise<IdentityLinks> {
    const read = await this.client.listUserIdentityLinks(this.projectId, userId, {
      limit,
    });
    return read.identity_links;
  }
}
