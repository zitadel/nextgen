import type { Credential, QueriedUser, UserQuery } from "@/lib/backend";
import { isCancellation } from "@/lib/errors";
import { mapBounded } from "@/lib/map-bounded";
import type { Step, StepContext, StepResult } from "@/lib/publish/pipeline";
import { warnings } from "@/lib/ui";
import { BrokenFile, isJsonObject, isJsonValue, type JsonObject, UserSchema } from "@/lib/zitadel";

/**
 * Users read per page.
 */
const PAGE_SIZE = 100;

/**
 * The most users the whole check reads, shared out across its scans.
 */
const SCAN_CAP = 1000;

/**
 * The most users of one schema whose credentials are looked up.
 */
const CREDENTIAL_CHECKS = 200;

/**
 * Credential reads in flight at once.
 */
const CONCURRENCY = 10;

/**
 * The ways in a user can hold a credential for, in the order a schema lists them.
 */
const CREDENTIALS: readonly Credential[] = ["password", "passkey", "sso"];

/**
 * One filter of a user query.
 */
type UserFilter = NonNullable<UserQuery["filter"]>[number];

/**
 * What a scan found, whose users it only partly read without finding anything,
 * and whether a request failed.
 */
type Scan = {
  readonly lockouts: readonly string[];
  readonly partial: readonly string[];
  readonly failed: boolean;
};

/**
 * A schema revision as the project lists it: its object type and the ways in it
 * enables.
 */
type SchemaInfo = {
  readonly objectType: string;
  readonly methods: readonly Credential[];
};

/**
 * A schema whose users this release takes a way to sign in from.
 */
type MethodChange = {
  readonly objectType: string;

  /**
   * The ways in the live release has and this one does not.
   */
  readonly lost: readonly Credential[];

  /**
   * The ways in this release has; `undefined` when it leaves the schema out.
   */
  readonly kept: readonly Credential[] | undefined;
};

/**
 * What this release takes from the users of the live one, and why that is not
 * all known, if it is not.
 */
type MethodChanges = {
  readonly changes: readonly MethodChange[];
  readonly note?: string;
};

/**
 * Some of the users a query matches, and whether there were more.
 */
type ReadUsers = {
  readonly users: readonly QueriedUser[];
  readonly truncated: boolean;
};

/**
 * Only active users can sign in, so only they can be locked out.
 */
const ACTIVE: UserFilter = { field: "status", operation: "equals", value: "active" };

/**
 * What is said when the live release's schemas could not be read.
 */
const UNREADABLE =
  "Skipped the check for existing users this release leaves unable to sign in: the live release's schemas could not be read.";

/**
 * Find the users who exist today that this deploy leaves unable to sign in. A
 * deploy that passes validation can still lock people out, because the schemas
 * are judged without the users they will meet:
 *
 * - users whose only credential is a method this release disables on their
 *   schema (a passkey, once passkeys are off) have nothing left to sign in with;
 * - users of a schema this release leaves out cannot sign in at all, and cannot
 *   be moved to another schema.
 *
 * A changed `x-identifier` locks nobody out: users keep the schema revision
 * they were created under, and its own designation finds them.
 *
 * Both are read from the users the project holds now. What it finds is handed
 * back as `lockouts`, which the deploy does not publish without consent: a
 * person is asked, and with nobody to ask it takes `--force`, for a deploy that
 * does this on purpose. What the check could not finish is only a warning: it is
 * best effort, as it only needs read access, and a failing read must never fail
 * a deploy.
 */
export const lockoutStep: Step = {
  name: "lockout",
  runsFor: ["deploy"],
  async run(ctx: StepContext): Promise<StepResult | undefined> {
    // Branding, policies and connections cannot lock anyone out. Without a
    // diff to say so, the check runs.
    if (ctx.learned?.schemasChanged === false) {
      return undefined;
    }
    try {
      const found = await findLockouts(ctx);
      for (const note of found.notes) {
        warnings.report(note);
      }
      if (found.lockouts.length === 0) {
        return undefined;
      }
      return { lockouts: found.lockouts };
    } catch (error) {
      // The person stopping the command is not a check that could not finish.
      if (isCancellation(error)) {
        throw error;
      }
      // Never a failed deploy, but never a silent pass either.
      warnings.report(
        "Could not finish checking existing users for sign-in lockouts: an unexpected error stopped the check.",
      );
    }
    return undefined;
  },
};

