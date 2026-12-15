import {
  BrokenFlowsError,
  CONFIG_DIRECTORIES,
  type ConfigError,
  type ConfigReason,
  type FlowMethodUse,
  PASSWORD_FIELD,
  type ToggleableMethod,
} from "@/lib/zitadel";

import type { Advice, Wordings } from "./wording";

/** What a step loses when each method is disabled, as the hint names it. */
const REMOVED_PART = {
  password: `${PASSWORD_FIELD} field`,
  passkey: "passkey actions and their transitions",
} as const satisfies Record<ToggleableMethod, string>;

/**
 * What the developer edits before disabling a method.
 *
 * @remarks
 * Only the edits these steps need are named: a step left with nothing goes, so
 * what leads to it changes too.
 *
 * @param method - The method being disabled.
 * @param uses - The steps that use it.
 * @returns The hint.
 */
function disableHint(method: ToggleableMethod, uses: readonly FlowMethodUse[]): string {
  const removed = REMOVED_PART[method];
  const emptied = uses.filter((use) => {
    return use.keeps.length === 0;
  });
  const incoming = emptied.flatMap((use) => {
    return use.staying;
  });
  const viaPurpose = incoming.some((item) => {
    return item.purpose !== undefined;
  });
  const retarget = viaPurpose
    ? "retarget the transitions listed for it (one marked via purposes.<key> follows that key instead)"
    : "retarget the transitions listed for it";
  const isEntry = emptied.some((use) => {
    return use.entryFor.length > 0;
  });
  const repoint = "point the purposes key it is the entry step of at another step";
  const retargets = incoming.length > 0 ? [retarget] : [];
  const repoints = isEntry ? [repoint] : [];
  const fixes = [...retargets, ...repoints];
  const deletion =
    fixes.length > 0
      ? `Delete a step left with no field or sign-in method: ${fixes.join(", and ")}.`
      : "Delete a step left with no field or sign-in method.";
  const deletions = emptied.length > 0 ? [deletion] : [];

  return [
    `Edit those steps first; login flows are not edited for you. From each step, remove its ${removed}.`,
    ...deletions,
    "`zitadel deploy --dry-run` checks the edited flow; then run the command again.",
  ].join(" ");
}

/** The check a developer runs to see every error a flow has. */
const DRY_RUN = [{ id: "deploy", flags: { dryRun: true } }] as const;

/**
 * The hint for a connection file that stands where a slug's file would go.
 *
 * @remarks
 * A catalog provider's slug is the provider's own name, which `--provider`
 * names and no flag changes, so only the file can move.
 *
 * @param error - The failure.
 * @returns The advice.
 */
function slugTaken(error: ConfigError): Advice {
  if (error.details.catalog === true) {
    return { hint: "Rename or remove that file, then run the command again." };
  }

  return {
    hint: "Rename or remove that file, or choose another slug, then run the command again.",
  };
}

/**
 * How a list of names is said in a hint.
 *
 * @param names - The names.
 * @returns The names joined, or `none`.
 */
function listed(names: unknown): string {
  return Array.isArray(names) && names.length > 0 ? names.join(", ") : "none";
}

