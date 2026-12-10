/**
 * MSW handlers for the Zitadel platform API used by the CLI.
 *
 * Every mutating endpoint validates its request (path params, query
 * params, body) against the generated Zod schemas from
 * `@zitadel/api/generated/endpoints/zitadelNextGen.zod` — the
 * same source of truth the real server's OpenAPI spec generates. Every
 * read endpoint validates its response on the way out, so the mock
 * cannot lie about its own outputs. Wire-shape drift in either
 * direction fails fast in `vitest run` instead of surfacing only
 * against a live Zitadel.
 *
 * Usage (Node / vitest):
 *
 *   import { setupServer } from 'msw/node';
 *   import { setupPlatformHandlers, resetPlatformStore } from '@zitadel/api-mock/platform';
 *
 *   const server = setupServer(...setupPlatformHandlers());
 *   beforeAll(() => server.listen({ onUnhandledRequest: 'error' }));
 *   afterAll(() => server.close());
 *   afterEach(() => { server.resetHandlers(); resetPlatformStore(); });
 */
import { createHash, randomBytes, randomUUID } from "node:crypto";
import { missingEndpoints } from "@zitadel/config/idp";

import { serverCanonicalFlow } from "./server-canonical-flow.js";

import type {
  AddProjectOrigin201,
  CompleteProjectClaim200,
  CreateProject201,
  CreateProject201OriginsItem,
  GetProjectClaimWindow200,
  GetProjectClaimStatus200,
  GetFlowDefinition200,
  GetProject200,
  GetSchema200,
  GetSchema200Schema,
  CreateProjectClaim201,
  ListFlowDefinitions200,
  ListSchemas200,
} from "@zitadel/api/generated/model";
import {
  AddProjectOriginBody,
  AddProjectOriginParams,
  AddProjectOriginResponse,
  CompleteProjectClaimResponse,
  CancelInvitationParams,
  CancelInvitationQueryParams,
  CreateGrantBody,
  CreateGrantQueryParams,
  CreateGrantResponse,
  CreateTeamBody,
  CreateTeamQueryParams,
  CreateTeamResponse,
  CreateTeamMembershipBody,
  CreateTeamMembershipParams,
  CreateTeamMembershipResponse,
  CreateUserBody,
  CreateUserQueryParams,
  CreateUserResponse,
  DeactivateTeamParams,
  DeleteTeamMembershipParams,
  DeleteGrantParams,
  DeleteGrantQueryParams,
  DeleteUserParams,
  GetTeamParams,
  GetTeamResponse,
  GetUserParams,
  GetUserQueryParams,
  GetUserResponse,
  QueryUsersResponse,
  QueryGrantsBody,
  QueryTeamsBody,
  QueryTeamsQueryParams,
  QueryTeamsResponse,
  QueryGrantsQueryParams,
  QueryGrantsResponse,
  CreateInvitationBody,
  CreateMyPersonalAccessTokenBody,
  CreateMyPersonalAccessTokenResponse,
  CreateInvitationQueryParams,
  CreateInvitationResponse,
  CreateProjectBody,
  DeleteVariableParams,
  DeleteVariableQueryParams,
  GetProjectClaimStatusParams,
  GetProjectClaimStatusQueryParams,
  GetProjectClaimStatusResponse,
  GetProjectClaimWindowParams,
  GetProjectClaimWindowQueryParams,
  GetProjectClaimWindowResponse,
  GetFlowDefinitionParams,
  GetFlowDefinitionResponse,
  GetApplicationRevisionParams,
  GetApplicationRevisionQueryParams,
  GetApplicationRevisionResponse,
  GetIdpParams,
  GetIdpQueryParams,
  GetIdpResponse,
  GetInvitationParams,
  GetInvitationQueryParams,
  GetInvitationResponse,
  GetPolicyParams,
  GetPolicyQueryParams,
  GetPolicyResponse,
  GetPolicyRevisionParams,
  GetPolicyRevisionQueryParams,
  GetPolicyRevisionResponse,
  GetProjectParams,
  GetProjectResponse,
  GetSchemaParams,
  GetSchemaQueryParams,
  GetVariableParams,
  GetVariableQueryParams,
  GetVariableResponse,
  ListVariablesQueryParams,
  ListVariablesResponse,
  CreateProjectClaimParams,
  ListFlowDefinitionsQueryParams,
  ListInvitationsQueryParams,
  ListInvitationsResponse,
  ListFlowDefinitionsResponse,
  ListPoliciesQueryParams,
  ListPoliciesResponse,
  ListPolicyRevisionsParams,
  ListPolicyRevisionsQueryParams,
  ListPolicyRevisionsResponse,
  ListSchemasQueryParams,
  EvaluatePolicyBody,
  EvaluatePolicyQueryParams,
  EvaluatePolicyResponse,
  QueryIdpsBody,
  QueryIdpsQueryParams,
  QueryIdpsResponse,
  QueryUsersBody,
  CreateSessionBody,
  CreateSessionResponse,
  GetSessionParams,
  GetSessionResponse,
  RemoveProjectOriginBody,
  RemoveProjectOriginParams,
  RevokeSessionParams,
  SetVariablesBody,
  SetVariablesQueryParams,
  SetVariablesResponse,
  ListMyPersonalAccessTokensQueryParams,
  ListMyPersonalAccessTokensResponse,
  RevokeMyPersonalAccessTokenParams,
  ApplyLoginConfigBody,
  ApplyLoginConfigQueryParams,
  GetLoginConfigQueryParams,
  applyLoginConfigBodySetFlowDefinitionsMax,
} from "@zitadel/api/generated/endpoints/zitadelNextGen.zod";
import { getDefaultHumanUserSchema, getDefaultLoginFlow } from "@zitadel/config/defaults";
import {
  flowConfigSchema,
  clientAdmitPolicyFileSchema,
  passwordSetPolicyFileSchema,
  userCreatePolicyFileSchema,
} from "@zitadel/config/schemas";
import { http, HttpResponse } from "msw";
import { z } from "zod";

/** The apply body with each flow definition as strict as the server holds it. */
const applyLoginConfigRequestSchema = ApplyLoginConfigBody.extend({
  set: ApplyLoginConfigBody.shape.set
    .unwrap()
    .extend({
      flow_definitions: z
        .array(flowConfigSchema)
        .max(applyLoginConfigBodySetFlowDefinitionsMax)
        .optional(),
    })
    .optional(),
});

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function shortId(): string {
  return randomUUID().replaceAll("-", "").slice(0, 12);
}

// Claim challenge id. Matches the `ch_`-prefixed opaque contract in
// `components/schemas/challenge-id.yaml` and mints the 128 bits of
// cryptographic randomness ADR 046 requires, since this value authorizes
// a project claim from the browser.
function challengeId(): string {
  return `ch_${randomBytes(16).toString("base64url")}`;
}

function nowIso(): string {
  return new Date().toISOString();
}

/**
 * Spec-defined error envelope. Matches `api/openapi/components/error-details.yaml`
 * and the structural shape of every per-endpoint `*Default`/`*4xx` error type
 * orval emits.
 */
export type ErrorBody = {
  code: string;
  message: string;
  details?: Record<string, unknown>;
};

export function errorBody(
  code: string,
  message: string,
  details?: Record<string, unknown>,
): ErrorBody {
  return details === undefined ? { code, message } : { code, message, details };
}

async function readJson(request: Request): Promise<Record<string, unknown> | null> {
  try {
    const parsed = (await request.json()) as unknown;
    if (parsed === null || typeof parsed !== "object" || Array.isArray(parsed)) {
      return null;
    }
    return parsed as Record<string, unknown>;
  } catch {
    return null;
  }
}

const INVALID_JSON = errorBody("req.invalid", "request body must be valid JSON");

/**
 * Run `safeParse` against the generated Zod and return either the
 * parsed (and defaulted) value or a 400 `req.invalid` `HttpResponse`
 * carrying the Zod issue list, as the server answers a request that fails
 * base validation. The discriminant key (`ok`) lets the caller short-
 * circuit cleanly. Used uniformly for path params, query params and
 * request bodies.
 */
function parse<S extends z.ZodTypeAny>(
  schema: S,
  value: unknown,
): { ok: true; data: z.output<S> } | { ok: false; response: HttpResponse<ErrorBody> } {
  return check(schema, value, 400, "req.invalid", "request does not conform to spec");
}

/**
 * `parse` for a response on its way out: a body the mock builds that breaks
 * the spec is the mock's own fault, so it answers `500 internal`.
 */
function parseOut<S extends z.ZodTypeAny>(
  schema: S,
  value: unknown,
): { ok: true; data: z.output<S> } | { ok: false; response: HttpResponse<ErrorBody> } {
  return check(schema, value, 500, "internal", "mock response does not conform to spec");
}

function check<S extends z.ZodTypeAny>(
  schema: S,
  value: unknown,
  status: number,
  code: string,
  message: string,
): { ok: true; data: z.output<S> } | { ok: false; response: HttpResponse<ErrorBody> } {
  const result = schema.safeParse(value);
  if (result.success) {
    return { ok: true, data: result.data };
  }
  return {
    ok: false,
    response: HttpResponse.json(errorBody(code, message, { issues: result.error.issues }), {
      status,
    }),
  };
}

/** Build a query-string record msw can hand to the generated `QueryParams` zod. */
function queryRecord(request: Request): Record<string, string> {
  return Object.fromEntries(new URL(request.url).searchParams);
}

/**
 * A `GET` list's query record with `limit` as a number: URLs carry strings and
 * the generated zod does not coerce, so an out-of-range limit is refused by the
 * schema rather than silently normalised.
 */
function listQueryRecord(request: Request): Record<string, unknown> {
  const { limit, ...rest } = queryRecord(request);
  return { ...rest, ...(limit === undefined ? {} : { limit: Number(limit) }) };
}

/**
 * One page of a `GET` list. The real cursor is opaque; the mock's is the next
 * start index, and a token it never minted is refused with `req.invalid`, like
 * the real server.
 */
function pageOf<T>(
  records: readonly T[],
  limit: number,
  pageToken: string | undefined,
):
  | { ok: true; page: T[]; next: string | undefined }
  | { ok: false; response: HttpResponse<ErrorBody> } {
  const start = pageToken === undefined ? 0 : Number(pageToken);
  if (!Number.isInteger(start) || start < 0) {
    return {
      ok: false,
      response: HttpResponse.json(errorBody("req.invalid", "invalid page token"), { status: 400 }),
    };
  }
  const page = records.slice(start, start + limit);
  return {
    ok: true,
    page,
    next: start + limit < records.length ? String(start + limit) : undefined,
  };
}

/**
 * Server-side record for a project: the server-only secrets and `updatedAt`
 * on top of the spec's project fields. It does not hold `owning_team_id`,
 * which `GetProject200` requires: the handlers derive that from the claims at
 * the boundary, where they project this record to the right wire shape.
 */
type ProjectRecord = {
  id: string;
  name: string;
  projectSecret: string;
  previewSecret: string;
  origins: CreateProject201OriginsItem[];
  createdAt: string;
  updatedAt: string;
};

/**
 * Server-side metadata wrapped around the flow body so the mock can answer
 * `flow-definition-response` per the OpenAPI contract.
 */
type FlowDefinitionRecord = {
  id: string;
  projectId: string;
  createdAt: string;
  updatedAt: string;
  seq: number;
  body: Record<string, unknown>;
};

/**
 * Server-side metadata wrapped around the schema body so the mock can answer
 * `POST /schemas`, `GET /schemas/:schema_id` and `GET /schemas` with the
 * `{id, schema, metadata}` envelope around the stored document (list
 * filterable by object_type).
 */
type SchemaRecord = {
  id: string;
  projectId: string;
  objectType?: string;
  createdAt: string;
  seq: number;
  body: GetSchema200Schema;
};

/**
 * The ephemeral claim challenge (ADR 046): minted by `claim/init`, polled by
 * `claim/status`, and spent by `claim/complete`. `initiatingSecret` records the
 * project secret that started the challenge so `status` can 403 a foreign secret.
 */
type ClaimChallengeRecord = {
  challengeId: string;
  projectId: string;
  initiatingSecret: string;
  status: "pending" | "completed";
  expiresAt: string;
};

/**
 * The grant a completed claim writes. Keyed by project id (a project belongs to
 * exactly one team), mirroring the permission-engine grant ADR 046 describes —
 * there is no `claimed` status field on the project itself.
 */
type ClaimRecord = {
  teamId: string;
  claimedAt: string;
  dashboardUrl: string;
};

/**
 * One identity provider connection, as the CLI's syncer publishes it.
 *
 * Keyed by `id`; `slug` is what dedupes a write. The server files each edit as
 * a revision beneath one connection id, so a second `POST /idps` carrying a
 * slug that already exists revises it rather than creating a second row —
 * which is what keeps the CLI's `plan`/`apply` idempotent.
 */
type IdpConnectionRecord = {
  id: string;
  revisionId: string;
  projectId: string;
  slug: string;
  createdAt: string;
  updatedAt: string;
  seq: number;
  body: Record<string, unknown>;
};

/**
 * One revision of an application a release declares. Revisions of one
 * application share `applicationId`; a build whose document for the slug
 * equals the newest revision reuses it, any other adds one.
 */
type ApplicationRevisionRecord = {
  applicationId: string;
  revisionId: string;
  projectId: string;
  slug: string;
  createdAt: string;
  updatedAt: string;
  seq: number;
  body: Record<string, unknown>;
};

/**
 * One operation policy (ADR 066), as the CLI's policy syncer publishes it.
 *
 * Keyed by `id`; `name` is what dedupes a write. A project has one policy
 * per operation, and every publish appends a revision beneath its id, so a
 * second `POST /policies` for the same name revises it — which is what
 * keeps the CLI's `plan`/`apply` idempotent. Revisions are oldest first.
 */
type PolicyRecord = {
  id: string;
  projectId: string;
  name: string;
  createdAt: string;
  seq: number;
  revisions: Array<{ revisionId: string; config: Record<string, unknown>; createdAt: string }>;
};

/**
 * One variable at the project level, which is the only owner the API addresses
 * today. `secret` decides what a read may say: a secret reports that a value is
 * held and withholds it (ADR 062 §7), so the stored value is only ever resolved
 * into a connection, never returned.
 */
type VariableRecord = { value: string | number | boolean; secret: boolean };

/**
 * One pinned resource of a release: which resource (`kind` + `handle`) and
 * which revision of it. A bundle synthesises the revision id; `pointers` pins
 * one that already exists.
 */
type ReleasePointer = { kind: string; handle: string; revision_id: string };

/**
 * A release in the store. `contentHash` is the bare 64-hex digest without the
 * `sha256:` prefix — the prefix is added at the wire boundary, as the Go
 * converter does — and is what dedupes a re-submitted bundle or pointer set.
 * `revokedAt` is null until the release is revoked, after which it can never be
 * served again.
 */
type ReleaseRecord = {
  id: string;
  projectId: string;
  contentHash: string;
  pointers: ReleasePointer[];
  message: string | null;
  gitSha: string | null;
  gitDirty: boolean;
  createdAt: string;
  revokedAt: string | null;
  seq: number;
};

/** One origin a deployment made its release live on, with a preview's expiry. */
type DeploymentTargetRow = { origin: string; expiresAt: string | null };

/**
 * A deployment in the store: the release, the resolved targets, and why it
 * happened. Append-only — a later deployment to an origin supersedes this one
 * there without rewriting it. `rollbackTo` names the deployment a rollback
 * re-applied, null otherwise.
 */
type DeploymentRecord = {
  id: string;
  projectId: string;
  releaseId: string;
  targets: DeploymentTargetRow[];
  reason: "deploy" | "rollback";
  message: string | null;
  rollbackTo: string | null;
  deployedAt: string;
  seq: number;
  /** The variables of its kind it froze, keyed by name, in the wire shape. */
  variables: Record<string, unknown>;
};

/**
 * An invitation as the server stores it: the token stays server-side, so no
 * read can return the link again.
 */
/**
 * A personal access token (ADR 095). The mock knows no people, so the owner is
 * the bearer that created it: whoever presents the same bearer lists and
 * revokes it, as the server answers a person's own.
 */
type PersonalAccessTokenRecord = {
  id: string;
  owner: string;
  name: string;
  scopes: string[];
  createdAt: string;
  expiresAt: string;
  clientId: string | null;
  seq: number;
};

type InvitationRecord = {
  id: string;
  projectId: string;
  relation: "viewer" | "editor" | "admin";
  metadata: { name: string } | null;
  status: "pending" | "accepted" | "rejected";
  createdAt: string;
  expiresAt: string;
  journeyId: string;
  respondedBy: string | null;
  respondedAt: string | null;
  seq: number;
};

/** A team as `internal/service/team.go` keeps it; deactivating keeps it readable (ADR 024). */
type TeamRecord = {
  id: string;
  projectId: string;
  name: string;
  status: "active" | "deactivated";
  createdAt: string;
  updatedAt: string;
};

