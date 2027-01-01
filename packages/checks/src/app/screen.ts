import type { Screen } from "../choose";
import type { ConnectionInfo } from "../configuration";
import type { JourneyIntent, UserFacts } from "../login";
import { fieldFor, type AskedField } from "../values";
import type { PageButton, PageField, PageView } from "./page";

/** A field somebody fills in, and where it is on the page. */
export interface PageInput {
  /** The field as the values are made for it, named after the property it is for. */
  asked: AskedField;
  from: PageField;
}

/** A page of an app, read as what a login shows somebody. */
export interface PageScreen extends Screen {
  page: true;
  inputs: PageInput[];
  /** Where on the page each action is, by its name. */
  places: Map<string, number>;
  /** Whether it asks for something a login asks for, and not for a quantity or a search. */
  login: boolean;
}

const SKIP =
  /\b(skip|later|not now|no,? thanks|remind me|without (it|one|(a |the |your )?(passkey|second)))\b/i;
const PASSKEY = /passkey|security key|fingerprint|face id|touch id|screen lock/i;
/** A passkey button that makes one, and not one that signs in with it. */
const CREATES = /\b(create|add|set ?up|register|save|new|enrol|enroll|sign ?up)\b/i;
const USES = /\b(use|sign ?in|log ?in|verify|confirm)\b/i;
/** Another way to go on in the same login. */
const DETOUR =
  /\b(instead|(another|other|different) (way|method|option)s?)\b|^(use|continue with|sign in with|log in with) (a |my |your )?(password|e-?mail)/i;
/** What carries on from a page that asks for nothing. */
const GOES_ON =
  /^(continue|next|ok|okay|done|finish|got it|accept|agree|allow|confirm|proceed|go to|get started)\b/i;
/** What a form's own small helpers say; none of them sends it. */
const HELPS =
  /^(clear|close|cancel|back|go back|show|hide|reveal|toggle|resend|copy|menu|edit|change)\b/i;
/** A link that explains, whatever it is about. */
const EXPLAINS = /\b(what|why|learn|about|help|how)\b/i;
const TERMS = /\b(agree|terms|accept|consent|privacy|conditions)\b/i;

/** Names a form has for a property the schema calls something else. */
const SYNONYMS: Record<string, string[]> = {
  givenname: ["firstname", "forename", "fname"],
  familyname: ["lastname", "surname", "lname"],
  phonenumber: ["phone", "tel", "telephone", "mobile"],
  name: ["fullname", "displayname"],
};

const plain = (text: string): string => text.toLowerCase().replace(/[^a-z0-9]/g, "");

/**
 * Read a page the way the server describes a sign-in: the fields it wants
 * filled, by the property each one is for, and what each button does. An app
 * says neither, so both come from what people go by: labels, names, autofill
 * tokens and the words on the buttons.
 *
 * @param view - The page.
 * @param facts - What the configuration calls things.
 * @param intent - What the person came for.
 * @param mine - The person's email address, which has no place in a page's name.
 */
export function readScreen(
  view: PageView,
  facts: UserFacts,
  intent: JourneyIntent,
  mine: string,
): PageScreen {
  const form = pickForm(view.fields, facts);
  const inputs = inputsOf(
    view.fields.filter((field) => field.form === form),
    facts,
  );
  const actions: Screen["actions"] = [];
  const places = new Map<string, number>();
  const offer = (button: PageButton, kind: string, primary = false): void => {
    if (!places.has(button.text)) {
      places.set(button.text, button.at);
      actions.push({ name: button.text, kind, ...(primary ? { primary } : {}) });
    }
  };
  const submit = submitOf(view.buttons, inputs, form, facts, intent);
  for (const button of view.buttons) {
    offer(button, button === submit ? "submit" : kindOf(button, facts, intent), button === submit);
  }
  return {
    page: true,
    name: nameOf(view, mine),
    fields: inputs
      .map(({ asked }) => asked)
      .filter((field, index, all) => all.findIndex(({ name }) => name === field.name) === index),
    actions,
    inputs,
    places,
    login: inputs.some(({ from }) => weigh(from, facts) > 1),
  };
}

/** `Sign in (/sign-in)`: the words on the page, and where to find it. */
export function nameOf(view: PageView, mine: string): string {
  const path = view.path
    .split("/")
    // An id in a path is another one each time.
    .map((part) => (/^(?=.*\d)[\w-]{12,}$/.test(part) ? "…" : part))
    .join("/");
  const heading = view.heading.replaceAll(mine, "…").slice(0, 60);
  return heading ? `${heading} (${path})` : path;
}

/** Whether a button is the one for signing in with `connection`. */
export function isProvider(button: { text: string }, connection: ConnectionInfo): boolean {
  const words = ` ${button.text.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, " ")} `;
  return [connection.displayName, connection.slug, connection.template].some(
    (name) =>
      name !== undefined &&
      words.includes(` ${name.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, " ")} `),
  );
}

function kindOf(button: PageButton, facts: UserFacts, intent: JourneyIntent): string {
  const { text } = button;
  if (SKIP.test(text)) {
    return "skip";
  }
  if (facts.connections.some((connection) => isProvider(button, connection))) {
    return "sso";
  }
  if (PASSKEY.test(text) && !EXPLAINS.test(text)) {
    return CREATES.test(text) || (intent.purpose === "register" && !USES.test(text))
      ? "passkey_register"
      : "passkey";
  }
  if (DETOUR.test(text)) {
    return "navigate";
  }
  return button.href === undefined ? "button" : "link";
}

