import { describe, expect, it } from "vitest";

import { fillAtomLabels } from "./atom-labels.js";
import { createLiquidEngine } from "./liquid.js";
import type { LiquidContext } from "./template-context.js";
import { withTemplateValues } from "./template-values.js";

const locale: Record<string, string> = {
  "identifier.field.email": "Email",
  "identifier.field.email.placeholder": "you@example.com",
  "identifier.field.email.help": "The one you signed up with",
  "password.field.password": "Password",
  "hint.field_min_length": "At least {0} characters",
  "submit.continue": "Continue",
  "action.passkey": "Use a passkey",
  "error.email_invalid": "Enter a valid email",
  "error.sso_failed.title": "Sign-in failed",
  "error.sso_failed.body": "The provider did not sign you in.",
  "notice.moved": "We moved you to sign-up",
};

function context(overrides: Partial<LiquidContext> = {}): LiquidContext {
  return {
    step: { name: "identifier", texts: {} },
    fields: [],
    actions: [],
    gates: {},
    sso_providers: [],
    challenge: null,
    identifier: null,
    consent: null,
    client: null,
    messages: [],
    identity: null,
    errors: [],
    branding: {},
    loading: false,
    pending_action: null,
    ...overrides,
  };
}

describe("withTemplateValues", () => {
  it("gives a field its words, its error and its test hook", async () => {
    const engine = await createLiquidEngine({ locale });
    const values = withTemplateValues(
      engine,
      context({
        fields: [{ name: "email", type: "email", text_key: "identifier.field.email" }],
        errors: [{ text_key: "error.email_invalid", field: "email" }],
      }),
    );

    expect(values.fields[0]).toMatchObject({
      name: "email",
      label: "Email",
      placeholder: "you@example.com",
      help: "The one you signed up with",
      error: "Enter a valid email",
      testid: "zitadel-field-email",
      options: [],
    });
  });

  it("hints a new password's minimum length when the field has no help", async () => {
    const engine = await createLiquidEngine({ locale });
    const values = withTemplateValues(
      engine,
      context({
        fields: [
          {
            name: "password",
            type: "password",
            text_key: "password.field.password",
            validation: { min_length: 12 },
          },
        ],
      }),
    );

    expect(values.fields[0]?.help).toBe("At least 12 characters");
  });

  it("gives a select its options", async () => {
    const engine = await createLiquidEngine({ locale });
    const values = withTemplateValues(
      engine,
      context({
        fields: [
          { name: "team", type: "select", text_key: "team", validation: { enum: ["a", "b"] } },
        ],
      }),
    );

    expect(values.fields[0]?.options).toEqual([
      { value: "a", label: "a" },
      { value: "b", label: "b" },
    ]);
  });

  it("marks only the control a submit in flight started as loading", async () => {
    const engine = await createLiquidEngine({ locale });
    const actions = [
      { name: "submit", kind: "submit", text_key: "submit.continue", primary: true },
      { name: "passkey", kind: "submit", text_key: "action.passkey" },
    ] as LiquidContext["actions"];

    const idle = withTemplateValues(engine, context({ actions }));
    expect(idle.actions.map((a) => a.loading)).toEqual([false, false]);

    const unnamed = withTemplateValues(engine, context({ actions, loading: true }));
    expect(unnamed.actions.map((a) => a.loading)).toEqual([true, false]);

    const passkey = withTemplateValues(
      engine,
      context({ actions, loading: true, pending_action: "passkey" }),
    );
    expect(passkey.actions.map((a) => a.loading)).toEqual([false, true]);
    expect(passkey.actions[1]).toMatchObject({
      label: "Use a passkey",
      testid: "zitadel-action-passkey",
    });
  });

  it("words a form-level error from its title and body", async () => {
    const engine = await createLiquidEngine({ locale });
    const values = withTemplateValues(
      engine,
      context({ errors: [{ text_key: "error.sso_failed" }, { message: "Plain words" }] }),
    );

    expect(values.errors[0]).toMatchObject({
      heading: "Sign-in failed",
      text: "The provider did not sign you in.",
    });
    expect(values.errors[1]).toMatchObject({ heading: "", text: "Plain words" });
  });

  it("translates a notice", async () => {
    const engine = await createLiquidEngine({ locale });
    const values = withTemplateValues(
      engine,
      context({ messages: [{ level: "info", text_key: "notice.moved" }] }),
    );

    expect(values.messages[0]?.text).toBe("We moved you to sign-up");
  });

  it("names the passkey ceremony a challenge runs", async () => {
    const engine = await createLiquidEngine({ locale });
    const run = (challenge: LiquidContext["challenge"]) =>
      withTemplateValues(engine, context({ challenge })).challenge;

    expect(run({ method: "passkey", challenge_id: "c1", options: {} })).toMatchObject({
      ceremony: "authenticate",
      submit_method: "passkey",
    });
    expect(run({ method: "passkey", challenge_id: "c1", options: { user: {} } })).toMatchObject({
      ceremony: "register",
      submit_method: "passkey_register",
    });
    expect(run({ method: "passkey_register", challenge_id: "c1", options: {} })).toMatchObject({
      ceremony: "register",
      submit_method: "passkey_register",
    });
  });

  it("reads a context without the lists a step leaves empty", async () => {
    const engine = await createLiquidEngine({ locale });
    const partial = { step: { name: "x", texts: {} } } as unknown as LiquidContext;

    expect(withTemplateValues(engine, partial)).toMatchObject({
      fields: [],
      actions: [],
      messages: [],
      errors: [],
      challenge: null,
      consent: null,
    });
  });
});

describe("fillAtomLabels", () => {
  it("fills the labels a template left out, and keeps the ones it wrote", () => {
    const template = document.createElement("template");
    template.innerHTML = `<zl-consent scopes-label="What it asks"></zl-consent><zl-passkey></zl-passkey>`;

    fillAtomLabels(template.content, {
      "consent.client": "Anwendung",
      "consent.scopes": "Berechtigungen",
      "action.cancel": "Abbrechen",
    });

    const consent = template.content.querySelector("zl-consent")!;
    expect(consent.getAttribute("client-label")).toBe("Anwendung");
    expect(consent.getAttribute("scopes-label")).toBe("What it asks");
    // A key the locale lacks leaves the atom's own default.
    expect(consent.hasAttribute("redirect-label")).toBe(false);
    expect(template.content.querySelector("zl-passkey")!.getAttribute("cancel-label")).toBe(
      "Abbrechen",
    );
  });
});
