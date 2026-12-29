import {
  createDeployment,
  createRelease,
  getFlowDefinition,
  getPolicyRevision,
  getSchema,
  listDeployments,
  publishFlowDefinition,
  publishPolicy,
  publishSchema,
} from "@zitadel/api/generated/endpoints/zitadelNextGen";
import { DepConflictError } from "@zitadel/api/generated/errors";
import type {
  ListDeployments200DeploymentsItemReleasePointersItem as Pointer,
  PublishFlowDefinitionBody,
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
   * What the sign-up form asks for, by the name the value has on the user. Empty when the project
   * lets nobody sign up.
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

type Flow = PublishFlowDefinitionBody["flow_definition"];
type UserSchema = Record<string, unknown> & {
  properties: Record<string, Record<string, unknown>>;
  required: string[];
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
   * Left out when no flow of the project signs people up.
   */
  form?: {
    flow: Flow;
    /**
     * The first step of signing up, which holds the fields.
     */
    step: Flow["steps"][number];
    schema: UserSchema;
  };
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
  const { form, password } = await readLive(client, projectId, init);
  const ask: SignupRules["ask"] = {};
  for (const name of form?.step.fields ?? []) {
    const property = form?.schema.properties[name];
    if (property) {
      const shown = FIELD_KEYWORDS.filter((keyword) => property[keyword] !== undefined);
      ask[name] = {
        ...(Object.fromEntries(shown.map((k) => [k, property[k]])) as unknown as SignupField),
        required: form?.schema.required.includes(name),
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

  const asked = Object.entries(change.ask ?? {});
  if (asked.length > 0) {
    if (!live.form) {
      throw new Error(`Nobody can sign up to project ${projectId}: no login flow of it registers.`);
    }
    const { flow, step, schema } = live.form;
    const fields = new Set(step.fields);
    const required = new Set(schema.required);
    for (const [name, field] of asked) {
      const signsIn = name === schema["x-identifier"];
      if (field === null && signsIn) {
        throw new Error(`Sign-up has to ask for ${name}, because people sign in with it.`);
      }
      required.delete(name);
      if (field === null) {
        fields.delete(name);
        continue;
      }
      const { required: isRequired, ...keywords } = field;
      const property = { ...schema.properties[name] };
      for (const keyword of FIELD_KEYWORDS) {
        delete property[keyword];
      }
      fields.add(name);
      schema.properties[name] = { ...property, ...keywords };
      if (isRequired || signsIn) {
        required.add(name);
      }
    }
    step.fields = [...fields];
    schema.required = [...required];
    // The schema first: a flow is checked against it.
    const newSchema = await publishSchema(
      client,
      projectId,
      schema as unknown as PublishSchemaBody,
      undefined,
      init,
    );
    changed.push({ kind: "schema", handle: flow.user_schema, revision_id: newSchema.id });
    const newFlow = await publishFlowDefinition(client, projectId, { flow_definition: flow }, init);
    changed.push({ kind: "flow_definition", handle: flow.name, revision_id: newFlow.id });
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

async function readLive(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<LiveSignup> {
  const { id: deploymentId, release } = await livePrimary(client, projectId, init);
  const pinned = (kind: string) => release.pointers.filter((pointer) => pointer.kind === kind);

  const flows = await Promise.all(
    pinned("flow_definition").map(({ revision_id }) =>
      getFlowDefinition(client, projectId, revision_id, init),
    ),
  );
  const flow = flows.find(({ flow_definition }) => flow_definition.purposes.register)
    ?.flow_definition as Flow | undefined;
  const step = flow?.steps.find(({ name }) => name === flow.purposes.register);
  const schemaPin = pinned("schema").find(({ handle }) => handle === flow?.user_schema);
  const passwordPin = pinned("policy").find(({ handle }) => handle === "password");
  const [read, policy] = await Promise.all([
    schemaPin && getSchema(client, projectId, schemaPin.revision_id, undefined, init),
    passwordPin && getPolicyRevision(client, projectId, passwordPin.revision_id, init),
  ]);
  // A changed schema is a new revision, so it can't keep the `$id` of the one it was read from.
  const { $id: _, ...document } = { ...read?.schema } as Record<string, unknown>;
  return {
    deploymentId,
    pointers: release.pointers,
    form: flow && step && { flow, step, schema: { properties: {}, required: [], ...document } },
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