/**
 * What the lockout check found, and what it could not do.
 */
type Found = {
  /**
   * Each group of existing users the deploy leaves unable to sign in.
   */
  readonly lockouts: readonly string[];

  /**
   * What the check could not finish, so a clean result is not proof.
   */
  readonly notes: readonly string[];
};

/**
 * Every lockout, and the notes that say what the check could not do.
 *
 * @param ctx - The step's context.
 * @returns The lockouts and the notes.
 */
async function findLockouts(ctx: StepContext): Promise<Found> {
  const { changes, note } = await methodChanges(ctx);
  // Every schema gets its own share of the cap up front, so none can starve
  // another and the total stays within it.
  const share = Math.max(1, Math.floor(SCAN_CAP / Math.max(1, changes.length)));
  // One schema at a time, so at most CONCURRENCY users are read at once.
  const scans = await mapBounded(changes, 1, (change) => {
    return scanUsers(ctx, change, share);
  });
  const partial = scans.flatMap((scan) => {
    return scan.partial;
  });
  const failed = scans.some((scan) => {
    return scan.failed;
  });
  // A clean result must not look the same as a check that did not run fully.
  return {
    lockouts: scans.flatMap((scan) => {
      return scan.lockouts;
    }),
    notes: [
      ...(failed
        ? [
            "Could not finish checking existing users for sign-in lockouts: a request to the server failed.",
          ]
        : []),
      ...(note === undefined ? [] : [note]),
      ...(partial.length > 0
        ? [
            `Checked only some of the users of ${partial.join(", ")} for sign-in lockouts (the read limit was reached), so a clean result is not proof.`,
          ]
        : []),
    ],
  };
}

/**
 * The schemas whose revision in a live release enables a way to sign in that
 * this release does not.
 *
 * @remarks
 * The live release is the baseline, not the newest revision listed: a schema
 * switched off and back on again pins an older revision. A schema nothing live
 * pins has nobody signing in to strand, and nothing deployed means nothing to
 * compare. Every primary origin's release counts, since a method any of them
 * enables is in use.
 *
 * @param ctx - The step's context.
 * @returns Each schema's lost and kept methods, and what could not be told.
 */
async function methodChanges(ctx: StepContext): Promise<MethodChanges> {
  const pinned = await livePins(ctx);
  if (pinned === undefined) {
    return { changes: [], note: UNREADABLE };
  }
  if (pinned.length === 0) {
    return { changes: [] };
  }
  const listed = await listSchemas(ctx);
  // A live revision the listing does not show leaves its methods unknown.
  const live = pinned.flatMap((id) => {
    return listed?.get(id) ?? [];
  });
  if (live.length !== pinned.length) {
    return { changes: [], note: UNREADABLE };
  }

  const schemas = ctx.config.schemas.all;
  const kept = new Map(
    schemas.flatMap((schema): readonly (readonly [string, readonly Credential[]])[] => {
      const objectType = schema.objectType;
      return objectType === undefined ? [] : [[objectType, credentialMethods(schema)]];
    }),
  );
  const objectTypes = [
    ...new Set(
      live.map((info) => {
        return info.objectType;
      }),
    ),
  ];
  // Only the server learns the objectType of a schema at an address, so a
  // schema that seems left out may be that one.
  const external = schemas.find((schema) => {
    return schema.isExternal;
  });
  const unknown =
    external === undefined
      ? []
      : objectTypes.filter((objectType) => {
          return !kept.has(objectType);
        });
  const changes = objectTypes.flatMap((objectType): readonly MethodChange[] => {
    if (unknown.includes(objectType)) {
      return [];
    }
    const keeps = kept.get(objectType);
    const lost = CREDENTIALS.filter((method) => {
      return (
        keeps?.includes(method) !== true &&
        live.some((info) => {
          return info.objectType === objectType && info.methods.includes(method);
        })
      );
    });
    return lost.length === 0 ? [] : [{ objectType, lost, kept: keeps }];
  });
  if (external === undefined || unknown.length === 0) {
    return { changes };
  }

  return {
    changes,
    note: `Skipped the check for existing users of ${unknown.map(quote).join(", ")}: ${external.path} points at an address, and only the server learns which users its schema is for.`,
  };
}

