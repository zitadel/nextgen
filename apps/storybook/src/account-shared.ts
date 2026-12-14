import {
  applyBranding,
  applySession,
  clearBranding,
  clearSession,
  setupMockHandlers,
} from "@zitadel/api-mock";
import type { Meta } from "@storybook/web-components-vite";
import { withActions } from "storybook/actions/decorator";
import { html as staticHtml, unsafeStatic } from "lit/static-html.js";
import { delay, http, HttpResponse, type HttpHandler } from "msw";

import { brandingPresets } from "./branding-presets.js";
import { waitFor } from "./orchestrator-shared.js";

export const SIGN_IN_URL = "https://login.example.com/ui/login/loginname";

export const LONG_NAME = "Maximilian-Alexander Montgomery-Fitzgerald-Worthington III";

export const LONG_EMAIL =
  "maximilian.alexander.montgomery-fitzgerald@an-extremely-long-company-name.example";

/** The events the account elements emit to the page; logged in the Actions panel. */
export const ACCOUNT_EVENTS = [
  "zitadel-profile-update",
  "zitadel-signout",
  "zitadel-session-error",
] as const;

export interface AccountStoryArgs {
  variant: "page" | "widget";
  theme: string;
  lang: string;
}

/** The signed-in user's identifier, shared by every account story. */
export const STORY_IDENTIFIER = "qwertz@acme.com";

/**
 * One entry of the signed-in user's session list.
 *
 * @param id - The session's id.
 * @param userAgent - The browser the session runs in.
 * @param ip - The address the session signed in from.
 * @returns The session as the sessions endpoint lists it.
 */
export function storySession(id: string, userAgent: string, ip: string) {
  return {
    session_id: id,
    project_id: "storybook",
    state: "active",
    factors: [],
    user_agent: { user_agent: userAgent, ip },
    created_at: "2026-12-01T09:30:00Z",
    expires_at: "2027-01-01T09:30:00Z",
  };
}

/**
 * A read that never answers, so the section stays in its loading state.
 *
 * @param path - The endpoint to hold, as an msw path.
 * @returns The handler that waits forever.
 */
export function pendingRead(path: string): HttpHandler {
  return http.get(path, async () => {
    await delay("infinite");
    return HttpResponse.json({});
  });
}

/**
 * A read the server refuses with a 500, so the section shows its error state.
 *
 * @param path - The endpoint to refuse, as an msw path.
 * @returns The handler that answers 500.
 */
export function failingRead(path: string): HttpHandler {
  return http.get(path, () => {
    return HttpResponse.json({ code: "internal" }, { status: 500 });
  });
}

interface AccountData {
  attributes: Record<string, unknown>;
  consents: Record<string, unknown>[];
  identityLinks: Record<string, unknown>[];
  passkeys: { id: string; name: string; created_at: string }[];
  sessions: ReturnType<typeof storySession>[];
  passwordSetAt: string | undefined;
}

/**
 * The account the reads return at the start of every story. Writes change it in memory, so a
 * save, rename or removal shows on screen the way it would against the server.
 *
 * @returns A new copy of the seeded account.
 */
function seedAccount(): AccountData {
  return {
    attributes: {
      email: STORY_IDENTIFIER,
      givenName: "Ada",
      plan: "free",
      newsletter: true,
      employeeNumber: "E-1815",
    },
    consents: [
      {
        id: "consent_story",
        client_id: "https://notes.example.com/client.json",
        scopes: ["openid", "profile", "user.read"],
        declined_scopes: [],
        created_at: "2026-11-20T10:00:00Z",
        updated_at: "2026-11-20T10:00:00Z",
        expires_at: "2027-02-18T10:00:00Z",
      },
      {
        id: "consent_story_calendar",
        client_id: "https://calendar.example.com/client.json",
        scopes: ["openid", "email"],
        declined_scopes: [],
        created_at: "2026-11-28T16:40:00Z",
        updated_at: "2026-11-28T16:40:00Z",
        expires_at: "2027-02-26T16:40:00Z",
      },
    ],
    identityLinks: [
      { id: "idl_story", connection_id: "google", created_at: "2026-10-12T14:05:00Z" },
      { id: "idl_story_github", connection_id: "github", created_at: "2026-11-02T09:12:00Z" },
    ],
    passkeys: [
      { id: "upk_story", name: "Work laptop", created_at: "2026-10-12T14:05:00Z" },
      { id: "upk_story_phone", name: "Personal phone", created_at: "2026-11-15T07:48:00Z" },
    ],
    sessions: [
      storySession("sess_story", "Mozilla/5.0 (Macintosh) Firefox/140.0", "203.0.113.7"),
      storySession("sess_phone", "Mozilla/5.0 (iPhone) Safari/605.1.15", "198.51.100.23"),
    ],
    passwordSetAt: "2026-11-01T08:00:00Z",
  };
}

