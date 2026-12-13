import { describe, expect, it } from "vitest";

import type {
  CreateFlow201StepActionsItem,
  CreateFlow201StepConsent,
  CreateFlow201StepFieldsItem,
} from "@zitadel/api/generated/model";

import { en, type Locale } from "./locales/en.js";
import { prepareContext, type PreparedContext } from "./prepare-context.js";
import type { LiquidContext } from "./template-context.js";

/** A login step with nothing on it but what a test sets. */
function contextOf(overrides: Partial<LiquidContext>): LiquidContext {
  return {
    step: {} as LiquidContext["step"],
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
  } as LiquidContext;
}

function fieldOf(overrides: Partial<CreateFlow201StepFieldsItem>): CreateFlow201StepFieldsItem {
  return {
    name: "email",
    type: "text",
    text_key: "identifier.field.email",
    ...overrides,
  } as CreateFlow201StepFieldsItem;
}

function actionOf(overrides: Partial<CreateFlow201StepActionsItem>): CreateFlow201StepActionsItem {
  return {
    name: "submit",
    kind: "submit",
    text_key: "action.cancel",
    ...overrides,
  } as CreateFlow201StepActionsItem;
}

/** Prepares a context with a real engine that reads `locale`. */
async function prepare(context: LiquidContext, locale: Locale = en): Promise<PreparedContext> {
  const { createLiquidEngine } = await import("./liquid.js");
  const engine = await createLiquidEngine({
    locale,
  });
  return prepareContext(engine, context, locale);
}

const acme: CreateFlow201StepConsent = {
  client: {
    client_id: "acme",
    name: "Acme Notes",
    redirect_host: "notes.acme.com",
    document_host: "acme.com",
  },
  resource: "https://api.acme.com",
  scopes: [
    {
      name: "notes.read",
      text_key: "consent.scope.notes.read",
      access: "read",
      selected: true,
      group: "notes",
    },
  ],
};