/**
 * The schema revisions the releases live on the primary origins pin.
 *
 * @param ctx - The step's context.
 * @returns Each revision's id, once, or nothing when the releases could not be read.
 * @throws When the person stopped the command.
 */
async function livePins(ctx: StepContext): Promise<readonly string[] | undefined> {
  try {
    const deployments = await ctx.deployments.primary({ expand: ["release"] });
    const pins = deployments.flatMap((deployment) => {
      return (deployment.release?.pointers ?? [])
        .filter((pointer) => {
          return pointer.kind === "schema";
        })
        .map((pointer) => {
          return pointer.revision_id;
        });
    });
    return [...new Set(pins)];
  } catch (error) {
    if (isCancellation(error)) {
      throw error;
    }
    return undefined;
  }
}

/**
 * Find the users of one schema who hold a credential of a method it loses and
 * none of a method it keeps.
 *
 * @remarks
 * A user who holds no credential at all could not sign in before either, so
 * is not counted. The credential reads are a few requests per user, so only
 * the first users are asked, and the count says so.
 *
 * @param ctx - The step's context.
 * @param change - The schema and what it loses.
 * @param share - The most users to read.
 * @returns What the scan found.
 */
async function scanUsers(ctx: StepContext, change: MethodChange, share: number): Promise<Scan> {
  const { objectType, lost } = change;
  const kept = change.kept ?? [];
  try {
    const read = await readUsers(
      ctx,
      [{ field: "schema_object_type", operation: "equals", value: objectType }, ACTIVE],
      share,
    );
    const checked = read.users.slice(0, CREDENTIAL_CHECKS);
    const partial = read.truncated || read.users.length > CREDENTIAL_CHECKS;
    // Its own boundary per user: one failed read must not discard the
    // counts of the others, so it only makes the count a lower bound.
    const held = await mapBounded(checked, CONCURRENCY, async (user) => {
      try {
        return await ctx.users.credentials(user.id, [...lost, ...kept]);
      } catch (error) {
        if (isCancellation(error)) {
          throw error;
        }
        return undefined;
      }
    });
    const failed = held.includes(undefined);
    const stranded = held.filter((credentials) => {
      return (
        lost.some((method) => {
          return credentials?.has(method) === true;
        }) &&
        !kept.some((method) => {
          return credentials?.has(method) === true;
        })
      );
    }).length;
    if (stranded === 0) {
      return { lockouts: [], partial: partial ? [quote(objectType)] : [], failed };
    }
    const users = `${count(stranded, partial || failed)} of ${count(read.users.length, read.truncated)} existing ${plural(read.users.length, "user")} of ${quote(objectType)}`;
    return { lockouts: [strandedMessage(change, users)], partial: [], failed };
  } catch (error) {
    if (isCancellation(error)) {
      throw error;
    }
    // One schema's failed read must not discard what the others found.
    return { lockouts: [], partial: [], failed: true };
  }
}

/**
 * What is said of the users stranded on one schema.
 *
 * @param change - The schema and what it loses.
 * @param users - How many of its users are stranded, in words.
 * @returns The sentence.
 */
function strandedMessage(change: MethodChange, users: string): string {
  if (change.kept === undefined) {
    return `${users} cannot sign in after this release, because it leaves that schema out. Users cannot move between schemas, so keep its file in .zitadel/schemas/.`;
  }
  const methods = change.lost.join(" or ");
  return `${users} can only sign in with ${methods}, which this release disables, so they cannot sign in after it. Keep ${change.lost.length === 1 ? methods : "them"} enabled until they have another way in.`;
}

/**
 * The ways in a schema enables that a user holds a credential for.
 *
 * @remarks
 * SSO is one method: an identity link names a connection, not a provider
 * slug, so a schema that keeps any provider counts every linked user as
 * having a way in. A server revision is read as a schema file is, so both are
 * judged alike.
 *
 * @param schema - The schema, from the release or the project's listing.
 * @returns The usable methods among password, passkey and SSO.
 */
function credentialMethods(schema: UserSchema): readonly Credential[] {
  return schema.usableMethods.filter(isCredential);
}

/**
 * Whether a method is one a user can hold a credential for.
 *
 * @param method - A method a schema enables.
 * @returns Whether it is password, passkey or SSO.
 */
