import type { GitReason } from "@/lib/git";
import type { ZitadelLibError } from "@/lib/lib-error";
import type { UpgradeReason } from "@/lib/upgrade";

import type { Wordings } from "./wording";

/**
 * The reasons whose message already says all there is to say: the command that
 * catches one words it for its own person, or nobody can do anything about it
 * but the author of the code. Each is listed so that a new reason of these
 * packages cannot be added without a decision here.
 */
export const NO_ADVICE_WORDINGS = {
  "git-failed": {},
  "upgrade-release-lookup-failed": {},
  "upgrade-install-failed": {},
  "wizard-definition-invalid": {},
} as const satisfies Wordings<
  GitReason | UpgradeReason | "wizard-definition-invalid",
  ZitadelLibError
>;
