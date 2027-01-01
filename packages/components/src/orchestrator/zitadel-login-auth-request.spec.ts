import {
  applyBranding,
  applySession,
  clearBranding,
  clearSession,
  clearSignInSettings,
  MOCK_AUTHORIZATION_CODE,
  setupMockHandlers,
  type MockAuthRequest,
  type MockHandle,
} from "@zitadel/api-mock";
import { configureZitadel, _resetConfigForTesting } from "@zitadel/api/config";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";

import "./zitadel-login.js";
import type { ZlConsent } from "../atoms/zl-consent.js";
import type { ZlField } from "../atoms/zl-field.js";
import { stepTexts } from "./liquid.js";
import { Translations } from "./locales/index.js";
import type { ZitadelLogin } from "./zitadel-login.js";

/**
 * A sign-in that answers an OAuth authorization request: the page was opened
 * by the authorization endpoint with `?auth_request=<handle>`, the server may
 * ask for the person's consent, and the sign-in ends in a redirect to the
 * client. The mock API plays the server, with the request a test opens.
 */

const API = "https://sign-in.test.invalid";
const ISSUER = "https://sign-in.test.invalid/oauth";

const REQUEST: MockAuthRequest = {
  id: "authreq_1",
  client: { client_id: "client_1", name: "Acme Reports" },
  redirect_uri: "https://reports.acme.example/callback",
  state: "s",
  resource: "https://zitadel.example/api/v1",
  scopes: ["user.read", "project.read"],
};

let mock: MockHandle = setupMockHandlers({ iss: ISSUER });
const server = setupServer(...mock.handlers);

let element: ZitadelLogin;
/** Where the page was sent, with what the server had seen by then. */
let navigations: { target: string; seen: string[] }[];
let assign: ReturnType<typeof vi.fn>;
const realLocation = window.location;

/** What reached the server, in order: each call, and what a `verifySignIn` sent. */
function seen(): string[] {
  return mock.getCaptured().map((request) => {
    if (request.kind !== "verifySignIn") return request.kind;
    const { consent } = request.body;
    return `verify:${consent?.decision ?? Object.keys(request.body).join("+")}`;
  });
}

/** The calls of a person who signs in as far as the consent. */
const SIGNED_IN = ["createSignIn", "verify:identifier+password"];

beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterAll(() => server.close());

beforeEach(() => {
  _resetConfigForTesting();
  mock = setupMockHandlers({ iss: ISSUER });
  server.resetHandlers(...mock.handlers);
  clearBranding();
  clearSignInSettings();
  clearSession();
  mock.openAuthRequest(REQUEST);
  navigations = [];
  assign = vi.fn((target: string) => navigations.push({ target, seen: seen() }));
  element = document.createElement("zitadel-login");
  element.project = configureZitadel({ proxyPath: API, projectId: "demo-project" });
});

afterEach(() => {
  element.remove();
  Object.defineProperty(window, "location", { configurable: true, value: realLocation });
  history.replaceState(null, "", "/");
  vi.restoreAllMocks();
});

/** Opens the login page at `path` and waits for its sign-in to start. */
async function open(path: string): Promise<void> {
  history.replaceState(null, "", path);
  const { location } = window;
  Object.defineProperty(window, "location", { configurable: true, value: { ...location, assign } });
  document.body.appendChild(element);
  await vi.waitFor(() => expect(seen()).toContain("createSignIn"));
  await element.updateComplete;
}

function root(): ShadowRoot {
  return element.shadowRoot!;
}

/** Presses the step's primary button: the form's submit. */
function pressPrimary(): void {
  root()
    .querySelector("form")!
    .dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
}

/** Presses a secondary button, as `<zl-button>` reports it. */
function press(action: string): void {
  root().dispatchEvent(
    new CustomEvent("zl-submit", { bubbles: true, composed: true, detail: { action } }),
  );
}