describe("prepareContext: text fields", () => {
  it("keeps the input type of a text field", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [
          fieldOf({
            type: "email",
          }),
        ],
      }),
    );

    expect(prepared.fields[0]?.props.type).toBe("email");
  });

  it("gives a text field its name", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [
          fieldOf({
            name: "login_name",
          }),
        ],
      }),
    );

    expect(prepared.fields[0]?.props.name).toBe("login_name");
  });

  it("gives a text field its test hook", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [
          fieldOf({
            name: "email",
          }),
        ],
      }),
    );

    expect(prepared.fields[0]?.props.data_testid).toBe("zitadel-field-email");
  });

  it("reads a text field's label from its text key", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [
          fieldOf({
            text_key: "password.field.password",
          }),
        ],
      }),
    );

    expect(prepared.fields[0]?.props.label).toBe(en["password.field.password"]);
  });

  it("gives a text field its value", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [
          fieldOf({
            value: "ada@example.com",
          }),
        ],
      }),
    );

    expect(prepared.fields[0]?.props.value).toBe("ada@example.com");
  });

  it("gives a text field its autocomplete token", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [
          fieldOf({
            autocomplete: "username",
          }),
        ],
      }),
    );

    expect(prepared.fields[0]?.props.autocomplete).toBe("username");
  });

  it("marks a read-only text field readonly", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [
          fieldOf({
            read_only: true,
          }),
        ],
      }),
    );

    expect(prepared.fields[0]?.props.readonly).toBe(true);
  });

  it("marks a required text field required", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [
          fieldOf({
            required: true,
          }),
        ],
      }),
    );

    expect(prepared.fields[0]?.props.required).toBe(true);
  });

  it("gives a text field the placeholder its catalog holds", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [
          fieldOf({
            text_key: "identifier.field.email",
          }),
        ],
      }),
    );

    expect(prepared.fields[0]?.props.placeholder).toBe(en["identifier.field.email.placeholder"]);
  });

  it("leaves the placeholder off when the catalog has none", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [
          fieldOf({
            text_key: "password.field.password",
          }),
        ],
      }),
    );

    expect(prepared.fields[0]?.props.placeholder).toBeUndefined();
  });

  it("gives a field the inline error that targets it", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [
          fieldOf({
            name: "email",
          }),
        ],
        errors: [
          {
            field: "email",
            text_key: "error.email_invalid",
          },
        ],
      }),
    );

    expect(prepared.fields[0]?.props.error).toBe(en["error.email_invalid"]);
  });

  it("marks a field invalid when an error targets it", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [
          fieldOf({
            name: "email",
          }),
        ],
        errors: [
          {
            field: "email",
            text_key: "error.email_invalid",
          },
        ],
      }),
    );

    expect(prepared.fields[0]?.props.invalid).toBe(true);
  });

  it("leaves a field valid when an error targets another field", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [
          fieldOf({
            name: "email",
          }),
        ],
        errors: [
          {
            field: "password",
            text_key: "error.password_incorrect",
          },
        ],
      }),
    );

    expect(prepared.fields[0]?.props.invalid).toBe(false);
  });

  it("gives the help text of a field as its slot help", async () => {
    const locale = {
      ...en,
      "identifier.field.email.help": "We never share it.",
    };
    const prepared = await prepare(
      contextOf({
        fields: [fieldOf({})],
      }),
      locale,
    );

    expect(prepared.fields[0]?.props.slot_help).toBe("We never share it.");
  });

  it("gives a password's minimum length as its slot help when it has no help text", async () => {
    const password = fieldOf({
      name: "password",
      type: "password",
      text_key: "password.field.password",
      validation: {
        min_length: 8,
      },
    });
    const prepared = await prepare(
      contextOf({
        fields: [password],
      }),
    );

    expect(prepared.fields[0]?.props.slot_help).toBe("At least 8 characters.");
  });

  it("prefers the help text of a password to its minimum length", async () => {
    const locale = {
      ...en,
      "password.field.password.help": "Use a passphrase.",
    };
    const password = fieldOf({
      name: "password",
      type: "password",
      text_key: "password.field.password",
      validation: {
        min_length: 8,
      },
    });
    const prepared = await prepare(
      contextOf({
        fields: [password],
      }),
      locale,
    );

    expect(prepared.fields[0]?.props.slot_help).toBe("Use a passphrase.");
  });

  it("leaves the slot help off a field with neither help text nor a rule hint", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [
          fieldOf({
            text_key: "password.field.password",
          }),
        ],
      }),
    );

    expect(prepared.fields[0]?.props.slot_help).toBeUndefined();
  });

  it("gives no rule hint for a text field with a minimum length", async () => {
    const text = fieldOf({
      text_key: "password.field.password",
      validation: {
        min_length: 8,
      },
    });
    const prepared = await prepare(
      contextOf({
        fields: [text],
      }),
    );

    expect(prepared.fields[0]?.props.slot_help).toBeUndefined();
  });

  it("gives a password field the forgot-password link when the step can recover", async () => {
    const password = fieldOf({
      name: "password",
      type: "password",
      text_key: "password.field.password",
    });
    const prepared = await prepare(
      contextOf({
        fields: [password],
        actions: [
          actionOf({
            name: "recover",
            kind: "navigate",
            text_key: "action.forgot_password",
          }),
        ],
      }),
    );

    expect(prepared.fields[0]?.props.forgot_password_action).toBe("recover");
  });

  it("gives the forgot-password link its label from the recover action", async () => {
    const password = fieldOf({
      name: "password",
      type: "password",
      text_key: "password.field.password",
    });
    const prepared = await prepare(
      contextOf({
        fields: [password],
        actions: [
          actionOf({
            name: "recover",
            kind: "navigate",
            text_key: "action.forgot_password",
          }),
        ],
      }),
    );

    expect(prepared.fields[0]?.props.forgot_password_label).toBe(en["action.forgot_password"]);
  });

  it("gives the forgot-password link the hash as its href", async () => {
    const password = fieldOf({
      name: "password",
      type: "password",
      text_key: "password.field.password",
    });
    const prepared = await prepare(
      contextOf({
        fields: [password],
        actions: [
          actionOf({
            name: "recover",
            kind: "navigate",
            text_key: "action.forgot_password",
          }),
        ],
      }),
    );

    expect(prepared.fields[0]?.props.forgot_password_href).toBe("#");
  });

  it("leaves the forgot-password link off a password field when the step cannot recover", async () => {
    const password = fieldOf({
      name: "password",
      type: "password",
      text_key: "password.field.password",
    });
    const prepared = await prepare(
      contextOf({
        fields: [password],
      }),
    );

    expect(prepared.fields[0]?.props.forgot_password_href).toBeUndefined();
  });

  it("leaves the forgot-password link off a text field even when the step can recover", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [
          fieldOf({
            name: "email",
          }),
        ],
        actions: [
          actionOf({
            name: "recover",
            kind: "navigate",
            text_key: "action.forgot_password",
          }),
        ],
      }),
    );

    expect(prepared.fields[0]?.props.forgot_password_href).toBeUndefined();
  });

  it("draws a field of another type as a text box", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [
          fieldOf({
            type: "number",
            value: "3",
          }),
        ],
      }),
    );

    expect(prepared.fields[0]?.props.value).toBe("3");
  });
});

