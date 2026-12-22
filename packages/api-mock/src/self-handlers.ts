/**
 * MSW handlers for the signed-in person's own resources: `/projects/{project_id}/users/me/...` and
 * `DELETE /projects/{project_id}/sessions/{session_id}`, which the spec lets a session cookie
 * revoke.
 *
 * Every read answers the person the seeded session names. A write answers only with the session's
 * CSRF token, as the cookie scheme requires, and mutates the same in-memory record the next read
 * shows. The record is seeded from the session the first time a handler sees it, and a new seed
 * mints a new session id, so the record follows the session: `reset()` drops it, and so does any
 * later `applySession(...)` or `clearSession()`.
 *
 * Each response is validated against the generated zod of its operation, as the platform handlers
 * validate theirs, so a body that breaks the spec answers `500` rather than reaching a test.
 */
import type {
  GetMySession200,
  GetMyPasswordState200,
  GetMyUser200,
  GetMyUserSchema200,
  ListMyConsents200,
  ListMyIdentityLinks200,
  ListMyPasskeys200,
  ListMySessions200,
  ListMyTeams200,
} from "@zitadel/api/generated/model";
import {
  DeleteMyPasskeyParams,
  DeleteMyPasskeyQueryParams,
  GetMyPasswordStateResponse,
  GetMyUserResponse,
  GetMyUserSchemaResponse,
  ListMyConsentsQueryParams,
  ListMyConsentsResponse,
  ListMyIdentityLinksQueryParams,
  ListMyIdentityLinksResponse,
  ListMyPasskeysQueryParams,
  ListMyPasskeysResponse,
  ListMySessionsQueryParams,
  ListMySessionsResponse,
  ListMyTeamsQueryParams,
  ListMyTeamsResponse,
  RevokeMyConsentParams,
  RevokeSessionParams,
  UpdateMyPasskeyBody,
  UpdateMyPasskeyParams,
  UpdateMyPasskeyResponse,
  UpdateMyUserBody,
  UpdateMyUserResponse,
} from "@zitadel/api/generated/endpoints/zitadelNextGen.zod";
import { http, HttpResponse, type JsonBodyType, type RequestHandler } from "msw";
import type { z } from "zod";

import type { MockHandle } from "./handlers.js";
import {
  errorBody,
  isObject,
  listQueryRecord,
  pageOf,
  parse,
  parseOut,
  readJson,
} from "./validation.js";
import {
  clearSession,
  csrfRefusal,
  csrfTokenOf,
  currentSession,
  noSession,
  refuseForProject,
  signedInUser,
} from "./session.js";

/** The schema the seeded person's record is validated against: the shipped default human schema. */
const SCHEMA_ID = "sch_mock_human_user";

/** The `identifier` property of the default human schema (`x-identifier`). */
const IDENTIFIER_PROPERTY = "email";

/**
 * The default human user schema document, reduced to the fields this mock serves. It mirrors what
 * `getDefaultHumanUserSchema()` of `@zitadel/config/defaults` renders from its templates, which is
 * not imported here: that module reads files from disk, and this one is in the browser bundle.
 * The spec-conformance spec holds the two equal on these fields.
 */
const DEFAULT_HUMAN_USER_SCHEMA: GetMyUserSchema200["schema"] = {
  $schema: "https://json-schema.org/draft/2020-12/schema",
  title: "DefaultHumanUserSchema",
  metaSchema: "https://zitadel.example.com/user-schema.json",
  objectType: "human-user",
  kind: "user-schema",
  type: "object",
  "x-identifier": IDENTIFIER_PROPERTY,
  "x-auth-methods": { password: { enabled: true }, passkey: { enabled: true } },
  required: [IDENTIFIER_PROPERTY],
  properties: { [IDENTIFIER_PROPERTY]: { type: "string" } },
};

/** One day in milliseconds, the unit the seeded record's timestamps are shifted by. */
const DAY_MS = 24 * 60 * 60 * 1000;

/** Every response of this file: the person's data is never cached. */
const PRIVATE = { "Cache-Control": "private, no-store" };