/**
 * A user's membership of a team. The server marks a removed membership
 * removed, which the wire's status has no value for, so the mock keeps it as
 * `inactive`; adding the user again makes it active and keeps its `createdAt`.
 */
type MembershipRecord = {
  teamId: string;
  userId: string;
  status: "active" | "inactive";
  createdAt: string;
  updatedAt: string;
};

/** A user as the server keeps it; deleting removes it. */
type UserRecord = {
  id: string;
  projectId: string;
  schema: string;
  attributes: Record<string, unknown>;
  status: "active" | "deactivated";
  createdAt: string;
};

/** An anonymous session, as `createSession` starts one; revoking deletes it. */
type SessionRecord = {
  id: string;
  projectId: string;
  createdAt: string;
  expiresAt: string;
};

/** How long an anonymous session lasts before its first factor, as the contract states. */
const ANONYMOUS_SESSION_TTL_MS = 10 * 60 * 1000;

/** A collaboration grant giving a user or a team a role on a project. */
type GrantRecord = {
  id: string;
  projectId: string;
  relation: "viewer" | "editor" | "admin";
  createdAt: string;
  expiresAt: string | null;
  principal: { user_id: string } | { team_id: string };
  seq: number;
};

/** How long an invitation's link stays redeemable (`domain.InvitationExpiration`). */
const INVITATION_TTL_MS = 72 * 60 * 60 * 1000;

const INVITATION_NOT_FOUND = errorBody("inv.not_found", "invitation not found");
const PROJECT_LAST_OWNER = errorBody(
  "proj.last_owner",
  "This user is the last active member of the team that owns a project. Add another member to that team, then try again.",
);
const TEAM_NOT_FOUND = errorBody("team.team_not_found", "team not found");
const TEAM_OWNS_PROJECT = errorBody(
  "team.owns_project",
  "the team still owns a project and cannot be deactivated while it does",
);
const TEAM_USER_NOT_ACTIVE = errorBody(
  "team.user_not_active",
  "The user is not active, so they cannot be added to the team.",
);
const USER_NOT_FOUND = errorBody("user.not_found", "user not found");
const GRANT_NOT_FOUND = errorBody("grant.not_found", "grant not found");
const SESSION_NOT_FOUND = errorBody("sess.not_found", "The session was not found");
const UNAUTHORIZED = errorBody("auth.unauthorized", "missing or invalid credentials");

type Store = {
  projects: Map<string, ProjectRecord>;
  schemas: Map<string, SchemaRecord>;
  flowDefinitions: Map<string, FlowDefinitionRecord>;
  idps: Map<string, IdpConnectionRecord>;
  /** Declared application revisions, keyed by revision id. */
  applicationRevisions: Map<string, ApplicationRevisionRecord>;
  releases: Map<string, ReleaseRecord>;
  deployments: Map<string, DeploymentRecord>;
  policies: Map<string, PolicyRecord>;
  invitations: Map<string, InvitationRecord>;
  personalAccessTokens: Map<string, PersonalAccessTokenRecord>;
  teams: Map<string, TeamRecord>;
  /** Memberships, keyed by {@link membershipKey}. */
  memberships: Map<string, MembershipRecord>;
  users: Map<string, UserRecord>;
  grants: Map<string, GrantRecord>;
  sessions: Map<string, SessionRecord>;
  /**
   * Owner key -> variable name -> value. The project level and each
   * environment are separate owners: the project does not see into its
   * environments and an environment does not inherit the project's, so they
   * cannot share a bucket. See {@link variableOwner}.
   */
  variables: Map<string, Map<string, VariableRecord>>;
  claimChallenges: Map<string, ClaimChallengeRecord>;
  claims: Map<string, ClaimRecord>;
  // Publication order. `nowIso()` is millisecond-resolution and ids are
  // random, so two records minted back to back would tie with nothing to say
  // which came first. Only some server dialects mint time-ordered ids, so
  // this stands in for the id tiebreak rather than reproducing it.
  lastSeq: number;
};

function makeStore(): Store {
  return {
    projects: new Map(),
    schemas: new Map(),
    flowDefinitions: new Map(),
    idps: new Map(),
    applicationRevisions: new Map(),
    releases: new Map(),
    deployments: new Map(),
    policies: new Map(),
    invitations: new Map(),
    personalAccessTokens: new Map(),
    teams: new Map(),
    memberships: new Map(),
    users: new Map(),
    grants: new Map(),
    sessions: new Map(),
    variables: new Map(),
    claimChallenges: new Map(),
    claims: new Map(),
    lastSeq: 0,
  };
}

const CLAIM_CHALLENGE_TTL_MS = 10 * 60 * 1000;

// Mirrors domain.ClaimWindow (internal/domain/claim.go): an unclaimed project
// can only be claimed within 14 days of creation; init and complete both 410
// with proj.claim_window_expired after that, and the already-claimed 409 wins
// over the closed window, matching the server's check order.
const CLAIM_WINDOW_MS = 14 * 24 * 60 * 60 * 1000;
const CLAIM_WINDOW_EXPIRED_MESSAGE =
  "the project was not claimed within 14 days of creation and can no longer be claimed";

function claimWindowClosed(createdAt: string): boolean {
  return Date.now() - new Date(createdAt).getTime() > CLAIM_WINDOW_MS;
}

/**
 * Some of the scopes a person's token can be used with, as the MCP endpoint's
 * metadata lists them: the server lists every one `api.PersonScopes` holds.
 */
const PERSON_SCOPES = [
  "project.read",
  "login_config.read",
  "personal_access_token.create",
  "personal_access_token.read",
  "personal_access_token.delete",
];

/** How every personal access token starts (ADR 095 §4). */
const PERSONAL_ACCESS_TOKEN_PREFIX = "zpat_";

/** The longest a personal access token may live (ADR 095 §3). */
const PERSONAL_ACCESS_TOKEN_MAX_LIFETIME_MS = 90 * 24 * 60 * 60 * 1000;

/**
 * A personal access token as the API answers it: its record, never its token.
 *
 * @param token - The stored token.
 * @returns The wire shape.
 */
function personalAccessTokenResponse(token: PersonalAccessTokenRecord) {
  return {
    id: token.id,
    name: token.name,
    scopes: token.scopes,
    created_at: token.createdAt,
    expires_at: token.expiresAt,
    client_id: token.clientId,
  };
}

/** Extract a bearer token from the Authorization header, or "" when absent. */
function bearerToken(request: Request): string {
  return (request.headers.get("authorization") ?? "").replace(/^Bearer\s+/i, "");
}

/**
 * Build a `flow-definition-response` envelope around a stored body, as
 * specified by `api/openapi/components/flows/flow-definition-response.yaml`.
 * Every read serves this — list included, which is the point of #939.
 * The Go server unconditionally echoes an `audience` (empty `{}` when the
 * stored flow has none — `internal/api/flow_definition.go`); mirror that so
 * consumers exercise the same wire shape the live server produces.
 */
function flowResponse(r: FlowDefinitionRecord): GetFlowDefinition200 {
  return {
    id: r.id,
    project_id: r.projectId,
    flow_definition: {
      audience: {},
      ...serverCanonicalFlow(r.body as Record<string, unknown>),
    } as unknown as GetFlowDefinition200["flow_definition"],
    created_at: r.createdAt,
    updated_at: r.updatedAt,
  } as unknown as GetFlowDefinition200;
}

function defaultHumanUserSchema(): GetSchema200Schema {
  return getDefaultHumanUserSchema();
}

function seedDefaultProjectResources(projectID: string, createdAt: string): void {
  const schemaId = `sch_${shortId()}`;
  const body = defaultHumanUserSchema();
  store.schemas.set(schemaId, {
    id: schemaId,
    projectId: projectID,
    objectType: schemaObjectType(body),
    createdAt,
    seq: ++store.lastSeq,
    body,
  });
  const id = `flowdef_${shortId()}`;
  store.flowDefinitions.set(id, {
    id,
    projectId: projectID,
    createdAt,
    updatedAt: createdAt,
    seq: ++store.lastSeq,
    body: getDefaultLoginFlow() as unknown as Record<string, unknown>,
  });
}

function schemaObjectType(body: GetSchema200Schema): string | undefined {
  const value = (body as unknown as { objectType?: unknown }).objectType;
  return typeof value === "string" ? value : undefined;
}

function schemaKind(body: GetSchema200Schema): string | undefined {
  const value = (body as unknown as { kind?: unknown }).kind;
  return typeof value === "string" ? value : undefined;
}

/**
 * `created_at DESC, id DESC`, the order the server lists in. `seq` stands in
 * for the id tiebreak.
 */
/**
 * Whether a connection passes every filter the query carries. Filters are
 * combined with AND, as the contract states.
 *
 * `slug` and `created_at` are the only filterable fields, and the mock supports
 * the operations the CLI sends. An operation it does not know is reported
 * rather than silently ignored: a filter that does not narrow looks like data
 * that is not there.
 */
function matchesIdpFilters(
  record: IdpConnectionRecord,
  filters: readonly { field: string; operation: string; value?: unknown }[] | undefined,
): boolean {
  for (const filter of filters ?? []) {
    const actual = filter.field === "slug" ? record.slug : record.createdAt;
    const expected = String(filter.value ?? "");
    const ok =
      filter.operation === "equals"
        ? actual === expected
        : filter.operation === "contains"
          ? actual.includes(expected)
          : filter.operation === "greater_than"
            ? actual > expected
            : filter.operation === "less_than"
              ? actual < expected
              : undefined;
    if (ok === undefined) {
      throw new Error(`api-mock: unsupported idp filter operation ${filter.operation}`);
    }
    if (!ok) {
      return false;
    }
  }
  return true;
}

const IDP_FIELD_IMMUTABLE_MESSAGE =
  "identity provider connection: the field is fixed for the life of the connection";

/**
 * The identity fields a revision would change, in the server's order, or empty
 * when none would.
 *
 * `protocol`, `subject_claim` and the field naming the authority decide which
 * provider account a stored subject belongs to, so changing one repoints
 * existing identities rather than reconfiguring them. The server refuses that
 * for the life of the connection, and a mock that accepted it would let the CLI
 * pass a test the real service fails.
 */
function immutableFieldsChanged(
  before: Record<string, unknown>,
  after: Record<string, unknown>,
): string[] {
  const changed: string[] = [];
  if (before.protocol !== undefined && before.protocol !== after.protocol) {
    changed.push("protocol");
  }
  // An absent subject_claim reads as `sub`, as the server resolves it.
  if ((before.subject_claim ?? "sub") !== (after.subject_claim ?? "sub")) {
    changed.push("subject_claim");
  }
  // The authority is the issuer, compared as the server does: exactly.
  const was = before.oidc;
  const now = after.oidc;
  if (isObject(was) && isObject(now) && was.issuer !== undefined && was.issuer !== now.issuer) {
    changed.push("oidc.issuer");
  }
  return changed;
}

type VariableKind = "primary" | "preview";

/** The requested kind, or both. */
function variableKinds(kind?: VariableKind): VariableKind[] {
  return kind === undefined ? ["primary", "preview"] : [kind];
}

/** The store key of one kind of a project's variables. */
function variableOwner(projectId: string, kind: VariableKind): string {
  return `${projectId}/${kind}`;
}

/** The project's variables for the given kinds, keyed by name. */
function variablesResponse(
  variables: Map<string, Map<string, VariableRecord>>,
  projectId: string,
  kinds: VariableKind[],
): Record<string, Record<string, unknown>> {
  const out: Record<string, Record<string, unknown>> = {};
  for (const kind of kinds) {
    for (const [name, held] of variables.get(variableOwner(projectId, kind)) ?? []) {
      // A secret is never returned.
      out[name] = { ...out[name], [kind]: held.secret ? { secret: true } : held.value };
    }
  }
  return out;
}

/** The variables of one kind a deployment freezes, keyed by name. */
function frozenVariables(
  variables: Map<string, Map<string, VariableRecord>>,
  projectId: string,
  kind: VariableKind,
): Record<string, unknown> {
  return Object.fromEntries(
    Object.entries(variablesResponse(variables, projectId, [kind])).map(([name, byKind]) => [
      name,
      byKind[kind],
    ]),
  );
}

/** One connection, in the wire shape every idp endpoint answers with. */
function idpResponse(record: IdpConnectionRecord): Record<string, unknown> {
  return {
    id: record.id,
    revision_id: record.revisionId,
    slug: record.slug,
    definition: record.body,
    created_at: record.createdAt,
    updated_at: record.updatedAt,
  };
}

/** One policy revision, in the wire shape every policy endpoint answers with. */
function policyResponse(
  record: PolicyRecord,
  revision: PolicyRecord["revisions"][number],
): Record<string, unknown> {
  return {
    id: record.id,
    revision_id: revision.revisionId,
    project_id: record.projectId,
    policy: record.name,
    config: revision.config,
    created_at: record.createdAt,
    updated_at: revision.createdAt,
  };
}

/** The newest revision of a policy; a stored policy always has one. */
/**
 * The violation the template's config rule `min_length_not_above_max_length`
 * (internal/policy/templates/password.json) reports.
 */
const MIN_ABOVE_MAX_VIOLATION = {
  config_rule: "min_length_not_above_max_length",
  settings: ["max_length", "min_length"],
};

/**
 * Whether a config breaks the template's config rule, which the server checks
 * on publish and on a release build. A rule the template gains must be added
 * here.
 */
function policyRuleViolated(config: Record<string, unknown>): boolean {
  const { min_length: min, max_length: max } = config;
  return typeof min === "number" && typeof max === "number" && min > max;
}

/**
 * Publish config as the newest revision of the named policy, creating the policy on
 * the first publish. With `reuseUnchanged`, a config equal to the newest
 * revision's reuses it, as a release build does.
 */
function publishPolicyRevision(
  projectId: string,
  name: string,
  config: Record<string, unknown>,
  { reuseUnchanged = false }: { reuseUnchanged?: boolean } = {},
): { record: PolicyRecord; revision: PolicyRecord["revisions"][number] } {
  const existing = [...store.policies.values()].find(
    (record) => record.projectId === projectId && record.name === name,
  );
  if (reuseUnchanged && existing) {
    const newest = newestRevision(existing);
    if (JSON.stringify(sortedKeys(newest.config)) === JSON.stringify(sortedKeys(config))) {
      return { record: existing, revision: newest };
    }
  }
  const now = nowIso();
  const revision = { revisionId: `polrev_${shortId()}`, config, createdAt: now };
  const record: PolicyRecord = existing
    ? { ...existing, revisions: [...existing.revisions, revision] }
    : {
        id: `pol_${shortId()}`,
        projectId,
        name,
        createdAt: now,
        seq: ++store.lastSeq,
        revisions: [revision],
      };
  store.policies.set(record.id, record);
  return { record, revision };
}

const [clientAdmitEvaluateBody, passwordSetEvaluateBody, userCreateEvaluateBody] =
  EvaluatePolicyBody.options;

/**
 * The evaluate body as the server decodes it. The generated schema is not
 * strict (orval's `strict.body: false`), so it would drop an unknown key the
 * server refuses with `req.invalid`: `config`, `input` and `facts` are closed
 * here, per policy, while an extra top-level key is ignored, as on publish.
 */
const EvaluatePolicyStrictBody = z.discriminatedUnion("policy", [
  clientAdmitEvaluateBody.extend({
    config: clientAdmitPolicyFileSchema.shape.config,
    input: z.strictObject(clientAdmitEvaluateBody.shape.input.shape),
  }),
  passwordSetEvaluateBody.extend({
    config: passwordSetPolicyFileSchema.shape.config,
    input: z.strictObject(passwordSetEvaluateBody.shape.input.shape),
    facts: z.strictObject(passwordSetEvaluateBody.shape.facts.unwrap().shape).optional(),
  }),
  userCreateEvaluateBody.extend({
    config: userCreatePolicyFileSchema.shape.config,
    input: z.strictObject(userCreateEvaluateBody.shape.input.shape),
  }),
]);

/**
 * What `POST /policies/evaluate` answers for a sign-up: the server's
 * `UserCreatePolicy.CheckSolved` (internal/service/user_create_policy.go). A
 * challenge the policy names must be the one solved; without one, any is.
 */
function evaluateUserCreate(
  config: { challenge?: string },
  solved: string,
): { allowed: boolean; code?: string } {
  if (config.challenge !== undefined && config.challenge !== solved) {
    return { allowed: false, code: "flow.proof_invalid" };
  }
  return { allowed: true };
}

/**
 * The host a client ID names as the server of its metadata document, or
 * `null` when it is no such URL: the server's `domain.ParseClientDocumentID`.
 * An `https` URL with a path and no credentials or fragment, spelled as a
 * URL parser prints it back, which is what keeps its host in lower case.
 */