describe("prepareContext: checkboxes", () => {
  const terms = fieldOf({
    name: "terms",
    type: "checkbox",
    text_key: "password.field.password",
  });

  it("gives a checkbox the value true", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [terms],
      }),
    );

    expect(prepared.fields[0]?.props.value).toBe("true");
  });

  it("checks a checkbox whose value is true", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [
          {
            ...terms,
            value: true,
          } as CreateFlow201StepFieldsItem,
        ],
      }),
    );

    expect(prepared.fields[0]?.props.checked).toBe(true);
  });

  it("leaves a checkbox whose value is false unchecked", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [
          {
            ...terms,
            value: false,
          } as CreateFlow201StepFieldsItem,
        ],
      }),
    );

    expect(prepared.fields[0]?.props.checked).toBe(false);
  });

  it("requires a checkbox whose only valid value is true", async () => {
    const required = {
      ...terms,
      validation: {
        const: true,
      },
    } as CreateFlow201StepFieldsItem;
    const prepared = await prepare(
      contextOf({
        fields: [required],
      }),
    );

    expect(prepared.fields[0]?.props.required).toBe(true);
  });

  it("does not require a checkbox with no fixed value", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [terms],
      }),
    );

    expect(prepared.fields[0]?.props.required).toBe(false);
  });
});

describe("prepareContext: selects", () => {
  const frequency = fieldOf({
    name: "frequency",
    type: "select",
    text_key: "password.field.password",
    validation: {
      enum: ["daily", "weekly"],
    },
  });

  it("gives a select its options from the closed set of values", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [frequency],
      }),
    );

    expect(prepared.fields[0]?.props.options).toBe(
      JSON.stringify([
        {
          value: "daily",
          label: "daily",
        },
        {
          value: "weekly",
          label: "weekly",
        },
      ]),
    );
  });

  it("gives a select its value", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [
          {
            ...frequency,
            value: "weekly",
          } as CreateFlow201StepFieldsItem,
        ],
      }),
    );

    expect(prepared.fields[0]?.props.value).toBe("weekly");
  });

  it("marks a required select required", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [
          {
            ...frequency,
            required: true,
          } as CreateFlow201StepFieldsItem,
        ],
      }),
    );

    expect(prepared.fields[0]?.props.required).toBe(true);
  });

  it("gives a select the placeholder its catalog holds", async () => {
    const country = fieldOf({
      name: "country",
      type: "select",
      text_key: "register.field.country",
      validation: {
        enum: ["NZ"],
      },
    });
    const prepared = await prepare(
      contextOf({
        fields: [country],
      }),
    );

    expect(prepared.fields[0]?.props.placeholder).toBe(en["register.field.country.placeholder"]);
  });

  it("gives a select with no closed set of values an empty option list", async () => {
    const prepared = await prepare(
      contextOf({
        fields: [
          fieldOf({
            type: "select",
            text_key: "password.field.password",
          }),
        ],
      }),
    );

    expect(prepared.fields[0]?.props.options).toBe("[]");
  });
});