/** A control or bidirectional control character, which a passkey name may not carry. */
const CONTROL_OR_BIDI = /[\p{Cc}\p{Bidi_Control}]/u;

/** One of the person's passkeys, as `listMyPasskeys` lists it. */
type Passkey = ListMyPasskeys200["passkeys"][number];

/** One consent the person gave a client, as `listMyConsents` lists it. */
type Consent = ListMyConsents200["consents"][number];

/** One provider account linked to the person, as `listMyIdentityLinks` lists it. */
type IdentityLink = ListMyIdentityLinks200["identity_links"][number];

/** One team the person belongs to, as `listMyTeams` lists it. */
type Team = ListMyTeams200["teams"][number];

/** One session of the person, as `listMySessions` lists it. */
type SessionEntry = ListMySessions200["sessions"][number];

/**
 * The person's own record: its attributes, which the schema validates, and when they last changed.
 */
type Profile = {
  attributes: Record<string, unknown>;
  createdAt: string;
  updatedAt: string;
};

/**
 * Everything the person-scoped endpoints serve for one seeded session. Each list is held in the
 * wire shape its operation answers with, so a read serves the record as stored.
 */
type SelfStore = {
  /** The session the record was seeded for; a different session reseeds it. */
  sessionId: string;
  userId: string;
  profile: Profile;
  passkeys: Passkey[];
  consents: Consent[];
  /** The person's other sessions: the seeded one is served from the session itself. */
  sessions: SessionEntry[];
  identityLinks: IdentityLink[];
  teams: Team[];
  passwordSetAt: string;
  schema: GetMyUserSchema200;
};

/** The outcome of checking a request is the person's own and may be served or changed. */
type Access =
  | { ok: true; session: GetMySession200; store: SelfStore }
  | { ok: false; response: Response };

/** The handlers of the person-scoped endpoints and the reset that drops their record. */
export type SelfHandlers = {
  /** The MSW handlers, to mount with the rest of the mock's handlers. */
  handlers: RequestHandler[];
  /** Drops the record, so the next seeded session starts from its seed. */
  reset: () => void;
};

/**
 * Shifts an ISO timestamp by whole days, so the seeded record reads as a history rather than a
 * single instant.
 *
 * @param iso - The timestamp to shift from.
 * @param days - The days to add; negative counts back.
 * @returns The shifted timestamp, in ISO form.
 */
function shift(iso: string, days: number): string {
  return new Date(Date.parse(iso) + days * DAY_MS).toISOString();
}

/**
 * The record a session's person starts with. It holds one profile, two passkeys (so the last
 * passkey can be refused as the only one after the other is removed), one consent, one identity
 * link, one team, the password state, the schema, and one other session besides the seeded one.
 *
 * @param session - The seeded session the record follows.
 * @param userId - The person the session names.
 * @returns The record.
 */
function seedStore(session: GetMySession200, userId: string): SelfStore {
  const created = session.created_at;
  return {
    sessionId: session.session_id,
    userId,
    profile: {
      attributes: { [IDENTIFIER_PROPERTY]: "ada@example.com" },
      createdAt: shift(created, -60),
      updatedAt: shift(created, -30),
    },
    passkeys: [
      {
        id: "upk_mock_laptop",
        name: "Work laptop",
        created_at: shift(created, -30),
        last_used_at: shift(created, -1),
      },
      { id: "upk_mock_phone", name: "Phone", created_at: shift(created, -10) },
    ],
    consents: [
      {
        id: "consent_mock_support",
        client_id: "client_mock_support",
        client_name: "Support assistant",
        resource: "https://zitadel.example.com/api/v1",
        scopes: ["user.read", "offline_access"],
        declined_scopes: ["user.write"],
        created_at: shift(created, -5),
        updated_at: shift(created, -5),
        expires_at: shift(created, 85),
      },
    ],
    sessions: [
      {
        session_id: `sess_other_${session.session_id}`,
        project_id: session.project_id,
        state: "active",
        user_id: userId,
        factors: [],
        created_at: shift(created, -2),
        expires_at: shift(created, 88),
        user_agent: { ip: "203.0.113.42" },
      },
    ],
    identityLinks: [
      {
        id: "connlink_mock_google",
        connection_id: "conn_mock_google",
        connection_name: "Google",
        created_at: shift(created, -20),
      },
    ],
    teams: [
      {
        id: "team_mock_research",
        name: "Research",
        membership_status: "active",
        personal: false,
        role: "editor",
        created_at: shift(created, -15),
        updated_at: shift(created, -15),
      },
    ],
    passwordSetAt: shift(created, -40),
    schema: {
      id: SCHEMA_ID,
      revision_id: SCHEMA_ID,
      schema: DEFAULT_HUMAN_USER_SCHEMA,
      metadata: { created_at: shift(created, -90) },
    },
  };
}

