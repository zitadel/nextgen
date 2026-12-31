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

import { apiBaseUrl } from "@zitadel/api/runtime/base-url";

import { serverCanonicalFlow } from "./server-canonical-flow.js";
import { csrfRefusal, csrfTokenOf, signedInUser } from "./session.js";
import {
  errorBody,
  INVALID_JSON,
  isObject,
  listQueryRecord,
  pageOf,
  parse,
  parseOut,
  queryRecord,
  readJson,
  type ErrorBody,
} from "./validation.js";

import type {
  AddProjectDomain201,
  AddProjectOrigin201,
  CompleteProjectClaim200,
  PublishFlowDefinition201,
  CreateProject201,
  CreateProject201OriginsItem,
  PublishSchema201,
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
  AddProjectDomainBody,
  AddProjectDomainResponse,
  AddProjectOriginBody,
  AddProjectOriginParams,
  AddProjectOriginResponse,
  CompleteProjectClaimResponse,
  PublishConnectionBody,
  PublishConnectionResponse,
  BuildReleaseBody,
  buildReleaseBodyBundleFlowDefinitionsMax,
  CancelInvitationParams,
  CreateRoleAssignmentBody,
  CreateRoleAssignmentResponse,
  CreateTeamBody,
  CreateTeamResponse,
  CreateTeamMembershipBody,
  CreateTeamMembershipParams,
  CreateTeamMembershipResponse,
  CreateUserBody,
  CreateUserQueryParams,
  CreateUserResponse,
  DeactivateTeamParams,
  DeleteTeamMembershipParams,
  DeleteRoleAssignmentParams,
  DeleteUserParams,
  GetTeamParams,
  GetTeamResponse,
  GetUserParams,
  GetUserQueryParams,
  GetUserResponse,
  QueryUsersResponse,
  QueryRoleAssignmentsBody,
  QueryTeamsBody,
  QueryTeamsParams,
  QueryTeamsResponse,
  QueryRoleAssignmentsResponse,
  CreateInvitationBody,
  CreateMyPersonalAccessTokenBody,
  CreateMyPersonalAccessTokenResponse,
  CreateInvitationResponse,
  CreateDeploymentBody,
  CreateProjectBody,
  CreateReleaseBody,
  PublishSchemaQueryParams,
  DeleteVariableParams,
  DeleteVariableQueryParams,
  GetProjectClaimStatusParams,
  GetProjectClaimStatusQueryParams,
  GetProjectClaimStatusResponse,
  GetProjectClaimWindowParams,
  GetProjectClaimWindowQueryParams,
  GetProjectClaimWindowResponse,
  GetProjectDomainParams,
  GetProjectDomainResponse,
  GetDeploymentParams,
  ListDeploymentVariablesParams,
  GetFlowDefinitionParams,
  GetFlowDefinitionResponse,
  GetApplicationRevisionParams,
  GetApplicationRevisionResponse,
  GetConnectionParams,
  GetConnectionResponse,
  GetInvitationParams,
  GetInvitationResponse,
  GetPolicyParams,
  GetPolicyResponse,
  GetPolicyRevisionParams,
  GetPolicyRevisionResponse,
  GetProjectParams,
  GetProjectResponse,
  GetReleaseParams,
  GetSchemaParams,
  GetSchemaQueryParams,
  GetVariableParams,
  GetVariableQueryParams,
  GetVariableResponse,
  ListVariablesQueryParams,
  ListVariablesResponse,
  CreateProjectClaimParams,
  ListDeploymentsQueryParams,
  ListFlowDefinitionsQueryParams,
  ListInvitationsQueryParams,
  ListInvitationsResponse,
  ListFlowDefinitionsResponse,
  ListProjectDomainsQueryParams,
  ListProjectDomainsResponse,
  ListProjectPreviewsParams,
  ListProjectPreviewsQueryParams,
  ListProjectPreviewsResponse,
  ListReleasesQueryParams,
  ListPoliciesQueryParams,
  ListPoliciesResponse,
  ListPolicyRevisionsParams,
  ListPolicyRevisionsQueryParams,
  ListPolicyRevisionsResponse,
  ListSchemasQueryParams,
  EvaluatePolicyBody,
  EvaluatePolicyResponse,
  PublishPolicyResponse,
  QueryConnectionsBody,
  QueryConnectionsResponse,
  QueryUsersBody,
  CreateSessionBody,
  CreateSessionResponse,
  GetSessionParams,
  GetSessionResponse,
  RemoveProjectDomainParams,
  RemoveProjectOriginBody,
  RemoveProjectOriginParams,
  RemoveProjectPreviewBody,
  RemoveProjectPreviewParams,
  RevokeReleaseParams,
  RevokeSessionParams,
  RollbackDeploymentBody,
  RollbackDeploymentParams,
  SetVariablesBody,
  SetVariablesQueryParams,
  SetVariablesResponse,
  ListMyPersonalAccessTokensQueryParams,
  ListMyPersonalAccessTokensResponse,
  RevokeMyPersonalAccessTokenParams,
  VerifyProjectDomainParams,
  VerifyProjectDomainResponse,
} from "@zitadel/api/generated/endpoints/zitadelNextGen.zod";
import { validateFlowDefinition } from "@zitadel/config/validate";
import { getDefaultHumanUserSchema, getDefaultLoginFlow } from "@zitadel/config/defaults";
import { missingEndpoints } from "@zitadel/config/idp";
import { schemaFileIssues } from "@zitadel/config/meta-schemas";
import {
  createFlowDefinitionRequestSchema,
  flowConfigSchema,
  authenticationPolicyFileSchema,
  clientAdmitPolicyFileSchema,
  factorEnrollmentPolicyFileSchema,
  passwordSetPolicyFileSchema,
  userCreatePolicyFileSchema,
} from "@zitadel/config/schemas";
import { http, HttpResponse } from "msw";
import { z } from "zod";

/** The build body with each flow definition as strict as the server holds it. */
const buildReleaseRequestSchema = BuildReleaseBody.extend({
  bundle: BuildReleaseBody.shape.bundle.extend({
    flow_definitions: z
      .array(flowConfigSchema)
      .max(buildReleaseBodyBundleFlowDefinitionsMax)
      .optional(),
  }),
});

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

/** Build a query-string record msw can hand to the generated `QueryParams` zod. */
/**
 * The project a request's path names (`/projects/{project_id}/...`).
 *
 * @param params - The handler's path parameters.
 * @returns The project id, or `""` when the path names none.
 */