describe("prepareContext: actions", () => {
  it("makes the primary action a primary submit", async () => {
    const prepared = await prepare(
      contextOf({
        actions: [
          actionOf({
            primary: true,
          }),
        ],
      }),
    );

    expect(prepared.actions[0]?.props.hierarchy).toBe("primary");
  });

  it("makes the primary action a submit button", async () => {
    const prepared = await prepare(
      contextOf({
        actions: [
          actionOf({
            primary: true,
          }),
        ],
      }),
    );

    expect(prepared.actions[0]?.props.type).toBe("submit");
  });

  it("makes any other action a secondary plain button", async () => {
    const prepared = await prepare(
      contextOf({
        actions: [
          actionOf({
            name: "skip",
            primary: false,
          }),
        ],
      }),
    );

    expect(prepared.actions[0]?.props.hierarchy).toBe("secondary");
  });

  it("makes any other action a plain button", async () => {
    const prepared = await prepare(
      contextOf({
        actions: [
          actionOf({
            name: "skip",
            primary: false,
          }),
        ],
      }),
    );

    expect(prepared.actions[0]?.props.type).toBe("button");
  });

  it("draws every button at medium size", async () => {
    const prepared = await prepare(
      contextOf({
        actions: [actionOf({})],
      }),
    );

    expect(prepared.actions[0]?.props.size).toBe("medium");
  });

  it("draws every button full width", async () => {
    const prepared = await prepare(
      contextOf({
        actions: [actionOf({})],
      }),
    );

    expect(prepared.actions[0]?.props.block).toBe(true);
  });

  it("gives a button its action name and test hook", async () => {
    const prepared = await prepare(
      contextOf({
        actions: [
          actionOf({
            name: "submit",
          }),
        ],
      }),
    );

    expect(prepared.actions[0]?.props.data_testid).toBe("zitadel-action-submit");
  });

  it("gives a button its action name", async () => {
    const prepared = await prepare(
      contextOf({
        actions: [
          actionOf({
            name: "submit",
          }),
        ],
      }),
    );

    expect(prepared.actions[0]?.props.action).toBe("submit");
  });

  it("gives a button its label from its text key", async () => {
    const prepared = await prepare(
      contextOf({
        actions: [
          actionOf({
            text_key: "action.cancel",
          }),
        ],
      }),
    );

    expect(prepared.actions[0]?.props.label).toBe(en["action.cancel"]);
  });

  it("shows the primary button as loading while a submit is pending without a name", async () => {
    const prepared = await prepare(
      contextOf({
        actions: [
          actionOf({
            primary: true,
          }),
        ],
        loading: true,
      }),
    );

    expect(prepared.actions[0]?.props.loading).toBe(true);
  });

  it("shows no loading on a secondary button while an unnamed submit is pending", async () => {
    const prepared = await prepare(
      contextOf({
        actions: [
          actionOf({
            name: "skip",
          }),
        ],
        loading: true,
      }),
    );

    expect(prepared.actions[0]?.props.loading).toBe(false);
  });

  it("shows loading on the button that started a named submit", async () => {
    const prepared = await prepare(
      contextOf({
        actions: [
          actionOf({
            name: "passkey",
          }),
        ],
        loading: true,
        pending_action: "passkey",
      }),
    );

    expect(prepared.actions[0]?.props.loading).toBe(true);
  });

  it("shows no loading on a primary button while a different named submit is pending", async () => {
    const prepared = await prepare(
      contextOf({
        actions: [
          actionOf({
            primary: true,
            name: "submit",
          }),
        ],
        loading: true,
        pending_action: "passkey",
      }),
    );

    expect(prepared.actions[0]?.props.loading).toBe(false);
  });

  it("shows no loading on a primary button while idle", async () => {
    const prepared = await prepare(
      contextOf({
        actions: [
          actionOf({
            primary: true,
          }),
        ],
      }),
    );

    expect(prepared.actions[0]?.props.loading).toBe(false);
  });
});

