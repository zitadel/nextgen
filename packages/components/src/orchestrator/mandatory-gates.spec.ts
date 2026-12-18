import type { CreateFlow201Step, CreateFlow201StepFieldsItem } from "@zitadel/api/generated/model";
import { describe, expect, it } from "vitest";

import { mandatoryGatesMarkerComment, patchMandatoryGates } from "./mandatory-gates.js";

const locale: Record<string, string> = {
  "identifier.field.email": "Work email",
  "submit.continue": "Continue",
};

const emailField: CreateFlow201StepFieldsItem = {
  name: "email",
  type: "email",
  text_key: "identifier.field.email",
  required: true,
};

const step: CreateFlow201Step = {
  name: "identifier",
  fields: [emailField],
  actions: [{ name: "submit", kind: "submit", text_key: "submit.continue", primary: true }],
  gates: {},
};

describe("patchMandatoryGates", () => {
  it("appends a missing required field at the marker", () => {
    const html = `<div>${mandatoryGatesMarkerComment}</div>`;
    const out = patchMandatoryGates(html, step, locale);
    expect(out).not.toContain(mandatoryGatesMarkerComment);
    expect(out).toContain('<zl-field name="email"');
    expect(out).toContain('label="Work email"');
    expect(out).toContain("required");
  });

  it("keeps a missing required field read-only", () => {
    const locked: CreateFlow201Step = {
      ...step,
      fields: [{ ...emailField, read_only: true }],
    };
    const out = patchMandatoryGates(mandatoryGatesMarkerComment, locked, locale);
    const field = new DOMParser().parseFromString(out, "text/html").querySelector("zl-field");
    expect(field?.hasAttribute("readonly")).toBe(true);
  });

  it("appends a missing primary submit button at the marker", () => {
    const html = `<zl-field name="email"></zl-field>${mandatoryGatesMarkerComment}`;
    const out = patchMandatoryGates(html, step, locale);
    expect(out).toContain('<zl-button hierarchy="primary"');
    expect(out).toContain('type="submit"');
    expect(out).toContain('action="submit"');
    expect(out).toContain('label="Continue"');
  });

  it("does not duplicate a primary submit button when one already exists", () => {
    const html =
      `<zl-field name="email"></zl-field>` +
      `<zl-button hierarchy="primary" type="submit" action="submit"></zl-button>` +
      `${mandatoryGatesMarkerComment}`;
    const out = patchMandatoryGates(html, step, locale);
    const matches = out.match(/<zl-button[^>]*hierarchy="primary"/g) ?? [];
    expect(matches.length).toBe(1);
  });

  it("does not re-inject a primary passkey button when a challenge already mounts zl-passkey", () => {
    const passkeyStep: CreateFlow201Step = {
      name: "password",
      fields: [],
      actions: [
        { name: "passkey", kind: "passkey", text_key: "password.action.passkey", primary: true },
      ],
      challenge: {
        method: "passkey",
        challenge_id: "ch-1",
        options: { challenge: "AAAA", rpId: "localhost" },
      },
      gates: {},
    };
    const html =
      `<zl-passkey ceremony="authenticate" challenge-id="ch-1"></zl-passkey>` +
      `${mandatoryGatesMarkerComment}`;
    const out = patchMandatoryGates(html, passkeyStep, locale);
    expect(out).toContain("<zl-passkey");
    expect(out).not.toContain("<zl-button");
  });

  it("does not add a zl-field when one already exists for the name", () => {
    const html =
      `<zl-field name="email"></zl-field>` +
      `<zl-button hierarchy="primary" type="submit" action="submit"></zl-button>` +
      `${mandatoryGatesMarkerComment}`;
    const out = patchMandatoryGates(html, step, locale);
    const fieldMatches = out.match(/<zl-field/g) ?? [];
    expect(fieldMatches.length).toBe(1);
  });

  it("does not duplicate a required select already rendered as <zl-select>", () => {
    // A required `select` renders as <zl-select>, not <zl-field>. The safety
    // net must recognise it so it doesn't append a duplicate generic text
    // field (with a raw text_key label) at the bottom of the form.
    const selectStep: CreateFlow201Step = {
      ...step,
      fields: [
        { name: "country", type: "select", text_key: "register.field.country", required: true },
      ],
    };
    const html =
      `<zl-select name="country"></zl-select>` +
      `<zl-button hierarchy="primary" type="submit" action="submit"></zl-button>` +
      `${mandatoryGatesMarkerComment}`;
    const out = patchMandatoryGates(html, selectStep, locale);
    expect(out).not.toContain("<zl-field");
    expect(out.match(/name="country"/g) ?? []).toHaveLength(1);
  });

  it("does not duplicate a required checkbox already rendered as <zl-checkbox>", () => {
    const checkboxStep: CreateFlow201Step = {
      ...step,
      fields: [
        { name: "terms", type: "checkbox", text_key: "register.field.terms", required: true },
      ],
    };
    const html =
      `<zl-checkbox name="terms"></zl-checkbox>` +
      `<zl-button hierarchy="primary" type="submit" action="submit"></zl-button>` +
      `${mandatoryGatesMarkerComment}`;
    const out = patchMandatoryGates(html, checkboxStep, locale);
    expect(out).not.toContain("<zl-field");
    expect(out.match(/name="terms"/g) ?? []).toHaveLength(1);
  });

  it("appends at end if the marker is missing entirely", () => {
    const html = `<zl-field name="email"></zl-field>`;
    const out = patchMandatoryGates(html, step, locale);
    expect(out.startsWith("<zl-field")).toBe(true);
    expect(out).toContain('<zl-button hierarchy="primary"');
  });

  it("escapes attribute values in injected fields so the payload can't break out", () => {
    const malicious: CreateFlow201Step = {
      ...step,
      fields: [
        {
          name: '"><script>',
          type: "text",
          text_key: '"><script>alert(1)</script>',
          required: true,
        },
      ],
    };
    const out = patchMandatoryGates(mandatoryGatesMarkerComment, malicious, locale);
    // The original payload must not appear verbatim — the browser serialiser
    // escapes the closing quote so the value stays trapped inside the
    // attribute. (The HTML spec only requires `&`, `"` and U+00A0 to be
    // escaped in attribute values, so `<` and `>` are emitted as-is; that's
    // safe because they're not significant inside attribute values.)
    expect(out).not.toContain('name=""');
    expect(out).toContain("&quot;");
    const parsed = new DOMParser().parseFromString(out, "text/html");
    expect(parsed.querySelector("script")).toBeNull();
    const field = parsed.querySelector("zl-field");
    expect(field).not.toBeNull();
    expect(field?.getAttribute("name")).toBe('"><script>');
  });
});