/** What the CLI says of each reason a configuration fails, one wording each. */
export const ZITADEL_WORDINGS = {
  "bundle-too-large": {},
  "client-id-mismatch": {
    hint: "Edit the connection file to change its client id, or run the command without one to reuse it.",
  },
  "connection-exists": {
    hint:
      "A connection file is yours to keep, so it is never replaced or removed. " +
      "Remove it to scaffold a fresh one, or keep it and enable the provider to reuse it.",
  },
  "directory-in-the-way": {
    hint: "Remove {file}, which is a directory where a file is expected, then run the command again.",
  },
  "duplicate-connection-file": {
    hint: "Keep the one this project should use and remove the others, then run the command again.",
  },
  "duplicate-connection-slug": {
    hint: "A slug names one connection. Remove or rename all but one, then run the command again.",
  },
  "duplicate-handle": {
    hint: "Remove or fix all but one of them, then run the command again.",
  },
  "external-schema": {
    hint:
      "Its sign-in methods live in the schema at its url, which the server fetches. " +
      "Edit x-auth-methods there instead.",
  },
  "file-blocked": {
    hint: "Remove {blocker}, which is a file where a directory is needed, then run the command again.",
  },
  "file-exists": {
    hint: "Move or rename the file that is already there, then run the command again.",
  },
  "file-unreadable": {
    hint: "Check that the file is readable, then run the command again.",
  },
  "flows-broken": {
    hint: "Fix the steps named above, then run the command again.",
  },
  "flows-unchecked": {
    hint: "Fix those errors first (`zitadel deploy --dry-run` reports them too), then run the command again.",
    next: DRY_RUN,
  },
  "invalid-handle": {
    hint: "A handle must be a single name, without slashes or dots that climb out of its directory.",
  },
  "json-not-object": {},
  "method-in-use": (error) => {
    if (error instanceof BrokenFlowsError && error.method !== undefined) {
      return { hint: disableHint(error.method, error.uses), next: DRY_RUN };
    }

    return {};
  },
  "no-flow-for-schema": {
    hint:
      "The provider is offered by a flow, and none of the files under .zitadel/flows/ " +
      "names this schema. Check that the flow's user_schema names the schema's objectType.",
  },
  "no-provider": (error) => {
    return {
      hint: `{schema} offers: {offered}. Connections under ${CONFIG_DIRECTORIES.connections}/: {connections}.`,
      values: {
        offered: listed(error.details.offered),
        connections: listed(error.details.connections),
      },
    };
  },
  "no-sign-in-left": {},
  "not-oidc-connection": {
    hint: "Fix the file, or choose another slug, then run the command again.",
  },
  "nothing-to-deploy": {
    hint: "Add a schema, flow, policy, branding, application or OAuth settings under .zitadel/, or run `zitadel project create` to start from a default configuration.",
  },
  "outside-config": {
    hint: "Files are only written and removed inside .zitadel/.",
  },
  "password-needs-identifier": {
    hint:
      "A password is checked against the user found by the schema's identifier. " +
      'Set "x-identifier" to the property users sign in with, e.g. "email", then run the command again.',
  },
  "password-policy-invalid": {
    hint: "Setup keeps an existing policy file and deploys it, so fix it against .zitadel/meta/policy.json or move it aside to start from an empty one.",
  },
  "reference-alias": {
    hint: "Use the file's full name, with no trailing dot or space and no `:`.",
  },
  "reference-outside-project": {
    hint:
      "Keep referenced files inside the project, next to the file that references them; " +
      "a symlink on the way must resolve inside the project too.",
  },
  "reference-secret": {
    hint: "Reference a file that holds no secret, because a deploy uploads what it names.",
  },
  "reference-unreadable": {
    hint: "Create the referenced file or fix the path.",
  },
  "schema-ambiguous": {},
  "schema-not-found": {},
  "second-descriptor": {
    hint: "A project has a single {what}; keep one descriptor under {directory}/.",
  },
  "shared-credentials": {
    hint: "Give client_id and client_secret separate ${{ NAME }} references, then run the command again.",
  },
  "shared-variable": {
    hint: "Point one of them at a variable of its own, then run the command again.",
  },
  "signup-policy-invalid": {
    hint: "Setup keeps an existing policy file and deploys it, so fix it against .zitadel/meta/policy.json or move it aside to start from the default.",
  },
  "slug-taken": {
    hint:
      "An applied connection keeps its issuer, and the server compares it exactly, so even a trailing slash names another provider. " +
      "Choose another slug for this connection, then move the schemas and flows that name the old one to it.",
  },
  "slug-taken-by-file": slugTaken,
  "slug-taken-elsewhere": {
    hint: "Point it at the provider if it is that connection. Otherwise change its slug, in the file and in the schemas and flows that name it, then run the command again.",
  },
  "sso-action-collision": {
    hint: 'Rename the action "{action}" on step "{step}" (and its transition), then run auth-method sso enable again.',
  },
  "sso-lossy-rename": {
    hint: 'Remove purpose and action from the transition "{transition}" on step "{step}", then run auth-method sso enable again.',
  },
  "sso-rename-to-action": {
    hint: 'Rename the action "{action}" on step "{step}" (and its transition), then run auth-method sso enable again.',
  },
  "uneditable-region": {
    hint:
      "This command edits that region, and it is not the shape it edits. " +
      "Fix it against the dialect in .zitadel/meta/, then run the command again.",
  },
  "unusable-setting": {
    hint: "Fix it in that file, or choose another slug.",
  },
  "broken-files": {
    hint: "Fix the files named above, then run the command again; nothing was changed.",
  },
} as const satisfies Wordings<ConfigReason, ConfigError>;
