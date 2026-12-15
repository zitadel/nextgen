import type { WizardDefinitionError } from "@/lib/wizard";

import type { Wordings } from "./wording";

/** What the CLI says of each reason a wizard is put together wrongly, one wording each. */
export const WIZARD_WORDINGS = {
  "wizard-definition-invalid": {},
} as const satisfies Wordings<"wizard-definition-invalid", WizardDefinitionError>;
