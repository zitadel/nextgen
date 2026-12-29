import { ZitadelAuthError } from "../failure/failure.ts";

/**
 * Fills the `$` expressions of a COAZ mapping.
 */
export interface ZitadelExpressionEvaluator {
  evaluate(
    expression: string,
    input: { readonly token: unknown; readonly params: unknown },
  ): { readonly present: boolean; readonly value: unknown };
}

const quoted = /^('[^'\\]*'|"[^"\\]*")$/;
const keywords: Readonly<Record<string, boolean | null>> = { true: true, false: false, null: null };

// The value of a literal expression, in a box, or `undefined` for another one.
function literal(expression: string): { readonly value: unknown } | undefined {
  if (Object.hasOwn(keywords, expression)) {
    return { value: keywords[expression] };
  }
  if (quoted.test(expression)) {
    return { value: expression.slice(1, -1) };
  }
  return /^-?\d+(\.\d+)?([eE][+-]?\d+)?$/.test(expression)
    ? { value: Number(expression) }
    : undefined;
}

const path = /^\$(token|params)((?:\.\??[A-Za-z_][A-Za-z0-9_]*)+)$/;

/**
 * The CEL subset that all libraries share: selection on `token` and `params`,
 * optional selection with `.?`, and literals. `$$` starts a literal `$`.
 *
 * @throws ZitadelAuthError `config_invalid` for any other expression, or for a
 * missing key without `.?`.
 */
export const ZitadelCelSubset: ZitadelExpressionEvaluator = Object.freeze({
  evaluate(expression: string, input: { readonly token: unknown; readonly params: unknown }) {
    if (!expression.startsWith("$")) {
      return { present: true, value: expression };
    }
    if (expression.startsWith("$$")) {
      return { present: true, value: expression.slice(1) };
    }
    const constant = literal(expression.slice(1));
    if (constant !== undefined) {
      return { present: true, value: constant.value };
    }
    const found = path.exec(expression);
    if (found === null) {
      throw new ZitadelAuthError("config_invalid", { field: "expression" });
    }
    let value: unknown = input[found[1] as "token" | "params"];
    for (const step of (found[2] as string).slice(1).split(".")) {
      const optional = step.startsWith("?");
      const name = optional ? step.slice(1) : step;
      if (typeof value !== "object" || value === null || !Object.hasOwn(value, name)) {
        if (optional) {
          return { present: false, value: undefined };
        }
        throw new ZitadelAuthError("config_invalid", { field: "expression" });
      }
      value = (value as Record<string, unknown>)[name];
    }
    return { present: true, value };
  },
});