/**
 * The person's record as `getMyUser` answers it: the attributes as stored, with the identifier
 * resolved from the schema's `x-identifier` when the person carries one.
 *
 * @param store - The person's record.
 * @returns The user.
 */
function userWire(store: SelfStore): GetMyUser200 {
  const identifier = store.profile.attributes[IDENTIFIER_PROPERTY];
  return {
    id: store.userId,
    schema: SCHEMA_ID,
    attributes: store.profile.attributes,
    metadata: {
      created_at: store.profile.createdAt,
      updated_at: store.profile.updatedAt,
      status: "active",
    },
    ...(typeof identifier === "string"
      ? { identifier, identifier_property: IDENTIFIER_PROPERTY }
      : {}),
  };
}

/**
 * The seeded session as one entry of `listMySessions`, which lists every session of the person,
 * the one the request holds included.
 *
 * @param session - The seeded session.
 * @returns The session entry.
 */
function currentEntry(session: GetMySession200): SessionEntry {
  return { ...session };
}

/**
 * Merges a patch into attributes as `updateMyUser` does: an omitted key stays, an object merges
 * recursively, `null` deletes the key, and any other value replaces the stored one.
 *
 * @param base - The attributes as stored.
 * @param patch - The changed attributes.
 * @returns The merged attributes; `base` is not changed.
 */
function mergeAttributes(
  base: Record<string, unknown>,
  patch: Record<string, unknown>,
): Record<string, unknown> {
  const merged: Record<string, unknown> = { ...base };
  for (const [key, value] of Object.entries(patch)) {
    if (value === null) {
      delete merged[key];
    } else if (isObject(value)) {
      merged[key] = mergeAttributes(isObject(merged[key]) ? merged[key] : {}, value);
    } else {
      merged[key] = value;
    }
  }
  return merged;
}

/**
 * A JSON answer that `served` builds from a spec-checked body, with the person's cache header.
 *
 * @param schema - The operation's zod response validator.
 * @param value - The body to answer with.
 * @param status - The status to answer with.
 * @returns The response, or the `500` the body's breach of the spec earns.
 */
function served<S extends z.ZodTypeAny>(schema: S, value: unknown, status = 200): Response {
  const out = parseOut(schema, value);
  if (!out.ok) {
    return out.response;
  }
  return HttpResponse.json(out.data as JsonBodyType, { status, headers: PRIVATE });
}

/**
 * A `204` with the person's cache header.
 *
 * @returns The empty answer.
 */
function noContent(): Response {
  return new HttpResponse(null, { status: 204, headers: PRIVATE });
}

/**
 * An error envelope with the person's cache header.
 *
 * @param code - The error code the operation declares.
 * @param message - What went wrong, in words.
 * @param status - The status to answer with.
 * @returns The response.
 */
function errorJson(code: string, message: string, status: number): Response {
  return HttpResponse.json(errorBody(code, message), { status, headers: PRIVATE });
}

/**
 * One page of a list operation. The list is served in the order given, and the next page token
 * names where the next page starts, as the other list handlers do.
 *
 * @param schema - The operation's zod response validator.
 * @param key - The response field the page is served under.
 * @param records - Every record, in the order the operation lists them.
 * @param query - The parsed `limit` and `page_token`.
 * @returns The page, or the refusal a malformed token earns.
 */