describe("prepareContext: identifier", () => {
  it("gives the account chip the identifier", async () => {
    const prepared = await prepare(
      contextOf({
        identifier: {
          value: "ada@example.com",
          autocomplete: "username",
        },
      }),
    );

    expect(prepared.identifier?.props.identifier).toBe("ada@example.com");
  });

  it("gives the account chip its test hook", async () => {
    const prepared = await prepare(
      contextOf({
        identifier: {
          value: "ada@example.com",
          autocomplete: "username",
        },
      }),
    );

    expect(prepared.identifier?.props.data_testid).toBe("zitadel-account");
  });

  it("shows the avatar when the password is a sign-in password", async () => {
    const password = fieldOf({
      name: "password",
      type: "password",
      autocomplete: "current-password",
    });
    const prepared = await prepare(
      contextOf({
        identifier: {
          value: "a",
          autocomplete: "username",
        },
        fields: [password],
      }),
    );

    expect(prepared.identifier?.props.avatar).toBe(true);
  });

  it("leaves the avatar off when the password asks for a new password", async () => {
    const password = fieldOf({
      name: "password",
      type: "password",
      autocomplete: "new-password",
    });
    const prepared = await prepare(
      contextOf({
        identifier: {
          value: "a",
          autocomplete: "username",
        },
        fields: [password],
      }),
    );

    expect(prepared.identifier?.props.avatar).toBe(false);
  });

  it("points the chip back when the step has a back action and no sign-in action", async () => {
    const prepared = await prepare(
      contextOf({
        identifier: {
          value: "a",
          autocomplete: "username",
        },
        actions: [
          actionOf({
            name: "back",
            kind: "back",
            text_key: "action.back",
          }),
        ],
      }),
    );

    expect(prepared.identifier?.props.action).toBe("back");
  });

  it("labels the back action of the chip as another account", async () => {
    const prepared = await prepare(
      contextOf({
        identifier: {
          value: "a",
          autocomplete: "username",
        },
        actions: [
          actionOf({
            name: "back",
            kind: "back",
            text_key: "action.back",
          }),
        ],
      }),
    );

    expect(prepared.identifier?.props.label).toBe(en["action.use_another_account"]);
  });

  it("gives the chip no back action when the step has its own sign-in action", async () => {
    const prepared = await prepare(
      contextOf({
        identifier: {
          value: "a",
          autocomplete: "username",
        },
        actions: [
          actionOf({
            name: "back",
            kind: "back",
            text_key: "action.back",
          }),
          actionOf({
            name: "sign_in",
            kind: "navigate",
            text_key: "identifier.action.passkey",
          }),
        ],
      }),
    );

    expect(prepared.identifier?.props.action).toBeUndefined();
  });

  it("leaves the identifier props off a step with no identifier", async () => {
    const prepared = await prepare(
      contextOf({
        identifier: null,
      }),
    );

    expect(prepared.identifier).toBeNull();
  });
});

describe("prepareContext: consent", () => {
  it("fills a placeholder in a consent word, like the t filter does", async () => {
    const prepared = await prepare(
      contextOf({
        consent: acme,
      }),
      {
        ...en,
        "consent.details": "Review permissions for {client}",
      },
    );

    expect(prepared.consent?.props.details_label).toBe("Review permissions for Acme Notes");
  });

  it("gives the consent its test hook", async () => {
    const prepared = await prepare(
      contextOf({
        consent: acme,
      }),
    );

    expect(prepared.consent?.props.data_testid).toBe("zitadel-consent");
  });

  it("names the client that asks", async () => {
    const prepared = await prepare(
      contextOf({
        consent: acme,
      }),
    );

    expect(prepared.consent?.props.client).toBe("Acme Notes");
  });

  it("gives the consent the document host of the client", async () => {
    const prepared = await prepare(
      contextOf({
        consent: acme,
      }),
    );

    expect(prepared.consent?.props.document_host).toBe("acme.com");
  });

  it("gives the redirect host of the client", async () => {
    const prepared = await prepare(
      contextOf({
        consent: acme,
      }),
    );

    expect(prepared.consent?.props.redirect_host).toBe("notes.acme.com");
  });

  it("gives the resource the client asks a token for", async () => {
    const prepared = await prepare(
      contextOf({
        consent: acme,
      }),
    );

    expect(prepared.consent?.props.resource).toBe("https://api.acme.com");
  });

  it("warns of a loopback client", async () => {
    const loopback = {
      ...acme,
      client: {
        ...acme.client,
        loopback: true,
      },
    } as CreateFlow201StepConsent;
    const prepared = await prepare(
      contextOf({
        consent: loopback,
      }),
    );

    expect(prepared.consent?.props.loopback_warning).toBe(en["consent.loopback_warning"]);
  });

  it("leaves the loopback warning off a client that is not loopback", async () => {
    const prepared = await prepare(
      contextOf({
        consent: acme,
      }),
    );

    expect(prepared.consent?.props.loopback_warning).toBeUndefined();
  });

  it("names the consent's scopes field", async () => {
    const prepared = await prepare(
      contextOf({
        consent: acme,
      }),
    );

    expect(prepared.consent?.props.name).toBe("scopes");
  });

  it("gives the choices of the consent as worded scopes", async () => {
    const prepared = await prepare(
      contextOf({
        consent: acme,
      }),
    );

    expect(prepared.consent?.props.choices).toContain('"name":"notes.read"');
  });

  it("gives the labels of the consent words through the locale", async () => {
    const prepared = await prepare(
      contextOf({
        consent: acme,
      }),
    );

    expect(prepared.consent?.props.client_label).toBe(en["consent.client"]);
  });

  it("fills the client name into a translated warning", async () => {
    const locale = {
      ...en,
      "consent.loopback_warning": "Warning for {client}",
    };
    const loopback = {
      ...acme,
      client: {
        ...acme.client,
        loopback: true,
      },
    } as CreateFlow201StepConsent;
    const prepared = await prepare(
      contextOf({
        consent: loopback,
      }),
      locale,
    );

    expect(prepared.consent?.props.loopback_warning).toBe("Warning for Acme Notes");
  });

  it("leaves the consent props off a step with no consent", async () => {
    const prepared = await prepare(
      contextOf({
        consent: null,
      }),
    );

    expect(prepared.consent).toBeNull();
  });
});

