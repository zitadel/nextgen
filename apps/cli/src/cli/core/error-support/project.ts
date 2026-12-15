import type { ProjectError, ProjectReason } from "@/lib/project";

import type { Wordings } from "./wording";

/**
 * What the CLI says of each reason a project's files fail, one wording each.
 */
export const PROJECT_WORDINGS = {
  "project-config-missing": {
    hint: "Create the project first.",
    next: [{ id: "project:create", flags: { origin: "<url>" } }],
  },
  "project-env-line-break": {
    hint: "A .env value is a single line; remove the newline or store the value another way.",
  },
  "project-env-unquotable": {
    hint: "Set it in the process environment instead of a .env file.",
  },
  "project-secret-missing": {
    hint: "Run `zitadel doctor --fix` to restore the project secret from .env.development.local.",
    next: [{ id: "doctor", flags: { fix: true } }],
  },
  "project-server-mismatch": {
    hint: "Put back the server zitadel.json named, or set ZITADEL_URL in {file} to the server the project is on.",
  },
} as const satisfies Wordings<ProjectReason, ProjectError>;