function pathProject(
  params: Readonly<Record<string, string | readonly string[] | undefined>>,
): string {
  const value = params.project_id;
  return typeof value === "string" ? value : "";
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
 * The role assignment a completed claim writes. Keyed by project id (a project belongs to
 * exactly one team), mirroring the permission-engine tuple ADR 046 describes —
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
 * a revision beneath one connection id, so a second `POST /connections` carrying a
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
 * A live preview: an origin matching one of the project's preview patterns
 * that a preview deployment wrote. `createdAt` is set by the first deployment
 * to the URL and kept across renewals; `expiresAt` is reset from each
 * deployment's `ttl`. Removed outright by `POST /previews/remove` and treated
 * as gone once past `expiresAt`. Keyed by {@link previewKey}.
 */
type PreviewRecord = {
  projectId: string;
  origin: string;
  expiresAt: string;
  createdAt: string;
  seq: number;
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
  role: "viewer" | "editor" | "admin";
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

/** A role assignment giving a user or a team a role on a project. */
type RoleAssignmentRecord = {
  id: string;
  projectId: string;
  role: "viewer" | "editor" | "admin";
  createdAt: string;
  expiresAt: string | null;
  principal: { user_id: string } | { team_id: string };
  seq: number;
};

/** A custom domain (ADR 104), its `value` what the TXT record has to hold. */
type DomainRecord = {
  id: string;
  projectId: string;
  hostname: string;
  value: string;
  /** Whether DNS holds the record, see {@link publishDomainRecord}. */
  published: boolean;
  createdAt: string;
  verifiedAt: string | null;
  seq: number;
};

/** How many custom domains a project holds at most (`domain.MaxProjectDomains`). */
const MAX_PROJECT_DOMAINS = 10;

/** The domain under which the server gives each project a name (`domains.projects_domain`). */
const PROJECTS_DOMAIN = "eu1.projects.example";

const DOMAIN_NOT_FOUND = errorBody("dom.not_found", "domain: not found");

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
const ROLE_ASSIGNMENT_NOT_FOUND = errorBody(
  "role_assignment.not_found",
  "role assignment not found",
);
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
  previews: Map<string, PreviewRecord>;
  policies: Map<string, PolicyRecord>;
  domains: Map<string, DomainRecord>;
  invitations: Map<string, InvitationRecord>;
  personalAccessTokens: Map<string, PersonalAccessTokenRecord>;
  teams: Map<string, TeamRecord>;
  /** Memberships, keyed by {@link membershipKey}. */
  memberships: Map<string, MembershipRecord>;
  users: Map<string, UserRecord>;
  roleAssignments: Map<string, RoleAssignmentRecord>;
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
    previews: new Map(),
    policies: new Map(),
    domains: new Map(),
    invitations: new Map(),
    personalAccessTokens: new Map(),
    teams: new Map(),
    memberships: new Map(),
    users: new Map(),
    roleAssignments: new Map(),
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
  "deployment.read",
  "release.read",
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
 * Who a personal access token request acts for. A bearer names its person as it always has. With no
 * bearer, the signed-in session's user does, and such a write must carry the session's CSRF token,
 * as the spec's cookie scheme requires.
 *
 * @param request - The request.
 * @returns The owner the token is kept under, and the CSRF token a cookie write must carry (`undefined`
 *   for a bearer); `undefined` when neither a bearer nor a signed-in session authenticates the request.
 */
function tokenOwnerOf(request: Request): { owner: string; csrf: string | undefined } | undefined {
  const bearer = bearerToken(request);
  if (bearer !== "") {
    return { owner: bearer, csrf: undefined };
  }
  const signed = signedInUser();
  return signed ? { owner: `user:${signed.userId}`, csrf: csrfTokenOf(signed.session) } : undefined;
}

/**
 * A cookie-authenticated write without the session's CSRF token is refused; a bearer is never
 * checked for one.
 *
 * @param request - The request.
 * @param csrf - The CSRF token a cookie write must carry, or `undefined` for a bearer.
 * @returns The refusal, or `undefined` when the request may go on.
 */
function csrfRefusalFor(request: Request, csrf: string | undefined): Response | undefined {
  if (csrf === undefined || request.headers.get("x-zitadel-csrf") === csrf) {
    return undefined;
  }
  return csrfRefusal();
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

/**
 * The publish body as the server decodes it: one branch per policy, each
 * with its own closed config, while an extra top-level key (the file's
 * `$schema`) is ignored.
 */
const PublishPolicyLooseBody = z.discriminatedUnion("policy", [
  authenticationPolicyFileSchema.loose(),
  clientAdmitPolicyFileSchema.loose(),
  factorEnrollmentPolicyFileSchema.loose(),
  passwordSetPolicyFileSchema.loose(),
  userCreatePolicyFileSchema.loose(),
]);

const [
  clientAdmitEvaluateBody,
  passwordSetEvaluateBody,
  userCreateEvaluateBody,
  authenticationEvaluateBody,
] = EvaluatePolicyBody.options;

/**
 * The evaluate body as the server decodes it. The generated schema is not
 * strict (orval's `strict.body: false`), so it would drop an unknown key the
 * server refuses with `req.invalid`: `config`, `input` and `facts` are closed
 * here, per policy, while an extra top-level key is ignored, as on publish.
 * The `authentication` branch is closed at the top level too, as its spec is.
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
  z.strictObject({
    ...authenticationEvaluateBody.shape,
    config: authenticationPolicyFileSchema.shape.config,
    facts: z.strictObject(authenticationEvaluateBody.shape.facts.unwrap().shape).optional(),
  }),
]);

/**
 * What `POST /policies/evaluate` answers for the checks of a sign-in: the
 * server's `fromAPICompletedFactors` (internal/api/policy.go) and
 * `domain.FactorTypes` (internal/domain/auth_check.go). A password and a
 * passkey's user verification are knowledge, a passkey is possession, and
 * `mfa_enforced` asks for both. A refusal has the server's code for the handoff
 * only, as in `PolicyService.Evaluate` (internal/service/policy_evaluate.go).
 *
 * @returns The decision, or `null` for a check the server refuses with
 *   `req.invalid`: a passkey without a payload, or a payload of another method.
 */
function evaluateAuthentication(
  config: { mfa_enforced?: boolean | undefined },
  operation: string,
  factors: readonly {
    method: string;
    payload?: { method: string; user_verified?: boolean | undefined } | undefined;
  }[],
): { allowed: boolean; code?: string; violations?: Record<string, unknown> } | null {
  let knowledge = false;
  let possession = false;
  for (const factor of factors) {
    if (factor.payload !== undefined && factor.payload.method !== factor.method) {
      return null;
    }
    if (factor.method === "password") {
      knowledge = true;
    }
    if (factor.method === "passkey") {
      if (factor.payload === undefined) {
        return null;
      }
      possession = true;
      knowledge ||= factor.payload.user_verified === true;
    }
  }
  if (config.mfa_enforced !== true || (knowledge && possession)) {
    return { allowed: true };
  }
  // Only the handoff refuses on the decision, so only it has a code. Without
  // a credential the server's handoff returns att.not_completed instead.
  const credential = factors.some((factor) =>
    ["password", "passkey", "sso"].includes(factor.method),
  );
  if (operation === "auth.attempt.hand_off" && credential) {
    return {
      allowed: false,
      code: "att.unmet_authentication_requirements",
      violations: { mfa: true },
    };
  }
  return { allowed: false, violations: { mfa: true } };
}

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

/** Puts a custom domain's TXT record into DNS, as its owner would at their provider. */
export function publishDomainRecord(domainId: string): void {
  const domain = store.domains.get(domainId);
  if (domain) {
    domain.published = true;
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
  // (server order): once the project has a role assignment — whether from this challenge
  // on an earlier call or from another challenge entirely — completion reports
  // it as already claimed instead of minting a second role assignment or silently
  // succeeding again. A completed challenge always has the role assignment, so it lands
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

/**
 * Mirror of the server's definition-time validation
 * (`internal/domain/flow_definition_validator.go`, ported to
 * `@zitadel/config/validate`): same rules, same fail-fast single-detail
 * `flowdef.invalid` envelope. Divergence kept deliberately lenient: the
 * schema-dependent subset runs only when `user_schema` resolves in the mock
 * store — the real server would refuse such a flow, but fixtures here may
 * name external URLs.
 * Returns null when the definition is valid.
 */
function invalidFlowDefinitionResponse(
  flowDefinition: Record<string, unknown>,
  schema: SchemaRecord | undefined,
): Response | null {
  const firstError = validateFlowDefinition(
    flowDefinition,
    schema?.body as object | undefined,
  ).find((issue) => issue.severity === "error");
  if (!firstError) {
    return null;
  }
  // The server wraps a producer's details in the envelope's `details` object
  // (`internal/api/error_handler.go`), so the reason arrives at
  // `details.details`, as the spec's object-typed `details` allows.
  return HttpResponse.json(
    errorBody("flowdef.invalid", "flow definition: invalid", { details: firstError.message }),
    { status: 400 },
  );
}

/**
 * The newest revision of the schema a flow's `user_schema` names, as the
 * server resolves it: a schema id stands for its `objectType`.
 */
function resolveUserSchema(projectId: string, ref: unknown): SchemaRecord | undefined {
  if (typeof ref !== "string") {
    return undefined;
  }
  const objectType = store.schemas.get(ref)?.objectType ?? ref;
  return [...store.schemas.values()]
    .filter((record) => record.projectId === projectId && record.objectType === objectType)
    .sort(compareNewestFirst)[0];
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
  for (const item of asArray(bundle.connections)) {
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
            revisionId: `connrev_${shortId()}`,
            updatedAt: now,
            seq: ++store.lastSeq,
            body: resource,
          }
        : {
            id: `conn_${shortId()}`,
            revisionId: `connrev_${shortId()}`,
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
  asArray(bundle.connections).forEach((item, index) => {
    const resource = isObject(item) ? item : {};
    const slug = bundleResourceHandle("idp", resource);
    const existing = [...store.idps.values()].find(
      (record) => record.projectId === projectId && record.slug === slug,
    );
    const fields = existing === undefined ? [] : immutableFieldsChanged(existing.body, resource);
    if (fields.length > 0) {
      failures.push({
        kind: "idp",
        index,
        handle: slug,
        code: "conn.field_immutable",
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

/** Everything a bundle carries, flattened for the digest, in input order. */
function bundleDigestEntries(
  bundle: Record<string, unknown>,
): { kind: string; handle: string; content: unknown }[] {
  const entries: { kind: string; handle: string; content: unknown }[] = [];
  const groups: [string, string][] = [
    ["schemas", "schema"],
    ["flow_definitions", "flow_definition"],
    ["connections", "idp"],
    ["applications", "application"],
  ];
  for (const [field, kind] of groups) {
    const items = bundle[field];
    if (!Array.isArray(items)) {
      continue;
    }
    for (const item of items) {
      const resource = isObject(item) ? item : {};
      entries.push({ kind, handle: bundleResourceHandle(kind, resource), content: resource });
    }
  }
  if (isObject(bundle.branding)) {
    entries.push({
      kind: "branding",
      handle: bundleResourceHandle("branding", bundle.branding),
      content: bundle.branding,
    });
  }
  if (isObject(bundle.oauth)) {
    entries.push({
      kind: "oauth",
      handle: bundleResourceHandle("oauth", bundle.oauth),
      content: bundle.oauth,
    });
  }
  return entries;
}

/**
 * The handle a pinned revision declares. Resolved from the store so a release
 * records the identity of the revision it pins, as the server does; `default`
 * for branding and OAuth settings, and the revision id itself when nothing in
 * the store answers.
 */
function pointerHandle(kind: string, revisionId: string): string {
  if (kind === "schema") {
    const record = store.schemas.get(revisionId);
    if (record?.objectType) {
      return record.objectType;
    }
  }
  if (kind === "flow_definition") {
    const record = store.flowDefinitions.get(revisionId);
    const name = record?.body.name;
    if (typeof name === "string") {
      return name;
    }
  }
  if (kind === "application") {
    const record = store.applicationRevisions.get(revisionId);
    if (record) {
      return record.slug;
    }
  }
  if (kind === "branding" || kind === "oauth") {
    return "default";
  }
  return revisionId;
}

/**
 * The project's default preview lifetime, applied when a preview deployment
 * omits `ttl`. A real project configures this; the mock stands in one value
 * for every project, matching the spec's "omitted, the project's default
 * applies" (create-deployment-request.yaml).
 */
const DEFAULT_PREVIEW_TTL = "P7D";

/** The milliseconds an ISO-8601 duration spans, or undefined when it is not one. */
function isoDurationMs(ttl: string): number | undefined {
  // The same shapes the server's parser takes (packages/go/ogenx): whole days
  // and a time part in hours, minutes or fractional seconds. Weeks, months and
  // years are not among them, so the mock refuses what the server would.
  const match = /^P(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+(?:\.\d+)?)S)?)?$/.exec(ttl);
  if (!match) {
    return undefined;
  }
  const [, days, hours, minutes, seconds] = match;
  // A bare `P` or `PT` carries no components and is not a duration.
  if ([days, hours, minutes, seconds].every((part) => part === undefined)) {
    return undefined;
  }
  return (
    Number(days ?? 0) * 86_400_000 +
    Number(hours ?? 0) * 3_600_000 +
    Number(minutes ?? 0) * 60_000 +
    Number(seconds ?? 0) * 1_000
  );
}

/** Turn a `ttl` (`PT30M`, `PT168H`, `P7D`) into an ISO expiry counted from now. */
function ttlToExpiry(ttl: string): string {
  const ms = isoDurationMs(ttl);
  if (ms === undefined) {
    return new Date().toISOString();
  }
  return new Date(Date.now() + ms).toISOString();
}

/** The project's primary origins, as exact URLs, sorted. */
function primaryOrigins(project: ProjectRecord): string[] {
  return project.origins
    .filter((origin) => origin.kind === "primary")
    .map((origin) => origin.pattern)
    .sort();
}

/**
 * The primary origins a project lists now, none for a project that is gone.
 *
 * @param projectId - The project.
 * @returns Its primary origins, as exact URLs, sorted.
 */
function listedPrimaries(projectId: string): string[] {
  const project = store.projects.get(projectId);

  return project === undefined ? [] : primaryOrigins(project);
}

/**
 * Compares two strings by code unit, which for the ASCII URLs the mock holds is
 * the byte order the server sorts them in (`strings.Compare`). `localeCompare`
 * orders punctuation differently, so `https://a.test:3000` would come before
 * `https://a.test.dev` here and after it on the server.
 *
 * @param a - The first string.
 * @param b - The second string.
 * @returns A negative number when `a` sorts first, a positive one when `b` does, else zero.
 */
function byteOrder(a: string, b: string): number {
  if (a < b) {
    return -1;
  }
  if (a > b) {
    return 1;
  }

  return 0;
}

/**
 * Whether a concrete origin matches one of the project's preview patterns. A
 * `*` in a pattern matches one or more characters that are not a dot, as the
 * origin rule (#1582) defines it.
 */
function matchesPreviewPattern(project: ProjectRecord, origin: string): boolean {
  for (const entry of project.origins) {
    if (entry.kind !== "preview") {
      continue;
    }
    const pattern = entry.pattern
      .replace(/[.*+?^${}()|[\]\\]/g, (ch) => (ch === "*" ? "\u0000" : `\\${ch}`))
      .replaceAll("\u0000", "[^.]+");
    if (new RegExp(`^${pattern}$`).test(origin)) {
      return true;
    }
  }
  return false;
}

/** The store key for a preview: unique per `(project, origin)`. */
function previewKey(projectId: string, origin: string): string {
  return `${projectId}\u0000${origin}`;
}

/** Whether a preview is still live: it exists and has not passed its expiry. */
function previewIsLive(preview: PreviewRecord | undefined): preview is PreviewRecord {
  return preview !== undefined && new Date(preview.expiresAt).getTime() > Date.now();
}

/**
 * The newest deployment to an origin, whatever it went there as and whether or
 * not it still serves it. The server's newest-per-origin read answers the
 * `expected_deployment_id` guard this way, which the contract words as "the
 * newest deployment to any of the preview URLs": a preview that was removed or
 * has expired is still the deployment a new one replaces. What serves the
 * origin now is a different question, which {@link servedOrigins} answers.
 *
 * @param projectId - The project.
 * @param origin - The origin.
 * @returns The newest deployment of the project that names the origin, if any.
 */
function newestDeploymentForOrigin(
  projectId: string,
  origin: string,
): DeploymentRecord | undefined {
  return projectDeployments(projectId).find((deployment) => {
    return deployment.targets.some((target) => {
      return target.origin === origin;
    });
  });
}

/**
 * An origin a deployment serves now.
 */
type ServedOrigin = {
  /**
   * The origin's URL.
   */
  origin: string;
  /**
   * The deployment that serves it.
   */
  deployment: DeploymentRecord;
  /**
   * Whether the deployment serves it as a primary origin or as a preview.
   */
  kind: "primary" | "preview";
  /**
   * The expiry of the preview the deployment serves it as, null for a primary
   * origin.
   */
  expiresAt: string | null;
};

/**
 * Where the deployments of a project are live now, one entry per origin a
 * deployment serves (a row of the server's deployment origins), newest
 * deployment first, decided row by row as the server's `RowServes` does.
 *
 * A primary row serves while its deployment is the project's newest primary
 * deployment, on every origin it names, whatever the project lists now. A
 * preview row serves while its deployment is the newest preview deployment to
 * that origin, the origin is not a primary origin of the project, and the
 * preview is live: removing the preview or letting it expire ends it without
 * rewriting the deployment, and a renewed preview is reported on the clock it
 * now runs on. One origin can be served by a primary row and a preview row at
 * once, as on the server. The live deployment list, the check that refuses to
 * revoke a served release and a deployment's status all read this.
 *
 * @param projectId - The project.
 * @param deployments - The project's deployments, newest first, which the
 * caller reads once.
 * @returns One entry for each origin of each deployment of the project that is
 * served.
 */
function servedOrigins(
  projectId: string,
  deployments: readonly DeploymentRecord[],
): ServedOrigin[] {
  const primaries = listedPrimaries(projectId);
  const previewed = new Set<string>();
  const served: ServedOrigin[] = [];
  const newestPrimary = firstPrimary(deployments);
  for (const deployment of deployments) {
    for (const { origin, expiresAt } of deployment.targets) {
      if (expiresAt === null) {
        if (deployment.id === newestPrimary?.id) {
          served.push({ origin, deployment, kind: "primary", expiresAt });
        }
        continue;
      }
      if (previewed.has(origin)) {
        continue;
      }
      previewed.add(origin);
      const preview = store.previews.get(previewKey(projectId, origin));
      if (previewIsLive(preview) && !primaries.includes(origin)) {
        served.push({ origin, deployment, kind: "preview", expiresAt: preview.expiresAt });
      }
    }
  }
  return served;
}

/**
 * What serves one origin of a project, as the server answers a live list for
 * an origin. It decides that with `OriginRowServes` rather than `RowServes`: a
 * primary row counts only while the project still lists the origin as a
 * primary origin, and a preview row only while it does not, so at most one row
 * serves an origin.
 *
 * @param projectId - The project.
 * @param origin - The origin asked about.
 * @param served - What serves in the project now.
 * @returns The entries that serve the origin: none, or one.
 */
function servedOn(
  projectId: string,
  origin: string,
  served: readonly ServedOrigin[],
): ServedOrigin[] {
  const listed = listedPrimaries(projectId);

  return served.filter((entry) => {
    if (entry.origin !== origin) {
      return false;
    }

    return entry.kind === "preview" || listed.includes(origin);
  });
}

/** The release metadata block, nulls written explicitly as the server does. */
function releaseMetadata(release: ReleaseRecord): Record<string, unknown> {
  return {
    message: release.message,
    git_sha: release.gitSha,
    git_dirty: release.gitDirty,
    created_at: release.createdAt,
    created_by: null,
    created_by_type: "service",
  };
}

/** The wire shape of a release, with its pointers. */
function releaseResponse(release: ReleaseRecord): Record<string, unknown> {
  return {
    id: release.id,
    project_id: release.projectId,
    content_hash: `${RELEASE_CONTENT_HASH_PREFIX}${release.contentHash}`,
    metadata: releaseMetadata(release),
    revoked_at: release.revokedAt,
    pointers: release.pointers,
  };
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

/**
 * A live deployment with every origin it serves.
 */
type LiveGroup = {
  /**
   * The deployment that serves the origins.
   */
  deployment: DeploymentRecord;
  /**
   * The origins it serves, with the expiry of each preview.
   */
  targets: DeploymentTargetRow[];
};

/**
 * The deployments that serve what a live list asked about, each with every
 * origin it serves, as the server attaches them.
 *
 * @param served - Everything that serves in the project now.
 * @param asked - The entries the live list asked about, all of them or the
 * ones for one origin.
 * @returns One group per matching deployment, newest first, as `served` is.
 */
function liveGroups(served: readonly ServedOrigin[], asked: readonly ServedOrigin[]): LiveGroup[] {
  const matched = new Set(
    asked.map((entry) => {
      return entry.deployment.id;
    }),
  );
  const groups = new Map<string, LiveGroup>();
  for (const entry of served) {
    if (!matched.has(entry.deployment.id)) {
      continue;
    }
    const group = groups.get(entry.deployment.id) ?? { deployment: entry.deployment, targets: [] };
    group.targets.push({ origin: entry.origin, expiresAt: entry.expiresAt });
    groups.set(entry.deployment.id, group);
  }

  return [...groups.values()];
}

/**
 * The ids of the deployments that serve at least one origin.
 *
 * @param served - What serves in a project now.
 * @returns The ids of the deployments in `served`.
 */
function servingIds(served: readonly ServedOrigin[]): ReadonlySet<string> {
  return new Set(
    served.map((entry) => {
      return entry.deployment.id;
    }),
  );
}

/** Whether a deployment has this release and exactly these origins. */
function repeats(deployment: DeploymentRecord, releaseId: string, origins: string[]): boolean {
  const named = deployment.targets.map((target) => target.origin).sort();
  const wanted = [...origins].sort();
  return (
    deployment.releaseId === releaseId &&
    named.length === wanted.length &&
    named.every((origin, index) => origin === wanted[index])
  );
}

/**
 * The wire shape of a deployment, optionally over a restricted target set.
 *
 * @param deployment - The deployment.
 * @param serving - The ids of the deployments that serve an origin of its
 * project now. It is `live` while it is among them, and `inactive` once a later
 * deployment, or its previews expiring or being removed, leaves it serving
 * nothing.
 * @param targets - The targets to report, all of them when not given.
 * @param expand - Whether to expand its release.
 * @returns The deployment as the API answers it.
 */
function deploymentResponse(
  deployment: DeploymentRecord,
  serving: ReadonlySet<string>,
  targets: DeploymentTargetRow[] = deployment.targets,
  expand?: { release: boolean },
): Record<string, unknown> {
  const status = serving.has(deployment.id) ? "live" : "inactive";
  const body: Record<string, unknown> = {
    id: deployment.id,
    project_id: deployment.projectId,
    release_id: deployment.releaseId,
    targets: targets.map((target) => ({ origin: target.origin })),
    kind: deploymentKind(deployment),
    status,
    deployed_at: deployment.deployedAt,
    metadata: {
      reason: deployment.reason,
      message: deployment.message,
      rollback_to: deployment.rollbackTo,
      deployed_by: null,
      deployed_by_type: "service",
    },
  };
  if (expand?.release) {
    const release = store.releases.get(deployment.releaseId);
    if (release) {
      body.release = releaseResponse(release);
    }
  }
  return body;
}

/**
 * The wire shape of a deployment a write answers with. The server reports the
 * deployment it wrote, or the one a refused write would have replaced, as live
 * without asking what serves (`toAPIDeployment(..., api.DeploymentStatusLive)`
 * in apps/api/internal/api/deployment.go), so this does too.
 *
 * @param deployment - The deployment the write answers with.
 * @returns The deployment as the API answers it, `live`.
 */
function answeredLive(deployment: DeploymentRecord): Record<string, unknown> {
  return deploymentResponse(deployment, new Set([deployment.id]));
}

/**
 * The refusal of a write whose `expected_deployment_id` is not the deployment
 * it replaces. It names that deployment, the newest to the targets whether or
 * not a removed or expired preview still serves them, as live.
 *
 * @param newest - The deployment the write replaces, if there is one.
 * @returns The `409 dep.conflict` answer, naming no deployment when there is none.
 */
function guardConflict(newest: DeploymentRecord | undefined) {
  let named: Record<string, unknown> | null = null;
  if (newest !== undefined) {
    named = answeredLive(newest);
  }

  return HttpResponse.json(
    errorBody(
      "dep.conflict",
      "deployment: the newest deployment to the targets does not match expected_deployment_id",
      { deployment: named },
    ),
    { status: 409 },
  );
}

/**
 * Create-or-dedup a release: an existing release with the same content answers
 * 200 and allocates nothing; otherwise a new record is written and answers 201.
 * `makePointers` is deferred so a bundle only materialises revisions when the
 * release is new, not on a deduped resubmission.
 */
function upsertRelease(
  projectId: string,
  digest: string,
  makePointers: () => ReleasePointer[],
  data: Record<string, unknown>,
) {
  const existing = [...store.releases.values()].find(
    (release) => release.projectId === projectId && release.contentHash === digest,
  );
  if (existing) {
    return HttpResponse.json(releaseResponse(existing), { status: 200 });
  }
  const id = `rel_${shortId()}`;
  const record: ReleaseRecord = {
    id,
    projectId,
    contentHash: digest,
    pointers: makePointers(),
    message: typeof data.message === "string" ? data.message : null,
    gitSha: typeof data.git_sha === "string" ? data.git_sha : null,
    gitDirty: data.git_dirty === true,
    createdAt: nowIso(),
    revokedAt: null,
    seq: ++store.lastSeq,
  };
  store.releases.set(id, record);
  return HttpResponse.json(releaseResponse(record), { status: 201 });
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
    project_member: { role: invitation.role },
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

/** The TXT record that proves a custom domain. */
function domainDnsRecord(domain: DomainRecord): AddProjectDomain201["dns_records"][number] {
  return { type: "TXT", name: `_zitadel-challenge.${domain.hostname}`, value: domain.value };
}

/** The name the server gives a project: its ID, as in `domain.ProjectHostname`. */
function projectHostname(projectId: string): string {
  return `${projectId}.${PROJECTS_DOMAIN}`;
}

/** Whether a domain is the name the server gave its project. */
function isGiven(domain: DomainRecord): boolean {
  return domain.hostname === projectHostname(domain.projectId);
}

/** A custom domain as every operation answers it. */
function domainResponse(domain: DomainRecord): AddProjectDomain201 {
  return {
    id: domain.id,
    hostname: domain.hostname,
    status: domain.verifiedAt === null ? "pending" : "verified",
    dns_records: isGiven(domain)
      ? []
      : [
          domainDnsRecord(domain),
          { type: "CNAME", name: domain.hostname, value: projectHostname(domain.projectId) },
        ],
    ...addressesOn(domain),
    created_at: domain.createdAt,
    ...(domain.verifiedAt === null ? {} : { verified_at: domain.verifiedAt }),
  };
}

/** Where the project's login and OAuth issuer are on a custom domain: nowhere until it is verified. */
function addressesOn(
  domain: DomainRecord | undefined,
): Pick<GetProject200, "issuer" | "login_url"> {
  if (domain === undefined || domain.verifiedAt === null) {
    return { issuer: null, login_url: null };
  }
  const origin = `https://${domain.hostname}`;
  return { issuer: origin, login_url: `${origin}/login` };
}

/**
 * Where a project is reached: the API and the MCP endpoint at the address the
 * request came to, and the login on the domain the project verified first,
 * where the name the server gave it comes after its own.
 */
function projectAddresses(
  projectId: string,
  request: Request,
): Pick<GetProject200, "api_url" | "mcp_url" | "issuer" | "login_url"> {
  const apiUrl = apiBaseUrl(new URL(request.url).origin);
  const verified = projectDomains(projectId)
    .filter((domain) => domain.verifiedAt !== null)
    .sort(
      (a, b) =>
        Number(isGiven(a)) - Number(isGiven(b)) ||
        Date.parse(a.verifiedAt ?? "") - Date.parse(b.verifiedAt ?? ""),
    );
  return { api_url: apiUrl, mcp_url: `${apiUrl}/mcp`, ...addressesOn(verified[0]) };
}

/** The project's custom domains, oldest first, as the server lists them. */
function projectDomains(projectId: string): DomainRecord[] {
  return [...store.domains.values()]
    .filter((domain) => domain.projectId === projectId)
    .sort((a, b) => a.seq - b.seq);
}

/** The project's custom domain `id`, if it holds one. */
function projectDomain(projectId: string, id: string): DomainRecord | undefined {
  const domain = store.domains.get(id);
  return domain?.projectId === projectId ? domain : undefined;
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
 * A role assignment as every read answers it, its principal a ref: a user's id, or a team's id and name.
 *
 * @param assignment - The stored role assignment.
 * @returns The role assignment's wire shape.
 */
function roleAssignmentResponse(assignment: RoleAssignmentRecord): Record<string, unknown> {
  return {
    id: assignment.id,
    project_id: assignment.projectId,
    object_type: "project",
    role: assignment.role,
    created_at: assignment.createdAt,
    expires_at: assignment.expiresAt,
    ...("user_id" in assignment.principal
      ? { user: assignment.principal }
      : {
          team: {
            ...assignment.principal,
            ...(store.teams.has(assignment.principal.team_id)
              ? { name: store.teams.get(assignment.principal.team_id)?.name }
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

/** What the role assignment list accepts, as `internal/service/role_assignment.go` builds its filters. */
const ROLE_ASSIGNMENT_FILTER_RULES: Readonly<Record<string, FilterRule>> = {
  created_at: TIMESTAMP_RULE,
  expires_at: { ...TIMESTAMP_RULE, nullable: true },
  user_id: TEXT_RULE,
  team_id: TEXT_RULE,
  role: {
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
 * A role assignment's value for a filter or sort field.
 *
 * @param assignment - The role assignment.
 * @param field - The filter or sort field.
 * @returns The value, or null when the role assignment has none.
 */
function roleAssignmentField(assignment: RoleAssignmentRecord, field: string): string | null {
  switch (field) {
    case "created_at":
      return assignment.createdAt;
    case "expires_at":
      return assignment.expiresAt;
    case "id":
      return assignment.id;
    case "role":
      return assignment.role;
    case "user_id":
      return "user_id" in assignment.principal ? assignment.principal.user_id : null;
    default:
      return "team_id" in assignment.principal ? assignment.principal.team_id : null;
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
 * A role assignment with its principal expanded: `schema`, `attributes` and `metadata`
 * on a user, `status`, `created_at` and `updated_at` on a team. A principal
 * that cannot be loaded stays a bare ref.
 *
 * @param assignment - The role assignment.
 * @returns The role assignment as an expanded read answers it.
 */
function expandedRoleAssignmentResponse(assignment: RoleAssignmentRecord): Record<string, unknown> {
  const base = roleAssignmentResponse(assignment);
  if ("user_id" in assignment.principal) {
    const user = store.users.get(assignment.principal.user_id);
    if (user === undefined) {
      return base;
    }
    const { schema, attributes, metadata } = userResponse(user);
    return { ...base, user: { ...assignment.principal, schema, attributes, metadata } };
  }
  const team = store.teams.get(assignment.principal.team_id);
  if (team === undefined) {
    return base;
  }
  const { status, created_at, updated_at } = teamResponse(team);
  return { ...base, team: { ...assignment.principal, status, created_at, updated_at } };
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
 * Why a request on `projectId` is refused before its body is read: no bearer
 * (401), or the secret of another project (403 `auth.project_mismatch`). An operation that declares its own code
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
  const bearer = bearerProjectId(request);
  if (bearer === undefined) {
    return HttpResponse.json(errorBody("auth.unauthorized", "missing or invalid credentials"), {
      status: 401,
    });
  }
  if (bearer !== projectId) {
    // As the server answers a secret on another project's path, before it
    // looks anything up.
    return HttpResponse.json(
      errorBody("auth.project_mismatch", "the credential belongs to another project"),
      { status: 403 },
    );
  }
  if (projectNotFound !== undefined && !store.projects.has(projectId)) {
    return HttpResponse.json(errorBody(projectNotFound, "project not found"), { status: 404 });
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
        ...projectAddresses(project.id, request),
      };
      return HttpResponse.json(responseBody, { status: 201 });
    }),

    http.get("*/projects/:project_id", ({ params, request }) => {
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
        ...projectAddresses(project.id, request),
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

    // --- releases --------------------------------------------------------
    // A release is assembled from a bundle (the CLI's form) or from pointers.
    // The content digest dedupes a re-submission; revoke blocks it from ever
    // being served again. The Go handlers are unimplemented stubs.

    // `POST /releases/build` — the CLI's path: build a release from the
    // `.zitadel/` bundle, reusing matching revisions and allocating the rest.
    http.post("*/projects/:project_id/releases/build", async ({ params, request }) => {
      const raw = await readJson(request);
      if (raw === null) {
        return HttpResponse.json(INVALID_JSON, { status: 400 });
      }
      const body = parse(buildReleaseRequestSchema, raw);
      if (!body.ok) {
        return body.response;
      }
      const project = store.projects.get(pathProject(params));
      if (!project) {
        return HttpResponse.json(errorBody("rel.project_not_found", "release: project not found"), {
          status: 404,
        });
      }
      const data = body.data as Record<string, unknown>;
      if (!isObject(data.bundle)) {
        return HttpResponse.json(errorBody("rel.invalid", "release: a build carries a bundle"), {
          status: 400,
        });
      }
      const bundle = data.bundle;
      // A connection's fixed fields are checked before anything is written, as
      // the service checks them inside the build's transaction: a bundle that
      // would change one is refused whole rather than revising it. The service
      // also validates each policy against its template and refuses two for
      // one operation. Every refused resource is reported at once under
      // `rel.invalid`.
      const refused = [...bundleIdpFailures(project.id, bundle), ...bundlePolicyFailures(bundle)];
      if (refused.length > 0) {
        return HttpResponse.json(
          errorBody("rel.invalid", "release: the bundle has invalid resources", {
            resources: refused,
          }),
          { status: 400 },
        );
      }
      const entries = bundleDigestEntries(bundle);
      const total = entries.length + asArray(bundle.policies).length;
      if (total === 0 || total > 50) {
        return HttpResponse.json(
          errorBody("rel.invalid", "release: a bundle carries between 1 and 50 resources"),
          { status: 400 },
        );
      }
      // Policies are published before the lookup, and the digest takes their
      // revision ids: see publishBundlePolicies.
      const policyPointers = publishBundlePolicies(project.id, bundle);
      for (const pointer of policyPointers) {
        entries.push({ kind: "policy", handle: pointer.handle, content: pointer.revision_id });
      }
      // `makePointers` is deferred so a bundle only materialises the other
      // revisions when the release is new, not on a deduped resubmission.
      return upsertRelease(
        project.id,
        contentDigest(entries),
        () => materializeBundle(project.id, bundle, policyPointers),
        data,
      );
    }),

    // `POST /releases` — pin pre-existing revision ids. Not a CLI flow, kept for
    // contract completeness.
    http.post("*/projects/:project_id/releases", async ({ params, request }) => {
      const raw = await readJson(request);
      if (raw === null) {
        return HttpResponse.json(INVALID_JSON, { status: 400 });
      }
      const body = parse(CreateReleaseBody, raw);
      if (!body.ok) {
        return body.response;
      }
      const project = store.projects.get(pathProject(params));
      if (!project) {
        return HttpResponse.json(errorBody("rel.project_not_found", "release: project not found"), {
          status: 404,
        });
      }
      // The body's zod requires `pointers`, so a create without them is
      // refused above as malformed.
      const data = body.data as Record<string, unknown>;
      const pointers = body.data.pointers.map((item) => {
        const pointer = item as { kind: string; revision_id: string };
        return {
          kind: pointer.kind,
          handle: pointerHandle(pointer.kind, pointer.revision_id),
          revision_id: pointer.revision_id,
        };
      });
      const digest = contentDigest(
        pointers.map((pointer) => ({
          kind: pointer.kind,
          handle: pointer.handle,
          content: pointer.revision_id,
        })),
      );
      return upsertRelease(project.id, digest, () => pointers, data);
    }),

    http.get("*/projects/:project_id/releases", ({ params, request }) => {
      const query = parse(ListReleasesQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const contentHash = queryRecord(request).content_hash;
      const releases = [...store.releases.values()]
        .filter((release) => release.projectId === pathProject(params))
        .filter((release) =>
          contentHash === undefined
            ? true
            : `${RELEASE_CONTENT_HASH_PREFIX}${release.contentHash}` === contentHash,
        )
        .sort((a, b) => b.seq - a.seq)
        .map((release) => ({
          id: release.id,
          project_id: release.projectId,
          content_hash: `${RELEASE_CONTENT_HASH_PREFIX}${release.contentHash}`,
          metadata: releaseMetadata(release),
          revoked_at: release.revokedAt,
        }));
      return HttpResponse.json({ releases });
    }),

    http.get("*/projects/:project_id/releases/:release_id", ({ params }) => {
      const path = parse(GetReleaseParams, params);
      if (!path.ok) {
        return path.response;
      }
      const release = store.releases.get(path.data.release_id);
      if (!release || release.projectId !== pathProject(params)) {
        return HttpResponse.json(errorBody("rel.not_found", "release: not found"), { status: 404 });
      }
      return HttpResponse.json(releaseResponse(release));
    }),

    http.post("*/projects/:project_id/releases/:release_id/revoke", ({ params }) => {
      const path = parse(RevokeReleaseParams, params);
      if (!path.ok) {
        return path.response;
      }
      const release = store.releases.get(path.data.release_id);
      if (!release || release.projectId !== pathProject(params)) {
        return HttpResponse.json(errorBody("rel.not_found", "release: not found"), { status: 404 });
      }
      if (release.revokedAt !== null) {
        return HttpResponse.json(releaseResponse(release), { status: 200 });
      }

      // A release an origin still serves cannot be revoked: what is live on an
      // origin must not pin it. Each origin names the deployment that pins the
      // release there, and whether it is a primary origin or a preview.
      const servedBy = servedOrigins(release.projectId, projectDeployments(release.projectId))
        .filter((entry) => {
          return entry.deployment.releaseId === release.id;
        })
        .map((entry) => {
          return { origin: entry.origin, deployment_id: entry.deployment.id, kind: entry.kind };
        });
      if (servedBy.length > 0) {
        return HttpResponse.json(
          errorBody("rel.in_use", "release: still served by an origin", {
            origins: servedBy.sort((a, b) => {
              return byteOrder(a.origin, b.origin);
            }),
          }),
          { status: 409 },
        );
      }

      release.revokedAt = nowIso();
      return HttpResponse.json(releaseResponse(release), { status: 200 });
    }),

    // --- deployments -----------------------------------------------------
    // A deployment makes a release live on a set of targets, expanding
    // `primary` to the project's primary origins. It is idempotent on what is
    // served and append-only; rollback re-applies an earlier one. Each one
    // freezes the variables of its kind; a rollback reuses the restored set.

    http.post("*/projects/:project_id/deployments", async ({ params, request }) => {
      const raw = await readJson(request);
      if (raw === null) {
        return HttpResponse.json(INVALID_JSON, { status: 400 });
      }
      const body = parse(CreateDeploymentBody, raw);
      if (!body.ok) {
        return body.response;
      }
      const project = store.projects.get(pathProject(params));
      if (!project) {
        return HttpResponse.json(errorBody("env.project_not_found", "project not found"), {
          status: 404,
        });
      }

      const data = body.data as Record<string, unknown>;
      const hasReleaseId = typeof data.release_id === "string";
      const hasContentHash = typeof data.content_hash === "string";
      if (hasReleaseId === hasContentHash) {
        return HttpResponse.json(
          errorBody("dep.invalid", "deployment: name the release by exactly one of id or digest"),
          { status: 400 },
        );
      }
      const release = hasReleaseId
        ? store.releases.get(data.release_id as string)
        : [...store.releases.values()].find(
            // In this project: another project built from the same scaffold
            // holds a release with the very same digest.
            (candidate) =>
              candidate.projectId === project.id &&
              `${RELEASE_CONTENT_HASH_PREFIX}${candidate.contentHash}` === data.content_hash,
          );
      if (!release || release.projectId !== project.id) {
        return HttpResponse.json(errorBody("rel.not_found", "release: not found"), { status: 404 });
      }
      if (release.revokedAt !== null) {
        return HttpResponse.json(errorBody("rel.revoked", "release: revoked"), { status: 409 });
      }

      const requested = data.targets as "primary" | string[];
      const previewUrls = requested === "primary" ? [] : requested;
      const sawPreview = requested !== "primary";
      // The contract's preview URLs are unique items: a repeated one is a
      // malformed request, not something to fold quietly.
      if (new Set(previewUrls).size !== previewUrls.length) {
        return HttpResponse.json(errorBody("req.invalid", "deployment: targets must be unique"), {
          status: 400,
        });
      }
      const primaries = primaryOrigins(project);
      if (!sawPreview && primaries.length === 0) {
        return HttpResponse.json(
          errorBody("dep.invalid", "deployment: the project has no primary origin"),
          { status: 400 },
        );
      }
      const resolved = new Set<string>(sawPreview ? [] : primaries);
      for (const target of previewUrls) {
        if (primaries.includes(target)) {
          return HttpResponse.json(
            errorBody(
              "dep.invalid",
              "deployment: deploy to primary origins with the primary target",
            ),
            { status: 400 },
          );
        }
        if (matchesPreviewPattern(project, target)) {
          resolved.add(target);
          continue;
        }
        return HttpResponse.json(
          errorBody(
            "proj.origin_not_allowed",
            `deployment: ${target} is neither a primary origin nor a preview URL of the project`,
          ),
          { status: 403 },
        );
      }
      const requestedTtl = typeof data.ttl === "string" ? data.ttl : undefined;
      if (requestedTtl !== undefined && !sawPreview) {
        return HttpResponse.json(
          errorBody("dep.invalid", "deployment: ttl is only valid for preview URLs"),
          { status: 400 },
        );
      }
      // A preview URL expires, so a deployment to one always gets a ttl. An
      // omitted ttl is not refused: the project's default applies, per
      // create-deployment-request.yaml, so a caller (the CLI included) need not
      // pin a lifetime of its own. A primary-only deployment keeps none.
      const ttl = sawPreview ? (requestedTtl ?? DEFAULT_PREVIEW_TTL) : undefined;
      // Resolved up here: the preview rows are renewed from this ttl before the
      // new deployment, which carries the same expiry, is written below.
      const expiresAt = sawPreview && ttl ? ttlToExpiry(ttl) : null;

      const targets = [...resolved].sort();
      const expectedId =
        typeof data.expected_deployment_id === "string" ? data.expected_deployment_id : undefined;
      // The contract's guard: the newest primary deployment, or the newest
      // deployment to any of the preview URLs. An id given where there is no
      // such deployment does not match either, and the answer names none.
      if (expectedId !== undefined) {
        const newest = sawPreview
          ? targets
              .map((origin) => newestDeploymentForOrigin(project.id, origin))
              .filter((deployment): deployment is DeploymentRecord => deployment !== undefined)
              .sort((a, b) => b.seq - a.seq)[0]
          : newestPrimaryDeployment(project.id);
        if (newest?.id !== expectedId) {
          return guardConflict(newest);
        }
      }

      // A preview deploy always renews its targets' previews — writing a new one
      // or extending the live one's expiry from this deploy's ttl — so
      // re-deploying unchanged content keeps the preview URL alive rather than
      // letting it expire on its old clock.
      if (sawPreview && expiresAt !== null) {
        for (const origin of targets) {
          const key = previewKey(project.id, origin);
          const existing = store.previews.get(key);
          // Renew a still-live preview in place (keep its creation time and
          // order); but an expired one is gone, so redeploying it is a new
          // preview and gets a fresh createdAt/seq rather than resurrecting
          // stale metadata that would missort it in `preview list`.
          const live = previewIsLive(existing);
          store.previews.set(key, {
            projectId: project.id,
            origin,
            expiresAt,
            createdAt: live ? existing.createdAt : nowIso(),
            seq: live ? existing.seq : ++store.lastSeq,
          });
        }
      }

      // Idempotent on what is served: when the newest primary deployment has
      // this release and these origins it is returned unchanged. Never for
      // preview URLs: the contract has a preview deploy always write a new
      // deployment (201), which is how its expiry is renewed.
      const newestPrimary = newestPrimaryDeployment(project.id);
      if (!sawPreview && newestPrimary && repeats(newestPrimary, release.id, targets)) {
        return HttpResponse.json(answeredLive(newestPrimary), { status: 200 });
      }

      const id = `dep_${shortId()}`;
      const createdAt = nowIso();
      const record: DeploymentRecord = {
        id,
        projectId: project.id,
        releaseId: release.id,
        targets: targets.map((origin) => ({ origin, expiresAt: sawPreview ? expiresAt : null })),
        reason: data.reason === "rollback" ? "rollback" : "deploy",
        message: typeof data.message === "string" ? data.message : null,
        rollbackTo: null,
        deployedAt: createdAt,
        seq: ++store.lastSeq,
        variables: frozenVariables(store.variables, project.id, sawPreview ? "preview" : "primary"),
      };
      store.deployments.set(id, record);
      return HttpResponse.json(answeredLive(record), { status: 201 });
    }),

    http.get("*/projects/:project_id/deployments", ({ params, request }) => {
      // URLs carry strings and the generated zod does not coerce: `live` is a
      // boolean, `limit` an int and `expand` an array, so build those before
      // validating, the way the schemas list handler coerces `limit`.
      const record = queryRecord(request);
      const expandRelease = (request.url.match(/[?&]expand=release\b/) ?? []).length > 0;
      const { live: liveRaw, limit, expand: _expand, ...rest } = record;
      const query = parse(ListDeploymentsQueryParams, {
        ...rest,
        ...(liveRaw === undefined ? {} : { live: liveRaw === "true" }),
        ...(limit === undefined ? {} : { limit: Number(limit) }),
        ...(expandRelease ? { expand: ["release"] } : {}),
      });
      if (!query.ok) {
        return query.response;
      }
      const origin = record.origin;
      const releaseId = query.data.release_id;
      const live = liveRaw === "true";
      const ofRelease = (deployment: DeploymentRecord): boolean => {
        return releaseId === undefined || deployment.releaseId === releaseId;
      };

      const deployments = projectDeployments(pathProject(params));
      const served = servedOrigins(pathProject(params), deployments);
      const serving = servingIds(served);
      let items: Record<string, unknown>[];
      if (live) {
        let asked = served;
        if (origin !== undefined) {
          asked = servedOn(pathProject(params), origin, served);
        }
        const groups = liveGroups(served, asked).filter((group) => {
          return ofRelease(group.deployment);
        });
        items = groups.map((group) => {
          return deploymentResponse(group.deployment, serving, group.targets, {
            release: expandRelease,
          });
        });
      } else {
        let named = deployments.filter(ofRelease);
        if (origin !== undefined) {
          named = named.filter((deployment) => {
            return deployment.targets.some((target) => {
              return target.origin === origin;
            });
          });
        }
        items = named.map((deployment) => {
          return deploymentResponse(deployment, serving, deployment.targets, {
            release: expandRelease,
          });
        });
      }
      // The real cursor is opaque; the mock's is the next start index, like the
      // schemas list. A target beyond the first page is only reachable by
      // following the cursor, so a caller that needs the whole history pages
      // through it rather than reading the first page alone.
      const start = query.data.page_token === undefined ? 0 : Number(query.data.page_token);
      if (!Number.isInteger(start) || start < 0) {
        return HttpResponse.json(errorBody("req.invalid", "invalid page token"), { status: 400 });
      }
      const page = items.slice(start, start + query.data.limit);
      const next =
        start + query.data.limit < items.length ? String(start + query.data.limit) : undefined;
      return HttpResponse.json({ deployments: page, next_page_token: next });
    }),

    http.get("*/projects/:project_id/deployments/:deployment_id", ({ params }) => {
      const path = parse(GetDeploymentParams, params);
      if (!path.ok) {
        return path.response;
      }
      const deployment = store.deployments.get(path.data.deployment_id);
      if (!deployment || deployment.projectId !== pathProject(params)) {
        return HttpResponse.json(errorBody("dep.not_found", "deployment: not found"), {
          status: 404,
        });
      }
      const deployments = projectDeployments(deployment.projectId);
      const serving = servingIds(servedOrigins(deployment.projectId, deployments));

      return HttpResponse.json(deploymentResponse(deployment, serving));
    }),

    http.post(
      "*/projects/:project_id/deployments/:deployment_id/rollback",
      async ({ params, request }) => {
        const path = parse(RollbackDeploymentParams, params);
        if (!path.ok) {
          return path.response;
        }
        const raw = (await readJson(request)) ?? {};
        const body = parse(RollbackDeploymentBody, raw);
        if (!body.ok) {
          return body.response;
        }
        // As on the server, project access is checked first: a write to a
        // project it does not hold is env.project_not_found.
        const project = store.projects.get(pathProject(params));
        if (!project) {
          return HttpResponse.json(errorBody("env.project_not_found", "project not found"), {
            status: 404,
          });
        }
        const target = store.deployments.get(path.data.deployment_id);
        if (!target || target.projectId !== project.id) {
          return HttpResponse.json(errorBody("dep.not_found", "deployment: not found"), {
            status: 404,
          });
        }

        // Only a deployment to primary origins can be rolled back. It restores
        // the origins it froze, listed or not.
        if (target.targets.some((row) => row.expiresAt !== null)) {
          return HttpResponse.json(
            errorBody(
              "dep.invalid",
              "deployment: a deployment to preview URLs cannot be rolled back",
            ),
            { status: 400 },
          );
        }
        const release = store.releases.get(target.releaseId);
        if (release?.revokedAt) {
          return HttpResponse.json(errorBody("rel.revoked", "release: revoked"), { status: 409 });
        }

        const origins = target.targets.map((row) => row.origin);
        // The optimistic guard: the deployment the caller believes is the newest
        // primary one. A mismatch is a deploy that raced in.
        const rollbackData = body.data as Record<string, unknown>;
        const expectedRollbackId =
          typeof rollbackData.expected_deployment_id === "string"
            ? rollbackData.expected_deployment_id
            : undefined;
        const newestPrimary = newestPrimaryDeployment(project.id);
        if (expectedRollbackId !== undefined && newestPrimary?.id !== expectedRollbackId) {
          return guardConflict(newestPrimary);
        }
        if (newestPrimary && repeats(newestPrimary, target.releaseId, origins)) {
          return HttpResponse.json(answeredLive(newestPrimary), { status: 200 });
        }

        const id = `dep_${shortId()}`;
        const record: DeploymentRecord = {
          id,
          projectId: project.id,
          releaseId: target.releaseId,
          targets: origins.sort().map((origin) => ({ origin, expiresAt: null })),
          reason: "rollback",
          message:
            typeof (body.data as Record<string, unknown>).message === "string"
              ? ((body.data as Record<string, unknown>).message as string)
              : null,
          rollbackTo: target.id,
          deployedAt: nowIso(),
          seq: ++store.lastSeq,
          variables: target.variables,
        };
        store.deployments.set(id, record);
        return HttpResponse.json(answeredLive(record), { status: 201 });
      },
    ),

    // --- previews --------------------------------------------------------
    // A preview is written by a preview deployment above and lives until it
    // expires or is removed here. There is no create endpoint. Kept in its own
    // block so parallel PRs do not collide. Auth matches the deployments
    // endpoints: no bearer check, so the narrower preview token the CLI uses
    // works — the Go handlers are unimplemented stubs regardless.

    http.get("*/projects/:project_id/previews", ({ params, request }) => {
      const path = parse(ListProjectPreviewsParams, params);
      if (!path.ok) {
        return path.response;
      }
      // `limit` arrives as a string on the URL and the generated zod does not
      // coerce, so build it before validating, as the deployments list does.
      const record = queryRecord(request);
      const { limit, ...rest } = record;
      const query = parse(ListProjectPreviewsQueryParams, {
        ...rest,
        ...(limit === undefined ? {} : { limit: Number(limit) }),
      });
      if (!query.ok) {
        return query.response;
      }

      const live = [...store.previews.values()]
        .filter((preview) => preview.projectId === path.data.project_id && previewIsLive(preview))
        .sort(compareNewestFirst)
        .map((preview) => ({
          origin: preview.origin,
          expires_at: preview.expiresAt,
          created_at: preview.createdAt,
        }));

      // Offset paging, like the schemas list: the opaque real cursor is the next
      // start index here, a page is `limit` rows from it, and a token the mock
      // never minted is rejected with req.invalid. `next_page_token` is the next
      // start when more rows remain, else null.
      const start = query.data.page_token === undefined ? 0 : Number(query.data.page_token);
      if (!Number.isInteger(start) || start < 0) {
        return HttpResponse.json(errorBody("req.invalid", "invalid page token"), { status: 400 });
      }
      const previews = live.slice(start, start + query.data.limit);
      const nextPageToken =
        start + query.data.limit < live.length ? String(start + query.data.limit) : null;
      const out = parseOut(ListProjectPreviewsResponse, {
        previews,
        next_page_token: nextPageToken,
      });
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    http.post("*/projects/:project_id/previews/remove", async ({ params, request }) => {
      const path = parse(RemoveProjectPreviewParams, params);
      if (!path.ok) {
        return path.response;
      }
      const raw = await readJson(request);
      if (raw === null) {
        return HttpResponse.json(INVALID_JSON, { status: 400 });
      }
      const body = parse(RemoveProjectPreviewBody, raw);
      if (!body.ok) {
        return body.response;
      }

      // Idempotent: a URL with no live preview answers 204 too. The preview row
      // is what admits the URL, so deleting it is the whole removal: the live
      // previews list and the live deployments view both stop showing the URL
      // because its preview is gone. The deployments that served it keep their
      // real target timestamps — removing a preview ends it, it does not rewrite
      // the history of what ran where and when.
      store.previews.delete(previewKey(path.data.project_id, body.data.origin));
      return new HttpResponse(null, { status: 204 });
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
      // The role assignment, not the polled challenge, is the claim source of truth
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
    http.post("*/projects/:project_id/users/query", async ({ request }) => {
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
                // The mock makes no personal teams: sign-in does, and the
                // mock has none.
                personal: false,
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

    http.post("*/projects/:project_id/schemas", async ({ params, request }) => {
      const query = parse(PublishSchemaQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }

      const raw = await readJson(request);
      if (raw === null) {
        return HttpResponse.json(INVALID_JSON, { status: 400 });
      }
      const issues = schemaFileIssues(raw);
      if (issues.length > 0) {
        return HttpResponse.json(
          errorBody("sch.invalid_request", "request does not conform to spec", { issues }),
          { status: 400 },
        );
      }

      const schemaBody = raw as unknown as GetSchema200Schema;
      const id = `sch_${shortId()}`;
      const createdAt = nowIso();
      store.schemas.set(id, {
        id,
        projectId: pathProject(params),
        objectType: schemaObjectType(schemaBody),
        createdAt,
        seq: ++store.lastSeq,
        body: schemaBody,
      });
      const responseBody: PublishSchema201 = {
        id,
        schema: schemaBody,
        metadata: { created_at: createdAt },
      };
      return HttpResponse.json(responseBody, { status: 201 });
    }),

    http.get("*/projects/:project_id/schemas", ({ params, request }) => {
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
        .filter((r) => r.projectId === pathProject(params))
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

    http.get("*/projects/:project_id/schemas/:schema_id", ({ params, request }) => {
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

    http.post("*/projects/:project_id/flow_definitions", async ({ params, request }) => {
      const raw = await readJson(request);
      if (raw === null) {
        return HttpResponse.json(INVALID_JSON, { status: 400 });
      }
      const body = parse(createFlowDefinitionRequestSchema, raw);
      if (!body.ok) {
        return body.response;
      }
      const flowDefinition = body.data.flow_definition as unknown as Record<string, unknown>;
      const schema = resolveUserSchema(pathProject(params), flowDefinition.user_schema);
      const invalid = invalidFlowDefinitionResponse(flowDefinition, schema);
      if (invalid) {
        return invalid;
      }

      const id = `flowdef_${shortId()}`;
      const now = nowIso();
      const record: FlowDefinitionRecord = {
        id,
        projectId: pathProject(params),
        createdAt: now,
        updatedAt: now,
        seq: ++store.lastSeq,
        // Stored as the `objectType` it names, like the server.
        body: schema?.objectType
          ? { ...flowDefinition, user_schema: schema.objectType }
          : flowDefinition,
      };
      store.flowDefinitions.set(id, record);
      const responseBody: PublishFlowDefinition201 = flowResponse(record);
      return HttpResponse.json(responseBody, { status: 201 });
    }),

    http.get("*/projects/:project_id/flow_definitions", ({ params, request }) => {
      const query = parse(ListFlowDefinitionsQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }

      // Newest by creation first, matching the server's
      // `created_at DESC, id DESC`.
      const matching = [...store.flowDefinitions.values()]
        .filter((record) => record.projectId === pathProject(params))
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

    http.get("*/projects/:project_id/flow_definitions/:flow_definition_id", ({ params }) => {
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
    // The CLI's connection syncer publishes `.zitadel/connections/*.json` here. These
    // stand in for the Go service in the CLI specs and the SSO journey, so
    // they mirror its refusals: a CLI check the mock skipped would pass a test
    // the real service fails.

    http.post("*/projects/:project_id/connections", async ({ params, request }) => {
      const raw = await readJson(request);
      if (raw === null) {
        return HttpResponse.json(INVALID_JSON, { status: 400 });
      }
      const body = parse(PublishConnectionBody, raw);
      if (!body.ok) {
        return body.response;
      }

      const definition = body.data.connection as unknown as Record<string, unknown>;
      // An oidc block names no endpoint or every one it needs. The server
      // refuses anything in between before it looks the slug up, and nests
      // the missing endpoints under details like any domain error's details.
      const missing = missingEndpoints(definition.oidc);
      if (missing.length > 0) {
        return HttpResponse.json(
          errorBody(
            "conn.endpoints_partial",
            "identity provider connection: the endpoints are partially set",
            { details: { missing } },
          ),
          { status: 400 },
        );
      }
      const slug = definition.slug as string;
      const now = nowIso();
      // A slug that already exists is revised under its own id, so everything
      // referencing the slug — the user schema, every flow step — keeps
      // pointing at the same connection.
      const existing = [...store.idps.values()].find(
        (record) => record.projectId === pathProject(params) && record.slug === slug,
      );
      if (existing) {
        const fields = immutableFieldsChanged(existing.body, definition);
        if (fields.length > 0) {
          return HttpResponse.json(
            errorBody("conn.field_immutable", IDP_FIELD_IMMUTABLE_MESSAGE, { details: { fields } }),
            { status: 400 },
          );
        }
      }
      const record: IdpConnectionRecord = existing
        ? {
            ...existing,
            revisionId: `connrev_${shortId()}`,
            updatedAt: now,
            seq: ++store.lastSeq,
            body: definition,
          }
        : {
            id: `conn_${shortId()}`,
            revisionId: `connrev_${shortId()}`,
            projectId: pathProject(params),
            slug,
            createdAt: now,
            updatedAt: now,
            seq: ++store.lastSeq,
            body: definition,
          };
      store.idps.set(record.id, record);

      const responseBody = idpResponse(record);
      const out = parseOut(PublishConnectionResponse, responseBody);
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data, { status: existing ? 200 : 201 });
    }),

    http.post("*/projects/:project_id/connections/query", async ({ params, request }) => {
      // The body carries filters, sorting and paging. Accepting it unread
      // would let a CLI slug filter appear to work while returning every
      // connection in the project.
      const raw = (await readJson(request)) ?? {};
      const body = parse(QueryConnectionsBody, raw);
      if (!body.ok) {
        return body.response;
      }

      const ascending = body.data.sorting?.direction !== "desc";
      const field = body.data.sorting?.field ?? "created_at";
      const records = [...store.idps.values()]
        .filter((record) => record.projectId === pathProject(params))
        .filter((record) => matchesIdpFilters(record, body.data.filter))
        .sort((a, b) => {
          const order = field === "slug" ? a.slug.localeCompare(b.slug) : a.seq - b.seq;
          // `seq` stands in for created_at; ids break ties either way.
          return ascending ? order : -order;
        })
        .slice(0, body.data.limit ?? undefined);
      const responseBody = { connections: records.map(idpResponse), next_page_token: null };
      const out = parseOut(QueryConnectionsResponse, responseBody);
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    http.get("*/projects/:project_id/connections/:connection_id", ({ params }) => {
      const path = parse(GetConnectionParams, params);
      if (!path.ok) {
        return path.response;
      }
      const record = store.idps.get(path.data.connection_id);
      if (!record || record.projectId !== pathProject(params)) {
        return HttpResponse.json(
          errorBody("conn.not_found", "identity provider connection: not found"),
          { status: 404 },
        );
      }
      const out = parseOut(GetConnectionResponse, idpResponse(record));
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

    http.post("*/projects/:project_id/policies", async ({ params, request }) => {
      const raw = await readJson(request);
      if (raw === null) {
        return HttpResponse.json(INVALID_JSON, { status: 400 });
      }
      // Like the server's decoder: unknown settings are refused, while an
      // extra top-level key (the file's `$schema`) is ignored.
      const body = parse(PublishPolicyLooseBody, raw);
      if (!body.ok) {
        return body.response;
      }
      const { policy, config } = body.data;
      if (policyRuleViolated(config)) {
        return HttpResponse.json(
          errorBody("pol.invalid", "policy: invalid", {
            details: { violations: [MIN_ABOVE_MAX_VIOLATION] },
          }),
          { status: 400 },
        );
      }
      const { record, revision } = publishPolicyRevision(pathProject(params), policy, config);

      const out = parseOut(PublishPolicyResponse, policyResponse(record, revision));
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data, { status: 201 });
    }),

    // A dry run: nothing is read or stored. The config is checked as a
    // publish checks it, then evaluated as the server's password set would.
    http.post("*/projects/:project_id/policies/evaluate", async ({ request }) => {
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
          case "authentication":
            return evaluateAuthentication(
              evaluation.config,
              evaluation.operation,
              evaluation.facts?.completed_factors ?? [],
            );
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
      if (decision === null) {
        return HttpResponse.json(errorBody("req.invalid", "The request is invalid."), {
          status: 400,
        });
      }
      const out = parseOut(EvaluatePolicyResponse, decision);
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    http.get("*/projects/:project_id/policies", ({ params, request }) => {
      const query = parse(ListPoliciesQueryParams, listQueryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      // First published first; `seq` stands in for created_at.
      const records = [...store.policies.values()]
        .filter((record) => record.projectId === pathProject(params))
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

    http.get("*/projects/:project_id/applications/revisions/:revision_id", ({ params }) => {
      const path = parse(GetApplicationRevisionParams, params);
      if (!path.ok) {
        return path.response;
      }
      const record = store.applicationRevisions.get(path.data.revision_id);
      if (!record || record.projectId !== pathProject(params)) {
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
    http.get("*/projects/:project_id/policies/revisions/:revision_id", ({ params }) => {
      const path = parse(GetPolicyRevisionParams, params);
      if (!path.ok) {
        return path.response;
      }
      for (const record of store.policies.values()) {
        if (record.projectId !== pathProject(params)) continue;
        const revision = record.revisions.find((r) => r.revisionId === path.data.revision_id);
        if (revision) {
          const out = parseOut(GetPolicyRevisionResponse, policyResponse(record, revision));
          return out.ok ? HttpResponse.json(out.data) : out.response;
        }
      }
      return HttpResponse.json(POLICY_NOT_FOUND, { status: 404 });
    }),

    http.get("*/projects/:project_id/policies/:policy_id", ({ params }) => {
      const path = parse(GetPolicyParams, params);
      if (!path.ok) {
        return path.response;
      }
      const record = store.policies.get(path.data.policy_id);
      if (!record || record.projectId !== pathProject(params)) {
        return HttpResponse.json(POLICY_NOT_FOUND, { status: 404 });
      }
      const out = parseOut(GetPolicyResponse, policyResponse(record, newestRevision(record)));
      return out.ok ? HttpResponse.json(out.data) : out.response;
    }),

    http.get("*/projects/:project_id/policies/:policy_id/revisions", ({ params, request }) => {
      const path = parse(ListPolicyRevisionsParams, params);
      if (!path.ok) {
        return path.response;
      }
      const query = parse(ListPolicyRevisionsQueryParams, listQueryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const record = store.policies.get(path.data.policy_id);
      if (!record || record.projectId !== pathProject(params)) {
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

    // Registered ahead of `*/variables`, which would otherwise match it.
    http.get("*/projects/:project_id/deployments/:deployment_id/variables", ({ params }) => {
      const path = parse(ListDeploymentVariablesParams, params);
      if (!path.ok) {
        return path.response;
      }
      const deployment = store.deployments.get(path.data.deployment_id);
      if (!deployment || deployment.projectId !== pathProject(params)) {
        return HttpResponse.json(errorBody("dep.not_found", "deployment: not found"), {
          status: 404,
        });
      }
      return HttpResponse.json(deployment.variables);
    }),

    http.get("*/projects/:project_id/variables", ({ params, request }) => {
      const query = parse(ListVariablesQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const body = variablesResponse(
        store.variables,
        pathProject(params),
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
    http.get("*/projects/:project_id/variables/:variableName", ({ request, params }) => {
      const path = parse(GetVariableParams, {
        project_id: pathProject(params),
        variable_name: String(params.variableName),
      });
      if (!path.ok) {
        return path.response;
      }
      const query = parse(GetVariableQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const body = variablesResponse(
        store.variables,
        pathProject(params),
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

    http.delete("*/projects/:project_id/variables/:variableName", ({ request, params }) => {
      const path = parse(DeleteVariableParams, {
        project_id: pathProject(params),
        variable_name: String(params.variableName),
      });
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
        const owned = store.variables.get(variableOwner(pathProject(params), kind));
        removed = (owned?.delete(path.data.variable_name) ?? false) || removed;
      }
      if (!removed) {
        return HttpResponse.json(errorBody("var.not_found", "variable not found"), { status: 404 });
      }
      return new HttpResponse(null, { status: 204 });
    }),

    http.patch("*/projects/:project_id/variables", async ({ params, request }) => {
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

      const projectId = pathProject(params);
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
    // Custom domains (ADR 104), as `internal/service/project_domain.go` keeps them.
    http.post("*/projects/:project_id/domains", async ({ params, request }) => {
      const raw = await readJson(request);
      if (raw === null) {
        return HttpResponse.json(INVALID_JSON, { status: 400 });
      }
      const body = parse(AddProjectDomainBody, raw);
      if (!body.ok) {
        return body.response;
      }
      const projectId = pathProject(params);
      if (!store.projects.has(projectId)) {
        return HttpResponse.json(errorBody("proj.not_found", "resource not found"), {
          status: 404,
        });
      }
      const given = body.data.hostname === undefined;
      if (given && !store.claims.has(projectId)) {
        return HttpResponse.json(
          errorBody(
            "dom.project_unclaimed",
            "claim the project before it gets a name from this server; a hostname of your own needs no claim",
          ),
          { status: 409 },
        );
      }
      // Stands in for `domain.NormalizeProjectDomain`, which also refuses
      // addresses, long names and names of the local machine.
      const hostname = (body.data.hostname ?? projectHostname(projectId))
        .trim()
        .toLowerCase()
        .replace(/\.$/, "");
      if (!/^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z][a-z0-9-]*[a-z0-9]$/.test(hostname)) {
        return HttpResponse.json(
          errorBody("dom.invalid", "domain: must be a hostname such as auth.example.com"),
          { status: 400 },
        );
      }
      const held = projectDomains(projectId);
      let domain = held.find((existing) => existing.hostname === hostname);
      if (domain === undefined) {
        if (held.length >= MAX_PROJECT_DOMAINS) {
          return HttpResponse.json(
            errorBody(
              "dom.limit_reached",
              "domain: the project has as many domains as it may have",
            ),
            { status: 409 },
          );
        }
        domain = {
          id: `dom_${shortId()}`,
          projectId,
          hostname,
          value: `zitadel-domain-verification=${randomBytes(16).toString("hex")}`,
          published: false,
          createdAt: nowIso(),
          verifiedAt: given ? nowIso() : null,
          seq: ++store.lastSeq,
        };
        store.domains.set(domain.id, domain);
      }
      const out = parseOut(AddProjectDomainResponse, domainResponse(domain));
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data, { status: 201 });
    }),

    http.get("*/projects/:project_id/domains", ({ params, request }) => {
      const query = parse(ListProjectDomainsQueryParams, listQueryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const { limit, page_token: pageToken } = query.data;
      const paged = pageOf(projectDomains(pathProject(params)), limit, pageToken);
      if (!paged.ok) {
        return paged.response;
      }
      const out = parseOut(ListProjectDomainsResponse, {
        domains: paged.page.map(domainResponse),
        next_page_token: paged.next ?? null,
      });
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    http.get("*/projects/:project_id/domains/:domain_id", ({ params }) => {
      const path = parse(GetProjectDomainParams, params);
      if (!path.ok) {
        return path.response;
      }
      const domain = projectDomain(pathProject(params), path.data.domain_id);
      if (domain === undefined) {
        return HttpResponse.json(DOMAIN_NOT_FOUND, { status: 404 });
      }
      const out = parseOut(GetProjectDomainResponse, domainResponse(domain));
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    http.delete("*/projects/:project_id/domains/:domain_id", ({ params }) => {
      const path = parse(RemoveProjectDomainParams, params);
      if (!path.ok) {
        return path.response;
      }
      const domain = projectDomain(pathProject(params), path.data.domain_id);
      if (domain !== undefined) {
        store.domains.delete(domain.id);
      }
      return new HttpResponse(null, { status: 204 });
    }),

    http.post("*/projects/:project_id/domains/:domain_id/verify", ({ params }) => {
      const path = parse(VerifyProjectDomainParams, params);
      if (!path.ok) {
        return path.response;
      }
      const domain = projectDomain(pathProject(params), path.data.domain_id);
      if (domain === undefined) {
        return HttpResponse.json(DOMAIN_NOT_FOUND, { status: 404 });
      }
      if (domain.verifiedAt === null) {
        if (!domain.published) {
          return HttpResponse.json(
            errorBody("dom.not_proven", "domain: DNS does not hold the record", {
              details: domainDnsRecord(domain),
            }),
            { status: 409 },
          );
        }
        const taken = [...store.domains.values()].some((other) => {
          return other.hostname === domain.hostname && other.verifiedAt !== null;
        });
        if (taken) {
          return HttpResponse.json(
            errorBody("dom.taken", "domain: another project has verified this hostname"),
            { status: 409 },
          );
        }
        domain.verifiedAt = nowIso();
      }
      const out = parseOut(VerifyProjectDomainResponse, domainResponse(domain));
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    // Invitations (ADR 086), as `internal/service/invitation.go` keeps them.
    http.post("*/projects/:project_id/invitations", async ({ params, request }) => {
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
      const projectId = pathProject(params);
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
        role: body.data.project_member.role,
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

    http.get("*/projects/:project_id/invitations", ({ params, request }) => {
      // `status` repeats, one per status, so every value is read, not the last.
      const statuses = new URL(request.url).searchParams.getAll("status");
      const query = parse(ListInvitationsQueryParams, {
        ...listQueryRecord(request),
        ...(statuses.length === 0 ? {} : { status: statuses }),
      });
      if (!query.ok) {
        return query.response;
      }
      const projectId = pathProject(params);
      const { status, type, limit, page_token: pageToken } = query.data;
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

    http.get("*/projects/:project_id/invitations/:invitation_id", ({ params }) => {
      const path = parse(GetInvitationParams, params);
      if (!path.ok) {
        return path.response;
      }
      const invitation = projectInvitation(pathProject(params), path.data.invitation_id);
      if (invitation === undefined) {
        return HttpResponse.json(INVITATION_NOT_FOUND, { status: 404 });
      }
      const out = parseOut(GetInvitationResponse, invitationResponse(invitation));
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    http.delete("*/projects/:project_id/invitations/:invitation_id", ({ params }) => {
      const path = parse(CancelInvitationParams, params);
      if (!path.ok) {
        return path.response;
      }
      const invitation = projectInvitation(pathProject(params), path.data.invitation_id);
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

    http.post("*/platform/users/me/personal_access_tokens", async ({ request }) => {
      const who = tokenOwnerOf(request);
      if (who === undefined) {
        return HttpResponse.json(UNAUTHORIZED, { status: 401 });
      }
      const csrfRefused = csrfRefusalFor(request, who.csrf);
      if (csrfRefused !== undefined) {
        return csrfRefused;
      }
      const owner = who.owner;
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

    http.get("*/platform/users/me/personal_access_tokens", ({ request }) => {
      const who = tokenOwnerOf(request);
      if (who === undefined) {
        return HttpResponse.json(UNAUTHORIZED, { status: 401 });
      }
      const owner = who.owner;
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
      "*/platform/users/me/personal_access_tokens/:personal_access_token_id",
      ({ params, request }) => {
        const who = tokenOwnerOf(request);
        if (who === undefined) {
          return HttpResponse.json(UNAUTHORIZED, { status: 401 });
        }
        const csrfRefused = csrfRefusalFor(request, who.csrf);
        if (csrfRefused !== undefined) {
          return csrfRefused;
        }
        const owner = who.owner;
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
    http.post("*/projects/:project_id/teams", async ({ params, request }) => {
      const refusal = projectRefusal(request, pathProject(params), "team.project_not_found");
      if (refusal !== undefined) {
        return refusal;
      }
      const body = parse(CreateTeamBody, await readJson(request));
      if (!body.ok) {
        return body.response;
      }
      const taken = [...store.teams.values()].some((candidate) => {
        return (
          candidate.projectId === pathProject(params) &&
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
        projectId: pathProject(params),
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

    http.post("*/projects/:project_id/teams/query", async ({ params, request }) => {
      const path = parse(QueryTeamsParams, params);
      if (!path.ok) {
        return path.response;
      }
      const auth = projectRefusal(request, pathProject(params));
      if (auth !== undefined) {
        return auth;
      }
      const projectId = pathProject(params);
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

    http.post("*/projects/:project_id/teams/:team_id/memberships", async ({ params, request }) => {
      const auth = projectRefusal(request, pathProject(params));
      if (auth !== undefined) {
        return auth;
      }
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

    http.delete(
      "*/projects/:project_id/teams/:team_id/memberships/:user_id",
      ({ params, request }) => {
        const auth = projectRefusal(request, pathProject(params));
        if (auth !== undefined) {
          return auth;
        }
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
      },
    ),

    http.get("*/projects/:project_id/teams/:team_id", ({ params, request }) => {
      const auth = projectRefusal(request, pathProject(params));
      if (auth !== undefined) {
        return auth;
      }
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

    http.delete("*/projects/:project_id/teams/:team_id", ({ params, request }) => {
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

    http.post("*/projects/:project_id/users", async ({ params, request }) => {
      const query = parse(CreateUserQueryParams, queryRecord(request));
      if (!query.ok) {
        return query.response;
      }
      const refusal = projectRefusal(request, pathProject(params));
      if (refusal !== undefined) {
        return refusal;
      }
      const body = parse(CreateUserBody, await readJson(request));
      if (!body.ok) {
        return body.response;
      }
      const schema = store.schemas.get(body.data.schema);
      if (schema === undefined || schema.projectId !== pathProject(params)) {
        return HttpResponse.json(errorBody("req.invalid", "schema not found"), { status: 400 });
      }
      const email = body.data.attributes.email;
      const taken = [...store.users.values()].some((candidate) => {
        return (
          candidate.projectId === pathProject(params) &&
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
        projectId: pathProject(params),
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

    http.get("*/projects/:project_id/users/:user_id", ({ params, request }) => {
      if (params.user_id === "me") {
        return undefined;
      }
      const path = parse(GetUserParams, params);
      if (!path.ok) {
        return path.response;
      }
      const auth = projectRefusal(request, pathProject(params));
      if (auth !== undefined) {
        return auth;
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

    http.delete("*/projects/:project_id/users/:user_id", ({ params, request }) => {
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
      for (const assignment of store.roleAssignments.values()) {
        if ("user_id" in assignment.principal && assignment.principal.user_id === user.id) {
          store.roleAssignments.delete(assignment.id);
        }
      }
      return new HttpResponse(null, { status: 204 });
    }),

    http.post("*/projects/:project_id/sessions", async ({ params, request }) => {
      const body = parse(CreateSessionBody, await readJson(request));
      if (!body.ok) {
        return body.response;
      }
      if (!store.projects.has(pathProject(params))) {
        return HttpResponse.json(errorBody("req.invalid", "project not found"), { status: 400 });
      }
      const createdAt = new Date();
      const session: SessionRecord = {
        id: `sess_${shortId()}`,
        projectId: pathProject(params),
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

    http.get("*/projects/:project_id/sessions/:session_id", ({ params, request }) => {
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

    http.delete("*/projects/:project_id/sessions/:session_id", ({ params, request }) => {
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

    http.post("*/projects/:project_id/role_assignments/query", async ({ params, request }) => {
      const auth = projectRefusal(request, pathProject(params));
      if (auth !== undefined) {
        return auth;
      }
      const body = parse(QueryRoleAssignmentsBody, (await readJson(request)) ?? {});
      if (!body.ok) {
        return body.response;
      }
      const refusal = filterRefusal(body.data.filter, ROLE_ASSIGNMENT_FILTER_RULES);
      if (refusal !== undefined) {
        return refusal;
      }
      const sortField = body.data.sorting?.field ?? "created_at";
      const direction = body.data.sorting?.direction === "desc" ? -1 : 1;
      const assignments = [...store.roleAssignments.values()]
        .filter((assignment) => {
          return assignment.projectId === pathProject(params);
        })
        .filter((assignment) => {
          return (body.data.filter ?? []).every((filter) => {
            return passesFilter(roleAssignmentField(assignment, filter.field), filter);
          });
        })
        .sort((a, b) => {
          const order =
            compareNullable(roleAssignmentField(a, sortField), roleAssignmentField(b, sortField)) ||
            a.seq - b.seq;
          return direction * order;
        });
      const paged = pageOf(assignments, body.data.limit, body.data.page_token ?? undefined);
      if (!paged.ok) {
        return paged.response;
      }
      const expanded = body.data.expand?.includes("principal") ?? false;
      const out = parseOut(QueryRoleAssignmentsResponse, {
        role_assignments: paged.page.map(
          expanded ? expandedRoleAssignmentResponse : roleAssignmentResponse,
        ),
        next_page_token: paged.next ?? null,
      });
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data);
    }),

    http.post("*/projects/:project_id/role_assignments", async ({ params, request }) => {
      const refusal = projectRefusal(request, pathProject(params));
      if (refusal !== undefined) {
        return refusal;
      }
      const body = parse(CreateRoleAssignmentBody, await readJson(request));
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
        return HttpResponse.json(
          errorBody("role_assignment.invalid", "the role assignment request is invalid"),
          {
            status: 400,
          },
        );
      }
      const byIdentifier = body.data.user?.identifier !== undefined;
      const { user: userRef, team: teamRef } = body.data;
      const users = [...store.users.values()].filter((candidate) => {
        return (
          candidate.projectId === pathProject(params) &&
          (candidate.id === userRef?.user_id ||
            (userRef?.identifier !== undefined &&
              identifierOf(candidate) === userRef.identifier.toLowerCase()))
        );
      });
      const team = [...store.teams.values()].find((candidate) => {
        return (
          candidate.status === "active" &&
          candidate.projectId === pathProject(params) &&
          (candidate.id === teamRef?.team_id ||
            candidate.name.toLowerCase() === teamRef?.name?.toLowerCase())
        );
      });
      const principal: RoleAssignmentRecord["principal"] | undefined =
        users.length === 1 && users[0] !== undefined
          ? { user_id: users[0].id }
          : team === undefined
            ? undefined
            : { team_id: team.id };
      const held =
        principal !== undefined &&
        [...store.roleAssignments.values()].some((assignment) => {
          return (
            assignment.projectId === pathProject(params) &&
            assignment.role === body.data.role &&
            JSON.stringify(assignment.principal) === JSON.stringify(principal)
          );
        });
      if (byIdentifier && (principal === undefined || held)) {
        return new HttpResponse(null, { status: 202 });
      }
      if (principal === undefined) {
        return HttpResponse.json(
          errorBody("role_assignment.principal_not_found", "the principal could not be resolved"),
          { status: 404 },
        );
      }
      if (held) {
        return HttpResponse.json(
          errorBody(
            "role_assignment.already_exists",
            "an unrevoked role assignment with this principal and role already exists on the project",
          ),
          {
            status: 409,
          },
        );
      }
      const assignment: RoleAssignmentRecord = {
        id: `asgn_${shortId()}`,
        projectId: pathProject(params),
        role: body.data.role,
        createdAt: nowIso(),
        expiresAt: body.data.expires_at ?? null,
        principal,
        seq: ++store.lastSeq,
      };
      store.roleAssignments.set(assignment.id, assignment);
      if (byIdentifier) {
        return new HttpResponse(null, { status: 202 });
      }
      const out = parseOut(CreateRoleAssignmentResponse, roleAssignmentResponse(assignment));
      if (!out.ok) {
        return out.response;
      }
      return HttpResponse.json(out.data, { status: 201 });
    }),

    http.delete(
      "*/projects/:project_id/role_assignments/:role_assignment_id",
      ({ params, request }) => {
        const path = parse(DeleteRoleAssignmentParams, params);
        if (!path.ok) {
          return path.response;
        }
        const auth = projectRefusal(request, pathProject(params));
        if (auth !== undefined) {
          return auth;
        }
        const assignment = store.roleAssignments.get(path.data.role_assignment_id);
        if (assignment === undefined || assignment.projectId !== pathProject(params)) {
          return HttpResponse.json(ROLE_ASSIGNMENT_NOT_FOUND, { status: 404 });
        }
        store.roleAssignments.delete(assignment.id);
        return new HttpResponse(null, { status: 204 });
      },
    ),
  ];
}
