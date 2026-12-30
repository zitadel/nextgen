import {
  createDeployment,
  createRelease,
  getPolicyRevision,
  getSchema,
  listDeployments,
  publishPolicy,
  publishSchema,
} from "@zitadel/api/generated/endpoints/zitadelNextGen";
import { DepConflictError } from "@zitadel/api/generated/errors";
import type {
  ListDeployments200DeploymentsItemReleasePointersItem as Pointer,
  PublishSchemaBody,
} from "@zitadel/api/generated/model";
import type { ZitadelClient } from "@zitadel/api/runtime/client";

/**
 * Something sign-up asks a person for, stored on their user.
 */
export interface SignupField {
  /**
   * What the value is. The sign-up form picks the input from it.
   */
  type: "string" | "number" | "integer" | "boolean";
  /**
   * The label on the form. Left out, it is made from the field's name: `company_name` shows as
   * "Company name".
   */
  title?: string;
  /**
   * A stricter text, such as `email`, `uri` or `date`.
   */
  format?: string;
  /**
   * The values to choose from.
   */
  enum?: (string | number)[];
  /**
   * Whether nobody can sign up without it. Left out, answering is optional.
   */
  required?: boolean;
}

/**
 * What signing up to a project takes.
 */
export interface SignupRules {
  /**
   * What the sign-up form asks for, by the name the value has on the user. A field inside an object,
   * such as `address.city`, is not among them.
   */
  ask: Record<string, SignupField>;
  /**
   * What a new password must be.
   */
  password: {
    /**
     * The fewest characters it may have. Left out, there is no minimum.
     */
    minLength?: number;
    /**
     * How many of the person's last passwords it can't repeat. Left out, any may be used again.
     */
    historyDepth?: number;
  };
}

/**
 * A change to {@link SignupRules}: only what it names changes.
 */
export interface SignupChange {
  /**
   * The fields to add or replace, and `null` for one to stop asking for. What people already
   * answered stays on their users. What people sign in with, such as `email`, always stays required.
   */
  ask?: Record<string, SignupField | null>;
  /**
   * The password rules to change.
   */
  password?: SignupRules["password"];
}

/**
 * The keywords of a schema property that a {@link SignupField} shows.
 */
const FIELD_KEYWORDS = ["type", "title", "format", "enum"] as const;

type UserSchema = Record<string, unknown> & {
  properties: Record<string, Record<string, unknown>>;
  required: string[];
  /**
   * What sign-up asks for, in this order. What else is required follows.
   */
  "x-sign-up"?: string[];
  /**
   * What people sign in with.
   */
  "x-identifier"?: string;
};

/**
 * The documents sign-up is made of, as the project's primary origins serve them.
 */
interface LiveSignup {
  deploymentId: string;
  /**
   * Everything the live release pins, which a change keeps.
   */
  pointers: readonly Pointer[];
  /**
   * The user schema. Left out when none is deployed.
   */
  schema?: { handle: string; document: UserSchema };
  password: { min_length?: number; history_depth?: number; [setting: string]: unknown };
}

/**
 * Reads what a project's sign-up asks for.
 */
