/**
 * Contract tests for the ejectable design catalog in `@zitadel/config`
 * (ADR 040): every shipped design must render through the real pipeline —
 * LiquidJS engine → DOMPurify sanitiser → `patchMandatoryGates` — and keep
 * the atoms a step needs. The authoring-side validation of the same files
 * lives in `packages/config/src/template.test.ts`.
 *
 * The retired page-layout designs (`split`, `split-right`, `hero`)
 * are no longer ejectable, but revisions already published from them keep
 * rendering on the `layout-chrome.css` split/hero chrome. Their last shipped
 * templates live in `__fixtures__/legacy-designs/` so that promise stays
 * tested until the chrome is removed.
 */
import type { CreateFlow201Step } from "@zitadel/api/generated/model";
import { BRANDING_DESIGNS, getDefaultBrandingConfig } from "@zitadel/config/defaults";
import { describe, expect, it } from "vitest";

import heroTemplate from "./__fixtures__/legacy-designs/hero.liquid";
import splitRightTemplate from "./__fixtures__/legacy-designs/split-right.liquid";
import splitTemplate from "./__fixtures__/legacy-designs/split.liquid";
import type { Liquid } from "liquidjs";

import { createLiquidEngine, localiseFlowErrorKeys } from "./liquid.js";
import { en } from "./locales/en.js";
import { mandatoryGatesMarkerComment, patchMandatoryGates } from "./mandatory-gates.js";
import { prepareContext, type PreparedContext } from "./prepare-context.js";
import { createSanitiser } from "./sanitiser/index.js";
import { TEMPLATE_NAMES } from "./template-names.js";
import type { LiquidContext } from "./template-context.js";

const sanitiser = await createSanitiser();

const locale: Record<string, string> = {
  "identifier.title": "Sign in",
  "identifier.field.email": "Work email",
  "identifier.field.remember": "Remember me",
  "identifier.action.register.lead": "New here? ",
  "identifier.action.register.link": "Create an account",
  "submit.continue": "Continue",
  "action.recover": "Forgot password?",
  "action.back": "Back",
  "register.action.sign_in.lead": "Have an account already? ",
  "register.action.sign_in.link": "Sign in",
  "sso-conflict.action.sign_in": "Back to sign in",
  "sso.continue_with": "Continue with {name}",
  "sso.divider": "or",
  "action.use_another_account": "Use another account",
};

const step: CreateFlow201Step = {
  name: "identifier",
  fields: [
    { name: "email", type: "email", text_key: "identifier.field.email", required: true },
    { name: "remember", type: "checkbox", text_key: "identifier.field.remember" },
  ],
  actions: [
    { name: "submit", kind: "submit", text_key: "submit.continue", primary: true },
    { name: "register", kind: "navigate", text_key: "identifier.action.register.link" },
    { name: "recover", kind: "navigate", text_key: "action.recover" },
  ],
  gates: {},
};

const context = {
  step: { name: step.name, texts: { title_key: "identifier.title" } },
  fields: step.fields,
  actions: step.actions,
  gates: [],
  messages: [],
  errors: [],
  identity: null,
  branding: {
    logo_url: "https://cdn.example.com/logo.svg",
    hero_url: "https://cdn.example.com/hero.png",
  },
  loading: false,
  challenge: null,
};

/** The context as the engine prepares it before a render: the props of each atom. */
function prepared(
  engine: Liquid,
  ctx: Record<string, unknown>,
  dictionary: Record<string, string> = locale,
): PreparedContext {
  return prepareContext(engine, ctx as unknown as LiquidContext, dictionary);
}

const LEGACY_TEMPLATES: Record<string, string> = {
  split: splitTemplate,
  "split-right": splitRightTemplate,
  hero: heroTemplate,
};
const LEGACY_DESIGNS = Object.keys(LEGACY_TEMPLATES);

function legacyTemplate(design: string): string {
  const template = LEGACY_TEMPLATES[design];
  if (template === undefined) throw new Error(`no legacy fixture for ${design}`);
  return template;
}

