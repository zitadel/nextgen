import type { GitReason, RepositoryError } from "@/lib/git";

import type { Wordings } from "./wording";

/** What the CLI says of each reason git fails, one wording each. */
export const GIT_WORDINGS = {
  "git-failed": {},
} as const satisfies Wordings<GitReason, RepositoryError>;