/** Types into the step's field of `type` and submits the step. */
async function answerField(type: string, value: string): Promise<void> {
  const selector = `zl-field[type="${type}"]`;
  await vi.waitFor(() => expect(root().querySelector(selector)).not.toBeNull());
  const field = root().querySelector<ZlField>(selector)!;
  await field.updateComplete;
  const input = field.shadowRoot!.querySelector("input")!;
  input.value = value;
  input.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
  pressPrimary();
}

/** The consent step's summary, once the step shows. */
async function consent(): Promise<ZlConsent> {
  await vi.waitFor(() => expect(root().querySelector("zl-consent")).not.toBeNull());
  const summary = root().querySelector<ZlConsent>("zl-consent")!;
  await summary.updateComplete;
  return summary;
}

/** Signs in as far as the consent step. */
async function signIn(path = "/login?auth_request=authreq_1"): Promise<ZlConsent> {
  await open(path);
  await answerField("email", "alice@example.com");
  await answerField("password", "hunter2");
  return consent();
}

/** Unticks or ticks the scope `name` in `summary`, as the visitor would. */
async function tick(summary: ZlConsent, name: string, checked: boolean): Promise<void> {
  const box = summary.shadowRoot!.querySelector<HTMLInputElement>(
    `[data-testid="zitadel-consent-scope-${name}"]`,
  )!;
  box.checked = checked;
  box.dispatchEvent(new Event("change", { bubbles: true }));
  await summary.updateComplete;
}

/** The permissions the accept that reached the server names. */
function acceptedScopes(): string[] | undefined {
  for (const request of mock.getCaptured()) {
    if (request.kind !== "verifySignIn" || !request.body.consent) continue;
    if (request.body.consent.decision === "accept") return request.body.consent.scopes;
  }
  return undefined;
}

function shown(summary: ZlConsent, testid: string): string | undefined {
  return summary.shadowRoot?.querySelector(`[data-testid="${testid}"]`)?.textContent?.trim();
}

describe("the request's handle", () => {
  it("is sent with the first call", async () => {
    await open("/login?auth_request=authreq_1&next=%2Fprojects");
    expect(mock.getCaptured()[0]).toEqual({
      kind: "createSignIn",
      projectId: "demo-project",
      body: { can: expect.arrayContaining(["consent"]), auth_request_id: "authreq_1" },
    });
  });

  it("is sent with the first call of a sign-up as well", async () => {
    element.purpose = "register";
    history.replaceState(null, "", "/login?auth_request=authreq_1");
    document.body.appendChild(element);

    await vi.waitFor(() => expect(seen()).toEqual(["createSignUp"]));
    expect(mock.getCaptured()[0]).toMatchObject({ body: { auth_request_id: "authreq_1" } });
  });

  it("is left out when the page was not opened for a request", async () => {
    await open("/login");
    expect(mock.getCaptured()[0]).toEqual({
      kind: "createSignIn",
      projectId: "demo-project",
      body: { can: expect.any(Array) },
    });
  });
});

describe("what the application wishes", () => {
  it("opens the sign-up with prompt=create, and the sign-in once the person chooses it", async () => {
    mock.openAuthRequest({ ...REQUEST, sign_up: true });
    await open("/login?auth_request=authreq_1");
    const title = () => root().querySelector(".zl-card-title")?.textContent;
    await vi.waitFor(() => expect(title()).toBe("Create your account"));

    press("sign_in");

    await vi.waitFor(() => expect(title()).toBe("Sign in"));
    expect(seen()).toEqual(["createSignIn", "createSignUp", "createSignIn"]);
  });

  it("fills in the login name it expects", async () => {
    mock.openAuthRequest({ ...REQUEST, login_hint: "alice@example.com" });
    await open("/login?auth_request=authreq_1");

    await vi.waitFor(() =>
      expect(root().querySelector('zl-field[name="email"]')?.getAttribute("value")).toBe(
        "alice@example.com",
      ),
    );
  });
});