/** A shipped design's template, or a retired one's last published fixture. */
function templateFor(design: string): string {
  return LEGACY_DESIGNS.includes(design)
    ? legacyTemplate(design)
    : getDefaultBrandingConfig(design).template;
}

async function renderDesign(design: string): Promise<string> {
  const engine = await createLiquidEngine({ locale });
  const rendered = engine.parseAndRenderSync(templateFor(design), prepared(engine, context));
  const sanitised = sanitiser.sanitise(rendered);
  return patchMandatoryGates(sanitised, step, locale);
}

/**
 * The account chip on a step that names the visitor's identifier. The
 * template decides what it shows: on the sign-in password step the avatar and
 * the way back to change the account; on sign-up the way back without the
 * avatar, since no account exists yet; on the SSO conflict step, which has its
 * own way out (`sign_in`), the avatar alone. Sign-up is read from the engine's
 * purpose, which marks the password field `new-password`, not from step names.
 */
describe("account chip", () => {
  const passwordStep = {
    ...context,
    step: { name: "password", texts: { title_key: "identifier.title" } },
    fields: [
      {
        name: "password",
        type: "password",
        text_key: "identifier.field.email",
        autocomplete: "current-password",
      },
    ],
    actions: [
      { name: "submit", kind: "submit", text_key: "submit.continue", primary: true },
      { name: "back", kind: "back", text_key: "action.back" },
    ],
    identifier: { value: "Maya@Example.com" },
  };
  // A custom flow's name for its sign-up password step: only the purpose says
  // it is one.
  const signUpStep = {
    ...passwordStep,
    step: { name: "choose-secret", texts: { title_key: "identifier.title" } },
    fields: [{ ...passwordStep.fields[0], autocomplete: "new-password" }],
  };
  const conflictStep = {
    ...passwordStep,
    actions: [
      ...passwordStep.actions,
      { name: "sign_in", kind: "navigate", text_key: "sso-conflict.action.sign_in" },
    ],
  };

  async function chip(design: string, data: Record<string, unknown>): Promise<Element | null> {
    const engine = await createLiquidEngine({ locale });
    const html = sanitiser.sanitise(
      engine.parseAndRenderSync(templateFor(design), prepared(engine, data)),
    );
    const doc = document.createElement("template");
    doc.innerHTML = html;
    return doc.content.querySelector('zl-account[data-testid="zitadel-account"]');
  }

  for (const design of BRANDING_DESIGNS) {
    describe(design, () => {
      it("signs in: the avatar, and the whole chip goes back to change the account", async () => {
        const account = await chip(design, passwordStep);
        expect(account?.getAttribute("identifier")).toBe("Maya@Example.com");
        expect(account?.getAttribute("action")).toBe("back");
        expect(account?.getAttribute("label")).toBe("Use another account");
        expect(account?.hasAttribute("avatar")).toBe(true);
      });

      it("signs up: the way back, but no avatar for an account that does not exist yet", async () => {
        const account = await chip(design, signUpStep);
        expect(account?.getAttribute("action")).toBe("back");
        expect(account?.hasAttribute("avatar")).toBe(false);
      });

      it("only names the account on a step with its own way out", async () => {
        const account = await chip(design, conflictStep);
        expect(account?.hasAttribute("action")).toBe(false);
        expect(account?.hasAttribute("avatar")).toBe(true);
      });
    });
  }
});

