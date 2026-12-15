import type { VariableViewError, VariableViewReason } from "@/lib/variable/errors";

import type { Wordings } from "./wording";

/** What the CLI says of each reason a typed value is refused, one wording each. */
export const VARIABLE_WORDINGS = {
  "variable-not-boolean": {
    hint: "A boolean variable is exactly true or false.",
  },
  "variable-not-number": {
    hint: "Write it as a JSON number, such as 5, -1.5 or 1e3.",
  },
  "variable-number-too-large": {
    hint: "Store it as a string, which keeps every digit.",
  },
} as const satisfies Wordings<VariableViewReason, VariableViewError>;