export async function getSignupRules(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<SignupRules> {
  const { schema, password } = await readLive(client, projectId, init);
  const ask: SignupRules["ask"] = {};
  const { properties, required } = schema?.document ?? { properties: {}, required: [] };
  for (const name of new Set([...asked(schema?.document), ...required])) {
    const property = properties[name];
    if (property && property.type !== "object" && property.type !== "array") {
      const shown = FIELD_KEYWORDS.filter((keyword) => property[keyword] !== undefined);
      ask[name] = {
        ...(Object.fromEntries(shown.map((k) => [k, property[k]])) as unknown as SignupField),
        required: required.includes(name),
      };
    }
  }
  return {
    ask,
    password: { minLength: password.min_length, historyDepth: password.history_depth },
  };
}

/**
 * How often an update tries while others change the project too.
 */
const UPDATE_ATTEMPTS = 3;

/**
 * Changes what a project's sign-up asks for, and makes it live.
 */
export async function updateSignupRules(
  client: ZitadelClient,
  projectId: string,
  change: SignupChange,
  init: RequestInit,
): Promise<void> {
  for (let attempt = 1; ; attempt++) {
    try {
      return await update(client, projectId, change, init);
    } catch (error) {
      if (!(error instanceof DepConflictError) || attempt === UPDATE_ATTEMPTS) {
        throw error;
      }
    }
  }
}

async function update(
  client: ZitadelClient,
  projectId: string,
  change: SignupChange,
  init: RequestInit,
): Promise<void> {
  const live = await readLive(client, projectId, init);
  /**
   * The new revision of each document that changes, over the live one.
   */
  const changed: Pointer[] = [];

  const changes = Object.entries(change.ask ?? {});
  if (changes.length > 0) {
    if (!live.schema) {
      throw new Error(`Project ${projectId} has no user schema deployed.`);
    }
    const { handle, document } = live.schema;
    const fields = new Set(asked(document));
    const required = new Set(document.required);
    for (const [name, field] of changes) {
      if (name.includes(".")) {
        throw new Error(`${name} is inside an object. Change it with \`zitadel deploy\`.`);
      }
      const signsIn = name === document["x-identifier"];
      if (field === null && signsIn) {
        throw new Error(`Sign-up has to ask for ${name}, because people sign in with it.`);
      }
      required.delete(name);
      if (field === null) {
        fields.delete(name);
        continue;
      }
      const { required: isRequired, ...keywords } = field;
      const property = { ...document.properties[name] };
      for (const keyword of FIELD_KEYWORDS) {
        delete property[keyword];
      }
      fields.add(name);
      document.properties[name] = { ...property, ...keywords };
      if (isRequired || signsIn) {
        required.add(name);
      }
    }
    document.required = [...required];
    document["x-sign-up"] = [...fields];
    const body = document as unknown as PublishSchemaBody;
    const { id } = await publishSchema(client, projectId, body, undefined, init);
    changed.push({ kind: "schema", handle, revision_id: id });
  }
  const { minLength, historyDepth } = change.password ?? {};
  if (minLength !== undefined || historyDepth !== undefined) {
    const config = {
      ...live.password,
      ...(minLength !== undefined && { min_length: minLength }),
      ...(historyDepth !== undefined && { history_depth: historyDepth }),
    };
    const newPolicy = await publishPolicy(client, projectId, { policy: "password", config }, init);
    changed.push({ kind: "policy", handle: "password", revision_id: newPolicy.revision_id });
  }
  if (changed.length === 0) {
    return;
  }

  const kept = live.pointers.filter(
    (pin) => !changed.some(({ kind, handle }) => kind === pin.kind && handle === pin.handle),
  );
  const pointers = [...changed, ...kept].map(({ kind, revision_id }) => ({ kind, revision_id }));
  const release = await createRelease(client, projectId, { pointers }, init);
  await createDeployment(
    client,
    projectId,
    { release_id: release.id, targets: "primary", expected_deployment_id: live.deploymentId },
    init,
  );
}

/**
 * The names a schema lists for sign-up, before what else it requires.
 */
function asked(schema: UserSchema | undefined): string[] {
  const identifier = schema?.["x-identifier"];
  return schema?.["x-sign-up"] ?? (identifier ? [identifier] : []);
}

async function readLive(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<LiveSignup> {
  const { id: deploymentId, release } = await livePrimary(client, projectId, init);
  const pinned = (kind: string) => release.pointers.filter((pointer) => pointer.kind === kind);

  const passwordPin = pinned("policy").find(({ handle }) => handle === "password");
  const [schemas, policy] = await Promise.all([
    Promise.all(
      pinned("schema").map(async ({ handle, revision_id }) => ({
        handle,
        ...(await getSchema(client, projectId, revision_id, undefined, init)),
      })),
    ),
    passwordPin && getPolicyRevision(client, projectId, passwordPin.revision_id, init),
  ]);
  const [read, second] = schemas.filter(({ schema }) => schema.kind === "user-schema");
  if (second) {
    throw new Error(
      `Project ${projectId} has several user schemas. Change them with \`zitadel deploy\`.`,
    );
  }
  // A changed schema is a new revision, so it can't keep the `$id` of the one it was read from.
  const { $id: _, ...document } = { ...read?.schema } as Record<string, unknown>;
  return {
    deploymentId,
    pointers: release.pointers,
    schema: read && {
      handle: read.handle,
      document: { properties: {}, required: [], ...document },
    },
    password: { ...policy?.config },
  };
}

/**
 * The deployment the project's primary origins serve, with its release.
 */
async function livePrimary(client: ZitadelClient, projectId: string, init: RequestInit) {
  let page_token: string | undefined;
  do {
    const page = await listDeployments(
      client,
      projectId,
      { live: true, expand: ["release"], limit: 100, page_token },
      init,
    );
    for (const { id, kind, release } of page.deployments) {
      if (kind === "primary" && release) {
        return { id, release };
      }
    }
    page_token = page.next_page_token || undefined;
  } while (page_token);
  throw new Error(
    `Nothing is deployed for project ${projectId} yet. Run \`zitadel deploy\` first.`,
  );
}
