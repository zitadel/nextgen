import type { InstallError, ReleaseLookupError, UpgradeReason } from "@/lib/upgrade";

import type { Wordings } from "./wording";

/** What the CLI says of each reason an upgrade fails, one wording each. */
export const UPGRADE_WORDINGS = {
  "upgrade-release-lookup-failed": {},
  "upgrade-install-failed": {},
} as const satisfies Wordings<UpgradeReason, InstallError | ReleaseLookupError>;
