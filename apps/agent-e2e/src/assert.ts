import type { Assertion } from "./journey.ts";

/** One check the harness made itself: what it asked, and whether reality matched. */
export interface CheckResult {
  readonly name: string;
  /** `pending` when a capability it needs has not landed on the server. */
  readonly status: "pass" | "fail" | "pending";
  readonly evidence: string;
}

type Json = unknown;

/** Every value `path` reaches in `value`: `*` maps over an array, so one path can reach many. */
export function resolveAll(value: Json, path: string): ReadonlyArray<Json> {
  if (path === "" || path === ".") {
    return [value];
  }
  return path.split(".").reduce<ReadonlyArray<Json>>(
    (current, key) =>
      current.flatMap((item) => {
        if (key === "*") {
          return Array.isArray(item) ? item : [];
        }
        if (item !== null && typeof item === "object" && key in (item as object)) {
          return [(item as Readonly<Record<string, Json>>)[key]];
        }
        return [];
      }),
    [value],
  );
}

const shown = (values: ReadonlyArray<Json>): string => {
  const one = values.length === 1 ? values[0] : values;
  const text =
    Array.isArray(one) && values.length === 1 ? `len ${one.length}` : JSON.stringify(one);
  return (text ?? "undefined").slice(0, 200);
};

const OPERATIONS: Readonly<
  Record<Assertion["op"], (values: ReadonlyArray<Json>, expected: unknown) => boolean>
> = {
  exists: (values) => values.some((value) => value !== undefined && value !== null),
  absent: (values) => values.every((value) => value === undefined || value === null),
  eq: (values, expected) => values.length > 0 && values.every((value) => value === expected),
  neq: (values, expected) => values.every((value) => value !== expected),
  includes: (values, expected) =>
    values.some(
      (value) => value === expected || (Array.isArray(value) && value.includes(expected)),
    ),
  matches: (values, expected) =>
    values.some((value) => typeof value === "string" && new RegExp(String(expected)).test(value)),
  "count-eq": (values, expected) => {
    const list = values.length === 1 && Array.isArray(values[0]) ? values[0] : values;
    return list.length === expected;
  },
  "count-gte": (values, expected) => {
    const list = values.length === 1 && Array.isArray(values[0]) ? values[0] : values;
    return typeof expected === "number" && list.length >= expected;
  },
};

/** Whether an answer satisfies an assertion, and what the harness saw there. */
export function evalAssertion(
  answer: Json,
  assertion: Assertion,
): { readonly passed: boolean; readonly actual: string } {
  const paths =
    assertion.path === undefined
      ? ["."]
      : typeof assertion.path === "string"
        ? [assertion.path]
        : assertion.path;
  const values =
    paths.map((path) => resolveAll(answer, path)).find((found) => found.length > 0) ??
    ([] as ReadonlyArray<Json>);
  return { passed: OPERATIONS[assertion.op](values, assertion.value), actual: shown(values) };
}

/** `${name}` in strings, replaced by stored values; a whole-string reference keeps the value's type. */
export function substitute<T>(value: T, vars: Readonly<Record<string, unknown>>): T {
  if (typeof value === "string") {
    const whole = /^\$\{([a-z0-9_]+)\}$/i.exec(value);
    if (whole?.[1] !== undefined && whole[1] in vars) {
      return vars[whole[1]] as T;
    }
    return value.replace(/\$\{([a-z0-9_]+)\}/gi, (match, name: string) =>
      name in vars ? String(vars[name]) : match,
    ) as T;
  }
  if (Array.isArray(value)) {
    return value.map((item) => substitute(item, vars)) as T;
  }
  if (value !== null && typeof value === "object") {
    return Object.fromEntries(
      Object.entries(value).map(([key, item]) => [key, substitute(item, vars)]),
    ) as T;
  }
  return value;
}