describe("the application that asks", () => {
  function subtitle(): string | undefined {
    return root().querySelector(".zl-card-subtitle")?.textContent?.trim();
  }

  it("is named on the step that asks who signs in", async () => {
    await open("/login?auth_request=authreq_1");

    expect(root().querySelector(".zl-card-title")?.textContent).toBe("Sign in");
    expect(subtitle()).toBe("to continue to Acme Reports");
  });

  it("leaves a later step its own description", async () => {
    await open("/login?auth_request=authreq_1");
    await answerField("email", "alice@example.com");
    await vi.waitFor(() =>
      expect(root().querySelector('zl-field[type="password"]')).not.toBeNull(),
    );

    expect(subtitle()).not.toContain("Acme Reports");
  });

  it("is not named when the page was not opened for a request", async () => {
    await open("/login");

    expect(subtitle()).toBe("Enter your email to continue");
  });

  it("is not named in a description the host wrote itself", async () => {
    element.locales = { en: { "identifier.description": "Use your work email" } };
    await open("/login?auth_request=authreq_1");

    expect(subtitle()).toBe("Use your work email");
  });

  it("is not named in English over a host's own language", async () => {
    element.lang = "fr";
    element.locales = { fr: { "identifier.description": "Saisissez votre e-mail" } };
    await open("/login?auth_request=authreq_1");

    expect(subtitle()).toBe("Saisissez votre e-mail");
  });

  it("is hidden in every language by an empty English text", async () => {
    element.lang = "de";
    element.locales = { en: { "identifier.description.client": "" } };
    await open("/login?auth_request=authreq_1");

    expect(subtitle()).toBe("Gib deine E-Mail-Adresse ein, um fortzufahren");
  });

  it("is not named on the step a provider's sign-up lands on", async () => {
    const texts = await Translations.load("en");
    const description_key = "register-sso.description";
    const fields = [
      {
        name: "email",
        type: "email",
        text_key: "register.field.email",
        autocomplete: "username",
        required: true,
      },
    ] as const;

    const step = { title_key: "register-sso.title", description_key };
    expect(stepTexts(step, fields, texts, true).description_key).toBe(description_key);
  });
});

describe("a request this browser cannot answer", () => {
  it("says what happened and what to do, in place of the server's message", async () => {
    const failed = vi.fn();
    element.addEventListener("zitadel-login-error", failed);
    await open("/login?auth_request=authreq_gone");

    const message =
      "This sign-in request has expired or was opened in another browser. Go back to the app and start again.";
    await vi.waitFor(() =>
      expect(root().querySelector("zl-alert")?.textContent?.trim()).toBe(message),
    );
    expect(failed).toHaveBeenCalledWith(expect.objectContaining({ detail: { message } }));
  });
});