let account = seedAccount();

/**
 * Restores the seeded account. Each story load calls it from the shared meta, so a write in one
 * story never shows in the next.
 */
export function resetAccount(): void {
  account = seedAccount();
}

function userResponse() {
  return { id: "user_story", schema: "sch_story", attributes: account.attributes, metadata: {} };
}

/** The account endpoints the sections read and write, which the api-mock does not serve itself. */
export const accountHandlers: HttpHandler[] = [
  http.get("*/users/me/schema", () => {
    return HttpResponse.json({
      id: "sch_story",
      schema: {
        required: ["email"],
        properties: {
          email: { type: "string", format: "email" },
          givenName: { type: "string" },
          plan: { type: "string", enum: ["free", "pro"] },
          newsletter: { type: "boolean" },
          employeeNumber: { type: "string", readOnly: true },
        },
      },
      metadata: {},
    });
  }),
  http.get("*/users/me", () => {
    return HttpResponse.json(userResponse());
  }),
  http.patch("*/users/me", async ({ request }) => {
    const body = (await request.json()) as { attributes?: Record<string, unknown> };
    account.attributes = { ...account.attributes, ...body.attributes };
    return HttpResponse.json(userResponse());
  }),
  http.delete("*/users/me", () => {
    return new HttpResponse(null, { status: 204 });
  }),
  http.get("*/users/me/consents", () => {
    return HttpResponse.json({ consents: account.consents });
  }),
  http.delete("*/users/me/consents", () => {
    account.consents = [];
    return new HttpResponse(null, { status: 204 });
  }),
  http.delete("*/users/me/consents/:id", ({ params }) => {
    account.consents = account.consents.filter((consent) => consent.id !== params.id);
    return new HttpResponse(null, { status: 204 });
  }),
  http.get("*/users/me/identity_links", () => {
    return HttpResponse.json({ identity_links: account.identityLinks });
  }),
  http.delete("*/users/me/identity_links/:id", ({ params }) => {
    account.identityLinks = account.identityLinks.filter((link) => link.id !== params.id);
    return new HttpResponse(null, { status: 204 });
  }),
  http.get("*/users/me/passkeys", () => {
    return HttpResponse.json({ passkeys: account.passkeys });
  }),
  http.patch("*/users/me/passkeys/:id", async ({ params, request }) => {
    const body = (await request.json()) as { name: string };
    account.passkeys = account.passkeys.map((passkey) =>
      passkey.id === params.id ? { ...passkey, name: body.name } : passkey,
    );
    return new HttpResponse(null, { status: 204 });
  }),
  http.post("*/users/me/passkeys/registrations", () => {
    return HttpResponse.json(
      {
        registration_id: "pkr_story",
        options: {
          challenge: "c3RvcnktY2hhbGxlbmdl",
          rp: { name: "Storybook", id: "localhost" },
          user: { id: "dXNlcl9zdG9yeQ", name: STORY_IDENTIFIER, displayName: "Ada" },
          pubKeyCredParams: [{ type: "public-key", alg: -7 }],
          timeout: 60000,
        },
      },
      { status: 201 },
    );
  }),
  http.post("*/users/me/passkeys/registrations/:id", async ({ request }) => {
    const body = (await request.json()) as { name?: string };
    account.passkeys = [
      ...account.passkeys,
      {
        id: "upk_story_added",
        name: body.name || "Passkey",
        created_at: new Date().toISOString(),
      },
    ];
    return HttpResponse.json({ id: "upk_story_added" });
  }),
  http.delete("*/users/me/passkeys/:id", ({ params }) => {
    account.passkeys = account.passkeys.filter((passkey) => passkey.id !== params.id);
    return new HttpResponse(null, { status: 204 });
  }),
  http.get("*/users/me/password", () => {
    return HttpResponse.json({ set_at: account.passwordSetAt, enabled: true });
  }),
  http.put("*/users/me/password", () => {
    account.passwordSetAt = new Date().toISOString();
    return new HttpResponse(null, { status: 204 });
  }),
  http.get("*/users/me/sessions", () => {
    return HttpResponse.json({ sessions: account.sessions });
  }),
  http.delete("*/sessions/:id", ({ params }) => {
    if (params.id === "me") {
      return undefined;
    }
    account.sessions = account.sessions.filter((session) => session.session_id !== params.id);
    return new HttpResponse(null, { status: 204 });
  }),
];

