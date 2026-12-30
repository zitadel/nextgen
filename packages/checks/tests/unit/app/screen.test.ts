import { describe, expect, it } from "vitest";

import type { PageButton, PageField, PageView } from "../../../src/app/page";
import { isProvider, nameOf, readScreen } from "../../../src/app/screen";
import { chooseAction } from "../../../src/choose";
import type { ConnectionInfo } from "../../../src/configuration";
import type { JourneyIntent, UserFacts } from "../../../src/login";

const google: ConnectionInfo = {
  slug: "google-main",
  file: ".zitadel/connections/google.json",
  template: "google",
  displayName: "Google",
  claimMapping: {},
  verifiedClaims: {},
};

const facts: UserFacts = {
  identifier: "email",
  required: new Set(["email"]),
  passwordLength: { min: 15, max: 40 },
  connections: [google],
  properties: new Map([
    ["email", { type: "string", format: "email" }],
    ["given_name", { type: "string", maxLength: 40 }],
    ["plan", { type: "string", enum: ["free", "pro"] }],
    ["terms", { type: "boolean", const: true }],
    ["address.city", { type: "string" }],
    ["age", { type: "integer", minimum: 18, maximum: 99 }],
  ]),
};

const me = "somebody@example.com";
const signIn: JourneyIntent = { purpose: "login" };
const signUp: JourneyIntent = { purpose: "register" };

const field = (more: Partial<PageField>): PageField => ({
  at: 0,
  form: 0,
  type: "text",
  name: "",
  id: "",
  label: "",
  autocomplete: "",
  required: false,
  readOnly: false,
  value: "",
  checked: false,
  options: [],
  invalid: "",
  ...more,
});

const button = (text: string, more: Partial<PageButton> = {}): PageButton => ({
  at: 90,
  form: 0,
  text,
  submits: false,
  disabled: false,
  ...more,
});

const page = (fields: PageField[], buttons: PageButton[]): PageView => ({
  path: "/sign-in",
  heading: "Sign in",
  lines: [],
  alerts: [],
  fields,
  buttons,
  busy: false,
});

const email = field({ at: 1, type: "email", name: "login" });
const password = field({ at: 2, type: "password", name: "secret" });

/** What each button of a page does, by the words on it. */
function kinds(
  buttons: (string | PageButton)[],
  fields: PageField[] = [],
  intent: JourneyIntent = signIn,
): Record<string, string> {
  const drawn = buttons.map((one, index) =>
    typeof one === "string" ? button(one, { at: 10 + index }) : one,
  );
  const { actions } = readScreen(page(fields, drawn), facts, intent, me);
  return Object.fromEntries(actions.map(({ name, kind }) => [name, kind]));
}

