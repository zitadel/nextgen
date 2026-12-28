import { appendFileSync, mkdirSync, readFileSync } from "node:fs";

// The only way that the tests read the shared vectors. A case of a list is
// recorded after it passed, for the parity test of auth-testdata.
const record = new URL("../../test-output/vectors.txt", import.meta.url);
const sections = new WeakMap<object, string>();

const register = (value: unknown, file: string, section: string): void => {
  if (Array.isArray(value)) {
    sections.set(value, `${file}#${section}`);
  } else if (value !== null && typeof value === "object") {
    for (const [key, child] of Object.entries(value)) {
      register(child, file, section === "" ? key : `${section}.${key}`);
    }
  }
};

export function vectorFile<T>(name: string): T {
  const value = JSON.parse(
    readFileSync(new URL(`../../../auth-testdata/vectors/${name}.json`, import.meta.url), "utf8"),
  ) as T;
  register(value, `${name}.json`, "");
  return value;
}

/** Records that the case `one` of a list from {@link vectorFile} passed. */
export function passed<T>(list: readonly T[], one: T): void {
  const section = sections.get(list);
  const index = list.indexOf(one);
  if (section === undefined || index < 0) {
    throw new Error("the case is not one of a shared list");
  }
  const id = (one as { name?: unknown } | null)?.name ?? index;
  mkdirSync(new URL(".", record), { recursive: true });
  appendFileSync(record, `${section}/${String(id)}\n`);
}

/** A test of one case of a list, which records the case when the test passes. */
export function ran<T>(list: readonly T[], run: (one: T) => unknown): (one: T) => Promise<void> {
  return async (one) => {
    await run(one);
    passed(list, one);
  };
}