/**
 * Stubs `navigator.credentials.create` for one story, so a passkey registration completes with a
 * credential the fake server accepts. The gallery has no authenticator to answer the prompt.
 *
 * @returns The teardown that puts the browser's own `navigator.credentials` back.
 */
export function stubPasskeyRegistration(): () => void {
  const original = Object.getOwnPropertyDescriptor(navigator, "credentials");
  const credential = {
    id: "cred_story",
    rawId: new Uint8Array([1, 2, 3]).buffer,
    type: "public-key",
    response: {
      clientDataJSON: new Uint8Array([4, 5]).buffer,
      attestationObject: new Uint8Array([6, 7]).buffer,
    },
  };
  Object.defineProperty(navigator, "credentials", {
    configurable: true,
    value: { create: async () => credential, get: async () => null },
  });
  return () => {
    if (original) {
      Object.defineProperty(navigator, "credentials", original);
    } else {
      delete (navigator as unknown as Record<string, unknown>).credentials;
    }
  };
}

/**
 * The `parameters` of a mock-backed account story: the given overrides first, so they win over the
 * default account endpoints and the api-mock.
 *
 * @param overrides - The handlers that replace one endpoint for this story.
 * @returns The `parameters` object with the `msw` handlers in order.
 */
export function accountParameters(...overrides: HttpHandler[]) {
  return {
    msw: { handlers: [...overrides, ...accountHandlers, ...setupMockHandlers().handlers] },
  };
}

/**
 * Clicks an element inside the shadow root of an account element, once it is drawn.
 *
 * @param canvasElement - The story's root element.
 * @param host - The tag of the account element that holds the target.
 * @param selector - The selector of the target inside that element's shadow root.
 * @returns A promise that resolves once the click is dispatched.
 * @throws {Error} When the target is not drawn within the wait limit.
 */
export async function clickIn(
  canvasElement: HTMLElement,
  host: string,
  selector: string,
): Promise<void> {
  const target = await waitFor(() => {
    return canvasElement.querySelector(host)?.shadowRoot?.querySelector<HTMLElement>(selector);
  });
  target.click();
}

/**
 * Submits the form of an account element, once it is drawn, as the visitor pressing its button.
 *
 * @param canvasElement - The story's root element.
 * @param host - The tag of the account element that holds the form.
 * @param selector - The selector of the form inside that element's shadow root.
 * @returns A promise that resolves once the submit is dispatched.
 * @throws {Error} When the form is not drawn within the wait limit.
 */
export async function submitIn(
  canvasElement: HTMLElement,
  host: string,
  selector: string,
): Promise<void> {
  const form = await waitFor(() => {
    return canvasElement.querySelector(host)?.shadowRoot?.querySelector<HTMLFormElement>(selector);
  });
  form.requestSubmit();
}