describe("readScreen", () => {
  it("knows a field by its name, its autofill token, its label or its type", () => {
    const { fields } = readScreen(
      page(
        [
          email,
          password,
          field({ at: 3, name: "firstName" }),
          field({ at: 4, name: "x1", label: "Plan", type: "select", options: ["pro", "team"] }),
          field({ at: 5, name: "accept", id: "terms", type: "checkbox", required: true }),
        ],
        [button("Continue", { submits: true })],
      ),
      facts,
      signUp,
      me,
    );

    expect(fields).toMatchObject([
      { name: "email", type: "email" },
      { name: "password", type: "password", validation: { min_length: 15 } },
      { name: "given_name", validation: { max_length: 40 } },
      { name: "plan", validation: { enum: ["pro"] } },
      { name: "terms", type: "checkbox" },
    ]);
  });

  it("knows which numbers a field takes, from its property and from the page", () => {
    const numbers = (more: Partial<PageField>) =>
      readScreen(page([field({ at: 3, ...more })], []), facts, signUp, me).fields[0];

    expect(numbers({ name: "age" })).toMatchObject({
      type: "number",
      numbers: { whole: true, min: 18, max: 99 },
    });
    expect(numbers({ name: "age", type: "number", min: 0, max: 35 })).toMatchObject({
      numbers: { min: 18, max: 35 },
    });
    expect(numbers({ name: "seats", type: "number", min: 2, max: 4 })).toMatchObject({
      type: "number",
      numbers: { whole: true, min: 2, max: 4 },
    });
    expect(numbers({ name: "firstName" })).toMatchObject({ type: "text" });
  });

  it("knows a property inside another one by its own name", () => {
    const { fields } = readScreen(
      page([email, field({ at: 3, name: "city" })], []),
      facts,
      signUp,
      me,
    );
    expect(fields.map(({ name }) => name)).toEqual(["email", "address.city"]);
  });

  it("takes a field no property explains by what the form calls it", () => {
    const { fields } = readScreen(
      page([email, field({ at: 3, name: "coupon" })], [button("Join", { submits: true })]),
      facts,
      signUp,
      me,
    );
    expect(fields.map(({ name }) => name)).toEqual(["email", "coupon"]);
  });

  it("reads the form people sign in with, not the search or the newsletter beside it", () => {
    const search = field({ at: 1, form: 0, type: "search", name: "q" });
    const login = [email, password].map((one) => ({ ...one, at: one.at + 5, form: 1 }));
    const newsletter = field({ at: 20, form: 2, type: "email", name: "newsletter" });
    const { fields, actions } = readScreen(
      page(
        [search, ...login, newsletter],
        [
          button("Search", { at: 2, form: 0, submits: true }),
          button("Go", { at: 9, form: 1, submits: true }),
          button("Subscribe", { at: 21, form: 2, submits: true }),
        ],
      ),
      facts,
      signIn,
      me,
    );

    expect(fields.map(({ name }) => name)).toEqual(["email", "password"]);
    expect(actions.filter(({ kind }) => kind === "submit")).toEqual([
      { name: "Go", kind: "submit", primary: true },
    ]);
  });

  it("leaves a box alone that nobody has to tick", () => {
    const remember = field({ at: 3, type: "checkbox", name: "remember", label: "Remember me" });
    const { fields } = readScreen(page([email, remember], []), facts, signIn, me);
    expect(fields.map(({ name }) => name)).toEqual(["email"]);
  });

  it("asks for a new password where a page asks for it twice", () => {
    const { fields } = readScreen(
      page([password, { ...password, at: 3, name: "again" }], []),
      facts,
      signIn,
      me,
    );
    expect(fields).toMatchObject([{ name: "password", autocomplete: "new-password" }]);
  });

  it("tells what a button does by the words on it", () => {
    expect(
      kinds([
        "Sign in with a passkey",
        "Set up a passkey",
        "Not now",
        "Continue without a passkey",
        "Continue with Google",
        "Use your password instead",
        "Try another way",
        "What is a passkey?",
      ]),
    ).toEqual({
      "Sign in with a passkey": "passkey",
      "Set up a passkey": "passkey_register",
      "Not now": "skip",
      "Continue without a passkey": "skip",
      "Continue with Google": "sso",
      "Use your password instead": "navigate",
      "Try another way": "navigate",
      "What is a passkey?": "button",
    });
  });

  it("takes a bare passkey button for creating one when somebody signs up", () => {
    expect(kinds(["Passkey"], [], signUp)).toEqual({ Passkey: "passkey_register" });
    expect(kinds(["Passkey"], [], signIn)).toEqual({ Passkey: "passkey" });
  });

  it("sends a form with its submit button, wherever that is", () => {
    const send = button("Weiter", { at: 0, submits: true });
    expect(kinds([send, "Show"], [email])).toEqual({ Weiter: "submit", Show: "button" });
  });

  it("takes the button after the last field where nothing is marked as sending", () => {
    // A field's own helpers come after it, too.
    expect(kinds(["Clear", "Show password", "Sign up"], [email])).toEqual({
      Clear: "button",
      "Show password": "button",
      "Sign up": "submit",
    });
  });

  it("carries on from a page that asks for nothing only by a button that says so", () => {
    expect(kinds(["Delete account", "Continue to the shop"])).toEqual({
      "Delete account": "button",
      "Continue to the shop": "submit",
    });
    expect(kinds([button("Back to the start", { href: "http://localhost/" })])).toEqual({
      "Back to the start": "link",
    });
  });

  it("reads a page into the same choices a step gives", () => {
    const passkeyOnly = { password: false, passkey: true };
    const screen = readScreen(
      page(
        [email, password],
        [button("Sign in", { submits: true }), button("Use a passkey", { at: 91, form: -1 })],
      ),
      facts,
      signIn,
      me,
    );

    expect(chooseAction(screen, { password: true, passkey: false }, signIn)).toEqual({
      action: "Sign in",
    });
    expect(chooseAction(screen, passkeyOnly, signIn)).toEqual({ action: "Use a passkey" });
  });
});

describe("nameOf", () => {
  const named = (heading: string, path: string) => nameOf({ ...page([], []), heading, path }, me);

  it("names a page by its heading and its path", () => {
    expect(named("Sign in", "/sign-in")).toBe("Sign in (/sign-in)");
    expect(named("", "/sign-in")).toBe("/sign-in");
  });

  it("leaves out what is another one each time", () => {
    expect(named(`Welcome back, ${me}`, "/flows/01hzx8k2v9qmtw/next")).toBe(
      "Welcome back, … (/flows/…/next)",
    );
  });
});

describe("isProvider", () => {
  it.each(["Continue with Google", "Google", "Sign in with GOOGLE →"])("knows %s", (text) => {
    expect(isProvider({ text }, google)).toBe(true);
  });

  it.each(["Continue", "Googleplex tour"])("does not take %s for one", (text) => {
    expect(isProvider({ text }, google)).toBe(false);
  });
});
