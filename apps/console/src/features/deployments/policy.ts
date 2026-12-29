import type { GetPolicyRevision200 } from "@zitadel/api/generated/model";

/**
 * Display helpers for policies (ADR 066).
 *
 * A policy is typed by its name. The release detail shows a
 * pinned policy revision as a short summary of its settings above its
 * document, so the helpers here turn the typed config into those rows and
 * that document.
 */

/** One revision of a policy, as `GET /policies/revisions/{revision_id}` reads it. */
type PolicyRevision = GetPolicyRevision200;

/** The settings of the password policy; every one optional, and off when left out. */
type PasswordPolicyConfig = Extract<PolicyRevision, { policy: "password" }>["config"];

/** The settings of the sign-up policy; left out, the server's own challenge applies. */
type UserCreatePolicyConfig = Extract<PolicyRevision, { policy: "sign_up" }>["config"];

/**
 * The settings of the client admission policy; left out, a client's metadata
 * document is admitted from any host.
 */
type ClientAdmitPolicyConfig = Extract<PolicyRevision, { policy: "client_admission" }>["config"];

/** One row of a policy's settings summary. */
export interface PolicySetting {
  label: string;
  value: string;
}

/**
 * What each policy is called. A policy the console does not know yet,
 * from a server whose catalog has grown, is called by its name as
 * written, which is the file name the operator edits, and shows its document
 * alone.
 */
const POLICY_NAMES: Partial<Record<string, string>> = {
  client_admission: "Client admission policy",
  password: "Password policy",
  sign_up: "Sign-up policy",
};

/** What the policy is called, by its name. */
export function policyDisplayName(name: string): string {
  return POLICY_NAMES[name] ?? name;
}

/** The settings rows for a revision, by its policy name. */
export function policySettings(revision: PolicyRevision): PolicySetting[] {
  switch (revision.policy) {
    case "client_admission":
      return clientAdmitPolicySettings(revision.config);
    case "password":
      return passwordPolicySettings(revision.config);
    case "sign_up":
      return userCreatePolicySettings(revision.config);
    default:
      return [];
  }
}

/**
 * The client admission policy's settings as rows: the hosts whose client
 * documents it admits. A list left out gets no row, as any rule left out: a
 * document from any host is admitted then. An empty list is a rule, and
 * admits none.
 */
export function clientAdmitPolicySettings(config: ClientAdmitPolicyConfig): PolicySetting[] {
  if (config.document_hosts === undefined) return [];
  return [
    {
      label: "Admitted hosts",
      value: config.document_hosts.length === 0 ? "None" : config.document_hosts.join(", "),
    },
  ];
}

/** What each challenge a sign-up policy can name is called. */
const CHALLENGES: Record<NonNullable<UserCreatePolicyConfig["challenge"]>, string> = {
  zitadel_pow: "Built-in proof of work",
  turnstile: "Cloudflare Turnstile",
};

/**
 * The sign-up policy's settings as rows: whether sign-up is open and the
 * challenge it names. One left out gets no row, as a password rule left out
 * does; sign-up is open then, with the server's own challenge.
 */
export function userCreatePolicySettings(config: UserCreatePolicyConfig): PolicySetting[] {
  const rows: PolicySetting[] = [];
  if (config.open !== undefined) {
    rows.push({ label: "Sign-up", value: config.open ? "Open" : "Closed" });
  }
  if (config.challenge !== undefined) {
    rows.push({ label: "Challenge", value: CHALLENGES[config.challenge] });
  }
  return rows;
}

/**
 * The password policy's settings as the design's rows: the length rule and
 * whether history is checked. A rule the config leaves out is off and gets no
 * row, as a kind the release does not pin gets no group, so `{}` shows the
 * document alone.
 */
export function passwordPolicySettings(config: PasswordPolicyConfig): PolicySetting[] {
  const rows: PolicySetting[] = [];
  const length = lengthRule(config);
  if (length) rows.push({ label: "Length", value: length });
  if (config.history_depth !== undefined) rows.push({ label: "History", value: "Enabled" });
  return rows;
}

function lengthRule({ min_length, max_length }: PasswordPolicyConfig): string | undefined {
  if (min_length !== undefined && max_length !== undefined) {
    if (min_length === max_length) return `Exactly ${min_length} characters`;
    return `${min_length} to ${max_length} characters`;
  }
  if (min_length !== undefined) return `At least ${min_length} characters`;
  if (max_length !== undefined) return `At most ${max_length} characters`;
  return undefined;
}

/**
 * The document the operator owns: the policy name and its config, which is the
 * body `POST /policies` takes and what `.zitadel/policies/<policy>.json`
 * holds beside its editor `$schema`. The ids and timestamps the read carries
 * are the revision's, not the policy's.
 */
export function policyDocument(
  revision: PolicyRevision,
): Pick<PolicyRevision, "policy" | "config"> {
  return { policy: revision.policy, config: revision.config };
}