describe("branding design catalog", () => {
  it("ships only widget-structure designs (#1039)", () => {
    expect([...BRANDING_DESIGNS]).toEqual(["centered", "minimal"]);
  });

  for (const design of [...BRANDING_DESIGNS, ...LEGACY_DESIGNS]) {
    describe(design, async () => {
      const html = await renderDesign(design);

      it("renders the declared field and primary action after the full pipeline", () => {
        expect(html).toContain('name="email"');
        expect(html).toContain('data-testid="zitadel-field-remember"');
        expect(html).toContain('data-testid="zitadel-action-submit"');
        expect(html).toContain('data-action="register"');
        // Recovery normally rides on the password field's label row. This step
        // declares no password field, so it falls back to a row of its own
        // rather than dropping the affordance.
        expect(html).not.toContain('forgot-password-action="recover"');
        expect(html).toContain('data-action="recover"');
      });

      it("consumes its mandatory_gates marker", () => {
        expect(html).not.toContain(mandatoryGatesMarkerComment);
        // Every declared capability is rendered, so the patcher must not
        // append a second field or submit button.
        expect(html.match(/data-testid="zitadel-field-email"/g) ?? []).toHaveLength(1);
        expect(html.match(/data-testid="zitadel-action-submit"/g) ?? []).toHaveLength(1);
      });

      it("survives sanitisation structurally", () => {
        expect(html).toContain("<zl-page-shell");
      });

      it("renders no visible control for a kind: back action (gesture-only)", async () => {
        const engine = await createLiquidEngine({ locale });
        const rendered = engine.parseAndRenderSync(
          templateFor(design),
          prepared(engine, {
            ...context,
            actions: [...step.actions, { name: "back", kind: "back", text_key: "action.back" }],
          }),
        );
        const html2 = sanitiser.sanitise(rendered);
        // Back-navigation is gesture-only (ADR 022): the template renders no
        // control for the action, and the kind-based exclusion keeps it out
        // of the secondary-button loop.
        expect(html2).not.toContain("back-action");
        expect(html2).not.toContain('data-testid="zitadel-action-back"');
      });
    });
  }

  // A verified unique provider claim renders read-only, so the user cannot
  // type a value the server refuses on submit.
  it.each([...BRANDING_DESIGNS])("%s renders a read_only field read-only", async (design) => {
    const engine = await createLiquidEngine({ locale });
    const rendered = engine.parseAndRenderSync(
      templateFor(design),
      prepared(engine, {
        ...context,
        fields: [
          { ...step.fields[0], value: "alice@example.com", read_only: true },
          { name: "given_name", type: "text", text_key: "identifier.field.email" },
        ],
      }),
    );
    const fields = sanitiser.sanitise(rendered).match(/<zl-field\b[^>]*>/g) ?? [];

    expect(fields).toHaveLength(2);
    expect(fields.find((f) => f.includes('name="email"'))).toMatch(/\sreadonly[\s>=]/);
    expect(fields.find((f) => f.includes('name="given_name"'))).not.toMatch(/\sreadonly[\s>=]/);
  });

  it.each([...BRANDING_DESIGNS])(
    "%s draws the secondary passkey button at size medium",
    async (design) => {
      const engine = await createLiquidEngine({ locale });
      const rendered = engine.parseAndRenderSync(
        templateFor(design),
        prepared(engine, {
          ...context,
          actions: [
            ...step.actions,
            { name: "passkey", kind: "navigate", text_key: "submit.continue", primary: false },
          ],
        }),
      );
      const button = sanitiser
        .sanitise(rendered)
        .match(/<zl-button\b[^>]*zitadel-action-passkey[^>]*>/);

      expect(button?.[0]).toContain('size="medium"');
    },
  );

  describe.each([...BRANDING_DESIGNS])("%s with identity providers", (design) => {
    /** The step as the engine renders it once a connection is enabled. */
    const withProviders = {
      ...context,
      sso_providers: [
        { id: "google", name: "Google", template: "google" },
        { id: "acme-sso", name: "Acme SSO", template: "oidc-generic" },
      ],
    };

    async function render(ctx: Record<string, unknown>): Promise<string> {
      const engine = await createLiquidEngine({ locale });
      const { template } = getDefaultBrandingConfig(design);
      return sanitiser.sanitise(engine.parseAndRenderSync(template, prepared(engine, ctx)));
    }

    it("renders the provider atom with the step's providers", async () => {
      const html = await render(withProviders);

      expect(html).toContain("<zl-sso-providers");
      expect(html).toContain('data-testid="zitadel-sso-providers"');
      // The payload survives sanitisation intact — the atom parses it back.
      expect(html).toContain("google");
      expect(html).toContain("acme-sso");
    });

    // The design draws no rule above the providers -- they sit directly under
    // the primary action -- so the shipped templates pass no divider. The atom
    // keeps the option for a tenant template that wants one.
    it("passes the localised label format through, and no divider", async () => {
      const html = await render(withProviders);

      expect(html).toContain('label-format="Continue with {name}"');
      expect(html).not.toContain("divider-label");
    });

    it("keeps the register row's copy for the register step's own sign_in", async () => {
      const html = await render({
        ...context,
        actions: [
          ...step.actions,
          { name: "sign_in", kind: "navigate", text_key: "register.action.sign_in.link" },
        ],
      });

      expect(html).toContain("Have an account already? ");
      expect(html).toContain('data-action="sign_in"');
    });

    it("uses a step's own copy when it supplies one, without the register lead", async () => {
      // The SSO conflict screen has just said "you already have an account";
      // repeating "Already have an account?" under it reads as a mistake.
      const html = await render({
        ...context,
        actions: [
          ...step.actions,
          { name: "sign_in", kind: "navigate", text_key: "sso-conflict.action.sign_in" },
        ],
      });

      expect(html).toContain("Back to sign in");
      expect(html).not.toContain("Have an account already? ");
    });

    it("renders nothing for a step with no providers", async () => {
      // The shipped presets carry none until `auth-method sso enable` adds one,
      // so this is the common case and must cost the markup nothing.
      expect(await render(context)).not.toContain("zl-sso-providers");
      expect(await render({ ...context, sso_providers: [] })).not.toContain("zl-sso-providers");
    });
  });

  /**
   * A failed provider sign-in comes back as a plain step error key the engine's
   * callback stored on the originating step (`flow_sso_callback.go`), and the
   * step shows it like any other form-level error: the key's `.title` and
   * `.body`, through the same localisation the orchestrator applies.
   */
  describe.each([...BRANDING_DESIGNS, "default.liquid"])(
    "%s after a failed provider return",
    (design) => {
      /**
       * The templates look the already localized title and body up again, so the engine's
       * dictionary maps each of those texts to itself and the lookup finds it.
       */
      const providerErrorTexts = ["error.sso_cancelled", "error.sso_failed"].flatMap((key) => {
        return [en[`${key}.title`], en[`${key}.body`]];
      });
      const engineLocale: Record<string, string> = {
        ...locale,
        ...en,
        ...Object.fromEntries(providerErrorTexts.map((text) => [text, text])),
      };

      async function render(stepError: string): Promise<string> {
        const engine = await createLiquidEngine({ locale: engineLocale });
        const errors = localiseFlowErrorKeys(stepError, {
          locale: en,
          stepName: step.name ?? "",
          fields: (step.fields ?? []).map((field) => field.name),
        });
        const ctx = { ...context, errors };
        const rendered =
          design === "default.liquid"
            ? engine.renderFileSync(TEMPLATE_NAMES.default, prepared(engine, ctx, engineLocale))
            : engine.parseAndRenderSync(
                getDefaultBrandingConfig(design).template,
                prepared(engine, ctx, engineLocale),
              );
        return sanitiser.sanitise(rendered);
      }

      it.each(["error.sso_cancelled", "error.sso_failed"])(
        "renders %s's title and body",
        async (key) => {
          const html = await render(key);

          expect(html).toContain(en[`${key}.title`]);
          expect(html).toContain(en[`${key}.body`]);
          // The key itself must not leak through as copy.
          expect(html).not.toContain(key);
        },
      );
    },
  );

  it("legacy split revisions keep the brand pane and mirror class", async () => {
    const split = await renderDesign("split");
    expect(split).toContain('class="zl-split"');
    expect(split).toContain('class="zl-split__brand"');
    expect(split).toContain('src="https://cdn.example.com/hero.png"');
    expect(split).not.toContain("zl-split--right");

    const right = await renderDesign("split-right");
    expect(right).toContain("zl-split--right");
  });

  it("split designs render the placeholder panel until an asset is set", async () => {
    const engine = await createLiquidEngine({ locale });
    const noAssets = { ...context, branding: {} };
    for (const design of ["split", "split-right"]) {
      const template = legacyTemplate(design);
      const bare = sanitiser.sanitise(
        engine.parseAndRenderSync(template, prepared(engine, noAssets)),
      );
      // An empty brand pane renders the whole design as a lonely off-centre
      // card; the decorative panel must survive the sanitiser.
      expect(bare, design).toContain("zl-split__placeholder");

      const branded = sanitiser.sanitise(
        engine.parseAndRenderSync(template, prepared(engine, context)),
      );
      expect(branded, design).not.toContain("zl-split__placeholder");
    }
  });

  it("split-family designs render the mobile compact brand header", async () => {
    // The chrome hides .zl-split__brand on narrow widths; the compact
    // node is the fallback that keeps the tenant's identity visible there.
    for (const design of ["split", "split-right", "hero"]) {
      expect(await renderDesign(design), design).toContain('class="zl-split__compact"');
    }
  });

  it("hero_url-only tenants still get a compact fallback (banner variant)", async () => {
    const engine = await createLiquidEngine({ locale });
    const heroOnly = {
      ...context,
      branding: { hero_url: "https://cdn.example.com/hero.png" },
    };
    for (const design of ["split", "split-right"]) {
      const template = legacyTemplate(design);
      const html = patchMandatoryGates(
        sanitiser.sanitise(engine.parseAndRenderSync(template, prepared(engine, heroOnly))),
        step,
        locale,
      );
      expect(html, design).toContain("zl-split__compact--hero");
      expect(html, design).toContain('src="https://cdn.example.com/hero.png"');
    }
  });

  it("hero keeps the landing pane on the split shell", async () => {
    const hero = await renderDesign("hero");
    expect(hero).toContain('class="zl-split"');
    expect(hero).toContain('class="zl-split__brand"');
    expect(hero).toContain('class="zl-hero"');
    expect(hero).toContain('class="zl-hero__headline"');
    expect(hero).toContain('class="zl-hero__bullets"');
    // Landing CTAs must be anchors — button/input/form are stripped by the
    // sanitiser, so a surviving <button> would mean the allowlist changed.
    expect(hero).not.toContain("<button");
  });

  it("minimal renders without card chrome", async () => {
    const minimal = await renderDesign("minimal");
    expect(minimal).toContain('class="zl-minimal"');
    expect(minimal).not.toContain("<zl-card");
  });

  it("centered keeps the card and header logo", async () => {
    const centered = await renderDesign("centered");
    expect(centered).toContain("<zl-card");
    expect(centered).toContain('src="https://cdn.example.com/logo.svg"');
  });

  // The step after the flow moved between sign-in and sign-up by itself
  // carries a notice, which <zitadel-login> lifts into `messages`.
  it("every shipped design shows a notice, as information", async () => {
    const engine = await createLiquidEngine({
      locale: { ...locale, "notice.user_not_found": "No account" },
    });
    const withNotice = {
      ...context,
      messages: [{ level: "info", text_key: "notice.user_not_found" }],
    };
    for (const design of BRANDING_DESIGNS) {
      const html = sanitiser.sanitise(
        engine.parseAndRenderSync(templateFor(design), prepared(engine, withNotice)),
      );
      expect(html, design).toContain(
        '<zl-alert severity="info" data-zl-step-message="">No account</zl-alert>',
      );
    }
  });
});