describe("prepareContext: passkey challenge", () => {
  it("authenticates a challenge that names no registration", async () => {
    const prepared = await prepare(
      contextOf({
        challenge: {
          method: "passkey",
          challenge_id: "c1",
        },
      }),
    );

    expect(prepared.challenge?.props.ceremony).toBe("authenticate");
  });

  it("keeps the method of an authentication challenge", async () => {
    const prepared = await prepare(
      contextOf({
        challenge: {
          method: "passkey",
          challenge_id: "c1",
        },
      }),
    );

    expect(prepared.challenge?.props.method).toBe("passkey");
  });

  it("registers a passkey challenge of the registration method", async () => {
    const prepared = await prepare(
      contextOf({
        challenge: {
          method: "passkey_register",
          challenge_id: "c1",
        },
      }),
    );

    expect(prepared.challenge?.props.ceremony).toBe("register");
  });

  it("names the registration method of a registration challenge", async () => {
    const prepared = await prepare(
      contextOf({
        challenge: {
          method: "passkey_register",
          challenge_id: "c1",
        },
      }),
    );

    expect(prepared.challenge?.props.method).toBe("passkey_register");
  });

  it("registers a challenge whose options name a user", async () => {
    const prepared = await prepare(
      contextOf({
        challenge: {
          method: "passkey",
          challenge_id: "c1",
          options: {
            user: {
              name: "ada",
            },
          },
        },
      }),
    );

    expect(prepared.challenge?.props.ceremony).toBe("register");
  });

  it("gives the challenge its id", async () => {
    const prepared = await prepare(
      contextOf({
        challenge: {
          method: "passkey",
          challenge_id: "c1",
        },
      }),
    );

    expect(prepared.challenge?.props.challenge_id).toBe("c1");
  });

  it("gives the challenge its options as JSON", async () => {
    const prepared = await prepare(
      contextOf({
        challenge: {
          method: "passkey",
          challenge_id: "c1",
          options: {
            challenge: "abc",
          },
        },
      }),
    );

    expect(prepared.challenge?.props.options).toBe('{"challenge":"abc"}');
  });

  it("gives the pending label of the passkey ceremony", async () => {
    const prepared = await prepare(
      contextOf({
        challenge: {
          method: "passkey",
          challenge_id: "c1",
        },
      }),
    );

    expect(prepared.challenge?.props.pending_label).toBe(en["passkey.pending.status"]);
  });

  it("gives the cancel label of the passkey ceremony", async () => {
    const prepared = await prepare(
      contextOf({
        challenge: {
          method: "passkey",
          challenge_id: "c1",
        },
      }),
    );

    expect(prepared.challenge?.props.cancel_label).toBe(en["action.cancel"]);
  });

  it("leaves the challenge props off a step with no challenge", async () => {
    const prepared = await prepare(
      contextOf({
        challenge: null,
      }),
    );

    expect(prepared.challenge).toBeNull();
  });
});

