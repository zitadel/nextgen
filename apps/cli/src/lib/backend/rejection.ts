/**
 * What a platform error body says it refused, in one sentence per kind: the
 * resources it names, the fields it blames and the endpoints it reports missing.
 *
 * @param body - The parsed body the server answered with.
 * @returns The sentences, joined; empty when the body names nothing.
 */
export function describeRejection(body: unknown): string {
  const fields = listedInDetails(body, "fields");
  const missing = listedInDetails(body, "missing");
  const resources = rejectedResources(body);

  return [
    ...(resources.length > 0 ? [`${resources.join("; ")}.`] : []),
    ...(fields.length > 0
      ? [
          `The server rejected ${counted(fields, "this field", "these fields")}: ${fields.join(", ")}.`,
        ]
      : []),
    ...(missing.length > 0
      ? [
          `The server reports ${counted(missing, "this endpoint", "these endpoints")} missing: ${missing.join(", ")}.`,
        ]
      : []),
  ].join(" ");
}

/**
 * Whether a value is an object with keys to read.
 *
 * @param value - The value.
 * @returns Whether it is a non-null, non-array object.
 */
function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

/**
 * The words for one item or for several.
 *
 * @param items - What is counted.
 * @param one - The words for one.
 * @param other - The words for several.
 * @returns The words that fit.
 */
function counted(items: readonly string[], one: string, other: string): string {
  return new Intl.PluralRules("en").select(items.length) === "one" ? one : other;
}

/**
 * The names a platform error body lists under `key`, at any depth of nested
 * `details`: the server wraps its own `details` map in the response's.
 *
 * @param body - The body, or a part of it.
 * @param key - Which list to read.
 * @param seen - The names read so far.
 * @param depth - How deep the read is.
 * @returns The names, once each.
 */
function listedInDetails(
  body: unknown,
  key: "fields" | "missing",
  seen = new Set<string>(),
  depth = 0,
): string[] {
  if (depth >= 4 || !isObject(body)) {
    return [...seen];
  }
  const listed = body[key];
  if (Array.isArray(listed)) {
    for (const name of listed) {
      if (typeof name === "string" && name !== "") {
        seen.add(name);
      }
    }
  }

  return listedInDetails(body.details, key, seen, depth + 1);
}

/**
 * The resources a body names as refused, one line each.
 *
 * @param body - The body, or a part of it.
 * @param depth - How deep the read is.
 * @returns The lines.
 */
function rejectedResources(body: unknown, depth = 0): readonly string[] {
  if (depth >= 4 || !isObject(body)) {
    return [];
  }
  const listed = body.resources;
  if (Array.isArray(listed)) {
    return listed.flatMap((item) => {
      return resourceLine(item) ?? [];
    });
  }

  return rejectedResources(body.details, depth + 1);
}

/**
 * One refused resource as a line. A flow keeps its reason in the resource's own
 * `details.details`, and a connection lists fields or endpoints there.
 *
 * @param item - The resource as the body lists it.
 * @returns `<kind> <handle>: <message>`, or nothing when it says none.
 */
function resourceLine(item: unknown): string | undefined {
  if (!isObject(item)) {
    return undefined;
  }
  const { kind, handle, message, details } = item;
  const reason = typeof message === "string" ? message : "";
  const nested = isObject(details) ? details.details : undefined;
  const detail =
    typeof nested === "string"
      ? nested
      : [...listedInDetails(details, "fields"), ...listedInDetails(details, "missing")].join(", ");
  const text =
    detail === "" || reason.includes(detail) ? reason : [reason, detail].filter(Boolean).join(": ");
  if (text === "") {
    return undefined;
  }
  const subject = [kind, handle]
    .filter((part) => {
      return typeof part === "string" && part !== "";
    })
    .join(" ");

  return subject === "" ? text : `${subject}: ${text}`;
}