function clientDocumentHost(clientId: string): string | null {
  if (!URL.canParse(clientId)) {
    return null;
  }
  const url = new URL(clientId);
  // The server reads the host as the client ID spells it, so a default port
  // spelled out stays part of it. URL drops that port, so the client ID is
  // compared with what URL prints once the port is taken out of it too.
  const authority = /^https:\/\/([^/?#]*)/.exec(clientId)?.[1] ?? "";
  const withoutDefaultPort = authority.endsWith(":443")
    ? clientId.replace(`//${authority}`, `//${authority.slice(0, -":443".length)}`)
    : clientId;
  const canonical =
    url.protocol === "https:" &&
    url.username === "" &&
    url.password === "" &&
    url.hash === "" &&
    !clientId.includes("#") &&
    url.pathname !== "/" &&
    url.href === withoutDefaultPort;
  return canonical ? authority : null;
}

/**
 * What `POST /policies/evaluate` answers for a client that presents a
 * metadata document: the server's `ClientAdmissionPolicy.Check`
 * (internal/service/client_admission_policy.go). Without a list any host is
 * admitted; with one, only a host it names, matched whole. Nothing is
 * fetched.
 */
function evaluateClientAdmit(
  config: { document_hosts?: string[] | undefined },
  clientId: string,
): { allowed: boolean; code?: string } {
  const host = clientDocumentHost(clientId);
  if (host === null) {
    return { allowed: false, code: "clientdoc.invalid" };
  }
  if (config.document_hosts !== undefined && !config.document_hosts.includes(host)) {
    return { allowed: false, code: "clientdoc.not_admitted" };
  }
  return { allowed: true };
}

/** The server's length cap on a password (`domain.MaxPasswordLength`). */
const MAX_PASSWORD_LENGTH = 64;

/**
 * What `POST /policies/evaluate` answers for a password set: the server's
 * `CheckPassword` (internal/service/password_policy.go) on the given config.
 * The empty guard comes first, then the template's rules on the length in
 * code points after NFC, the history only for a user's own set within the
 * cap, and the cap as `max_length`. A rule the template gains must be added
 * here.
 */
function evaluatePasswordSet(
  config: Record<string, unknown>,
  password: string,
  facts: { self_service: boolean; history_matches: boolean[] },
): { allowed: boolean; code?: string; violations?: Record<string, unknown> } {
  const normalized = password.normalize("NFC");
  if (normalized === "") {
    return { allowed: false, code: "user.password_empty" };
  }
  const length = [...normalized].length;
  const { min_length: min, max_length: max, history_depth: depth } = config;
  const violations: Record<string, unknown> = {};
  if (typeof min === "number" && length < min) {
    violations.min_length = min;
  }
  if (typeof max === "number" && length > max) {
    violations.max_length = max;
  }
  if (
    typeof depth === "number" &&
    facts.self_service &&
    length <= MAX_PASSWORD_LENGTH &&
    facts.history_matches.slice(0, depth).some(Boolean)
  ) {
    violations.history_depth = depth;
  }
  if (!("max_length" in violations) && length > MAX_PASSWORD_LENGTH) {
    violations.max_length = MAX_PASSWORD_LENGTH;
  }
  if (Object.keys(violations).length === 0) {
    return { allowed: true };
  }
  return { allowed: false, code: "user.password_policy_violation", violations };
}

/** A shallow copy with its keys in order, so two configs compare by value. */
function sortedKeys(config: Record<string, unknown>): Record<string, unknown> {
  return Object.fromEntries(Object.entries(config).sort(([a], [b]) => a.localeCompare(b)));
}

function newestRevision(record: PolicyRecord): PolicyRecord["revisions"][number] {
  return record.revisions[record.revisions.length - 1] as PolicyRecord["revisions"][number];
}

const POLICY_NOT_FOUND = errorBody("pol.not_found", "policy: not found");

function compareNewestFirst(
  a: { createdAt: string; seq: number },
  b: { createdAt: string; seq: number },
): number {
  if (a.createdAt !== b.createdAt) {
    return a.createdAt < b.createdAt ? 1 : -1;
  }
  return b.seq - a.seq;
}

/**
 * `revisions=latest` keeps the newest revision of each `objectType`. Takes the
 * list already sorted newest-first, so the first record of an `objectType` is
 * the one to keep. A record without an `objectType` is a revision of nothing
 * and is kept rather than grouped — matching the server's anti-join, which
 * cannot correlate a NULL either.
 */
function latestSchemaRevisions(newestFirst: SchemaRecord[]): SchemaRecord[] {
  const seen = new Set<string>();
  return newestFirst.filter((r) => {
    if (r.objectType === undefined) {
      return true;
    }
    if (seen.has(r.objectType)) {
      return false;
    }
    seen.add(r.objectType);
    return true;
  });
}

/**
 * Mirrors the server's `purpose` filter: `purposes` maps each served purpose
 * to its entry step, so a flow serves a purpose when the key is present.
 */
function flowServesPurpose(body: Record<string, unknown>, purpose: string): boolean {
  const purposes = body.purposes;
  return typeof purposes === "object" && purposes !== null && Object.hasOwn(purposes, purpose);
}

/**
 * `revisions=latest` keeps the newest revision of each flow `name`. Takes the
 * list already sorted newest-first, so the first record of a name is the one
 * to keep — matching the server's anti-join on `(project_id, name)`.
 */
function latestFlowRevisions(newestFirst: FlowDefinitionRecord[]): FlowDefinitionRecord[] {
  const seen = new Set<string>();
  return newestFirst.filter((r) => {
    const name = r.body.name;
    if (typeof name !== "string") {
      return true;
    }
    if (seen.has(name)) {
      return false;
    }
    seen.add(name);
    return true;
  });
}

function schemaID(id: string): string {
  try {
    return decodeURIComponent(id);
  } catch {
    return id;
  }
}

let store: Store = makeStore();

/** Reset all in-memory state between tests. */
export function resetPlatformStore(): void {
  store = makeStore();
}

export type PlatformStoreSnapshot = {
  projects: number;
  schemas: number;
  flowDefinitions: number;
  idps: number;
  policies: number;
  claimChallenges: number;
  claims: number;
  projectIds: string[];
  schemaIds: string[];
  flowDefinitionIds: string[];
  /** Connection slugs, which is what schemas and flows reference. */
  idpSlugs: string[];
  /** Release ids, newest first, for a caller that drove the HTTP API. */
  releaseIds: string[];
  /** Release content digests (full `sha256:` form), insertion order. */
  releaseContentHashes: string[];
  /** Deployment ids, newest first. */
  deploymentIds: string[];
  /**
   * Variable names entered at the project, secrets included. Names only: a
   * secret's value is not readable over the API, and a snapshot that returned
   * it would be a way around that.
   */
  variableNames: string[];
  /**
   * Ids of the live challenges. A caller that drove `claim/init` over HTTP
   * (a CLI under test, say) never sees the response body, so this is the only
   * way to learn the id it needs to hand to {@link completeClaimChallenge} or
   * {@link expireClaimChallenge}.
   */
  claimChallengeIds: string[];
};

export function snapshotPlatformStore(): PlatformStoreSnapshot {
  return {
    projects: store.projects.size,
    schemas: store.schemas.size,
    flowDefinitions: store.flowDefinitions.size,
    idps: store.idps.size,
    policies: store.policies.size,
    claimChallenges: store.claimChallenges.size,
    claims: store.claims.size,
    projectIds: [...store.projects.keys()],
    schemaIds: [...store.schemas.keys()],
    flowDefinitionIds: [...store.flowDefinitions.keys()],
    idpSlugs: [...store.idps.values()].map((record) => record.slug),
    releaseIds: [...store.releases.values()]
      .sort((a, b) => b.seq - a.seq)
      .map((release) => release.id),
    releaseContentHashes: [...store.releases.values()].map(
      (release) => `${RELEASE_CONTENT_HASH_PREFIX}${release.contentHash}`,
    ),
    deploymentIds: [...store.deployments.values()]
      .sort((a, b) => b.seq - a.seq)
      .map((deployment) => deployment.id),
    variableNames: [...store.variables.values()].flatMap((owned) => [...owned.keys()]),
    claimChallengeIds: [...store.claimChallenges.keys()],
  };
}

/**
 * Test/server mutators for the claim challenge lifecycle. Exported so the
 * conformance suite can force expiry and the Express `claim/complete` route
 * (which needs the module-scoped session store) can spend a challenge.
 */
export function expireClaimChallenge(challengeId: string): void {
  const challenge = store.claimChallenges.get(challengeId);
  if (challenge) {
    challenge.expiresAt = new Date(Date.now() - 1000).toISOString();
  }
}

/**
 * Marks an invitation accepted, as redeeming its link would: final, and its
 * metadata cleared. The mock serves no accept, so a test arranges it here.
 */
export function acceptInvitation(invitationId: string): void {
  const invitation = store.invitations.get(invitationId);
  if (invitation) {
    invitation.status = "accepted";
    invitation.metadata = null;
    invitation.respondedBy = `user_${shortId()}`;
    invitation.respondedAt = nowIso();
  }
}

/**
 * Marks an invitation declined, as the invitee's decline would: final, and it
 * keeps its metadata. The mock serves no reject, so a test arranges it here.
 */
export function rejectInvitation(invitationId: string): void {
  const invitation = store.invitations.get(invitationId);
  if (invitation) {
    invitation.status = "rejected";
    invitation.respondedBy = `user_${shortId()}`;
    invitation.respondedAt = nowIso();
  }
}

/** Backdates an invitation past its expiry, as 72 hours passing would. */
export function expireInvitation(invitationId: string): void {
  const invitation = store.invitations.get(invitationId);
  if (invitation) {
    invitation.expiresAt = new Date(Date.now() - 1000).toISOString();
  }
}

/**
 * Deactivates a user, as deactivating the team that owns their lifecycle
 * would; the API has no call that does it. The server then refuses to add
 * them to a team (`team.user_not_active`).
 *
 * @param userId - The user to deactivate.
 */
export function deactivateUser(userId: string): void {
  const user = store.users.get(userId);
  if (user) {
    store.users.set(userId, { ...user, status: "deactivated" });
  }
}

/**
 * Makes a team own its own project, as claiming the project would. Its last
 * active member can then not be removed (`proj.last_owner`).
 *
 * @param teamId - The team to make the project's owner.
 */
export function ownProject(teamId: string): void {
  const team = store.teams.get(teamId);
  if (team) {
    store.claims.set(team.projectId, {
      teamId: team.id,
      claimedAt: nowIso(),
      dashboardUrl: `https://dashboard.example.com/teams/${team.id}`,
    });
  }
}

/** Backdates the project past the claim window, for window-expiry tests. */
export function expireClaimWindow(projectId: string): void {
  const project = store.projects.get(projectId);
  if (project) {
    project.createdAt = new Date(Date.now() - CLAIM_WINDOW_MS - 1000).toISOString();
  }
}

export function completeClaimChallenge(
  challengeId: string,
  projectId: string,
): { status: number; body: CompleteProjectClaim200 | ErrorBody } {
  const challenge = store.claimChallenges.get(challengeId);
  if (!challenge || challenge.projectId !== projectId) {
    return {
      status: 404,
      body: errorBody("claim_challenge.not_found", "claim challenge not found"),
    };
  }
  // Fail closed on a challenge without its project, mirroring the server's
  // proj.not_found: a claim must never be minted from an inconsistent store,
  // and letting it through would also bypass the window check below.
  const project = store.projects.get(projectId);
  if (!project) {
    return { status: 404, body: errorBody("proj.not_found", "project not found") };
  }
  // First-claim-wins and single-use, checked before both expiry answers
  // (server order): once the project has a grant — whether from this challenge
  // on an earlier call or from another challenge entirely — completion reports
  // it as already claimed instead of minting a second grant or silently
  // succeeding again. A completed challenge always has the grant, so it lands
  // here, never on the expiry answers below.
  const existing = store.claims.get(projectId);
  if (existing) {
    return {
      status: 409,
      body: errorBody("proj.already_claimed", "the project is already claimed by a team", {
        team_id: existing.teamId,
        dashboard_url: existing.dashboardUrl,
      }),
    };
  }
  // The closed window outranks challenge expiry (server order): both are 410,
  // but only challenge expiry recovers with a fresh init, so a both-expired
  // complete must report the final refusal.
  if (claimWindowClosed(project.createdAt)) {
    return {
      status: 410,
      body: errorBody("proj.claim_window_expired", CLAIM_WINDOW_EXPIRED_MESSAGE),
    };
  }
  if (new Date(challenge.expiresAt).getTime() < Date.now()) {
    return {
      status: 410,
      body: errorBody("proj.claim_expired", "the claim challenge has expired"),
    };
  }

  const teamId = `team-${shortId()}`;
  const claim: ClaimRecord = {
    teamId,
    claimedAt: nowIso(),
    dashboardUrl: `https://dashboard.example.com/teams/${teamId}`,
  };
  store.claims.set(projectId, claim);
  challenge.status = "completed";

  const responseBody: CompleteProjectClaim200 = {
    project_id: projectId,
    team_id: claim.teamId,
    claimed_at: claim.claimedAt,
  };
  const out = CompleteProjectClaimResponse.safeParse(responseBody);
  if (!out.success) {
    return {
      status: 500,
      body: errorBody("internal", "mock response does not conform to spec", {
        issues: out.error.issues,
      }),
    };
  }
  return { status: 200, body: out.data as CompleteProjectClaim200 };
}

// --- releases and deployments ------------------------------------------
// Releases and deployments are stored in their own block so the two features
// do not collide with the rest of the store. The Go handlers are unimplemented
// stubs; the behaviour the CLI drives against lives here.

/** The wire prefix for a release digest. The store keeps the bare hex. */
const RELEASE_CONTENT_HASH_PREFIX = "sha256:";

/**
 * A stable digest over the content a release pins. Faithful enough for the
 * mock: it is a sha256 over a canonical JSON of the sorted entries, so the
 * same content always digests the same way and a re-submission dedupes. It
 * does not reproduce the server's RFC 8785 canonicalisation.
 */
function contentDigest(entries: { kind: string; handle: string; content: unknown }[]): string {
  const sorted = [...entries].sort((a, b) =>
    a.kind === b.kind ? a.handle.localeCompare(b.handle) : a.kind.localeCompare(b.kind),
  );
  const canonical = JSON.stringify({ version: 1, resources: sorted });
  return createHash("sha256").update(canonical).digest("hex");
}

/** The handle a schema, flow definition, branding or OAuth settings declare. */
function bundleResourceHandle(kind: string, resource: Record<string, unknown>): string {
  if (kind === "schema") {
    return typeof resource.objectType === "string" ? resource.objectType : "schema";
  }
  if (kind === "flow_definition") {
    return typeof resource.name === "string" ? resource.name : "flow";
  }
  if (kind === "idp") {
    return typeof resource.slug === "string" ? resource.slug : "idp";
  }
  if (kind === "application") {
    return typeof resource.slug === "string" ? resource.slug : "application";
  }
  if (kind === "policy") {
    return typeof resource.policy === "string" ? resource.policy : "policy";
  }
  return "default";
}

/**
 * Turn a bundle into pinned revisions, materialising each resource into the
 * store the way the server allocates revisions from a bundle: a schema or flow
 * whose content matches the project's newest revision of the same handle reuses
 * it, anything else allocates a new one. This is what makes a deployed schema or
 * flow observable through `schema list` / `flow-definition list`. Branding has
 * no store here, so it keeps a synthesised revision id.
 */
function materializeBundle(
  projectId: string,
  bundle: Record<string, unknown>,
  policyPointers: ReleasePointer[],
): ReleasePointer[] {
  const pointers: ReleasePointer[] = [...policyPointers];
  for (const item of asArray(bundle.schemas)) {
    const resource = isObject(item) ? item : {};
    const handle = bundleResourceHandle("schema", resource);
    const existing = [...store.schemas.values()].find(
      (record) =>
        record.projectId === projectId &&
        record.objectType === handle &&
        JSON.stringify(record.body) === JSON.stringify(resource),
    );
    const id = existing?.id ?? `sch_${shortId()}`;
    if (!existing) {
      store.schemas.set(id, {
        id,
        projectId,
        objectType: handle,
        createdAt: nowIso(),
        seq: ++store.lastSeq,
        body: resource as unknown as GetSchema200Schema,
      });
    }
    pointers.push({ kind: "schema", handle, revision_id: id });
  }
  for (const item of asArray(bundle.flow_definitions)) {
    const resource = isObject(item) ? item : {};
    const handle = bundleResourceHandle("flow_definition", resource);
    const existing = [...store.flowDefinitions.values()].find(
      (record) =>
        record.projectId === projectId &&
        record.body.name === handle &&
        JSON.stringify(record.body) === JSON.stringify(resource),
    );
    const id = existing?.id ?? `flowdef_${shortId()}`;
    if (!existing) {
      const createdAt = nowIso();
      store.flowDefinitions.set(id, {
        id,
        projectId,
        createdAt,
        updatedAt: createdAt,
        seq: ++store.lastSeq,
        body: resource,
      });
    }
    pointers.push({ kind: "flow_definition", handle, revision_id: id });
  }
  // A connection is resolved by its slug, as the service does: an unchanged
  // document reuses the revision it already has, a changed one revises the same
  // connection so everything referencing the slug keeps pointing at it.
  for (const item of asArray(bundle.idps)) {
    const resource = isObject(item) ? item : {};
    const handle = bundleResourceHandle("idp", resource);
    const existing = [...store.idps.values()].find(
      (record) => record.projectId === projectId && record.slug === handle,
    );
    const unchanged =
      existing !== undefined && JSON.stringify(existing.body) === JSON.stringify(resource);
    const now = nowIso();
    const record: IdpConnectionRecord = unchanged
      ? (existing as IdpConnectionRecord)
      : existing
        ? {
            ...existing,
            revisionId: `idprev_${shortId()}`,
            updatedAt: now,
            seq: ++store.lastSeq,
            body: resource,
          }
        : {
            id: `idp_${shortId()}`,
            revisionId: `idprev_${shortId()}`,
            projectId,
            slug: handle,
            createdAt: now,
            updatedAt: now,
            seq: ++store.lastSeq,
            body: resource,
          };
    if (!unchanged) {
      store.idps.set(record.id, record);
    }
    pointers.push({ kind: "idp", handle, revision_id: record.revisionId });
  }
  for (const item of asArray(bundle.applications)) {
    const resource = isObject(item) ? item : {};
    const handle = bundleResourceHandle("application", resource);
    const revisions = [...store.applicationRevisions.values()]
      .filter((record) => record.projectId === projectId && record.slug === handle)
      .sort((a, b) => b.seq - a.seq);
    const newest = revisions[0];
    // Any revision with the same document is reused, the newest match first, as
    // the service does: rebuilding an older bundle keeps its release id.
    const match = revisions.find(
      (record) => JSON.stringify(record.body) === JSON.stringify(resource),
    );
    const now = nowIso();
    const record: ApplicationRevisionRecord = match ?? {
      applicationId: newest?.applicationId ?? `app_${shortId()}`,
      revisionId: `apprev_${shortId()}`,
      projectId,
      slug: handle,
      createdAt: newest?.createdAt ?? now,
      updatedAt: now,
      seq: ++store.lastSeq,
      body: resource,
    };
    if (!match) {
      store.applicationRevisions.set(record.revisionId, record);
    }
    pointers.push({ kind: "application", handle, revision_id: record.revisionId });
  }
  for (const item of isObject(bundle.branding) ? [bundle.branding] : []) {
    const resource = item;
    pointers.push({
      kind: "branding",
      handle: bundleResourceHandle("branding", resource),
      revision_id: `branding_${shortId()}`,
    });
  }
  if (isObject(bundle.oauth)) {
    pointers.push({
      kind: "oauth",
      handle: bundleResourceHandle("oauth", bundle.oauth),
      revision_id: `oauthset_${shortId()}`,
    });
  }
  return pointers;
}

/**
 * Every connection in the bundle that would change a field fixed for the life
 * of the connection, as the server reports it under `rel.invalid`: the fields
 * sit in the resource's own `details`, where the CLI's hint reads them.
 */
function bundleIdpFailures(
  projectId: string,
  bundle: Record<string, unknown>,
): Record<string, unknown>[] {
  const failures: Record<string, unknown>[] = [];
  asArray(bundle.idps).forEach((item, index) => {
    const resource = isObject(item) ? item : {};
    const slug = bundleResourceHandle("idp", resource);
    const existing = [...store.idps.values()].find(
      (record) => record.projectId === projectId && record.slug === slug,
    );
    // An oidc block names no endpoint or every one it needs; the server
    // refuses anything in between before it looks the slug up.
    const missing = missingEndpoints(resource.oidc);
    if (missing.length > 0) {
      failures.push({
        kind: "idp",
        index,
        handle: slug,
        code: "idp.endpoints_partial",
        message: "identity provider connection: the endpoints are partially set",
        details: { details: { missing } },
      });
      return;
    }
    const fields = existing === undefined ? [] : immutableFieldsChanged(existing.body, resource);
    if (fields.length > 0) {
      failures.push({
        kind: "idp",
        index,
        handle: slug,
        code: "idp.field_immutable",
        message: IDP_FIELD_IMMUTABLE_MESSAGE,
        details: { details: { fields } },
      });
    }
  });
  return failures;
}

/**
 * Publish a bundle's policies the way the service does inside a build, before
 * the release is looked up: an unchanged config reuses the operation's newest
 * revision, any other adds one. They run first because the revision a policy
 * gets decides the release's content, as it does on the server: going back to
 * an earlier config adds a revision and so builds a new release.
 */
function publishBundlePolicies(
  projectId: string,
  bundle: Record<string, unknown>,
): ReleasePointer[] {
  return asArray(bundle.policies).map((item) => {
    const resource = isObject(item) ? item : {};
    const handle = bundleResourceHandle("policy", resource);
    const config = isObject(resource.config) ? resource.config : {};
    const { revision } = publishPolicyRevision(projectId, handle, config, { reuseUnchanged: true });
    return { kind: "policy", handle, revision_id: revision.revisionId };
  });
}

/**
 * The `details.resources` entries a bundle's policies earn: a config the
 * template's rule refuses (`pol.invalid`), and both of two policies for one
 * operation (`rel.invalid`).
 */
function bundlePolicyFailures(bundle: Record<string, unknown>): Record<string, unknown>[] {
  const failures: Record<string, unknown>[] = [];
  const seen = new Map<string, number>();
  asArray(bundle.policies).forEach((item, index) => {
    const resource = isObject(item) ? item : {};
    const handle = bundleResourceHandle("policy", resource);
    const earlier = seen.get(handle);
    if (earlier !== undefined) {
      for (const at of [earlier, index]) {
        failures.push({
          kind: "policy",
          index: at,
          handle,
          code: "rel.invalid",
          message: `policy "${handle}" appears twice`,
        });
      }
      return;
    }
    seen.set(handle, index);
    if (policyRuleViolated(isObject(resource.config) ? resource.config : {})) {
      failures.push({
        kind: "policy",
        index,
        handle,
        code: "pol.invalid",
        message: "policy: invalid",
        details: { details: { violations: [MIN_ABOVE_MAX_VIOLATION] } },
      });
    }
  });
  return failures;
}

/** The array at a bundle field, or an empty one when the field is absent. */
function asArray(value: unknown): unknown[] {
  return Array.isArray(value) ? value : [];
}

/** The project's primary origins, as exact URLs, sorted. */
function primaryOrigins(project: ProjectRecord): string[] {
  return project.origins
    .filter((origin) => origin.kind === "primary")
    .map((origin) => origin.pattern)
    .sort();
}

/**
 * Which origins a deployment went to: a preview target carries an expiry, a
 * primary one never does, and the two cannot be mixed in one deployment.
 */
function deploymentKind(deployment: DeploymentRecord): "primary" | "preview" {
  return deployment.targets.some((target) => target.expiresAt !== null) ? "preview" : "primary";
}

/**
 * The deployments of a project, newest first.
 *
 * @param projectId - The project.
 * @returns Its deployments ordered by sequence, newest first.
 */
function projectDeployments(projectId: string): DeploymentRecord[] {
  return [...store.deployments.values()]
    .filter((deployment) => {
      return deployment.projectId === projectId;
    })
    .sort((a, b) => {
      return b.seq - a.seq;
    });
}

/**
 * The newest primary deployment among deployments ordered newest first.
 *
 * @param deployments - A project's deployments, newest first.
 * @returns The newest one that went to the primary origins, if any.
 */
function firstPrimary(deployments: readonly DeploymentRecord[]): DeploymentRecord | undefined {
  return deployments.find((deployment) => {
    return deploymentKind(deployment) === "primary";
  });
}

/**
 * The project's newest primary deployment, what a deploy or rollback replaces.
 *
 * @param projectId - The project.
 * @returns Its newest deployment that went to the primary origins, if any.
 */
function newestPrimaryDeployment(projectId: string): DeploymentRecord | undefined {
  return firstPrimary(projectDeployments(projectId));
}

/** The release live on the project's primary origins, and the deployment that made it live. */
function liveLoginConfig(
  projectId: string,
): { release: ReleaseRecord; deployment: DeploymentRecord } | undefined {
  const deployment = newestPrimaryDeployment(projectId);
  const release = deployment ? store.releases.get(deployment.releaseId) : undefined;
  return deployment && release ? { release, deployment } : undefined;
}

/** A login config as getLoginConfig and applyLoginConfig answer it. */
function loginConfigResponse(
  project: ProjectRecord,
  release: ReleaseRecord,
  deployment: DeploymentRecord,
): Record<string, unknown> {
  return {
    project_id: project.id,
    version: release.id,
    applied_at: deployment.deployedAt,
    ...(release.message === null ? {} : { message: release.message }),
    origins: deployment.targets.map((target) => target.origin),
    resources: release.pointers.map((pointer) => ({
      kind: pointer.kind,
      handle: pointer.handle,
      revision_id: pointer.revision_id,
    })),
  };
}

/** An invitation's status on read: a pending one past its expiry is `expired`. */
function invitationStatus(
  invitation: InvitationRecord,
): "pending" | "accepted" | "rejected" | "expired" {
  return invitation.status === "pending" && Date.parse(invitation.expiresAt) <= Date.now()
    ? "expired"
    : invitation.status;
}

/** An invitation as every read answers it, without the link. */
function invitationResponse(invitation: InvitationRecord): Record<string, unknown> {
  return {
    id: invitation.id,
    project_id: invitation.projectId,
    type: "project_member",
    project_member: { relation: invitation.relation },
    metadata: invitation.metadata,
    status: invitationStatus(invitation),
    created_by: null,
    created_by_type: "service",
    created_at: invitation.createdAt,
    expires_at: invitation.expiresAt,
    journey_id: invitation.journeyId,
    responded_by: invitation.respondedBy,
    responded_at: invitation.respondedAt,
  };
}

/** The project's invitation `id`, if it holds one. */
function projectInvitation(projectId: string, id: string): InvitationRecord | undefined {
  const invitation = store.invitations.get(id);
  return invitation?.projectId === projectId ? invitation : undefined;
}

/**
 * A team as every read answers it.
 *
 * @param team - The stored team.
 * @returns The team's wire shape.
 */
function teamResponse(team: TeamRecord): Record<string, unknown> {
  return {
    id: team.id,
    name: team.name,
    status: team.status,
    created_at: team.createdAt,
    updated_at: team.updatedAt,
  };
}

/**
 * A user as every read answers it, its `email` as the identifier the default
 * schema designates.
 *
 * @param user - The stored user.
 * @returns The user's wire shape.
 */
function userResponse(user: UserRecord): Record<string, unknown> {
  const email = user.attributes.email;
  return {
    id: user.id,
    schema: user.schema,
    attributes: user.attributes,
    ...(typeof email === "string" ? { identifier: email, identifier_property: "email" } : {}),
    metadata: {
      created_at: user.createdAt,
      updated_at: user.createdAt,
      status: user.status,
      lifecycle_owner_team_id: null,
    },
  };
}

/**
 * A grant as every read answers it, its principal a ref: a user's id, or a team's id and name.
 *
 * @param grant - The stored grant.
 * @returns The grant's wire shape.
 */
function grantResponse(grant: GrantRecord): Record<string, unknown> {
  return {
    id: grant.id,
    project_id: grant.projectId,
    object_type: "project",
    relation: grant.relation,
    created_at: grant.createdAt,
    expires_at: grant.expiresAt,
    ...("user_id" in grant.principal
      ? { user: grant.principal }
      : {
          team: {
            ...grant.principal,
            ...(store.teams.has(grant.principal.team_id)
              ? { name: store.teams.get(grant.principal.team_id)?.name }
              : {}),
          },
        }),
  };
}

/** One criterion of a query body's `filter`. */
type QueryFilter = {
  field: string;
  operation: string;
  value?: string | number | boolean | null;
};

/**
 * Whether a stored value passes one filter, with the operations the contract
 * defines: `equals` is exact, `contains` and `starts_with` fold case, and the
 * ordering operations compare text, which orders RFC3339 timestamps.
 *
 * @param actual - The stored value, or null when the record has none.
 * @param filter - The criterion, already checked by `filterRefusal`; a null value matches a missing one.
 * @param rule - The field's rule, when it says `equals` folds case too.
 * @returns Whether the record passes.
 */
function passesFilter(actual: string | null, filter: QueryFilter, rule?: FilterRule): boolean {
  if (filter.value === null) {
    return actual === null;
  }
  const expected = String(filter.value);
  if (filter.operation === "not_equals") {
    return actual !== expected;
  }
  if (actual === null) {
    return filter.operation === "not_contains";
  }
  const folded = actual.toLowerCase();
  const wanted = expected.toLowerCase();
  switch (filter.operation) {
    case "equals":
      return rule?.foldsCase === true ? folded === wanted : actual === expected;
    case "contains":
      return folded.includes(wanted);
    case "not_contains":
      return !folded.includes(wanted);
    case "starts_with":
      return folded.startsWith(wanted);
    case "less_than":
      return actual < expected;
    case "less_than_or_equal":
      return actual <= expected;
    case "greater_than":
      return actual > expected;
    default:
      return actual >= expected;
  }
}

/** What a list accepts on one filter field. */
type FilterRule = {
  allowed: readonly string[];
  unimplemented?: readonly string[];
  once?: boolean;
  nullable?: boolean;
  values?: readonly string[];
  /** Whether `equals` folds case, as the contract states of a team's `name`. */
  foldsCase?: boolean;
};

/** Every operation, for a field the server answers them all on. */
const ALL_OPERATIONS = [
  "equals",
  "not_equals",
  "contains",
  "not_contains",
  "starts_with",
  "less_than",
  "less_than_or_equal",
  "greater_than",
  "greater_than_or_equal",
] as const;

/**
 * What the user list accepts: `identifier` only `starts_with` and `team_id`
 * only `equals`, each once, as the contract states.
 */
const USER_FILTER_RULES: Readonly<Record<string, FilterRule>> = {
  created_at: { allowed: ALL_OPERATIONS },
  id: { allowed: ALL_OPERATIONS },
  identifier: { allowed: ["starts_with"], once: true },
  schema: { allowed: ALL_OPERATIONS },
  schema_object_type: { allowed: ALL_OPERATIONS },
  status: { allowed: ALL_OPERATIONS },
  team_id: { allowed: ["equals"], once: true },
  lifecycle_owner_team_id: { allowed: ALL_OPERATIONS },
};

/** A timestamp filter, as `internal/service/list.go` compares one. */
const TIMESTAMP_RULE: FilterRule = {
  allowed: ["equals", "less_than", "greater_than", "greater_than_or_equal"],
  unimplemented: ["not_equals", "less_than_or_equal"],
};

/** A text filter, as `internal/service/list.go` matches one. */
const TEXT_RULE: FilterRule = {
  allowed: ["equals", "contains"],
  unimplemented: ["not_equals", "not_contains"],
};

/** What the grant list accepts, as `internal/service/grant.go` builds its filters. */
const GRANT_FILTER_RULES: Readonly<Record<string, FilterRule>> = {
  created_at: TIMESTAMP_RULE,
  expires_at: { ...TIMESTAMP_RULE, nullable: true },
  user_id: TEXT_RULE,
  team_id: TEXT_RULE,
  relation: {
    allowed: ["equals"],
    unimplemented: ["not_equals", "contains", "not_contains"],
    values: ["viewer", "editor", "admin"],
  },
};

/**
 * What the team list accepts, as `internal/service/team.go` builds its filters:
 * `created_at` as a timestamp, `name` as text whose `equals` folds case, and
 * `status` by `equals` on its two values.
 */
const TEAM_FILTER_RULES: Readonly<Record<string, FilterRule>> = {
  created_at: TIMESTAMP_RULE,
  name: { ...TEXT_RULE, foldsCase: true },
  status: {
    allowed: ["equals"],
    unimplemented: ["not_equals"],
    values: ["active", "deactivated"],
  },
};

/**
 * Why a query's filters are refused, as the server refuses them: an operation
 * it has not built yet answers 501 `not_implemented`, and a value that is not
 * text, an operation the field does not take, a value outside the field's set
 * or a field given twice that may be given once answers 400 `req.invalid`. A
 * null value is taken only with `equals`, on a field that may be null.
 *
 * @param filters - The query's criteria.
 * @param rules - What the list accepts on each field.
 * @returns The refusal, or undefined when every filter is allowed.
 */
function filterRefusal(
  filters: readonly QueryFilter[] | undefined,
  rules: Readonly<Record<string, FilterRule>>,
): HttpResponse<ErrorBody> | undefined {
  for (const filter of filters ?? []) {
    const rule = rules[filter.field];
    const nullAllowed = rule?.nullable === true && filter.operation === "equals";
    const badValue =
      (filter.value === null ? !nullAllowed : typeof filter.value !== "string") ||
      (rule?.values !== undefined && !rule.values.includes(String(filter.value)));
    const repeated =
      rule?.once === true &&
      (filters ?? []).filter((other) => {
        return other.field === filter.field;
      }).length > 1;
    if (rule === undefined || badValue || repeated) {
      return HttpResponse.json(errorBody("req.invalid", `invalid filter on ${filter.field}`), {
        status: 400,
      });
    }
    if (rule.unimplemented?.includes(filter.operation) && filter.value !== null) {
      return HttpResponse.json(
        errorBody("not_implemented", `operation ${filter.operation} is not supported`),
        { status: 501 },
      );
    }
    if (!rule.allowed.includes(filter.operation)) {
      return HttpResponse.json(errorBody("req.invalid", `invalid filter on ${filter.field}`), {
        status: 400,
      });
    }
  }
  return undefined;
}

/**
 * A user's value for a filter or sort field, as the server reads it. The mock
 * keeps no lifecycle owners, so `lifecycle_owner_team_id` reads as null and
 * matches no `equals`; `team_id` is read where users are queried.
 *
 * @param user - The user.
 * @param field - The filter or sort field.
 * @returns The value, or null when the user has none.
 */
function userField(user: UserRecord, field: string): string | null {
  switch (field) {
    case "created_at":
      return user.createdAt;
    case "id":
      return user.id;
    case "identifier":
      return identifierOf(user) ?? null;
    case "schema":
      return user.schema;
    case "schema_object_type":
      return store.schemas.get(user.schema)?.objectType ?? "";
    case "status":
      return user.status;
    default:
      return null;
  }
}

/**
 * A team's value for a filter or sort field.
 *
 * @param team - The team.
 * @param field - The filter or sort field.
 * @returns The value.
 */
function teamField(team: TeamRecord, field: string): string {
  switch (field) {
    case "created_at":
      return team.createdAt;
    case "name":
      return team.name;
    default:
      return team.status;
  }
}

/**
 * Whether a user leaving a team, or every team, leaves a project with no
 * owner, as `ensureProjectOwnerRemains` in `internal/service` refuses it: the
 * user is the one active member, who is an active user, of a team that owns
 * a project.
 *
 * @param userId - The user who leaves.
 * @param teamId - The one team they leave, or undefined when they leave every team.
 * @returns Whether a project would be left without an owner.
 */
function leavesNoOwner(userId: string, teamId?: string): boolean {
  return [...store.claims.values()].some((claim) => {
    if (teamId !== undefined && claim.teamId !== teamId) {
      return false;
    }
    const active = [...store.memberships.values()].filter((membership) => {
      return (
        membership.teamId === claim.teamId &&
        membership.status === "active" &&
        store.users.get(membership.userId)?.status === "active"
      );
    });
    return active.length === 1 && active[0]?.userId === userId;
  });
}

/** How many of a user's teams a query embeds before it marks the list truncated. */
const EMBEDDED_TEAMS = 10;

/**
 * The key a membership is kept under: its team and its user.
 *
 * @param teamId - The team.
 * @param userId - The user.
 * @returns The key.
 */
function membershipKey(teamId: string, userId: string): string {
  return `${teamId}/${userId}`;
}

/**
 * A grant's value for a filter or sort field.
 *
 * @param grant - The grant.
 * @param field - The filter or sort field.
 * @returns The value, or null when the grant has none.
 */
function grantField(grant: GrantRecord, field: string): string | null {
  switch (field) {
    case "created_at":
      return grant.createdAt;
    case "expires_at":
      return grant.expiresAt;
    case "id":
      return grant.id;
    case "relation":
      return grant.relation;
    case "user_id":
      return "user_id" in grant.principal ? grant.principal.user_id : null;
    default:
      return "team_id" in grant.principal ? grant.principal.team_id : null;
  }
}

/**
 * Orders two values of a sort field, a missing value first.
 *
 * @param a - The first value.
 * @param b - The second value.
 * @returns Negative, zero or positive, as `Array.prototype.sort` wants.
 */
function compareNullable(a: string | null, b: string | null): number {
  return (a ?? "").localeCompare(b ?? "");
}

/**
 * A grant with its principal expanded: `schema`, `attributes` and `metadata`
 * on a user, `status`, `created_at` and `updated_at` on a team. A principal
 * that cannot be loaded stays a bare ref.
 *
 * @param grant - The grant.
 * @returns The grant as an expanded read answers it.
 */
function expandedGrantResponse(grant: GrantRecord): Record<string, unknown> {
  const base = grantResponse(grant);
  if ("user_id" in grant.principal) {
    const user = store.users.get(grant.principal.user_id);
    if (user === undefined) {
      return base;
    }
    const { schema, attributes, metadata } = userResponse(user);
    return { ...base, user: { ...grant.principal, schema, attributes, metadata } };
  }
  const team = store.teams.get(grant.principal.team_id);
  if (team === undefined) {
    return base;
  }
  const { status, created_at, updated_at } = teamResponse(team);
  return { ...base, team: { ...grant.principal, status, created_at, updated_at } };
}

/**
 * A session as every read answers it: anonymous, so still building, with no
 * user and no factors.
 *
 * @param session - The stored session.
 * @returns The session's wire shape.
 */
function sessionResponse(session: SessionRecord): Record<string, unknown> {
  return {
    session_id: session.id,
    project_id: session.projectId,
    state: "building",
    user_id: null,
    factors: [],
    created_at: session.createdAt,
    expires_at: session.expiresAt,
  };
}

/**
 * The project whose secret the request carries as its bearer, the way the
 * server scopes a team or a user read by id alone.
 *
 * @param request - The request.
 * @returns The project's id, or undefined when the bearer names none.
 */
function bearerProjectId(request: Request): string | undefined {
  const token = bearerToken(request);
  return [...store.projects.values()].find((project) => {
    return token !== "" && project.projectSecret === token;
  })?.id;
}

/**
 * Why a request on `projectId` is refused before its body is read: the bearer
 * is not that project's secret (401). An operation that declares its own code
 * for a project that does not exist answers that with 404 first; one that
 * declares none answers 401, since no secret can name a missing project.
 *
 * @param request - The request.
 * @param projectId - The project the request names.
 * @param projectNotFound - The operation's own code for a missing project, if it declares one.
 * @returns The refusal, or undefined when the request may go on.
 */
function projectRefusal(
  request: Request,
  projectId: string,
  projectNotFound?: string,
): HttpResponse<ErrorBody> | undefined {
  if (projectNotFound !== undefined && !store.projects.has(projectId)) {
    return HttpResponse.json(errorBody(projectNotFound, "project not found"), { status: 404 });
  }
  if (bearerProjectId(request) !== projectId) {
    return HttpResponse.json(errorBody("auth.unauthorized", "missing or invalid credentials"), {
      status: 401,
    });
  }
  return undefined;
}

/**
 * A user's identifier: its `email`, which the default schema designates.
 *
 * @param user - The user.
 * @returns The identifier, or undefined when the user has none.
 */
function identifierOf(user: UserRecord): string | undefined {
  const email = user.attributes.email;
  return typeof email === "string" ? email.toLowerCase() : undefined;
}

export function setupPlatformHandlers() {
  return [
    http.post("*/projects", async ({ request }) => {
      const raw = await readJson(request);
      if (raw === null) {
        return HttpResponse.json(INVALID_JSON, { status: 400 });
      }
      const body = parse(CreateProjectBody, raw);
      if (!body.ok) {
        return body.response;
      }

      const id = `proj-${shortId()}`;
      const createdAt = nowIso();
      const project: ProjectRecord = {
        id,
        name: body.data.name,
        projectSecret: `sk_proj_${id.replaceAll("-", "")}_full`,
        previewSecret: `sk_proj_${id.replaceAll("-", "")}_preview`,
        origins: body.data.origins ?? [],
        createdAt,
        updatedAt: createdAt,
      };
      store.projects.set(id, project);
      if (body.data.seed_defaults ?? true) {
        seedDefaultProjectResources(project.id, createdAt);
      }
      const responseBody: CreateProject201 = {
        id: project.id,
        name: project.name,
        project_secret: project.projectSecret,
        preview_secret: project.previewSecret,
        origins: project.origins,
        created_at: project.createdAt,
      };
      return HttpResponse.json(responseBody, { status: 201 });
    }),

    http.get("*/projects/:project_id", ({ params }) => {
      const path = parse(GetProjectParams, params);
      if (!path.ok) {
        return path.response;
      }

      const project = store.projects.get(path.data.project_id);
      if (!project) {
        return HttpResponse.json(errorBody("proj.not_found", "resource not found"), {
          status: 404,
        });
      }
      const responseBody: GetProject200 = {
        id: project.id,
        name: project.name,
        origins: project.origins,
        created_at: project.createdAt,
        updated_at: project.updatedAt,
        // The claim's team owns the project, as the server's owning-team
        // assignment does; null until the project is claimed.
        owning_team_id: store.claims.get(project.id)?.teamId ?? null,
        claim: projectClaim(project.createdAt, store.claims.has(project.id)),
      };
      const out = parseOut(GetProjectResponse, responseBody);
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    // POST /projects/:project_id/origins/remove — drop one pattern. Missing
    // project is 404; removing an already-absent pattern is idempotent 204.
    http.post("*/projects/:project_id/origins/remove", async ({ params, request }) => {
      const path = parse(RemoveProjectOriginParams, params);
      if (!path.ok) {
        return path.response;
      }
      const raw = await readJson(request);
      if (raw === null) {
        return HttpResponse.json(INVALID_JSON, { status: 400 });
      }
      const body = parse(RemoveProjectOriginBody, raw);
      if (!body.ok) {
        return body.response;
      }

      const project = store.projects.get(path.data.project_id);
      if (!project) {
        return HttpResponse.json(errorBody("origin.not_found", "origin: not found"), {
          status: 404,
        });
      }

      const next = project.origins.filter((o) => o.pattern !== body.data.pattern);
      if (next.length !== project.origins.length) {
        project.origins = next;
        project.updatedAt = nowIso();
      }
      return new HttpResponse(null, { status: 204 });
    }),

    // POST /projects/:project_id/origins — add one {pattern, kind}. Same
    // pattern+kind is idempotent 201; same pattern with a different kind is
    // origin.kind_conflict. No check/warning field on the response.
    http.post("*/projects/:project_id/origins", async ({ params, request }) => {
      const path = parse(AddProjectOriginParams, params);
      if (!path.ok) {
        return path.response;
      }
      const raw = await readJson(request);
      if (raw === null) {
        return HttpResponse.json(INVALID_JSON, { status: 400 });
      }
      const body = parse(AddProjectOriginBody, raw);
      if (!body.ok) {
        return body.response;
      }

      const project = store.projects.get(path.data.project_id);
      if (!project) {
        return HttpResponse.json(errorBody("origin.not_found", "origin: not found"), {
          status: 404,
        });
      }

      const existing = project.origins.find((o) => o.pattern === body.data.pattern);
      if (existing && existing.kind !== body.data.kind) {
        return HttpResponse.json(
          errorBody(
            "origin.kind_conflict",
            "origin: the pattern is already stored with a different kind",
          ),
          { status: 409 },
        );
      }

      const origin: CreateProject201OriginsItem = {
        pattern: body.data.pattern,
        kind: body.data.kind,
      };
      if (!existing) {
        project.origins = [...project.origins, origin];
        project.updatedAt = nowIso();
      }

      const responseBody: AddProjectOrigin201 = existing ?? origin;
      const out = parseOut(AddProjectOriginResponse, responseBody);
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data, { status: 201 });
    }),

    // --- login config ----------------------------------------------------
    // The login config is the release live on the project's primary origins.
    // applyLoginConfig builds one from the live config with the change made
    // and serves it at once: there is no build or deploy step.

    http.get("*/login_config", ({ request }) => {
      const query = parse(GetLoginConfigQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const project = store.projects.get(query.data.project_id);
      if (!project) {
        return HttpResponse.json(errorBody("rel.not_found", "release: not found"), {
          status: 404,
        });
      }
      const live = liveLoginConfig(project.id);
      if (!live) {
        return HttpResponse.json(
          errorBody(
            "rel.no_default",
            "the project has no login config yet: apply one with applyLoginConfig",
          ),
          { status: 409 },
        );
      }
      return HttpResponse.json(loginConfigResponse(project, live.release, live.deployment));
    }),

    http.put("*/login_config", async ({ request }) => {
      const query = parse(ApplyLoginConfigQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const raw = await readJson(request);
      if (raw === null) {
        return HttpResponse.json(INVALID_JSON, { status: 400 });
      }
      const body = parse(applyLoginConfigRequestSchema, raw);
      if (!body.ok) {
        return body.response;
      }
      const project = store.projects.get(query.data.project_id);
      if (!project) {
        return HttpResponse.json(errorBody("rel.project_not_found", "release: project not found"), {
          status: 404,
        });
      }
      const data = body.data as Record<string, unknown>;
      const bundle = isObject(data.set) ? data.set : {};
      // Every refused resource is reported at once, and nothing is written.
      const refused = [...bundleIdpFailures(project.id, bundle), ...bundlePolicyFailures(bundle)];
      if (refused.length > 0) {
        return HttpResponse.json(
          errorBody("rel.invalid", "release: the bundle has invalid resources", {
            resources: refused,
          }),
          { status: 400 },
        );
      }
      const live = liveLoginConfig(project.id);
      if (typeof data.expected_version === "string" && data.expected_version !== live?.release.id) {
        return HttpResponse.json(
          errorBody("rel.login_config_conflict", "login config: the live version changed"),
          { status: 409 },
        );
      }
      const key = (pointer: { kind: string; handle: string }) =>
        `${pointer.kind}:${pointer.handle}`;
      const livePointers = live?.release.pointers ?? [];
      const removed = asArray(data.remove).filter(isObject) as { kind: string; handle: string }[];
      for (const item of removed) {
        if (!livePointers.some((pointer) => key(pointer) === key(item))) {
          return HttpResponse.json(
            errorBody(
              "rel.invalid",
              `login config: remove: the live login config has no ${item.kind} "${item.handle}"`,
            ),
            { status: 400 },
          );
        }
      }
      const changed = materializeBundle(
        project.id,
        bundle,
        publishBundlePolicies(project.id, bundle),
      );
      const replaced = new Set([...changed, ...removed].map(key));
      const pointers = [
        ...livePointers.filter((pointer) => !replaced.has(key(pointer))),
        ...changed,
      ];
      if (pointers.length === 0) {
        return HttpResponse.json(
          errorBody("rel.invalid", "login config: a login config holds at least one resource"),
          { status: 400 },
        );
      }
      const message = typeof data.message === "string" ? data.message : null;
      const release: ReleaseRecord = {
        id: `rel_${shortId()}`,
        projectId: project.id,
        contentHash: contentDigest(
          pointers.map((pointer) => ({
            kind: pointer.kind,
            handle: pointer.handle,
            content: pointer.revision_id,
          })),
        ),
        pointers,
        message,
        gitSha: null,
        gitDirty: false,
        createdAt: nowIso(),
        revokedAt: null,
        seq: ++store.lastSeq,
      };
      store.releases.set(release.id, release);
      const deployment: DeploymentRecord = {
        id: `dep_${shortId()}`,
        projectId: project.id,
        releaseId: release.id,
        targets: primaryOrigins(project).map((origin) => ({ origin, expiresAt: null })),
        reason: "deploy",
        message,
        rollbackTo: null,
        deployedAt: release.createdAt,
        seq: ++store.lastSeq,
        variables: frozenVariables(store.variables, project.id, "primary"),
      };
      store.deployments.set(deployment.id, deployment);
      return HttpResponse.json(loginConfigResponse(project, release, deployment));
    }),

    // POST /projects/:project_id/claim/init — mint a claim challenge. Auth
    // mirrors the real server: the project secret is the bearer (as in GET
    // /users). First-claim-wins is a 409 derived from the existing claim.
    http.post("*/projects/:project_id/claim/init", ({ params, request }) => {
      const path = parse(CreateProjectClaimParams, params);
      if (!path.ok) {
        return path.response;
      }
      const token = bearerToken(request);
      const authed = [...store.projects.values()].find((p) => p.projectSecret === token);
      if (!authed) {
        return HttpResponse.json(errorBody("auth.unauthorized", "missing or invalid credentials"), {
          status: 401,
        });
      }
      // The project secret is project-scoped: it may only initiate a claim for
      // its own project. A secret belonging to a different project cannot reach
      // this project, so it is treated as not found rather than authorized.
      if (authed.id !== path.data.project_id) {
        return HttpResponse.json(errorBody("proj.not_found", "project not found"), { status: 404 });
      }
      const project = authed;
      const claim = store.claims.get(project.id);
      if (claim) {
        return HttpResponse.json(
          errorBody("proj.already_claimed", "the project is already claimed by a team", {
            team_id: claim.teamId,
            dashboard_url: claim.dashboardUrl,
          }),
          { status: 409 },
        );
      }

      if (claimWindowClosed(project.createdAt)) {
        return HttpResponse.json(
          errorBody("proj.claim_window_expired", CLAIM_WINDOW_EXPIRED_MESSAGE),
          { status: 410 },
        );
      }

      const id = challengeId();
      const expiresAt = new Date(Date.now() + CLAIM_CHALLENGE_TTL_MS).toISOString();
      store.claimChallenges.set(id, {
        challengeId: id,
        projectId: project.id,
        initiatingSecret: token,
        status: "pending",
        expiresAt,
      });
      const responseBody: CreateProjectClaim201 = {
        claim_url: `${new URL(request.url).origin}/claim/${id}`,
        challenge_id: id,
        expires_at: expiresAt,
      };
      return HttpResponse.json(responseBody, { status: 201 });
    }),

    // GET /projects/:project_id/claim/status — poll a challenge. The bearer
    // must be a valid project secret (401 otherwise) and specifically the one
    // that initiated the challenge (403 otherwise). Outbound-validated like
    // GET /projects/:id so the mock cannot lie about its own output.
    http.get("*/projects/:project_id/claim/status", ({ params, request }) => {
      const path = parse(GetProjectClaimStatusParams, params);
      if (!path.ok) {
        return path.response;
      }
      const query = parse(GetProjectClaimStatusQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }

      // A missing, malformed, or unknown bearer is unauthenticated (401),
      // distinct from a valid secret that simply did not initiate this
      // challenge (403 below).
      const token = bearerToken(request);
      const authed = [...store.projects.values()].find((p) => p.projectSecret === token);
      if (!authed) {
        return HttpResponse.json(errorBody("auth.unauthorized", "missing or invalid credentials"), {
          status: 401,
        });
      }

      const challenge = store.claimChallenges.get(query.data.challenge_id);
      if (!challenge || challenge.projectId !== path.data.project_id) {
        return HttpResponse.json(
          errorBody("claim_challenge.not_found", "claim challenge not found"),
          {
            status: 404,
          },
        );
      }
      if (challenge.initiatingSecret !== token) {
        return HttpResponse.json(
          errorBody(
            "proj.permission_denied",
            "the presented project secret did not initiate this challenge",
          ),
          { status: 403 },
        );
      }
      // The grant, not the polled challenge, is the claim source of truth
      // (server order): a project claimed through any challenge reports
      // completed with its owning team, surviving challenge expiry and the
      // closed window alike. `authed` initiated this challenge (403 above),
      // so it is the challenge's own project.
      const claim = store.claims.get(challenge.projectId);
      let responseBody: GetProjectClaimStatus200;
      if (claim) {
        responseBody = {
          status: "completed",
          team_id: claim.teamId,
          claimed_at: claim.claimedAt,
          dashboard_url: claim.dashboardUrl,
        };
        const completedOut = parseOut(GetProjectClaimStatusResponse, responseBody);
        if (!completedOut.ok) {
          return completedOut.response;
        }
        return HttpResponse.json(completedOut.data);
      }
      // The closed claim window outranks challenge expiry for a pending
      // challenge: both are 410, but only challenge expiry recovers with a
      // fresh init, so the poller must learn the final refusal (mirrors the
      // server's check order).
      if (claimWindowClosed(authed.createdAt)) {
        return HttpResponse.json(
          errorBody("proj.claim_window_expired", CLAIM_WINDOW_EXPIRED_MESSAGE),
          { status: 410 },
        );
      }
      if (new Date(challenge.expiresAt).getTime() < Date.now()) {
        return HttpResponse.json(
          errorBody("proj.claim_expired", "the claim challenge has expired"),
          { status: 410 },
        );
      }

      responseBody = { status: "pending" };
      const out = parseOut(GetProjectClaimStatusResponse, responseBody);
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    // GET /projects/:project_id/claim/window — the claim page's countdown
    // read. Unauthenticated by contract: the browser runs it before the
    // developer signs in, and the challenge from the claim URL is the
    // capability. An unknown challenge is the only refusal, so a caller
    // learns nothing about which project ids exist.
    http.get("*/projects/:project_id/claim/window", ({ params, request }) => {
      const path = parse(GetProjectClaimWindowParams, params);
      if (!path.ok) {
        return path.response;
      }
      const query = parse(GetProjectClaimWindowQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }

      const challenge = store.claimChallenges.get(query.data.challenge_id);
      if (!challenge || challenge.projectId !== path.data.project_id) {
        return HttpResponse.json(
          errorBody("claim_challenge.not_found", "claim challenge not found"),
          {
            status: 404,
          },
        );
      }
      const project = store.projects.get(challenge.projectId);
      if (!project) {
        return HttpResponse.json(
          errorBody("claim_challenge.not_found", "claim challenge not found"),
          {
            status: 404,
          },
        );
      }

      // The window belongs to the project, not the challenge: a spent or
      // lapsed challenge still reports it, because the page shows the
      // deadline beside the outcome it is explaining.
      const expiresAt = new Date(new Date(project.createdAt).getTime() + CLAIM_WINDOW_MS);
      const responseBody: GetProjectClaimWindow200 = {
        expires_at: expiresAt.toISOString(),
        expired: expiresAt.getTime() < Date.now(),
      };
      const out = parseOut(GetProjectClaimWindowResponse, responseBody);
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    // Auth mirrors the real server: the project secret is the bearer and
    // scopes the result to the project's own users.
    http.post("*/users/query", async ({ request }) => {
      // The query body is JSON, so `limit` arrives already numeric — unlike the
      // query string this endpoint replaced, which needed it coerced by hand.
      const body = parse(QueryUsersBody, await request.json());
      if (!body.ok) {
        return body.response;
      }
      const token = (request.headers.get("authorization") ?? "").replace(/^Bearer\s+/i, "");
      const project = [...store.projects.values()].find((p) => p.projectSecret === token);
      if (!project) {
        return HttpResponse.json(errorBody("auth.unauthorized", "missing or invalid credentials"), {
          status: 401,
        });
      }
      const refusal = filterRefusal(body.data.filter, USER_FILTER_RULES);
      if (refusal !== undefined) {
        return refusal;
      }
      const byIdentifier = (body.data.filter ?? []).some((filter) => {
        return filter.field === "identifier";
      });
      if (byIdentifier && body.data.sorting !== undefined) {
        return HttpResponse.json(
          errorBody("req.invalid", "an identifier filter cannot be sorted"),
          { status: 400 },
        );
      }
      const sortField = byIdentifier ? "identifier" : (body.data.sorting?.field ?? "created_at");
      const direction = byIdentifier || body.data.sorting?.direction === "asc" ? 1 : -1;
      const users = [...store.users.values()]
        .filter((user) => {
          return user.projectId === project.id;
        })
        .filter((user) => {
          return (body.data.filter ?? []).every((filter) => {
            if (filter.field !== "team_id") {
              return passesFilter(userField(user, filter.field), filter);
            }
            const membership = store.memberships.get(membershipKey(String(filter.value), user.id));
            return passesFilter(membership?.status === "active" ? membership.teamId : null, filter);
          });
        })
        .sort((a, b) => {
          const order =
            compareNullable(userField(a, sortField), userField(b, sortField)) ||
            a.id.localeCompare(b.id);
          return direction * order;
        });
      const paged = pageOf(users, body.data.limit, body.data.page_token ?? undefined);
      if (!paged.ok) {
        return paged.response;
      }
      const expand = body.data.expand ?? [];
      const out = parseOut(QueryUsersResponse, {
        users: paged.page.map((user) => {
          const read = userResponse(user);
          const teams = [...store.memberships.values()]
            .filter((membership) => {
              return membership.userId === user.id && membership.status === "active";
            })
            .flatMap((membership) => {
              const team = store.teams.get(membership.teamId);
              return team === undefined ? [] : [{ membership, team }];
            })
            .sort((a, b) => {
              return a.team.name.localeCompare(b.team.name) || a.team.id.localeCompare(b.team.id);
            })
            .map(({ membership, team }) => {
              return {
                id: team.id,
                name: team.name,
                membership_status: membership.status,
                created_at: membership.createdAt,
                updated_at: membership.updatedAt,
              };
            });
          return {
            ...read,
            ...(expand.includes("teams")
              ? {
                  teams: teams.slice(0, EMBEDDED_TEAMS),
                  teams_truncated: teams.length > EMBEDDED_TEAMS,
                }
              : {}),
            ...(expand.includes("lifecycle_owner_team")
              ? { metadata: { ...(read.metadata as object), lifecycle_owner_team: null } }
              : {}),
          };
        }),
        next_page_token: paged.next ?? null,
      });
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    http.get("*/schemas", ({ request }) => {
      // `expand` repeats (`expand=in_use&expand=…`) and is an array in the
      // spec; queryRecord keeps only its last value.
      const expand = new URL(request.url).searchParams.getAll("expand");
      const raw = {
        ...listQueryRecord(request),
        ...(expand.length === 0 ? {} : { expand }),
      };
      const query = parse(ListSchemasQueryParams, raw);
      if (!query.ok) {
        return query.response;
      }
      const matching = [...store.schemas.values()]
        .filter((r) => r.projectId === query.data.project_id)
        .filter((r) => !query.data.object_type || r.objectType === query.data.object_type)
        .sort(compareNewestFirst);
      // The server's anti-join repeats none of the caller's filters, and only
      // object_type can correlate a suppressing row — so narrowing by
      // object_type before selecting the latest is equivalent, while narrowing
      // by kind is not: a newer revision of another kind still supersedes an
      // older one, and the schema drops out of a kind-filtered result entirely.
      const current =
        query.data.revisions === "latest" ? latestSchemaRevisions(matching) : matching;
      const records = current.filter(
        (r) => !query.data.kind || schemaKind(r.body) === query.data.kind,
      );
      const paged = pageOf(records, query.data.limit, query.data.page_token);
      if (!paged.ok) {
        return paged.response;
      }
      const { page, next } = paged;
      // The mock keeps no users, so no revision is ever in use.
      const inUse = query.data.expand?.includes("in_use") ? { in_use: false } : {};
      const responseBody: ListSchemas200 = {
        schemas: page.map((r) => ({
          id: r.id,
          schema: r.body,
          metadata: { created_at: r.createdAt, ...inUse },
        })),
        next_page_token: next,
      };
      return HttpResponse.json(responseBody);
    }),

    http.get("*/schemas/:schema_id", ({ params, request }) => {
      const path = parse(GetSchemaParams, params);
      if (!path.ok) {
        return path.response;
      }
      // Flat-by-id: OpenAPI dropped required project_id; optional team_id may
      // still appear. Authz on the real server resolves ownership via RSI.
      const query = parse(GetSchemaQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }

      const record = store.schemas.get(schemaID(path.data.schema_id));
      if (!record) {
        return HttpResponse.json(errorBody("sch.not_found", "resource not found"), { status: 404 });
      }
      const responseBody: GetSchema200 = {
        id: record.id,
        schema: record.body,
        metadata: { created_at: record.createdAt },
      };
      return HttpResponse.json(responseBody);
    }),

    http.get("*/flow_definitions", ({ request }) => {
      const query = parse(ListFlowDefinitionsQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }

      // Newest by creation first, matching the server's
      // `created_at DESC, id DESC`.
      const matching = [...store.flowDefinitions.values()]
        .filter((record) => record.projectId === query.data.project_id)
        .filter((record) => !query.data.name || record.body.name === query.data.name)
        .sort(compareNewestFirst);
      // `name` is the column the server's anti-join correlates on, so
      // narrowing by name before selecting the latest is equivalent. The
      // purpose predicate is not: the server applies it to the outer query
      // only, so a flow whose newest revision lacks the purpose drops out
      // rather than falling back to an older matching revision — filter
      // after selecting the latest to match.
      const current = query.data.revisions === "latest" ? latestFlowRevisions(matching) : matching;
      const records = current.filter(
        (r) => !query.data.purpose || flowServesPurpose(r.body, query.data.purpose),
      );
      const responseBody: ListFlowDefinitions200 = {
        flow_definitions: records.map(flowResponse),
        next_page_token: null,
      };
      const out = parseOut(ListFlowDefinitionsResponse, responseBody);
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    http.get("*/flow_definitions/:flow_definition_id", ({ params }) => {
      const path = parse(GetFlowDefinitionParams, params);
      if (!path.ok) {
        return path.response;
      }

      // Flat-by-id: no project_id query — ownership is resolved via RSI+Check
      // on the real server.
      const record = store.flowDefinitions.get(path.data.flow_definition_id);
      if (!record) {
        return HttpResponse.json(errorBody("flowdef.not_found", "resource not found"), {
          status: 404,
        });
      }
      const responseBody: GetFlowDefinition200 = flowResponse(record);
      const out = parseOut(GetFlowDefinitionResponse, responseBody);
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    // --- identity provider connections -----------------------------------
    // The CLI's connection syncer publishes `.zitadel/idps/*.json` here. These
    // stand in for the Go service in the CLI specs and the SSO journey, so
    // they mirror its refusals: a CLI check the mock skipped would pass a test
    // the real service fails.

    http.post("*/idps/query", async ({ request }) => {
      const query = parse(QueryIdpsQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      // The body carries filters, sorting and paging. Accepting it unread
      // would let a CLI slug filter appear to work while returning every
      // connection in the project.
      const raw = (await readJson(request)) ?? {};
      const body = parse(QueryIdpsBody, raw);
      if (!body.ok) {
        return body.response;
      }

      const ascending = body.data.sorting?.direction !== "desc";
      const field = body.data.sorting?.field ?? "created_at";
      const records = [...store.idps.values()]
        .filter((record) => record.projectId === query.data.project_id)
        .filter((record) => matchesIdpFilters(record, body.data.filter))
        .sort((a, b) => {
          const order = field === "slug" ? a.slug.localeCompare(b.slug) : a.seq - b.seq;
          // `seq` stands in for created_at; ids break ties either way.
          return ascending ? order : -order;
        })
        .slice(0, body.data.limit ?? undefined);
      const responseBody = { idps: records.map(idpResponse), next_page_token: null };
      const out = parseOut(QueryIdpsResponse, responseBody);
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    http.get("*/idps/:idp_id", ({ params, request }) => {
      const path = parse(GetIdpParams, params);
      if (!path.ok) {
        return path.response;
      }
      const query = parse(GetIdpQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const record = store.idps.get(path.data.idp_id);
      if (!record || record.projectId !== query.data.project_id) {
        return HttpResponse.json(
          errorBody("idp.not_found", "identity provider connection: not found"),
          { status: 404 },
        );
      }
      const out = parseOut(GetIdpResponse, idpResponse(record));
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    // --- operation policies ---------------------------------------------------
    // `setup` publishes the password policy here, a release build publishes
    // `.zitadel/policies/*.json` through the same revision helper, and
    // `policy list|get` read them back. They mirror the server's answers: an
    // unknown setting is malformed (`req.invalid` there), and a minimum above
    // the maximum fails the template's config rule (`pol.invalid`).

    // A dry run: nothing is read or stored. The config is checked as a
    // publish checks it, then evaluated as the server's password set would.
    http.post("*/policies/evaluate", async ({ request }) => {
      const query = parse(EvaluatePolicyQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const raw = await readJson(request);
      if (raw === null) {
        return HttpResponse.json(INVALID_JSON, { status: 400 });
      }
      const body = parse(EvaluatePolicyStrictBody, raw);
      if (!body.ok) {
        return body.response;
      }
      if (policyRuleViolated(body.data.config)) {
        return HttpResponse.json(
          errorBody("pol.invalid", "policy: invalid", {
            details: { violations: [MIN_ABOVE_MAX_VIOLATION] },
          }),
          { status: 400 },
        );
      }
      const decision = ((evaluation) => {
        switch (evaluation.policy) {
          case "client_admission":
            return evaluateClientAdmit(evaluation.config, evaluation.input.client_id);
          case "sign_up":
            return evaluateUserCreate(evaluation.config, evaluation.input.solved_challenge);
          case "password":
            return evaluatePasswordSet(evaluation.config, evaluation.input.password, {
              self_service: evaluation.facts?.self_service ?? true,
              history_matches: evaluation.facts?.history_matches ?? [],
            });
        }
      })(body.data);
      const out = parseOut(EvaluatePolicyResponse, decision);
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    http.get("*/policies", ({ request }) => {
      const query = parse(ListPoliciesQueryParams, listQueryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      // First published first; `seq` stands in for created_at.
      const records = [...store.policies.values()]
        .filter((record) => record.projectId === query.data.project_id)
        .filter((record) => !query.data.policy || record.name === query.data.policy)
        .sort((a, b) => a.seq - b.seq);
      const paged = pageOf(records, query.data.limit, query.data.page_token);
      if (!paged.ok) {
        return paged.response;
      }
      const responseBody = {
        policies: paged.page.map((record) => policyResponse(record, newestRevision(record))),
        next_page_token: paged.next ?? null,
      };
      const out = parseOut(ListPoliciesResponse, responseBody);
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    http.get("*/applications/revisions/:revision_id", ({ params, request }) => {
      const path = parse(GetApplicationRevisionParams, params);
      if (!path.ok) {
        return path.response;
      }
      const query = parse(GetApplicationRevisionQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const record = store.applicationRevisions.get(path.data.revision_id);
      if (!record || record.projectId !== query.data.project_id) {
        return HttpResponse.json(errorBody("app.not_found", "application: not found"), {
          status: 404,
        });
      }
      const out = parseOut(GetApplicationRevisionResponse, {
        id: record.applicationId,
        revision_id: record.revisionId,
        slug: record.slug,
        declared: true,
        // A response carries each client's first_party in effect; a declared
        // client is first-party unless its document says otherwise.
        definition: {
          ...record.body,
          clients: asArray(record.body.clients).map((client) =>
            isObject(client) ? { first_party: true, ...client } : client,
          ),
        },
        created_at: record.createdAt,
        updated_at: record.updatedAt,
      });
      return out.ok ? HttpResponse.json(out.data) : out.response;
    }),

    // Ahead of `*/policies/:policy_id`, which would otherwise read "revisions"
    // as a policy id.
    http.get("*/policies/revisions/:revision_id", ({ params, request }) => {
      const path = parse(GetPolicyRevisionParams, params);
      if (!path.ok) {
        return path.response;
      }
      const query = parse(GetPolicyRevisionQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      for (const record of store.policies.values()) {
        if (record.projectId !== query.data.project_id) continue;
        const revision = record.revisions.find((r) => r.revisionId === path.data.revision_id);
        if (revision) {
          const out = parseOut(GetPolicyRevisionResponse, policyResponse(record, revision));
          return out.ok ? HttpResponse.json(out.data) : out.response;
        }
      }
      return HttpResponse.json(POLICY_NOT_FOUND, { status: 404 });
    }),

    http.get("*/policies/:policy_id", ({ params, request }) => {
      const path = parse(GetPolicyParams, params);
      if (!path.ok) {
        return path.response;
      }
      const query = parse(GetPolicyQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const record = store.policies.get(path.data.policy_id);
      if (!record || record.projectId !== query.data.project_id) {
        return HttpResponse.json(POLICY_NOT_FOUND, { status: 404 });
      }
      const out = parseOut(GetPolicyResponse, policyResponse(record, newestRevision(record)));
      return out.ok ? HttpResponse.json(out.data) : out.response;
    }),

    http.get("*/policies/:policy_id/revisions", ({ params, request }) => {
      const path = parse(ListPolicyRevisionsParams, params);
      if (!path.ok) {
        return path.response;
      }
      const query = parse(ListPolicyRevisionsQueryParams, listQueryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const record = store.policies.get(path.data.policy_id);
      if (!record || record.projectId !== query.data.project_id) {
        return HttpResponse.json(POLICY_NOT_FOUND, { status: 404 });
      }
      const paged = pageOf(
        [...record.revisions].reverse(),
        query.data.limit,
        query.data.page_token,
      );
      if (!paged.ok) {
        return paged.response;
      }
      const responseBody = {
        revisions: paged.page.map((revision) => policyResponse(record, revision)),
        next_page_token: paged.next ?? null,
      };
      const out = parseOut(ListPolicyRevisionsResponse, responseBody);
      return out.ok ? HttpResponse.json(out.data) : out.response;
    }),

    // --- variables ---------------------------------------------------------
    // Where a connection's `${{ NAME }}` references resolve from. The CLI
    // publishes the client id and secret here, so without them a scaffolded
    // provider has no credentials and sign-in fails at the token endpoint.

    http.get("*/variables", ({ request }) => {
      const query = parse(ListVariablesQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const body = variablesResponse(
        store.variables,
        query.data.project_id,
        variableKinds(query.data.kind),
      );
      const out = parseOut(ListVariablesResponse, body);
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    // One variable by name, which `variables get` and `variables delete`
    // address directly.
    http.get("*/variables/:variableName", ({ request, params }) => {
      const path = parse(GetVariableParams, { variable_name: String(params.variableName) });
      if (!path.ok) {
        return path.response;
      }
      const query = parse(GetVariableQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const body = variablesResponse(
        store.variables,
        query.data.project_id,
        variableKinds(query.data.kind),
      )[path.data.variable_name];
      if (body === undefined) {
        return HttpResponse.json(errorBody("var.not_found", "variable not found"), { status: 404 });
      }
      const out = parseOut(GetVariableResponse, body);
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    http.delete("*/variables/:variableName", ({ request, params }) => {
      const path = parse(DeleteVariableParams, { variable_name: String(params.variableName) });
      if (!path.ok) {
        return path.response;
      }
      const query = parse(DeleteVariableQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      // A removal naming a kind leaves the other kind's value.
      let removed = false;
      for (const kind of variableKinds(query.data.kind)) {
        const owned = store.variables.get(variableOwner(query.data.project_id, kind));
        removed = (owned?.delete(path.data.variable_name) ?? false) || removed;
      }
      if (!removed) {
        return HttpResponse.json(errorBody("var.not_found", "variable not found"), { status: 404 });
      }
      return new HttpResponse(null, { status: 204 });
    }),

    http.patch("*/variables", async ({ request }) => {
      const query = parse(SetVariablesQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const raw = await readJson(request);
      if (raw === null) {
        return HttpResponse.json(INVALID_JSON, { status: 400 });
      }
      const body = parse(SetVariablesBody, raw);
      if (!body.ok) {
        return body.response;
      }

      const projectId = query.data.project_id;
      const kinds = variableKinds(query.data.kind);
      const owned = (kind: VariableKind) => {
        const owner = variableOwner(projectId, kind);
        const held = store.variables.get(owner) ?? new Map<string, VariableRecord>();
        store.variables.set(owner, held);
        return held;
      };
      // RFC 7386: a name present is written, `null` removes it, and a name
      // absent is left alone. Without a kind, a plain value is written for
      // both kinds, and a secret for primary only, removing the preview value.
      for (const [name, value] of Object.entries(body.data as Record<string, unknown>)) {
        if (value === null) {
          for (const kind of kinds) {
            owned(kind).delete(name);
          }
        } else if (typeof value === "object") {
          const input = value as { value: string | number | boolean; secret: boolean };
          const kindless = input.secret && query.data.kind === undefined;
          for (const kind of kindless ? (["primary"] as const) : kinds) {
            owned(kind).set(name, { value: input.value, secret: input.secret });
          }
          if (kindless) {
            owned("preview").delete(name);
          }
        } else {
          for (const kind of kinds) {
            owned(kind).set(name, { value: value as string | number | boolean, secret: false });
          }
        }
      }
      // 200 with the variables read back, including what the write did not touch.
      const response = variablesResponse(store.variables, projectId, kinds);
      const out = parseOut(SetVariablesResponse, response);
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),
    // Invitations (ADR 086), as `internal/service/invitation.go` keeps them.
    http.post("*/invitations", async ({ request }) => {
      const query = parse(CreateInvitationQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const raw = await readJson(request);
      if (raw === null) {
        return HttpResponse.json(INVALID_JSON, { status: 400 });
      }
      const body = parse(CreateInvitationBody, raw);
      if (!body.ok) {
        return body.response;
      }
      if (body.data.type !== "project_member") {
        return HttpResponse.json(
          errorBody("not_implemented", "This feature is not implemented yet."),
          { status: 501 },
        );
      }
      const projectId = query.data.project_id;
      if (!store.projects.has(projectId)) {
        return HttpResponse.json(errorBody("proj.not_found", "resource not found"), {
          status: 404,
        });
      }
      let journeyId: string = randomUUID();
      let metadata = body.data.metadata ?? null;
      const replaces = body.data.replaces_invitation_id;
      if (replaces !== undefined) {
        const original = projectInvitation(projectId, replaces);
        // The server answers a replace of an accepted invitation as not found.
        if (original === undefined || original.status === "accepted") {
          return HttpResponse.json(INVITATION_NOT_FOUND, { status: 404 });
        }
        journeyId = original.journeyId;
        metadata = body.data.metadata ?? original.metadata;
        store.invitations.delete(original.id);
      }
      const now = Date.now();
      const invitation: InvitationRecord = {
        id: `inv_${shortId()}`,
        projectId,
        relation: body.data.project_member.relation,
        metadata,
        status: "pending",
        createdAt: new Date(now).toISOString(),
        expiresAt: new Date(now + INVITATION_TTL_MS).toISOString(),
        journeyId,
        respondedBy: null,
        respondedAt: null,
        seq: ++store.lastSeq,
      };
      store.invitations.set(invitation.id, invitation);
      const token = randomBytes(32).toString("base64url");
      const out = parseOut(CreateInvitationResponse, {
        ...invitationResponse(invitation),
        link: `${new URL(request.url).origin}/invitations/accept#token=${token}`,
      });
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data, { status: 201 });
    }),

    http.get("*/invitations", ({ request }) => {
      // `status` repeats, one per status, so every value is read, not the last.
      const statuses = new URL(request.url).searchParams.getAll("status");
      const query = parse(ListInvitationsQueryParams, {
        ...listQueryRecord(request),
        ...(statuses.length === 0 ? {} : { status: statuses }),
      });
      if (!query.ok) {
        return query.response;
      }
      const { project_id: projectId, status, type, limit, page_token: pageToken } = query.data;
      // The mock keeps project invitations only, so a `team_member` filter matches none.
      const invitations = [...store.invitations.values()]
        .filter((invitation) => invitation.projectId === projectId)
        .filter(
          (invitation) => status === undefined || status.includes(invitationStatus(invitation)),
        )
        .filter(() => type === undefined || type === "project_member")
        .sort((a, b) => b.seq - a.seq);
      const paged = pageOf(invitations, limit, pageToken);
      if (!paged.ok) {
        return paged.response;
      }
      const out = parseOut(ListInvitationsResponse, {
        invitations: paged.page.map(invitationResponse),
        next_page_token: paged.next ?? null,
      });
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    http.get("*/invitations/:invitation_id", ({ params, request }) => {
      const path = parse(GetInvitationParams, params);
      if (!path.ok) {
        return path.response;
      }
      const query = parse(GetInvitationQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const invitation = projectInvitation(query.data.project_id, path.data.invitation_id);
      if (invitation === undefined) {
        return HttpResponse.json(INVITATION_NOT_FOUND, { status: 404 });
      }
      const out = parseOut(GetInvitationResponse, invitationResponse(invitation));
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    http.delete("*/invitations/:invitation_id", ({ params, request }) => {
      const path = parse(CancelInvitationParams, params);
      if (!path.ok) {
        return path.response;
      }
      const query = parse(CancelInvitationQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const invitation = projectInvitation(query.data.project_id, path.data.invitation_id);
      // An accepted invitation can't be cancelled; the server answers it as not found.
      if (invitation === undefined || invitationStatus(invitation) === "accepted") {
        return HttpResponse.json(INVITATION_NOT_FOUND, { status: 404 });
      }
      store.invitations.delete(invitation.id);
      return new HttpResponse(null, { status: 204 });
    }),

    // The platform issuer as a client finds it (RFC 9728, RFC 8414): enough
    // for `zitadel login` to know where to send the person. The mock signs
    // nobody in; a browser that would is the CLI's own unit tests' to fake.
    http.get("*/.well-known/oauth-protected-resource/api/v1/mcp", ({ request }) => {
      const origin = new URL(request.url).origin;
      return HttpResponse.json({
        resource: `${origin}/api/v1/mcp`,
        authorization_servers: [`${origin}/oauth`],
        scopes_supported: PERSON_SCOPES,
      });
    }),
    http.get("*/.well-known/oauth-authorization-server/oauth", ({ request }) => {
      const issuer = `${new URL(request.url).origin}/oauth`;
      return HttpResponse.json({
        issuer,
        authorization_endpoint: `${issuer}/authorize`,
        token_endpoint: `${issuer}/token`,
        response_types_supported: ["code"],
        grant_types_supported: ["authorization_code", "refresh_token"],
        code_challenge_methods_supported: ["S256"],
        token_endpoint_auth_methods_supported: ["none", "client_secret_basic"],
        authorization_response_iss_parameter_supported: true,
        client_id_metadata_document_supported: true,
      });
    }),

    http.post("*/users/me/personal_access_tokens", async ({ request }) => {
      const owner = bearerToken(request);
      if (owner === "") {
        return HttpResponse.json(UNAUTHORIZED, { status: 401 });
      }
      // ADR 095 §5: a PAT never creates a PAT. The server's security handler
      // refuses it before the operation, as it refuses any credential the
      // operation does not take.
      if (owner.startsWith(PERSONAL_ACCESS_TOKEN_PREFIX)) {
        return HttpResponse.json(UNAUTHORIZED, { status: 401 });
      }
      const raw = await readJson(request);
      if (raw === null) {
        return HttpResponse.json(INVALID_JSON, { status: 400 });
      }
      const body = parse(CreateMyPersonalAccessTokenBody, raw);
      if (!body.ok) {
        return body.response;
      }
      // Mirrors domain.NewPersonalAccessToken: a future expiry at most 90 days
      // away, and never the create scope.
      const expiresAt = Date.parse(body.data.expires_at);
      const now = Date.now();
      if (
        Number.isNaN(expiresAt) ||
        expiresAt <= now ||
        expiresAt > now + PERSONAL_ACCESS_TOKEN_MAX_LIFETIME_MS ||
        body.data.scopes.includes("personal_access_token.create")
      ) {
        return HttpResponse.json(
          errorBody("tkn.pat_invalid", "the personal access token cannot be created"),
          { status: 400 },
        );
      }
      const id = `tkn_${shortId()}`;
      const record: PersonalAccessTokenRecord = {
        id,
        owner,
        name: body.data.name.trim(),
        scopes: [...new Set(body.data.scopes)].sort(),
        createdAt: new Date(now).toISOString(),
        expiresAt: new Date(expiresAt).toISOString(),
        clientId: null,
        seq: ++store.lastSeq,
      };
      store.personalAccessTokens.set(id, record);
      const out = parseOut(CreateMyPersonalAccessTokenResponse, {
        ...personalAccessTokenResponse(record),
        token: `${PERSONAL_ACCESS_TOKEN_PREFIX}${id.slice("tkn_".length)}_${randomBytes(32).toString("base64url")}`,
      });
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data, { status: 201 });
    }),

    http.get("*/users/me/personal_access_tokens", ({ request }) => {
      const owner = bearerToken(request);
      if (owner === "") {
        return HttpResponse.json(UNAUTHORIZED, { status: 401 });
      }
      const query = parse(ListMyPersonalAccessTokensQueryParams, listQueryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const tokens = [...store.personalAccessTokens.values()]
        .filter((token) => token.owner === owner)
        .sort((a, b) => b.seq - a.seq);
      const paged = pageOf(tokens, query.data.limit, query.data.page_token);
      if (!paged.ok) {
        return paged.response;
      }
      const out = parseOut(ListMyPersonalAccessTokensResponse, {
        personal_access_tokens: paged.page.map(personalAccessTokenResponse),
        next_page_token: paged.next ?? null,
      });
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    http.delete(
      "*/users/me/personal_access_tokens/:personal_access_token_id",
      ({ params, request }) => {
        const owner = bearerToken(request);
        if (owner === "") {
          return HttpResponse.json(UNAUTHORIZED, { status: 401 });
        }
        const path = parse(RevokeMyPersonalAccessTokenParams, params);
        if (!path.ok) {
          return path.response;
        }
        // Someone else's token is answered as no token at all.
        const token = store.personalAccessTokens.get(path.data.personal_access_token_id);
        if (token === undefined || token.owner !== owner) {
          return HttpResponse.json(
            errorBody("tkn.pat_not_found", "personal access token not found"),
            { status: 404 },
          );
        }
        store.personalAccessTokens.delete(token.id);
        return new HttpResponse(null, { status: 204 });
      },
    ),
    http.post("*/teams", async ({ request }) => {
      const query = parse(CreateTeamQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const refusal = projectRefusal(request, query.data.project_id, "team.project_not_found");
      if (refusal !== undefined) {
        return refusal;
      }
      const body = parse(CreateTeamBody, await readJson(request));
      if (!body.ok) {
        return body.response;
      }
      const taken = [...store.teams.values()].some((candidate) => {
        return (
          candidate.projectId === query.data.project_id &&
          candidate.name.toLowerCase() === body.data.name.toLowerCase()
        );
      });
      if (taken) {
        return HttpResponse.json(errorBody("team.already_exists", "team name already exists"), {
          status: 409,
        });
      }
      const now = nowIso();
      const team: TeamRecord = {
        id: `team_${shortId()}`,
        projectId: query.data.project_id,
        name: body.data.name,
        status: "active",
        createdAt: now,
        updatedAt: now,
      };
      store.teams.set(team.id, team);
      const out = parseOut(CreateTeamResponse, teamResponse(team));
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data, { status: 201 });
    }),

    http.post("*/teams/query", async ({ request }) => {
      const query = parse(QueryTeamsQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const projectId = query.data.project_id ?? bearerProjectId(request);
      if (projectId === undefined) {
        return HttpResponse.json(UNAUTHORIZED, { status: 401 });
      }
      const auth = projectRefusal(request, projectId);
      if (auth !== undefined) {
        return auth;
      }
      const body = parse(QueryTeamsBody, (await readJson(request)) ?? {});
      if (!body.ok) {
        return body.response;
      }
      const refusal = filterRefusal(body.data.filter, TEAM_FILTER_RULES);
      if (refusal !== undefined) {
        return refusal;
      }
      const sortField = body.data.sorting?.field ?? "created_at";
      const direction = body.data.sorting?.direction === "desc" ? -1 : 1;
      const teams = [...store.teams.values()]
        .filter((team) => {
          return team.projectId === projectId;
        })
        .filter((team) => {
          return (body.data.filter ?? []).every((filter) => {
            return passesFilter(
              teamField(team, filter.field),
              filter,
              TEAM_FILTER_RULES[filter.field],
            );
          });
        })
        .sort((a, b) => {
          const order =
            teamField(a, sortField).localeCompare(teamField(b, sortField)) ||
            a.id.localeCompare(b.id);
          return direction * order;
        });
      const paged = pageOf(teams, body.data.limit, body.data.page_token ?? undefined);
      if (!paged.ok) {
        return paged.response;
      }
      const out = parseOut(QueryTeamsResponse, {
        teams: paged.page.map(teamResponse),
        next_page_token: paged.next ?? null,
      });
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    http.post("*/teams/:team_id/memberships", async ({ params, request }) => {
      const path = parse(CreateTeamMembershipParams, params);
      if (!path.ok) {
        return path.response;
      }
      if (bearerProjectId(request) === undefined) {
        return HttpResponse.json(UNAUTHORIZED, { status: 401 });
      }
      const body = parse(CreateTeamMembershipBody, await readJson(request));
      if (!body.ok) {
        return body.response;
      }
      const team = store.teams.get(path.data.team_id);
      if (
        team === undefined ||
        team.projectId !== bearerProjectId(request) ||
        team.status !== "active"
      ) {
        return HttpResponse.json(TEAM_NOT_FOUND, { status: 404 });
      }
      const user = store.users.get(body.data.user_id);
      if (user === undefined || user.projectId !== bearerProjectId(request)) {
        return HttpResponse.json(USER_NOT_FOUND, { status: 404 });
      }
      if (user.status !== "active") {
        return HttpResponse.json(TEAM_USER_NOT_ACTIVE, { status: 409 });
      }
      const key = membershipKey(team.id, user.id);
      const existing = store.memberships.get(key);
      const now = nowIso();
      const membership: MembershipRecord =
        existing?.status === "active"
          ? existing
          : {
              teamId: team.id,
              userId: user.id,
              status: "active",
              createdAt: existing?.createdAt ?? now,
              updatedAt: now,
            };
      store.memberships.set(key, membership);
      const out = parseOut(CreateTeamMembershipResponse, {
        team_id: membership.teamId,
        user_id: membership.userId,
        status: membership.status,
        created_at: membership.createdAt,
        updated_at: membership.updatedAt,
      });
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data, { status: 201 });
    }),

    http.delete("*/teams/:team_id/memberships/:user_id", ({ params, request }) => {
      const path = parse(DeleteTeamMembershipParams, params);
      if (!path.ok) {
        return path.response;
      }
      if (bearerProjectId(request) === undefined) {
        return HttpResponse.json(UNAUTHORIZED, { status: 401 });
      }
      const team = store.teams.get(path.data.team_id);
      if (team === undefined || team.projectId !== bearerProjectId(request)) {
        return HttpResponse.json(TEAM_NOT_FOUND, { status: 404 });
      }
      const user = store.users.get(path.data.user_id);
      if (user === undefined || user.projectId !== bearerProjectId(request)) {
        return HttpResponse.json(USER_NOT_FOUND, { status: 404 });
      }
      const key = membershipKey(team.id, user.id);
      const membership = store.memberships.get(key);
      if (membership === undefined || membership.status !== "active") {
        return new HttpResponse(null, { status: 204 });
      }
      if (leavesNoOwner(user.id, team.id)) {
        return HttpResponse.json(PROJECT_LAST_OWNER, { status: 409 });
      }
      store.memberships.set(key, { ...membership, status: "inactive", updatedAt: nowIso() });
      return new HttpResponse(null, { status: 204 });
    }),

    http.get("*/teams/:team_id", ({ params, request }) => {
      const path = parse(GetTeamParams, params);
      if (!path.ok) {
        return path.response;
      }
      if (bearerProjectId(request) === undefined) {
        return HttpResponse.json(UNAUTHORIZED, { status: 401 });
      }
      const team = store.teams.get(path.data.team_id);
      if (team === undefined || team.projectId !== bearerProjectId(request)) {
        return HttpResponse.json(TEAM_NOT_FOUND, { status: 404 });
      }
      const out = parseOut(GetTeamResponse, teamResponse(team));
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    http.delete("*/teams/:team_id", ({ params, request }) => {
      const path = parse(DeactivateTeamParams, params);
      if (!path.ok) {
        return path.response;
      }
      if (bearerProjectId(request) === undefined) {
        return HttpResponse.json(UNAUTHORIZED, { status: 401 });
      }
      const team = store.teams.get(path.data.team_id);
      if (team === undefined || team.projectId !== bearerProjectId(request)) {
        return new HttpResponse(null, { status: 204 });
      }
      if (team.status === "deactivated") {
        return new HttpResponse(null, { status: 204 });
      }
      const ownsAProject = [...store.claims.values()].some((claim) => {
        return claim.teamId === team.id;
      });
      if (ownsAProject) {
        return HttpResponse.json(TEAM_OWNS_PROJECT, { status: 409 });
      }
      const deactivatedAt = nowIso();
      store.teams.set(team.id, { ...team, status: "deactivated", updatedAt: deactivatedAt });
      for (const membership of store.memberships.values()) {
        if (membership.teamId === team.id && membership.status === "active") {
          store.memberships.set(membershipKey(team.id, membership.userId), {
            ...membership,
            status: "inactive",
            updatedAt: deactivatedAt,
          });
        }
      }
      return new HttpResponse(null, { status: 204 });
    }),

    http.post("*/users", async ({ request }) => {
      const query = parse(CreateUserQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const refusal = projectRefusal(request, query.data.project_id);
      if (refusal !== undefined) {
        return refusal;
      }
      const body = parse(CreateUserBody, await readJson(request));
      if (!body.ok) {
        return body.response;
      }
      const schema = store.schemas.get(body.data.schema);
      if (schema === undefined || schema.projectId !== query.data.project_id) {
        return HttpResponse.json(errorBody("req.invalid", "schema not found"), { status: 400 });
      }
      const email = body.data.attributes.email;
      const taken = [...store.users.values()].some((candidate) => {
        return (
          candidate.projectId === query.data.project_id &&
          typeof email === "string" &&
          identifierOf(candidate) === email.toLowerCase()
        );
      });
      if (taken) {
        return HttpResponse.json(errorBody("user.already_exists", "user already exists"), {
          status: 409,
        });
      }
      const user: UserRecord = {
        id: `user_${shortId()}`,
        projectId: query.data.project_id,
        schema: body.data.schema,
        attributes: body.data.attributes,
        status: "active",
        createdAt: nowIso(),
      };
      store.users.set(user.id, user);
      const out = parseOut(CreateUserResponse, userResponse(user));
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data, { status: 201 });
    }),

    http.get("*/users/:user_id", ({ params, request }) => {
      if (params.user_id === "me") {
        return undefined;
      }
      const path = parse(GetUserParams, params);
      if (!path.ok) {
        return path.response;
      }
      if (bearerProjectId(request) === undefined) {
        return HttpResponse.json(UNAUTHORIZED, { status: 401 });
      }
      const query = parse(GetUserQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const user = store.users.get(path.data.user_id);
      const member = query.data.team_id === undefined;
      if (user === undefined || user.projectId !== bearerProjectId(request) || !member) {
        return HttpResponse.json(USER_NOT_FOUND, { status: 404 });
      }
      const out = parseOut(GetUserResponse, userResponse(user));
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    http.delete("*/users/:user_id", ({ params, request }) => {
      const path = parse(DeleteUserParams, params);
      if (!path.ok) {
        return path.response;
      }
      if (bearerProjectId(request) === undefined) {
        return HttpResponse.json(UNAUTHORIZED, { status: 401 });
      }
      const user = store.users.get(path.data.user_id);
      if (user === undefined || user.projectId !== bearerProjectId(request)) {
        return new HttpResponse(null, { status: 204 });
      }
      if (leavesNoOwner(user.id)) {
        return HttpResponse.json(PROJECT_LAST_OWNER, { status: 409 });
      }
      store.users.delete(user.id);
      for (const membership of store.memberships.values()) {
        if (membership.userId === user.id) {
          store.memberships.delete(membershipKey(membership.teamId, user.id));
        }
      }
      for (const grant of store.grants.values()) {
        if ("user_id" in grant.principal && grant.principal.user_id === user.id) {
          store.grants.delete(grant.id);
        }
      }
      return new HttpResponse(null, { status: 204 });
    }),

    http.post("*/sessions", async ({ request }) => {
      const body = parse(CreateSessionBody, await readJson(request));
      if (!body.ok) {
        return body.response;
      }
      if (!store.projects.has(body.data.project_id)) {
        return HttpResponse.json(errorBody("req.invalid", "project not found"), { status: 400 });
      }
      const createdAt = new Date();
      const session: SessionRecord = {
        id: `sess_${shortId()}`,
        projectId: body.data.project_id,
        createdAt: createdAt.toISOString(),
        expiresAt: new Date(createdAt.getTime() + ANONYMOUS_SESSION_TTL_MS).toISOString(),
      };
      store.sessions.set(session.id, session);
      const out = parseOut(CreateSessionResponse, {
        session: sessionResponse(session),
        session_token: randomBytes(32).toString("base64url"),
        project_id: session.projectId,
      });
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data, { status: 201 });
    }),

    http.get("*/sessions/:session_id", ({ params, request }) => {
      if (params.session_id === "me") {
        return undefined;
      }
      const path = parse(GetSessionParams, params);
      if (!path.ok) {
        return path.response;
      }
      if (bearerProjectId(request) === undefined) {
        return HttpResponse.json(UNAUTHORIZED, { status: 401 });
      }
      const session = store.sessions.get(path.data.session_id);
      if (session === undefined || session.projectId !== bearerProjectId(request)) {
        return HttpResponse.json(SESSION_NOT_FOUND, { status: 404 });
      }
      const out = parseOut(GetSessionResponse, sessionResponse(session));
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    http.delete("*/sessions/:session_id", ({ params, request }) => {
      if (params.session_id === "me") {
        return undefined;
      }
      const path = parse(RevokeSessionParams, params);
      if (!path.ok) {
        return path.response;
      }
      if (bearerProjectId(request) === undefined) {
        return HttpResponse.json(UNAUTHORIZED, { status: 401 });
      }
      const session = store.sessions.get(path.data.session_id);
      if (session !== undefined && session.projectId === bearerProjectId(request)) {
        store.sessions.delete(session.id);
      }
      return new HttpResponse(null, { status: 204 });
    }),

    http.post("*/grants/query", async ({ request }) => {
      const query = parse(QueryGrantsQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const auth = projectRefusal(request, query.data.project_id);
      if (auth !== undefined) {
        return auth;
      }
      const body = parse(QueryGrantsBody, (await readJson(request)) ?? {});
      if (!body.ok) {
        return body.response;
      }
      const refusal = filterRefusal(body.data.filter, GRANT_FILTER_RULES);
      if (refusal !== undefined) {
        return refusal;
      }
      const sortField = body.data.sorting?.field ?? "created_at";
      const direction = body.data.sorting?.direction === "desc" ? -1 : 1;
      const grants = [...store.grants.values()]
        .filter((grant) => {
          return grant.projectId === query.data.project_id;
        })
        .filter((grant) => {
          return (body.data.filter ?? []).every((filter) => {
            return passesFilter(grantField(grant, filter.field), filter);
          });
        })
        .sort((a, b) => {
          const order =
            compareNullable(grantField(a, sortField), grantField(b, sortField)) || a.seq - b.seq;
          return direction * order;
        });
      const paged = pageOf(grants, body.data.limit, body.data.page_token ?? undefined);
      if (!paged.ok) {
        return paged.response;
      }
      const expanded = body.data.expand?.includes("principal") ?? false;
      const out = parseOut(QueryGrantsResponse, {
        grants: paged.page.map(expanded ? expandedGrantResponse : grantResponse),
        next_page_token: paged.next ?? null,
      });
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    http.post("*/grants", async ({ request }) => {
      const query = parse(CreateGrantQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const refusal = projectRefusal(request, query.data.project_id);
      if (refusal !== undefined) {
        return refusal;
      }
      const body = parse(CreateGrantBody, await readJson(request));
      if (!body.ok) {
        return body.response;
      }
      const locators = [
        body.data.user?.user_id,
        body.data.user?.identifier,
        body.data.team?.team_id,
        body.data.team?.name,
      ].filter((locator) => {
        return locator !== undefined && locator !== "";
      });
      const expired =
        body.data.expires_at !== undefined &&
        body.data.expires_at !== null &&
        Date.parse(body.data.expires_at) <= Date.now();
      if (locators.length !== 1 || expired) {
        return HttpResponse.json(errorBody("grant.invalid", "the grant request is invalid"), {
          status: 400,
        });
      }
      const relation = body.data.relation;
      if (relation === "approver") {
        // The mock holds no APIs, so it cannot name who approves for one.
        return HttpResponse.json(
          errorBody("not_implemented", "This feature is not implemented yet."),
          { status: 501 },
        );
      }
      const byIdentifier = body.data.user?.identifier !== undefined;
      const { user: userRef, team: teamRef } = body.data;
      const users = [...store.users.values()].filter((candidate) => {
        return (
          candidate.projectId === query.data.project_id &&
          (candidate.id === userRef?.user_id ||
            (userRef?.identifier !== undefined &&
              identifierOf(candidate) === userRef.identifier.toLowerCase()))
        );
      });
      const team = [...store.teams.values()].find((candidate) => {
        return (
          candidate.status === "active" &&
          candidate.projectId === query.data.project_id &&
          (candidate.id === teamRef?.team_id ||
            candidate.name.toLowerCase() === teamRef?.name?.toLowerCase())
        );
      });
      const principal: GrantRecord["principal"] | undefined =
        users.length === 1 && users[0] !== undefined
          ? { user_id: users[0].id }
          : team === undefined
            ? undefined
            : { team_id: team.id };
      const held =
        principal !== undefined &&
        [...store.grants.values()].some((grant) => {
          return (
            grant.projectId === query.data.project_id &&
            grant.relation === body.data.relation &&
            JSON.stringify(grant.principal) === JSON.stringify(principal)
          );
        });
      if (byIdentifier && (principal === undefined || held)) {
        return new HttpResponse(null, { status: 202 });
      }
      if (principal === undefined) {
        return HttpResponse.json(
          errorBody("grant.principal_not_found", "grant names no active user or team"),
          { status: 404 },
        );
      }
      if (held) {
        return HttpResponse.json(errorBody("grant.already_exists", "grant already exists"), {
          status: 409,
        });
      }
      const grant: GrantRecord = {
        id: `asgn_${shortId()}`,
        projectId: query.data.project_id,
        relation,
        createdAt: nowIso(),
        expiresAt: body.data.expires_at ?? null,
        principal,
        seq: ++store.lastSeq,
      };
      store.grants.set(grant.id, grant);
      if (byIdentifier) {
        return new HttpResponse(null, { status: 202 });
      }
      const out = parseOut(CreateGrantResponse, grantResponse(grant));
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data, { status: 201 });
    }),

    http.delete("*/grants/:grant_id", ({ params, request }) => {
      const path = parse(DeleteGrantParams, params);
      if (!path.ok) {
        return path.response;
      }
      const query = parse(DeleteGrantQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const auth = projectRefusal(request, query.data.project_id);
      if (auth !== undefined) {
        return auth;
      }
      const grant = store.grants.get(path.data.grant_id);
      if (grant === undefined || grant.projectId !== query.data.project_id) {
        return HttpResponse.json(GRANT_NOT_FOUND, { status: 404 });
      }
      store.grants.delete(grant.id);
      return new HttpResponse(null, { status: 204 });
    }),
  ];
}

const DAY_MS = 24 * 60 * 60 * 1000;

/**
 * getProject's `claim`, as the server derives it (docs/design/api/on-ramp.md
 * §1): a project nobody claimed is unclaimed for 14 days after it is created,
 * then stopped, and deleted 7 days later. The mock deletes nothing; it only
 * reports the dates.
 */
function projectClaim(createdAt: string, claimed: boolean): GetProject200["claim"] {
  if (claimed) return { status: "claimed" };
  const windowEndsAt = new Date(Date.parse(createdAt) + 14 * DAY_MS);
  return {
    status: Date.now() < windowEndsAt.getTime() ? "unclaimed" : "stopped",
    window_ends_at: windowEndsAt.toISOString(),
    deletes_at: new Date(windowEndsAt.getTime() + 7 * DAY_MS).toISOString(),
  };
}