/**
 * Types the deletion phrase into the confirmation field of `<zitadel-my-deletion>`, reading the
 * phrase from the field's label so the story works in every language.
 *
 * @param canvasElement - The story's root element.
 * @returns A promise that resolves once the phrase is typed.
 * @throws {Error} When the confirmation field is not drawn within the wait limit.
 */
export async function typeDeletionPhrase(canvasElement: HTMLElement): Promise<void> {
  const field = await waitFor(() => {
    return canvasElement
      .querySelector("zitadel-my-deletion")
      ?.shadowRoot?.querySelector<HTMLElement>("[data-phrase]");
  });
  const phrase = /["„](.+?)["“]/.exec(field.getAttribute("label") ?? "")?.[1] ?? "";
  const input = await waitFor(() => field.shadowRoot?.querySelector<HTMLInputElement>("input"));
  input.value = phrase;
  input.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
  input.dispatchEvent(new Event("change", { bubbles: true, composed: true }));
}

const accountArgTypes: Meta<AccountStoryArgs>["argTypes"] = {
  lang: {
    control: { type: "select" },
    options: ["", "en", "de", "it"],
    description:
      "Host prop `lang`: the language of the texts and dates. Unset falls back to the browser's language, then the page's.",
    table: {
      category: "Component",
      type: { summary: "string" },
      defaultValue: { summary: "unset" },
    },
  },
  variant: {
    control: {
      type: "inline-radio",
      labels: { page: "page (full-page)", widget: "widget (embedded)" },
    },
    options: ["page", "widget"],
    description:
      "Host prop `variant`: how the element fills its container. `page` = fills its box and paints its own background (a full-page login; default theme `dark`). `widget` = shrinks to its content and stays transparent, to embed inside your own page (default theme `auto`).",
    table: {
      category: "Component",
      type: { summary: '"page" | "widget"' },
      defaultValue: { summary: "page" },
    },
  },
  theme: {
    control: {
      type: "select",
      labels: {
        "": "unset (defer to branding)",
        light: "light",
        dark: "dark",
        auto: "auto (follow OS)",
      },
    },
    options: ["", "light", "dark", "auto"],
    description:
      "Host prop `theme`: the embedding page's colour-mode preference. `unset` defers to the branding's own mode; `light`/`dark` force a side; `auto` follows the visitor's OS. Takes precedence over the branding's mode — EXCEPT a branding that publishes only one side forces that side and ignores this (e.g. `dark`, `light-only`).",
    table: {
      category: "Component",
      type: { summary: '"" | "light" | "dark" | "auto"' },
      defaultValue: { summary: "unset" },
    },
  },
};

/** The page with nobody signed in, which shows each section's signed-out message. */
export const signedOut = {
  beforeEach: () => {
    clearSession();
  },
};

/**
 * The meta every account section spreads in: the signed-in user's session and branding, the host
 * controls, the event log, and the msw handlers. Each section file adds only its `title` and `render`.
 * Storybook indexes a meta statically, so the section files spell out the object rather than
 * calling a factory.
 */
export const accountBase: Meta<AccountStoryArgs> = {
  decorators: [withActions],
  parameters: {
    layout: "fullscreen",
    actions: { handles: [...ACCOUNT_EVENTS] },
    ...accountParameters(),
  },
  beforeEach: () => {
    resetAccount();
    clearBranding();
    applySession({
      session_id: "sess_story",
      project_id: "storybook",
      user_id: "user_story",
      user: {
        user_id: "user_story",
        identifier: STORY_IDENTIFIER,
        identifier_property: "email",
      },
    });
    applyBranding(brandingPresets.centered);
  },
  args: {
    variant: "page",
    theme: "light",
    lang: "",
  },
  argTypes: accountArgTypes,
};

/**
 * The render of one account element with the host controls, which every section shares.
 *
 * @param tag - The custom element's tag name.
 * @returns The render function for the element.
 */
export function accountRender(tag: string): Meta<AccountStoryArgs>["render"] {
  return ({ variant, theme, lang }: AccountStoryArgs) =>
    staticHtml`<${unsafeStatic(tag)} variant=${variant} theme=${theme} lang=${lang}></${unsafeStatic(tag)}>`;
}
