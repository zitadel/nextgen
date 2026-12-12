import type { AtomAttributes, AtomValue } from "./types.js";

// Strings stay as they are, numbers and booleans are written out,
// everything else becomes "".
export function text(value: unknown): string {
  if (typeof value === "string") {
    return value;
  }
  if (typeof value === "number" || typeof value === "boolean") {
    return String(value);
  }
  return "";
}

// A blank string counts as no value.
export function nonBlank(value: string | undefined): string | undefined {
  if (value === undefined || value.trim() === "") {
    return undefined;
  }
  return value;
}

export function escapeAttribute(value: string): string {
  return value
    .replaceAll("&", "&amp;")
    .replaceAll('"', "&quot;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;");
}

export function escapeText(value: string): string {
  return value.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");
}

// LiquidJS hands `nil`, `blank` and `empty` over as placeholder objects.
// Their valueOf() gives the null or "" they stand for. A variable that is
// not set arrives as undefined and stays undefined, so its attribute is left
// off instead of being written empty (which HTML reads as "on").
export function literal(value: unknown): AtomValue {
  let plain = value;
  if (typeof value === "object" && value !== null) {
    plain = value.valueOf();
  }
  if (plain === undefined || plain === null) {
    return plain;
  }
  if (typeof plain === "string" || typeof plain === "boolean") {
    return plain;
  }
  if (typeof plain === "object") {
    return JSON.stringify(plain);
  }
  return text(plain);
}

// A name that cannot break out of the tag: no spaces, quotes, "=" or ">".
const ATTRIBUTE_NAME = /^[A-Za-z_:][-A-Za-z0-9_:.]*$/;

// One attribute as markup, or "" when the value leaves it off or the name
// is not a plain attribute name.
export function writeAttribute(name: string, value: AtomValue): string {
  if (!ATTRIBUTE_NAME.test(name)) {
    return "";
  }
  if (value === undefined || value === null || value === false) {
    return "";
  }
  if (value === true) {
    return name;
  }
  return `${name}="${escapeAttribute(value)}"`;
}

// Copies the keys of `source` that `allowed` accepts. A key written
// as snake_case is read as kebab-case, and only strings, numbers and
// booleans are copied. A `text` string becomes the inner text, and a
// `slot_<name>` string becomes a span in that slot. Neither is written
// as an attribute.
export function forward(
  source: unknown,
  allowed: (name: string) => boolean,
): {
  attributes: AtomAttributes;
  children: string;
} {
  const attributes: AtomAttributes = {};
  let inner = "";
  let slots = "";
  if (typeof source !== "object" || source === null) {
    return {
      attributes,
      children: "",
    };
  }
  for (const [key, value] of Object.entries(source)) {
    if (key === "text" && typeof value === "string") {
      inner = escapeText(value);
      continue;
    }
    if (key.startsWith("slot_")) {
      let content: string | undefined;
      if (typeof value === "string") {
        content = nonBlank(value);
      }
      if (content !== undefined) {
        const slot = escapeAttribute(key.slice("slot_".length).replaceAll("_", "-"));
        slots += `<span slot="${slot}">${escapeText(content)}</span>`;
      }
      continue;
    }
    const name = key.replaceAll("_", "-");
    if (!allowed(name)) {
      continue;
    }
    if (typeof value === "number") {
      attributes[name] = String(value);
    } else if (typeof value === "string" || typeof value === "boolean") {
      attributes[name] = value;
    }
  }
  return {
    attributes,
    children: inner + slots,
  };
}
