import { describe, expect, it } from "vitest";

import { createLiquidEngine } from "./liquid.js";
import { en } from "./locales/en.js";

const consent = {
  client: { name: "Acme Notes", redirect_host: "notes.acme.com" },
  resource: "https://api.acme.com",
  scopes: [{ name: "notes.read", text_key: "consent.scope.notes.read", access: "view" }],
};

async function render(template: string, context: Record<string, unknown>): Promise<string> {
  const engine = await createLiquidEngine({ locale: en });
  return engine.parseAndRender(template, context);
}

describe("{% atom %}", () => {
  it("writes the consent atom's data and words from the step", async () => {
    const html = await render('{% atom tag: "zl-consent", from: consent %}', { consent });

    expect(html).toContain('<zl-consent data-testid="zitadel-consent" client="Acme Notes"');
    expect(html).toContain('redirect-host="notes.acme.com"');
    expect(html).toContain('resource="https://api.acme.com"');
    expect(html).toContain('view-label="');
    expect(html).toContain('name="scopes"');
  });

  it("leaves off an attribute the source does not have", async () => {
    const html = await render('{% atom tag: "zl-consent", from: consent %}', { consent });

    expect(html).not.toContain("document-host");
    expect(html).not.toContain("loopback-warning");
  });

  it("leaves off an attribute the source holds blank", async () => {
    const blank = { ...consent, resource: "  " };
    const html = await render('{% atom tag: "zl-consent", from: blank %}', { blank });

    expect(html).not.toContain("resource=");
  });

  it("writes a word the template overrides", async () => {
    const html = await render('{% atom tag: "zl-consent", from: consent, view-label: "Read" %}', {
      consent,
    });

    expect(html).toContain('view-label="Read"');
  });

  it("removes an attribute the template sets to nil", async () => {
    const html = await render('{% atom tag: "zl-consent", from: consent, resource: nil %}', {
      consent,
    });

    expect(html).not.toContain("resource=");
  });

  it("writes an attribute the template sets to an empty string", async () => {
    const html = await render('{% atom tag: "zl-consent", from: consent, offline-hint: "" %}', {
      consent,
    });

    expect(html).toContain('offline-hint=""');
  });

  it("writes a true attribute bare and drops a false one", async () => {
    const html = await render(
      '{% atom tag: "zl-field", from: f, required: false, readonly: true %}',
      { f: { name: "email", type: "email", text_key: "identifier.field.email", required: true } },
    );

    expect(html).toContain(" readonly");
    expect(html).not.toContain("required");
  });

  it("escapes every value", async () => {
    const html = await render('{% atom tag: "zl-consent", from: consent %}', {
      consent: { ...consent, client: { name: '"><script>x</script>', redirect_host: "a.b" } },
    });

    expect(html).not.toContain("<script>");
    expect(html).toContain("&quot;&gt;&lt;script&gt;");
  });

  it("drops an attribute the atom does not list", async () => {
    const html = await render('{% atom tag: "zl-consent", from: consent, onclick: "x()" %}', {
      consent,
    });

    expect(html).not.toContain("onclick");
  });

  it("writes nothing for an atom it does not know", async () => {
    const html = await render('{% atom tag: "zl-nope", from: consent %}', { consent });

    expect(html).toBe("");
  });

  it("writes a text field with its name, hook, label, value and error", async () => {
    const html = await render('{% atom tag: "zl-field", from: f %}', {
      f: {
        name: "x-auth-methods#password",
        type: "password",
        text_key: "identifier.field.email",
        value: "abc",
        required: true,
        autocomplete: "current-password",
      },
      errors: [{ field: "x-auth-methods#password", message: "Wrong password" }],
    });

    expect(html).toContain('name="x-auth-methods#password"');
    expect(html).toContain('data-testid="zitadel-field-password"');
    expect(html).toContain('type="password"');
    expect(html).toContain('value="abc"');
    expect(html).toContain('autocomplete="current-password"');
    expect(html).toContain(" required");
    expect(html).toContain(" invalid");
    expect(html).toContain('error="Wrong password"');
  });

  it("offers recovery on a password field when the step has the action", async () => {
    const html = await render(
      '{% assign recover = actions | where: "name", "recover" | first %}{% atom tag: "zl-field", from: f %}',
      {
        f: { name: "password", type: "password", text_key: "identifier.field.email" },
        actions: [{ name: "recover", text_key: "action.recover" }],
      },
    );

    expect(html).toContain('forgot-password-href="#"');
    expect(html).toContain('forgot-password-action="recover"');
  });

  it("writes a checkbox that is required only when it must be true", async () => {
    const html = await render('{% atom tag: "zl-checkbox", from: f %}', {
      f: { name: "terms", type: "checkbox", value: true, validation: { const: true } },
    });

    expect(html).toContain('value="true"');
    expect(html).toContain(" checked");
    expect(html).toContain(" required");
  });

  it("writes a select with its options", async () => {
    const html = await render('{% atom tag: "zl-select", from: f %}', {
      f: { name: "role", type: "select", validation: { enum: ["a", "b"] } },
    });

    expect(html).toContain("options=");
    expect(html).toContain("&quot;value&quot;:&quot;a&quot;");
  });

  it("writes the primary action as a submit button and any other as a plain one", async () => {
    const primary = await render('{% atom tag: "zl-button", from: a %}', {
      a: { name: "next", text_key: "submit.continue", primary: true },
    });
    const secondary = await render('{% atom tag: "zl-button", from: a %}', {
      a: { name: "skip", text_key: "submit.continue" },
    });

    expect(primary).toContain('hierarchy="primary"');
    expect(primary).toContain('type="submit"');
    expect(primary).toContain('data-testid="zitadel-action-next"');
    expect(secondary).toContain('hierarchy="secondary"');
    expect(secondary).toContain('type="button"');
  });

  it("shows progress only on the control that started the submit", async () => {
    const template = '{% atom tag: "zl-button", from: a %}';
    const a = { name: "next", text_key: "submit.continue", primary: true };

    expect(await render(template, { a, loading: true, pending_action: "next" })).toContain(
      " loading",
    );
    expect(await render(template, { a, loading: true, pending_action: "other" })).not.toContain(
      " loading",
    );
    expect(await render(template, { a, loading: false })).not.toContain(" loading");
  });

  it("drops the type and size a template sets to nil", async () => {
    const html = await render('{% atom tag: "zl-button", from: a, type: nil, size: nil %}', {
      a: { name: "passkey", text_key: "submit.continue" },
    });

    expect(html).not.toContain("type=");
    expect(html).not.toContain("size=");
  });

  it("writes the account chip with a way to change the account", async () => {
    const html = await render('{% atom tag: "zl-account", from: identifier %}', {
      identifier: { value: "ada@example.com" },
      actions: [{ name: "back", kind: "back" }],
      fields: [{ type: "password", autocomplete: "current-password" }],
    });

    expect(html).toContain('identifier="ada@example.com"');
    expect(html).toContain('action="back"');
    expect(html).toContain(" avatar");
  });

  it("keeps the account chip static on a step with its own sign-in action", async () => {
    const html = await render('{% atom tag: "zl-account", from: identifier %}', {
      identifier: { value: "ada@example.com" },
      actions: [
        { name: "back", kind: "back" },
        { name: "sign_in", kind: "link" },
      ],
    });

    expect(html).not.toContain("action=");
  });

  it("leaves the avatar off where the password is a new one", async () => {
    const html = await render('{% atom tag: "zl-account", from: identifier %}', {
      identifier: { value: "ada@example.com" },
      fields: [{ type: "password", autocomplete: "new-password" }],
    });

    expect(html).not.toContain("avatar");
  });

  it("writes a step message as an alert of its level", async () => {
    const html = await render('{% atom tag: "zl-alert", from: message %}', {
      message: { level: "info", text_key: "submit.continue" },
    });

    expect(html).toContain('severity="info"');
    expect(html).toContain("data-zl-step-message");
    expect(html).toContain(">Continue</zl-alert>");
  });

  it("writes a provider error with its detail and an escaped link", async () => {
    const html = await render('{% atom tag: "zl-alert", from: err %}', {
      err: { message: "Denied", detail: "<b>no</b>", uri: 'https://x.test/?a=1&b="2"' },
    });

    expect(html).toContain("data-zl-step-error");
    expect(html).toContain('<span slot="detail">&lt;b&gt;no&lt;/b&gt;</span>');
    expect(html).toContain('href="https://x.test/?a=1&amp;b=&quot;2&quot;"');
    expect(html).not.toContain("<b>");
  });

  it("writes the identity providers and disables them while the step loads", async () => {
    const html = await render('{% atom tag: "zl-sso-providers", from: sso_providers %}', {
      sso_providers: [{ id: "google", name: "Google" }],
      loading: true,
    });

    expect(html).toContain("&quot;id&quot;:&quot;google&quot;");
    expect(html).toContain(" disabled");
  });

  it("writes a passkey sign-in as the authenticate ceremony", async () => {
    const html = await render('{% atom tag: "zl-passkey", from: challenge %}', {
      challenge: { method: "passkey", challenge_id: "c1", options: { challenge: "x" } },
    });

    expect(html).toContain('ceremony="authenticate"');
    expect(html).toContain('method="passkey"');
    expect(html).toContain('challenge-id="c1"');
  });

  it("writes a passkey whose options name a user as the register ceremony", async () => {
    const html = await render('{% atom tag: "zl-passkey", from: challenge %}', {
      challenge: { method: "passkey", challenge_id: "c1", options: { user: { id: "u" } } },
    });

    expect(html).toContain('ceremony="register"');
    expect(html).toContain('method="passkey_register"');
  });
});