describe("the consent step", () => {
  it("shows who asks, where the answer goes and what for", async () => {
    const summary = await signIn();

    expect(root().querySelector(".zl-card-title")?.textContent).toBe("Authorize Acme Reports");
    expect(shown(summary, "zitadel-consent-client")).toBe("Acme Reports");
    expect(shown(summary, "zitadel-consent-redirect")).toBe("reports.acme.example");
    expect(shown(summary, "zitadel-consent-resource")).toBe("https://zitadel.example/api/v1");
    // The scopes to choose from, grouped and ticked as the server says:
    // reading starts ticked. The component ships no words for an API's
    // scopes, so without the host's they show themselves.
    expect(
      summary.choices.map(({ name, label, group_label, selected }) => [
        name,
        label,
        group_label,
        selected,
      ]),
    ).toEqual([
      ["user.read", "user.read", "user", true],
      ["project.read", "project.read", "project", true],
    ]);
    expect(
      root().querySelector('[data-testid="zitadel-action-accept"]')?.getAttribute("label"),
    ).toBe("Allow");
    expect(root().querySelector('[data-testid="zitadel-action-deny"]')?.getAttribute("label")).toBe(
      "Deny",
    );
    expect(root().querySelector('[data-testid="zitadel-action-back"]')).toBeNull();
  });

  it("shows nothing about a document or a device for a registered client", async () => {
    const summary = await signIn();

    expect(
      summary.shadowRoot?.querySelector('[data-testid="zitadel-consent-document"]'),
    ).toBeNull();
    expect(
      summary.shadowRoot?.querySelector('[data-testid="zitadel-consent-loopback"]'),
    ).toBeNull();
  });

  it("shows who vouches for a client nobody registered, and warns of an answer to this device", async () => {
    mock.openAuthRequest({
      ...REQUEST,
      client: {
        client_id: "https://client.example/oauth/client-metadata.json",
        name: "Example Code",
        document_host: "client.example",
      },
      redirect_uri: "http://127.0.0.1:51004/callback",
    });
    const summary = await signIn();

    expect(shown(summary, "zitadel-consent-client")).toBe("Example Code");
    expect(shown(summary, "zitadel-consent-document")).toBe("client.example");
    expect(shown(summary, "zitadel-consent-redirect")).toBe("127.0.0.1:51004");
    expect(shown(summary, "zitadel-consent-loopback")).toBe(
      "This goes to a program on your device. Any program on it can use this app's name, so allow it only if you started this sign-in yourself.",
    );
  });

  it("warns of no device when such a client's answer goes to a host of its own", async () => {
    mock.openAuthRequest({
      ...REQUEST,
      client: {
        client_id: "https://client.example/oauth/client-metadata.json",
        name: "Example Code",
        document_host: "client.example",
      },
      redirect_uri: "https://client.example/callback",
    });
    const summary = await signIn();

    expect(shown(summary, "zitadel-consent-document")).toBe("client.example");
    expect(
      summary.shadowRoot?.querySelector('[data-testid="zitadel-consent-loopback"]'),
    ).toBeNull();
  });

  it("words a scope and its group with the texts the host gives their keys", async () => {
    element.locales = {
      en: { "consent.scope.user.read": "Read users", "consent.group.user": "People" },
    };
    const summary = await signIn();

    expect(summary.choices.map((choice) => [choice.label, choice.group_label])).toEqual([
      ["Read users", "People"],
      ["project.read", "project"],
    ]);
    // Closed, a section says how much of it allow reaches.
    expect(shown(summary, "zitadel-consent-count-read")).toBe("2 of 2");
  });

  it("allows nothing until an API scope is ticked, and denying stays open", async () => {
    mock.openAuthRequest({ ...REQUEST, scopes: ["user.write", "user.delete", "offline_access"] });
    const summary = await signIn();
    const allow = () => root().querySelector('[data-testid="zitadel-action-accept"]')!;

    // Changing and deleting take a deliberate tick; staying connected is
    // ticked but grants no API.
    expect(summary.formValue).toBe("offline_access");
    await vi.waitFor(() => expect(allow().hasAttribute("disabled")).toBe(true));
    expect(
      root().querySelector('[data-testid="zitadel-action-deny"]')!.hasAttribute("disabled"),
    ).toBe(false);

    // The choice says why allow waits, where a screen reader hears it.
    expect(shown(summary, "zitadel-consent-required")).toBe(
      "Tick at least one permission to allow, or deny.",
    );

    // Enter submits the form past a disabled button: still nothing is sent,
    // and the visitor is taken to the choice instead.
    pressPrimary();
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(seen()).not.toContain("verify:accept");
    const write = summary.shadowRoot!.querySelector<HTMLInputElement>(
      '[data-testid="zitadel-consent-scope-user.write"]',
    )!;
    await vi.waitFor(() =>
      expect(
        summary
          .shadowRoot!.querySelector('[data-testid="zitadel-consent-toggle-change"]')!
          .getAttribute("aria-expanded"),
      ).toBe("true"),
    );
    expect(summary.shadowRoot!.activeElement).toBe(write);

    write.checked = true;
    write.dispatchEvent(new Event("change", { bubbles: true }));
    await vi.waitFor(() => expect(allow().hasAttribute("disabled")).toBe(false));
    expect(shown(summary, "zitadel-consent-required")).toBe("");
  });

  // The server refuses a grant the choice would not send, such as one from a
  // template whose allow is no submit, or from a page older than the step.
  // Its step stands, so the visitor chooses again or denies.
  it("keeps the step when the server refuses the grant, and says why", async () => {
    const summary = await signIn();
    mock.refuseNextSignInCall(400, {
      code: "sign_in.consent_scopes_invalid",
      message: "The scopes are invalid.",
    });

    pressPrimary();

    await vi.waitFor(() =>
      expect(root().textContent).toContain(
        "The app needs at least one of the permissions it asks for. Choose one, or deny.",
      ),
    );
    expect(root().textContent).not.toContain("The scopes are invalid.");
    expect((await consent()).formValue).toBe("user.read project.read");
    expect(summary.formValue).toBe("user.read project.read");
    expect(root().querySelector('[data-testid="zitadel-action-deny"]')).toBeTruthy();
  });

  it("says so when the client asks for no scope and names no API", async () => {
    mock.openAuthRequest({ ...REQUEST, resource: undefined, scopes: [] });
    const summary = await signIn();

    expect(shown(summary, "zitadel-consent-scopes")).toBe("Nothing beyond signing you in.");
    expect(
      summary.shadowRoot?.querySelector('[data-testid="zitadel-consent-resource"]'),
    ).toBeNull();
  });

  it("shows what the client calls itself as text", async () => {
    const name = '<img src=x onerror="window.__owned = true"><b>Trusted</b>';
    mock.openAuthRequest({
      ...REQUEST,
      client: {
        client_id: "https://client.example/oauth/client-metadata.json",
        name,
        document_host: "client.example",
      },
    });
    const summary = await signIn();

    expect(summary.shadowRoot?.querySelector("img, b")).toBeNull();
    expect(root().querySelector(".zl-card-title img, .zl-card-title b")).toBeNull();
    expect(shown(summary, "zitadel-consent-client")).toBe(name);
    expect((window as unknown as { __owned?: boolean }).__owned).toBeUndefined();
  });
});

