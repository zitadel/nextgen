import type { Rules } from "./filter.ts";

export type Message = Readonly<Record<string, unknown>>;

export const open: ReadonlySet<string> = new Set([
  "initialize",
  "ping",
  "server/discover",
  "tools/list",
  "prompts/list",
  "resources/list",
  "resources/templates/list",
]);
const protocolKeys = [
  "jsonrpc",
  "id",
  "method",
  "params",
  "name",
  "uri",
  "arguments",
  "ref",
  "type",
  "result",
  "error",
];
// The letters outside ASCII that a reader without case takes for ASCII ones.
const lookalike = /[\u017f\u212a]/;
const maxDepth = 64;
// The list methods: the field of their entries, their rules, the key that
// names one, and the method that calls one.
export type Listing = readonly [string, keyof Rules, string, string | undefined];
export const listings: Readonly<Record<string, Listing>> = {
  "tools/list": ["tools", "tools", "name", "tools/call"],
  "prompts/list": ["prompts", "prompts", "name", "prompts/get"],
  "resources/list": ["resources", "resources", "uri", "resources/read"],
  // A template names no entity, so only its rule is checked.
  "resources/templates/list": ["resourceTemplates", "resources", "uriTemplate", undefined],
};

/**
 * Reads one message strictly, so that the endpoint and the server never see two
 * different ones: no repeated key, also not in another letter case, no protocol
 * key in another letter case outside the arguments, no letter that folds to an
 * ASCII one, no argument number that loses digits, at most 64 levels, and the
 * members that the endpoint reads have their types. A batch is not a message.
 *
 * @example
 * ```ts
 * const body = parseStrict('{"a":1}');
 * ```
 */
export function parseStrict(text: string): unknown {
  // Parsing comes first, so only valid JSON is split. The closing quote is optional
  // so that the split cannot fail and start again inside a string.
  const value: unknown = JSON.parse(text);
  const tokens =
    text.match(/"[^"\\]*(?:\\.[^"\\]*)*"?|-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?|[{}[\]:,]/g) ?? [];
  const stack: { keys: Set<string> | undefined; key: string }[] = [];
  for (let index = 0; index < tokens.length; index++) {
    const token = tokens[index] as string;
    if (token === "{" || token === "[") {
      stack.push({ keys: token === "{" ? new Set() : undefined, key: "" });
      if (stack.length > maxDepth) {
        throw new SyntaxError("too deep");
      }
    } else if (token === "}" || token === "]") {
      stack.pop();
    } else if (/^-?\d/.test(token) && stack.some((level) => level.key === "arguments")) {
      if (losesDigits(token)) {
        throw new SyntaxError("number that loses digits");
      }
    } else if (token.startsWith('"') && tokens[index + 1] === ":") {
      const object = stack.at(-1);
      const key = JSON.parse(token) as string;
      const folded = fold(key);
      if (object?.keys === undefined || object.keys.has(folded) || lookalike.test(key)) {
        throw new SyntaxError("repeated key");
      }
      object.keys.add(folded);
      object.key = key;
      // The keys of tool arguments are data of the tool.
      const protocol = stack.slice(0, -1).every((level) => level.key !== "arguments");
      if (protocol && protocolKeys.some((known) => known !== key && known === folded)) {
        throw new SyntaxError("key in another case");
      }
    }
  }
  checkTypes(value);
  return value;
}

/**
 * True for a number that a reader of 64-bit floating point numbers takes for another one.
 */
function losesDigits(token: string): boolean {
  if (/^-?\d+$/.test(token)) {
    const whole = BigInt(token);
    return whole > 2n ** 53n || whole < -(2n ** 53n);
  }
  const value = Number(token);
  return (
    !Number.isFinite(value) ||
    (Number.isInteger(value) && decimal(token) !== decimal(String(value)))
  );
}

/**
 * The value of a number as its significant digits and power of ten.
 */
function decimal(text: string): string {
  const [mantissa = "", power = "0"] = text.replace("-", "").toLowerCase().split("e");
  const [whole = "", fraction = ""] = mantissa.split(".");
  const digits = `${whole}${fraction}`.replace(/^0+/, "");
  const significant = digits.replace(/(?<!0)0+$/, "");
  return significant === ""
    ? "0"
    : `${significant}e${Number(power) - fraction.length + digits.length - significant.length}`;
}

/**
 * The members that the endpoint reads must have the type that the server reads.
 */
function checkTypes(message: unknown): void {
  const members = (value: unknown, strings: readonly string[]): Message => {
    if (value === undefined || value === null) {
      return {};
    }
    if (typeof value !== "object" || Array.isArray(value)) {
      throw new SyntaxError("not an object");
    }
    for (const key of strings) {
      const text = (value as Message)[key] ?? "";
      if (typeof text !== "string") {
        throw new SyntaxError(`${key} is not a text`);
      }
    }
    return value as Message;
  };
  if (message === null) {
    throw new SyntaxError("not a message");
  }
  const { method, params } = members(message, ["method"]);
  const read = members(params, ["name", "uri"]);
  members(read.arguments, []);
  const named =
    method === "completion/complete" ? members(read.ref, ["type", "name", "uri"]) : read;
  // A broken escape is replaced differently by different readers.
  if (/[\p{Cs}\ufffd]/u.test(`${String(named.name ?? "")}${String(named.uri ?? "")}`)) {
    throw new SyntaxError("broken text");
  }
}

/**
 * The same text for every key that a reader without case takes for another one.
 */
export function fold(key: string): string {
  return key.toUpperCase().toLowerCase();
}

export function record(value: unknown): Message {
  return typeof value === "object" && value !== null && !Array.isArray(value)
    ? (value as Message)
    : {};
}