describe("prepareContext: single sign-on providers", () => {
  const providers = [
    {
      id: "idp",
      name: "Acme ID",
      template: "generic",
    },
  ];

  it("lists the providers as JSON", async () => {
    const prepared = await prepare(
      contextOf({
        sso_providers: providers,
      }),
    );

    expect(prepared.sso_props.providers).toBe(JSON.stringify(providers));
  });

  it("gives the providers the continue-with label", async () => {
    const prepared = await prepare(
      contextOf({
        sso_providers: providers,
      }),
    );

    expect(prepared.sso_props.label_format).toBe(en["sso.continue_with"]);
  });

  it("disables the providers while the step is loading", async () => {
    const prepared = await prepare(
      contextOf({
        sso_providers: providers,
        loading: true,
      }),
    );

    expect(prepared.sso_props.disabled).toBe(true);
  });

  it("enables the providers while the step is idle", async () => {
    const prepared = await prepare(
      contextOf({
        sso_providers: providers,
      }),
    );

    expect(prepared.sso_props.disabled).toBe(false);
  });

  it("gives the providers their test hook", async () => {
    const prepared = await prepare(
      contextOf({
        sso_providers: providers,
      }),
    );

    expect(prepared.sso_props.data_testid).toBe("zitadel-sso-providers");
  });
});

describe("prepareContext: messages and errors", () => {
  it("gives a message its severity", async () => {
    const prepared = await prepare(
      contextOf({
        messages: [
          {
            level: "info",
            text_key: "recover.title",
          },
        ],
      }),
    );

    expect(prepared.messages[0]?.props.severity).toBe("info");
  });

  it("marks a message as a step message", async () => {
    const prepared = await prepare(
      contextOf({
        messages: [
          {
            level: "info",
            text_key: "recover.title",
          },
        ],
      }),
    );

    expect(prepared.messages[0]?.props.data_zl_step_message).toBe(true);
  });

  it("gives a message its translated text", async () => {
    const prepared = await prepare(
      contextOf({
        messages: [
          {
            level: "warning",
            text_key: "recover.title",
          },
        ],
      }),
    );

    expect(prepared.messages[0]?.props.text).toBe(en["recover.title"]);
  });

  it("gives an error the words of its body text", async () => {
    const prepared = await prepare(
      contextOf({
        errors: [
          {
            text_key: "error.sign_in_server",
          },
        ],
      }),
    );

    expect(prepared.errors[0]?.props.text).toBe(en["error.sign_in_server.body"]);
  });

  it("gives an error the words of its key when it has no body text", async () => {
    const prepared = await prepare(
      contextOf({
        errors: [
          {
            text_key: "error.email_invalid",
          },
        ],
      }),
    );

    expect(prepared.errors[0]?.props.text).toBe(en["error.email_invalid"]);
  });

  it("gives an error without a key the words of its message", async () => {
    const prepared = await prepare(
      contextOf({
        errors: [
          {
            message: "The server is busy.",
          },
        ],
      }),
    );

    expect(prepared.errors[0]?.props.text).toBe("The server is busy.");
  });

  it("gives an error its heading from its title", async () => {
    const prepared = await prepare(
      contextOf({
        errors: [
          {
            text_key: "error.sign_in_server",
          },
        ],
      }),
    );

    expect(prepared.errors[0]?.props.heading).toBe(en["error.sign_in_server.title"]);
  });

  it("leaves the heading off an error with no title", async () => {
    const prepared = await prepare(
      contextOf({
        errors: [
          {
            text_key: "error.email_invalid",
          },
        ],
      }),
    );

    expect(prepared.errors[0]?.props.heading).toBeUndefined();
  });
});

describe("prepareContext: the input", () => {
  it("does not change the context it is given", async () => {
    const context = contextOf({
      fields: [
        fieldOf({
          name: "email",
        }),
      ],
      actions: [
        actionOf({
          primary: true,
        }),
      ],
      identifier: {
        value: "a",
        autocomplete: "username",
      },
      consent: acme,
      errors: [
        {
          text_key: "error.email_invalid",
        },
      ],
    });
    const before = structuredClone(context);

    await prepare(context);

    expect(context).toEqual(before);
  });

  it("gives an input field no props of its own", async () => {
    const context = contextOf({
      fields: [
        fieldOf({
          name: "email",
        }),
      ],
    });

    await prepare(context);

    expect(context.fields[0]).not.toHaveProperty("props");
  });

  it("returns a new field object for each field", async () => {
    const context = contextOf({
      fields: [
        fieldOf({
          name: "email",
        }),
      ],
    });

    const prepared = await prepare(context);

    expect(prepared.fields[0]).not.toBe(context.fields[0]);
  });

  it("keeps the step of the context as it was", async () => {
    const context = contextOf({
      loading: true,
    });

    const prepared = await prepare(context);

    expect(prepared.step).toBe(context.step);
  });
});