describe("the consent step under a project's own template", () => {
  // A template as a project wrote it before the consent step existed: it
  // greets the visitor in every title and knows no summary.
  const BEFORE_CONSENT = `
    <section data-testid="tenant-template">
      <h1 class="zl-card-title">{{ step.texts.title_key | t: identity.display_name }}</h1>
      {% for f in fields %}
        <zl-field name="{{ f.name }}" type="{{ f.type }}" label="{{ f.text_key | t }}"></zl-field>
      {% endfor %}
      <div class="tenant-actions">
        {% for a in actions %}
          <zl-button
            hierarchy="{% if a.primary %}primary{% else %}secondary{% endif %}"
            type="{% if a.primary %}submit{% else %}button{% endif %}"
            action="{{ a.name }}"
            data-testid="zitadel-action-{{ a.name }}"
            label="{{ a.text_key | t }}"
          ></zl-button>
        {% endfor %}
      </div>
      {% mandatory_gates %}
    </section>`;

  it("keeps the template, and puts the summary it leaves out before its first button", async () => {
    applyBranding({ liquid_template: BEFORE_CONSENT });
    const summary = await signIn();

    expect(root().querySelector('[data-testid="tenant-template"]')).not.toBeNull();
    expect(root().querySelectorAll("zl-consent")).toHaveLength(1);
    expect(shown(summary, "zitadel-consent-client")).toBe("Acme Reports");
    expect(shown(summary, "zitadel-consent-redirect")).toBe("reports.acme.example");
    const actions = root().querySelector(".tenant-actions")!;
    expect(actions.firstElementChild).toBe(summary);
    expect(summary.nextElementSibling?.getAttribute("action")).toBe("accept");
  });

  it("names the client in the title, whatever the template passes to it", async () => {
    applyBranding({ liquid_template: BEFORE_CONSENT });
    await signIn();

    expect(root().querySelector(".zl-card-title")?.textContent).toBe("Authorize Acme Reports");
  });

  it("leaves the summary where a template places it", async () => {
    applyBranding({
      liquid_template: BEFORE_CONSENT.replace(
        '<div class="tenant-actions">',
        `{% if consent %}
           <aside class="tenant-consent">
             <zl-consent
               client="{{ consent.client.name }}"
               redirect-host="{{ consent.client.redirect_host }}"
               scopes='{{ consent.scopes | consentScopes | json }}'
             ></zl-consent>
           </aside>
         {% endif %}
         <div class="tenant-actions">`,
      ),
    });
    const summary = await signIn();

    expect(root().querySelectorAll("zl-consent")).toHaveLength(1);
    expect(summary.parentElement?.className).toBe("tenant-consent");
    expect(shown(summary, "zitadel-consent-client")).toBe("Acme Reports");
  });
});