function isCredential(method: string): method is Credential {
  return CREDENTIALS.some((credential) => {
    return credential === method;
  });
}

/**
 * Read the users a query matches, a page at a time, up to a limit.
 *
 * @param ctx - The step's context.
 * @param filter - The query's filters.
 * @param max - The most users to read.
 * @param read - The users read so far, and the token of the next page.
 * @returns The users, and whether there were more.
 * @throws When a page cannot be read.
 */
async function readUsers(
  ctx: StepContext,
  filter: readonly UserFilter[],
  max: number,
  read: { readonly users: readonly QueriedUser[]; readonly pageToken?: string } = { users: [] },
): Promise<ReadUsers> {
  const pageToken = read.pageToken;
  const page = await ctx.users.page({
    limit: Math.min(PAGE_SIZE, max - read.users.length),
    filter: [...filter],
    page_token: pageToken,
  });
  const users = [...read.users, ...page.items];
  const next = page.next ?? undefined;
  // An empty page that still offers another is not progress.
  const more = next !== undefined && page.items.length > 0;
  if (!more || users.length >= max) {
    return { users, truncated: next !== undefined };
  }
  return readUsers(ctx, filter, max, { users, pageToken: next });
}

/**
 * The project's schema revisions, by id.
 *
 * @remarks
 * A revision the schema contract refuses is read from its raw body, since it
 * is still what the server serves.
 *
 * @param ctx - The step's context.
 * @returns Each revision's object type and methods, or nothing when the
 *   schemas could not be listed.
 * @throws When the person stopped the command.
 */
async function listSchemas(ctx: StepContext): Promise<ReadonlyMap<string, SchemaInfo> | undefined> {
  try {
    const listed = await ctx.schemas.list();
    return new Map(
      listed.flatMap((entry): readonly (readonly [string, SchemaInfo])[] => {
        const listedBody = entry.schema;
        const body: JsonObject =
          isJsonValue(listedBody) && isJsonObject(listedBody) ? listedBody : {};
        const objectType = body.objectType;
        if (typeof objectType !== "string") {
          return [];
        }
        const schema = UserSchema.read({ path: "", body });
        // A live revision is what the server serves, so the local contract's
        // refusal of it does not remove it; its raw body is read instead.
        const methods = schema instanceof BrokenFile ? rawMethods(body) : credentialMethods(schema);
        return [[entry.id, { objectType, methods }]];
      }),
    );
  } catch (error) {
    if (isCancellation(error)) {
      throw error;
    }
    return undefined;
  }
}

/**
 * The methods of a revision the schema contract refuses, read leniently from
 * its raw body.
 *
 * @remarks
 * The server's revision is what is live, so the local contract's strictness
 * does not apply to it. The methods enabled in `x-auth-methods` are read as the
 * contract would read them, wherever the body has them in the right shape. SSO
 * counts only with a provider listed.
 *
 * @param body - The revision's raw body.
 * @returns The usable methods among password, passkey and SSO.
 */
function rawMethods(body: JsonObject): readonly Credential[] {
  const listed = body["x-auth-methods"];
  const authMethods: JsonObject = listed !== undefined && isJsonObject(listed) ? listed : {};
  return CREDENTIALS.filter((method) => {
    const entry = authMethods[method];
    if (entry === undefined || !isJsonObject(entry) || entry.enabled !== true) {
      return false;
    }
    if (method !== "sso") {
      return true;
    }
    return Array.isArray(entry.providers) && entry.providers.length > 0;
  });
}

/**
 * A name as a warning quotes it.
 *
 * @param value - The name.
 * @returns The name in double quotes.
 */
function quote(value: string): string {
  return `"${value}"`;
}

/**
 * A noun in the number a count calls for.
 *
 * @param n - The count.
 * @param noun - The noun in the singular.
 * @returns The noun, with an `s` unless the count is one.
 */
function plural(n: number, noun: string): string {
  if (new Intl.PluralRules("en").select(n) === "one") {
    return noun;
  }
  return `${noun}s`;
}

/**
 * A count, as a lower bound when it was only partly read.
 *
 * @param n - The count.
 * @param truncated - Whether it is only a lower bound.
 * @returns The count in words.
 */
function count(n: number, truncated: boolean): string {
  if (truncated) {
    return `at least ${n}`;
  }
  return `${n}`;
}