function listed<T, S extends z.ZodTypeAny>(
  schema: S,
  key: string,
  records: readonly T[],
  query: { limit: number; page_token?: string | undefined },
): Response {
  const paged = pageOf(records, query.limit, query.page_token);
  if (!paged.ok) {
    return paged.response;
  }
  return served(schema, { [key]: paged.page, next_page_token: paged.next ?? null });
}

/**
 * A comparator that puts the newest record first, by the timestamp `time` reads from it.
 *
 * @param time - Reads the record's timestamp.
 * @returns The comparator.
 */
function newestFirst<T>(time: (record: T) => string): (a: T, b: T) => number {
  return (a, b) => Date.parse(time(b)) - Date.parse(time(a));
}

/**
 * A comparator that puts the oldest record first, by the timestamp `time` reads from it.
 *
 * @param time - Reads the record's timestamp.
 * @returns The comparator.
 */
function oldestFirst<T>(time: (record: T) => string): (a: T, b: T) => number {
  return (a, b) => Date.parse(time(a)) - Date.parse(time(b));
}

/**
 * Builds the handlers of the person-scoped endpoints over one record. Each call owns its record,
 * so a test's `reset()` drops only its own.
 *
 * @returns The handlers and the reset that drops the record.
 */
export function createSelfHandlers(): SelfHandlers {
  let store: SelfStore | undefined;

  /**
   * The record of a session's person, seeded when the session is new to it.
   *
   * @param session - The seeded session.
   * @param userId - The person the session names.
   * @returns The record.
   */
  function storeFor(session: GetMySession200, userId: string): SelfStore {
    if (store === undefined || store.sessionId !== session.session_id) {
      store = seedStore(session, userId);
    }
    return store;
  }

  /**
   * Holds a read to the signed-in person: a session with no user is anonymous, and a session of
   * another project than the path names is refused. Both are answered as the spec answers them.
   *
   * @param projectId - The project the request's path names.
   * @returns The person's record, or the refusal.
   */
  function readAccess(projectId: string): Access {
    const signed = signedInUser();
    if (signed === null) {
      return { ok: false, response: noSession() };
    }
    const refused = refuseForProject(projectId, signed.session);
    if (refused !== undefined) {
      return { ok: false, response: refused };
    }
    return { ok: true, session: signed.session, store: storeFor(signed.session, signed.userId) };
  }

  /**
   * Holds a write to the signed-in person as a read is held, and also to the session's CSRF token,
   * which a cookie write carries and which is checked before the project, as the server does.
   *
   * @param request - The request.
   * @param projectId - The project the request's path names.
   * @returns The person's record, or the refusal.
   */
  function writeAccess(request: Request, projectId: string): Access {
    const signed = signedInUser();
    if (signed === null) {
      return { ok: false, response: noSession() };
    }
    if (request.headers.get("x-zitadel-csrf") !== csrfTokenOf(signed.session)) {
      return { ok: false, response: csrfRefusal() };
    }
    const refused = refuseForProject(projectId, signed.session);
    if (refused !== undefined) {
      return { ok: false, response: refused };
    }
    return { ok: true, session: signed.session, store: storeFor(signed.session, signed.userId) };
  }

  const handlers: RequestHandler[] = [
    http.get("*/projects/:project_id/users/me", ({ params }) => {
      const access = readAccess(String(params.project_id));
      if (!access.ok) {
        return access.response;
      }
      return served(GetMyUserResponse, userWire(access.store));
    }),

    http.patch("*/projects/:project_id/users/me", async ({ params, request }) => {
      const access = writeAccess(request, String(params.project_id));
      if (!access.ok) {
        return access.response;
      }
      const body = parse(UpdateMyUserBody, await readJson(request));
      if (!body.ok) {
        return body.response;
      }
      if (Object.keys(body.data.attributes).length === 0) {
        return errorJson("req.invalid", "the patch names no attribute", 400);
      }
      const attributes = mergeAttributes(access.store.profile.attributes, body.data.attributes);
      const identifier = attributes[IDENTIFIER_PROPERTY];
      if (typeof identifier !== "string" || identifier.trim() === "") {
        return errorJson("user.invalid", "the merged attributes fail the user schema", 400);
      }
      access.store.profile = {
        ...access.store.profile,
        attributes,
        updatedAt: new Date().toISOString(),
      };
      return served(UpdateMyUserResponse, userWire(access.store));
    }),

    http.get("*/projects/:project_id/users/me/schema", ({ params }) => {
      const access = readAccess(String(params.project_id));
      if (!access.ok) {
        return access.response;
      }
      return served(GetMyUserSchemaResponse, access.store.schema);
    }),

    http.get("*/projects/:project_id/users/me/password", ({ params }) => {
      const access = readAccess(String(params.project_id));
      if (!access.ok) {
        return access.response;
      }
      const state: GetMyPasswordState200 = {
        enabled: true,
        set_at: access.store.passwordSetAt,
      };
      return served(GetMyPasswordStateResponse, state);
    }),

    http.get("*/projects/:project_id/users/me/sessions", ({ params, request }) => {
      const access = readAccess(String(params.project_id));
      if (!access.ok) {
        return access.response;
      }
      const query = parse(ListMySessionsQueryParams, listQueryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const sessions = [currentEntry(access.session), ...access.store.sessions].sort(
        newestFirst((session: SessionEntry) => session.created_at),
      );
      return listed(ListMySessionsResponse, "sessions", sessions, query.data);
    }),

    http.get("*/projects/:project_id/users/me/passkeys", ({ params, request }) => {
      const access = readAccess(String(params.project_id));
      if (!access.ok) {
        return access.response;
      }
      const query = parse(ListMyPasskeysQueryParams, listQueryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const passkeys = [...access.store.passkeys].sort(
        newestFirst((passkey: Passkey) => passkey.created_at),
      );
      return listed(ListMyPasskeysResponse, "passkeys", passkeys, query.data);
    }),

    http.patch(
      "*/projects/:project_id/users/me/passkeys/:passkey_id",
      async ({ params, request }) => {
        const access = writeAccess(request, String(params.project_id));
        if (!access.ok) {
          return access.response;
        }
        const path = parse(UpdateMyPasskeyParams, params);
        if (!path.ok) {
          return path.response;
        }
        const body = parse(UpdateMyPasskeyBody, await readJson(request));
        if (!body.ok) {
          return body.response;
        }
        const name = body.data.name.trim();
        if (name === "" || CONTROL_OR_BIDI.test(name)) {
          return errorJson("req.invalid", "the passkey name is not a visible name", 400);
        }
        const passkey = access.store.passkeys.find(
          (candidate) => candidate.id === path.data.passkey_id,
        );
        if (passkey === undefined) {
          return errorJson("user.passkey_not_found", "the user has no such passkey", 404);
        }
        const renamed: Passkey = { ...passkey, name };
        access.store.passkeys = access.store.passkeys.map((candidate) =>
          candidate.id === renamed.id ? renamed : candidate,
        );
        return served(UpdateMyPasskeyResponse, renamed);
      },
    ),

    http.delete("*/projects/:project_id/users/me/passkeys/:passkey_id", ({ params, request }) => {
      const access = writeAccess(request, String(params.project_id));
      if (!access.ok) {
        return access.response;
      }
      const path = parse(DeleteMyPasskeyParams, params);
      if (!path.ok) {
        return path.response;
      }
      const query = parse(
        DeleteMyPasskeyQueryParams,
        Object.fromEntries(new URL(request.url).searchParams),
      );
      if (!query.ok) {
        return query.response;
      }
      const passkey = access.store.passkeys.find(
        (candidate) => candidate.id === path.data.passkey_id,
      );
      if (passkey === undefined) {
        return errorJson("user.passkey_not_found", "the user has no such passkey", 404);
      }
      // The mock keeps no auth attempts, so an attempt the request names proves nothing, and the
      // user's only passkey is never removed.
      if (query.data.auth_attempt_id !== undefined || access.store.passkeys.length === 1) {
        return errorJson(
          "att.unmet_authentication_requirements",
          "the verified checks do not meet the authentication policy",
          409,
        );
      }
      access.store.passkeys = access.store.passkeys.filter(
        (candidate) => candidate.id !== passkey.id,
      );
      // Removing a passkey ends the person's other sessions.
      access.store.sessions = [];
      return noContent();
    }),

    http.get("*/projects/:project_id/users/me/identity_links", ({ params, request }) => {
      const access = readAccess(String(params.project_id));
      if (!access.ok) {
        return access.response;
      }
      const query = parse(ListMyIdentityLinksQueryParams, listQueryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const links = [...access.store.identityLinks].sort(
        oldestFirst((link: IdentityLink) => link.created_at),
      );
      return listed(ListMyIdentityLinksResponse, "identity_links", links, query.data);
    }),

    http.get("*/projects/:project_id/users/me/consents", ({ params, request }) => {
      const access = readAccess(String(params.project_id));
      if (!access.ok) {
        return access.response;
      }
      const query = parse(ListMyConsentsQueryParams, listQueryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const consents = [...access.store.consents].sort(
        newestFirst((consent: Consent) => consent.updated_at),
      );
      return listed(ListMyConsentsResponse, "consents", consents, query.data);
    }),

    http.delete("*/projects/:project_id/users/me/consents/:consent_id", ({ params, request }) => {
      const access = writeAccess(request, String(params.project_id));
      if (!access.ok) {
        return access.response;
      }
      const path = parse(RevokeMyConsentParams, params);
      if (!path.ok) {
        return path.response;
      }
      const consent = access.store.consents.find(
        (candidate) => candidate.id === path.data.consent_id,
      );
      if (consent === undefined) {
        return errorJson("consent.not_found", "consent not found", 404);
      }
      access.store.consents = access.store.consents.filter(
        (candidate) => candidate.id !== consent.id,
      );
      return noContent();
    }),

    http.get("*/projects/:project_id/users/me/teams", ({ params, request }) => {
      const access = readAccess(String(params.project_id));
      if (!access.ok) {
        return access.response;
      }
      const query = parse(ListMyTeamsQueryParams, listQueryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const teams = [...access.store.teams].sort((a, b) => a.name.localeCompare(b.name));
      return listed(ListMyTeamsResponse, "teams", teams, query.data);
    }),

    // A session cookie may end its own session, or another one of the person's. The `me` path, and
    // a bearer with no session seeded, belong to the platform handlers, so this one falls through.
    // A bearer next to a session cookie is a browser sending the project's publishable key, which
    // carries no session scope, and the server answers it `403`.
    http.delete("*/projects/:project_id/sessions/:session_id", ({ params, request }) => {
      if (params.session_id === "me") {
        return undefined;
      }
      if ((request.headers.get("authorization") ?? "") !== "") {
        return currentSession() === null
          ? undefined
          : HttpResponse.json(
              {
                code: "sess.permission_denied",
                message: "session: requires a session scope bound to the project",
              },
              { status: 403, headers: PRIVATE },
            );
      }
      const access = writeAccess(request, String(params.project_id));
      if (!access.ok) {
        return access.response;
      }
      const path = parse(RevokeSessionParams, params);
      if (!path.ok) {
        return path.response;
      }
      // Revoking the session the request holds clears it, as its cookie is cleared.
      if (path.data.session_id === access.session.session_id) {
        clearSession();
        return noContent();
      }
      const other = access.store.sessions.find(
        (candidate) => candidate.session_id === path.data.session_id,
      );
      if (other === undefined) {
        return errorJson("sess.not_found", "the session was not found", 404);
      }
      access.store.sessions = access.store.sessions.filter((candidate) => candidate !== other);
      return noContent();
    }),
  ];

  return {
    handlers,
    reset: () => {
      store = undefined;
    },
  };
}

/**
 * The mock with the signed-in person's own resources added, for a test or a server that runs in
 * Node. The handlers read the spec's zod validators, whose `new Function` probe a strict CSP
 * reports as an eval, so they stay out of `setupMockHandlers`, which the browser bundles load.
 *
 * @param handle - The mock `setupMockHandlers` returned.
 * @returns The mock whose handlers also answer `users/me`.
 */
export function withSelfHandlers(handle: MockHandle): MockHandle {
  return { ...handle, handlers: [...handle.handlers, ...createSelfHandlers().handlers] };
}