describe("the consent step's choice under a project's own template", () => {
  const consent = (attributes: string) => `
    <zl-consent
      client="{{ consent.client.name }}"
      redirect-host="{{ consent.client.redirect_host }}"
      choices='{{ consent.scopes | consentChoices | json }}'
      ${attributes}
    ></zl-consent>`;
  const template = (summaries: string) => `
    <section data-testid="tenant-template">
      {% if consent %}${summaries}{% endif %}
      {% for a in actions %}
        <zl-button
          hierarchy="{% if a.primary %}primary{% else %}secondary{% endif %}"
          type="{% if a.primary %}submit{% else %}button{% endif %}"
          action="{{ a.name }}"
          data-testid="zitadel-action-{{ a.name }}"
          label="{{ a.text_key | t }}"
        ></zl-button>
      {% endfor %}
    </section>`;

  it("keeps every copy of the choice showing one grant, and submits it", async () => {
    applyBranding({
      liquid_template: template(consent('name="scopes"') + consent('name="scopes"')),
    });
    mock.openAuthRequest({ ...REQUEST, scopes: ["user.read", "project.read"] });
    await signIn();
    const [first, second] = Array.from(root().querySelectorAll<ZlConsent>("zl-consent"));

    await tick(second!, "project.read", false);

    expect(first!.formValue).toBe("user.read");
    pressPrimary();
    await vi.waitFor(() => expect(seen()).toContain("verify:accept"));
    expect(acceptedScopes()).toEqual(["user.read"]);
  });

  it("keeps allow in step with a choice the template left unnamed", async () => {
    applyBranding({ liquid_template: template(consent("")) });
    mock.openAuthRequest({ ...REQUEST, scopes: ["user.read", "user.write"] });
    const summary = await signIn();
    const allow = () => root().querySelector('[data-testid="zitadel-action-accept"]')!;
    await vi.waitFor(() => expect(allow().hasAttribute("disabled")).toBe(false));

    await tick(summary, "user.read", false);

    expect(allow().hasAttribute("disabled")).toBe(true);
  });
});