/** The button that sends what was filled in, or carries on from a page that asks for nothing. */
function submitOf(
  buttons: PageButton[],
  inputs: PageInput[],
  form: number | undefined,
  facts: UserFacts,
  intent: JourneyIntent,
): PageButton | undefined {
  const others = buttons.filter((button) => kindOf(button, facts, intent) === "button");
  const last = inputs.at(-1)?.from.at;
  if (last === undefined) {
    return [...others, ...buttons.filter((button) => button.href !== undefined)].find((button) =>
      GOES_ON.test(button.text),
    );
  }
  const own = others.filter((button) => button.form === form);
  const rest = own.filter((button) => !HELPS.test(button.text));
  // Without a form there is only the order on the page to go by.
  return own.find((button) => button.submits) ?? rest.find((button) => button.at > last);
}

/**
 * How much a field looks like one of a login: more than 1 when it asks for a
 * credential, for who somebody is, or for a property of theirs.
 */
function weigh(field: PageField, facts: UserFacts): number {
  if (field.type === "search" || plain(field.name) === "q") {
    return -10;
  }
  if (field.type === "password" || /password|username|email/.test(field.autocomplete)) {
    return 4;
  }
  if (field.type === "email") {
    // A newsletter asks for one too.
    return 3;
  }
  return propertyOf(field, facts) ? 2 : 1;
}

/** The form somebody signs in with, where the page has others too. */
function pickForm(fields: PageField[], facts: UserFacts): number | undefined {
  const weights = new Map<number, number>();
  for (const field of fields) {
    weights.set(field.form, (weights.get(field.form) ?? 0) + weigh(field, facts));
  }
  const [best] = [...weights].filter(([, weight]) => weight > 0).sort((a, b) => b[1] - a[1]);
  return best?.[0];
}

function inputsOf(fields: PageField[], facts: UserFacts): PageInput[] {
  const passwords = fields.filter((field) => field.type === "password").length;
  const seen = new Set<string>();
  const inputs: PageInput[] = [];
  for (const field of fields) {
    if (field.type === "search") {
      continue;
    }
    if (field.type === "checkbox" && (field.checked || !wanted(field))) {
      continue;
    }
    if (field.type === "radio") {
      if (seen.has(field.name)) {
        continue;
      }
      seen.add(field.name);
    }
    inputs.push({ asked: asAsked(field, facts, passwords), from: field });
  }
  return inputs;
}

/** Whether somebody has to tick a box to go on: "remember me" can stay as it is. */
const wanted = (field: PageField): boolean => field.required || TERMS.test(field.label);

const TYPES: Record<string, string> = {
  email: "email",
  password: "password",
  tel: "tel",
  url: "url",
  number: "number",
  date: "date",
  "datetime-local": "date_time",
  checkbox: "checkbox",
};

function asAsked(field: PageField, facts: UserFacts, passwords: number): AskedField {
  const base = {
    required: field.required,
    read_only: field.readOnly,
    ...(field.value !== "" && !["password", "radio", "checkbox"].includes(field.type)
      ? { value: field.value }
      : {}),
  };
  if (field.type === "password") {
    return {
      ...base,
      name: "password",
      type: "password",
      // Asked twice, it is one they are choosing.
      autocomplete: field.autocomplete || (passwords > 1 ? "new-password" : ""),
      validation: {
        min_length: Math.max(field.minLength ?? 0, facts.passwordLength.min ?? 0),
        max_length: Math.min(field.maxLength ?? Infinity, facts.passwordLength.max ?? Infinity),
      },
    };
  }
  const property = propertyOf(field, facts);
  const definition = (property && facts.properties.get(property)) || {};
  const { numbers } = fieldFor("", definition);
  const options =
    field.options.filter((option) => definition.enum?.includes(option)).length > 0
      ? field.options.filter((option) => definition.enum?.includes(option))
      : field.options;
  return {
    ...base,
    name: property ?? (field.name || field.id || field.label || field.type),
    type:
      definition.format === "email"
        ? "email"
        : (TYPES[field.type] ?? (numbers ? "number" : "text")),
    autocomplete: field.autocomplete,
    validation: {
      format: definition.format,
      const: definition.const,
      enum: options.length > 0 ? options : definition.enum,
      min_length: field.minLength ?? definition.minLength,
      max_length: field.maxLength ?? definition.maxLength,
    },
    numbers: {
      whole: true,
      ...numbers,
      min: Math.max(field.min ?? -Infinity, numbers?.min ?? -Infinity),
      max: Math.min(field.max ?? Infinity, numbers?.max ?? Infinity),
    },
  };
}

/** The property of the user a field is for, by whatever the form calls it. */
function propertyOf(field: PageField, facts: UserFacts): string | undefined {
  const names = [...facts.properties.keys()];
  const called = (name: string, said: string): boolean =>
    plain(name) === said || SYNONYMS[plain(name)]?.includes(said) === true;
  const tokens = field.autocomplete.split(/\s+/).filter((token) => token && token !== "off");
  for (const said of [field.name, field.id, ...tokens, field.label].map(plain)) {
    const found =
      said === ""
        ? undefined
        : (names.find((name) => called(name, said)) ??
          // One inside an object goes by its own name on a page.
          names.find((name) => called(name.split(".").at(-1) ?? name, said)));
    if (found) {
      return found;
    }
  }
  if (field.type === "email") {
    return names.find((name) => facts.properties.get(name)?.format === "email");
  }
  return tokens.includes("username") || /^(user|login|identifier)/.test(plain(field.name))
    ? facts.identifier
    : undefined;
}