/**
 * Every shipped design places the consent step's summary itself, ahead of
 * the step's two answers, so none of them leans on the safety net for it.
 */
describe("the consent step's summary in the shipped designs", () => {
  const consentStep = {
    ...context,
    step: { name: "consent", texts: { title_key: "consent.title" } },
    fields: [],
    actions: [
      { name: "accept", kind: "submit", text_key: "consent.action.accept", primary: true },
      { name: "deny", kind: "submit", text_key: "consent.action.deny" },
    ],
    consent: {
      client: {
        client_id: "client_1",
        name: "Acme Reports",
        redirect_host: "reports.acme.example",
      },
      resource: "https://zitadel.example/api/v1",
      scopes: [
        {
          name: "user.read",
          text_key: "consent.scope.user.read",
          group: "user",
          access: "read",
          selected: true,
        },
        {
          name: "user.delete",
          text_key: "consent.scope.user.delete",
          group: "user",
          access: "delete",
          selected: false,
        },
      ],
    },
  };

  for (const design of BRANDING_DESIGNS) {
    it(`${design}: who asks, where the answer goes and what for, before the answers`, async () => {
      const dictionary = { ...en, "consent.scope.user.read": "Read users" };
      const engine = await createLiquidEngine({ locale: dictionary });
      const doc = document.createElement("template");
      doc.innerHTML = sanitiser.sanitise(
        engine.parseAndRenderSync(templateFor(design), prepared(engine, consentStep, dictionary)),
      );
      const summaries = doc.content.querySelectorAll("zl-consent");
      expect(summaries).toHaveLength(1);
      const summary = summaries[0]!;

      expect(summary.getAttribute("client")).toBe("Acme Reports");
      expect(summary.getAttribute("redirect-host")).toBe("reports.acme.example");
      expect(summary.getAttribute("resource")).toBe("https://zitadel.example/api/v1");
      expect(summary.getAttribute("name")).toBe("scopes");
      expect(
        (
          JSON.parse(summary.getAttribute("choices")!) as { label: string; selected: boolean }[]
        ).map(({ label, selected }) => [label, selected]),
      ).toEqual([
        ["Read users", true],
        ["user.delete", false],
      ]);
      expect(summary.getAttribute("view-label")).toBe(en["consent.access.read"]);
      expect(summary.getAttribute("client-label")).toBe(en["consent.client"]);
      expect(summary.getAttribute("no-scopes-label")).toBe(en["consent.no_scopes"]);
      const accept = doc.content.querySelector('zl-button[action="accept"]')!;
      expect(
        summary.compareDocumentPosition(accept) & Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
      expect(doc.content.querySelector(".zl-card-title")?.textContent).toBe(
        "Authorize Acme Reports",
      );
    });
  }

  for (const design of BRANDING_DESIGNS) {
    it(`${design}: who vouches for a client nobody registered, and the warning for this device`, async () => {
      const engine = await createLiquidEngine({ locale: en });
      const render = (client: Record<string, unknown>) => {
        const doc = document.createElement("template");
        doc.innerHTML = sanitiser.sanitise(
          engine.parseAndRenderSync(
            templateFor(design),
            prepared(engine, {
              ...consentStep,
              consent: { ...consentStep.consent, client },
            }),
          ),
        );
        return doc.content.querySelector("zl-consent")!;
      };

      const unregistered = render({
        client_id: "https://client.example/oauth/client-metadata.json",
        name: "Example Code",
        redirect_host: "127.0.0.1:51004",
        document_host: "client.example",
        loopback: true,
      });
      expect(unregistered.getAttribute("document-host")).toBe("client.example");
      expect(unregistered.getAttribute("document-label")).toBe(en["consent.document"]);
      expect(unregistered.getAttribute("loopback-warning")).toBe(en["consent.loopback_warning"]);

      const registered = render(consentStep.consent.client);
      expect(registered.hasAttribute("document-host")).toBe(false);
      expect(registered.hasAttribute("loopback-warning")).toBe(false);
    });
  }

  it("no shipped design shows the summary on a step that asks for no consent", async () => {
    const engine = await createLiquidEngine({ locale });
    for (const design of BRANDING_DESIGNS) {
      const html = sanitiser.sanitise(
        engine.parseAndRenderSync(templateFor(design), prepared(engine, context)),
      );
      expect(html, design).not.toContain("zl-consent");
    }
  });
});