describe("the answer", () => {
  it("is followed only after the handoff bought the session its code is bound to", async () => {
    await signIn();

    pressPrimary();

    await vi.waitFor(() => expect(assign).toHaveBeenCalled());
    const answer = new URL(navigations[0]!.target);
    expect(answer.origin + answer.pathname).toBe("https://reports.acme.example/callback");
    expect(answer.searchParams.get("code")).toBe(MOCK_AUTHORIZATION_CODE);
    expect(answer.searchParams.get("state")).toBe("s");
    expect(answer.searchParams.get("iss")).toBe(ISSUER);
    expect(navigations[0]!.seen).toEqual([...SIGNED_IN, "verify:accept", "exchangeHandoff"]);
  });

  it("names the scopes the person ticked", async () => {
    mock.openAuthRequest({ ...REQUEST, scopes: ["user.read", "user.write", "offline_access"] });
    const summary = await signIn();
    const offline = summary.shadowRoot!.querySelector<HTMLInputElement>(
      '[data-testid="zitadel-consent-scope-offline_access"]',
    )!;
    offline.checked = false;
    offline.dispatchEvent(new Event("change", { bubbles: true }));
    await summary.updateComplete;

    pressPrimary();

    await vi.waitFor(() => expect(seen()).toContain("verify:accept"));
    expect(acceptedScopes()).toEqual(["user.read"]);
  });

  // A client that names no API asks for no API scope: staying connected, or
  // nothing, is all there is to allow.
  it("of a request for no API scope can be allowed, with or without staying connected", async () => {
    mock.openAuthRequest({ ...REQUEST, resource: undefined, scopes: ["offline_access"] });
    const summary = await signIn();
    const allow = () => root().querySelector('[data-testid="zitadel-action-accept"]')!;

    await vi.waitFor(() => expect(allow().hasAttribute("disabled")).toBe(false));
    await tick(summary, "offline_access", false);
    expect(allow().hasAttribute("disabled")).toBe(false);

    pressPrimary();

    await vi.waitFor(() => expect(seen()).toContain("verify:accept"));
    expect(acceptedScopes()).toEqual([]);
  });

  it("is not followed when the exchange fails", async () => {
    const failed = vi.fn();
    element.addEventListener("zitadel-login-error", failed);
    await signIn();
    mock.failNextExchange();

    pressPrimary();

    await vi.waitFor(() => expect(failed).toHaveBeenCalled());
    // Diagnostic for a CI-only flake: on failure, the message shows every request
    // the page sent, each navigation, and each error the page reported.
    const diagnostic = JSON.stringify({
      requests: seen(),
      navigated: navigations.map((navigation) => navigation.target),
      errors: failed.mock.calls.map((call) => call[0]?.detail?.message),
    });
    expect(seen(), diagnostic).toContain("exchangeHandoff");
    expect(assign, diagnostic).not.toHaveBeenCalled();
  });

  it("of a refusal is followed at once: it carries no handoff", async () => {
    await signIn();

    press("deny");

    await vi.waitFor(() => expect(assign).toHaveBeenCalled());
    const refusal = new URL(navigations[0]!.target);
    expect(refusal.searchParams.get("error")).toBe("access_denied");
    expect(refusal.searchParams.get("code")).toBeNull();
    expect(navigations[0]!.seen).toEqual([...SIGNED_IN, "verify:deny"]);
  });

  it("comes at once for a person who is signed in, when the project's own client asks", async () => {
    applySession({ session_id: "sess_1", project_id: "demo-project", user_id: "user_1" });
    mock.openAuthRequest({ ...REQUEST, client: { ...REQUEST.client, first_party: true } });

    await open("/login?auth_request=authreq_1");

    await vi.waitFor(() => expect(assign).toHaveBeenCalled());
    const answer = new URL(navigations[0]!.target);
    expect(answer.searchParams.get("code")).toBe(MOCK_AUTHORIZATION_CODE);
    // The session holds the sign-in already, so there is nothing to exchange.
    expect(navigations[0]!.seen).toEqual(["createSignIn"]);
  });

  it("to the project's own client needs no consent, and still waits for the handoff", async () => {
    mock.openAuthRequest({ ...REQUEST, client: { ...REQUEST.client, first_party: true } });
    await open("/login?auth_request=authreq_1");
    await answerField("email", "alice@example.com");
    await answerField("password", "hunter2");

    await vi.waitFor(() => expect(assign).toHaveBeenCalled());
    expect(root().querySelector("zl-consent")).toBeNull();
    expect(navigations[0]!.seen).toEqual([...SIGNED_IN, "exchangeHandoff"]);
  });
});