/**
 * The consent step's summary is owed whatever the template renders: nobody is
 * asked to allow a client they are not shown.
 */
describe("patchMandatoryGates on the consent step", () => {
  const consentLocale: Record<string, string> = {
    "consent.client": "App",
    "consent.document": "Name published by",
    "consent.redirect": "Returns you to",
    "consent.loopback_warning": "This goes to a program on your device.",
    "consent.resource": "Asks for access to",
    "consent.scopes": "Permissions",
    "consent.no_scopes": "Nothing beyond signing you in.",
    "consent.action.accept": "Allow",
    "consent.scope.user.read": "Read users",
    "consent.group.user": "Users",
    "consent.access.read": "View",
  };

  const consentStep: CreateFlow201Step = {
    name: "consent",
    fields: [],
    actions: [
      { name: "accept", kind: "submit", text_key: "consent.action.accept", primary: true },
      { name: "deny", kind: "submit", text_key: "consent.action.deny" },
    ],
    gates: {},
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
          name: "project.read",
          text_key: "consent.scope.project.read",
          group: "project",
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

  function parse(html: string): DocumentFragment {
    const template = document.createElement("template");
    template.innerHTML = html;
    return template.content;
  }

  it("puts a missing summary before the template's first button, not at the marker", () => {
    const html = `<h1>Allow?</h1><div class="actions"><zl-button hierarchy="primary" action="accept"></zl-button><zl-button action="deny"></zl-button></div>${mandatoryGatesMarkerComment}`;
    const out = parse(patchMandatoryGates(html, consentStep, consentLocale));

    const summary = out.querySelector("zl-consent")!;
    expect(summary.nextElementSibling?.getAttribute("action")).toBe("accept");
    expect(summary.getAttribute("client")).toBe("Acme Reports");
    expect(summary.getAttribute("redirect-host")).toBe("reports.acme.example");
    expect(summary.getAttribute("resource")).toBe("https://zitadel.example/api/v1");
    // A scope the locale words, and one it does not; a group the locale
    // names, and one it does not. Only reading starts ticked.
    expect(summary.getAttribute("name")).toBe("scopes");
    expect(JSON.parse(summary.getAttribute("choices")!)).toEqual([
      {
        name: "user.read",
        label: "Read users",
        group: "user",
        group_label: "Users",
        access: "read",
        selected: true,
      },
      {
        name: "project.read",
        label: "project.read",
        group: "project",
        group_label: "project",
        access: "read",
        selected: true,
      },
      {
        name: "user.delete",
        label: "user.delete",
        group: "user",
        group_label: "Users",
        access: "delete",
        selected: false,
      },
    ]);
    expect(summary.getAttribute("view-label")).toBe("View");
    expect(summary.getAttribute("client-label")).toBe("App");
    expect(summary.getAttribute("redirect-label")).toBe("Returns you to");
    expect(summary.getAttribute("scopes-label")).toBe("Permissions");
    expect(out.querySelectorAll("zl-consent")).toHaveLength(1);
  });

  it("says who vouches for a client nobody registered, and warns of an answer to this device", () => {
    const unregistered: CreateFlow201Step = {
      ...consentStep,
      consent: {
        ...consentStep.consent!,
        client: {
          client_id: "https://client.example/oauth/client-metadata.json",
          name: "Example Code",
          redirect_host: "127.0.0.1:51004",
          document_host: "client.example",
          loopback: true,
        },
      },
    };
    const html = `<zl-button hierarchy="primary" action="accept"></zl-button>`;
    const summary = parse(patchMandatoryGates(html, unregistered, consentLocale)).querySelector(
      "zl-consent",
    )!;
    expect(summary.getAttribute("document-host")).toBe("client.example");
    expect(summary.getAttribute("document-label")).toBe("Name published by");
    expect(summary.getAttribute("loopback-warning")).toBe("This goes to a program on your device.");

    const registered = parse(patchMandatoryGates(html, consentStep, consentLocale)).querySelector(
      "zl-consent",
    )!;
    expect(registered.hasAttribute("document-host")).toBe(false);
    expect(registered.hasAttribute("loopback-warning")).toBe(false);
  });

  it("puts it ahead of the button it builds for a template that renders none", () => {
    const out = parse(
      patchMandatoryGates(
        `<h1>Allow?</h1>${mandatoryGatesMarkerComment}`,
        consentStep,
        consentLocale,
      ),
    );

    const summary = out.querySelector("zl-consent")!;
    expect(summary.nextElementSibling?.tagName.toLowerCase()).toBe("zl-button");
    expect(summary.nextElementSibling?.getAttribute("action")).toBe("accept");
  });

  it("leaves a summary the template rendered where it is", () => {
    const html = `<aside><zl-consent client="Acme Reports"></zl-consent></aside><zl-button hierarchy="primary" action="accept"></zl-button>${mandatoryGatesMarkerComment}`;
    const out = parse(patchMandatoryGates(html, consentStep, consentLocale));

    expect(out.querySelectorAll("zl-consent")).toHaveLength(1);
    expect(out.querySelector("zl-consent")?.parentElement?.tagName.toLowerCase()).toBe("aside");
  });

  // A template written before the choice lists every requested scope, while
  // an allow without one grants only the preselected: the visitor is shown
  // what they grant instead.
  it("gives a summary the template rendered without choices the step's scopes to choose from", () => {
    const html = `<zl-consent client="Acme Reports" scopes='["Read users"]'></zl-consent><zl-button hierarchy="primary" action="accept"></zl-button>`;
    const summary = parse(patchMandatoryGates(html, consentStep, consentLocale)).querySelector(
      "zl-consent",
    )!;
    expect(summary.getAttribute("name")).toBe("scopes");
    expect(JSON.parse(summary.getAttribute("choices")!)).toHaveLength(3);
  });

  // The scopes are the server's: a template places and words the choice, and
  // cannot change what it offers, nor offer nothing by forgetting `| json`.
  it("replaces the choices a template rendered with the step's, and keeps its words", () => {
    const html = `<zl-consent client="Acme Reports" choices="[object Object]" view-label="See"></zl-consent><zl-button hierarchy="primary" action="accept"></zl-button>`;
    const summary = parse(patchMandatoryGates(html, consentStep, consentLocale)).querySelector(
      "zl-consent",
    )!;
    expect(summary.getAttribute("name")).toBe("scopes");
    expect(JSON.parse(summary.getAttribute("choices")!)).toHaveLength(3);
    expect(summary.getAttribute("view-label")).toBe("See");
  });

  it("adds none to a step that asks for no consent", () => {
    const out = patchMandatoryGates(`<zl-button hierarchy="primary"></zl-button>`, step, locale);
    expect(out).not.toContain("zl-consent");
  });

  it("escapes what the client calls itself", () => {
    const hostile: CreateFlow201Step = {
      ...consentStep,
      consent: {
        ...consentStep.consent!,
        client: {
          client_id: "client_1",
          name: `"><img src=x onerror=alert(1)>`,
          redirect_host: "reports.acme.example",
        },
      },
    };
    const out = parse(
      patchMandatoryGates(`<zl-button hierarchy="primary"></zl-button>`, hostile, consentLocale),
    );

    expect(out.querySelector("img")).toBeNull();
    expect(out.querySelector("zl-consent")?.getAttribute("client")).toBe(
      `"><img src=x onerror=alert(1)>`,
    );
  });
});
