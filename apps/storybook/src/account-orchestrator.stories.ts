import { applyBranding, applySession, clearBranding, setupMockHandlers } from "@zitadel/api-mock";
import type { Meta, StoryObj } from "@storybook/web-components-vite";
import { html } from "lit";
import { http, HttpResponse } from "msw";

import "@zitadel/components";

import { brandingPresets } from "./branding-presets.js";

const STORY_IDENTIFIER = "qwertz@acme.com";

/** One entry of the signed-in user's session list. */
function storySession(id: string, userAgent: string, ip: string) {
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

/** The account endpoints the sections read, which the api-mock does not serve itself. */
const accountHandlers = [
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
    return HttpResponse.json({
      id: "user_story",
      schema: "sch_story",
      attributes: {
        email: STORY_IDENTIFIER,
        givenName: "Ada",
        plan: "free",
        newsletter: true,
        employeeNumber: "E-1815",
      },
      metadata: {},
    });
  }),
  http.get("*/users/me/consents", () => {
    return HttpResponse.json({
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
    });
  }),
  http.get("*/users/me/identity_links", () => {
    return HttpResponse.json({
      identity_links: [
        { id: "idl_story", connection_id: "google", created_at: "2026-10-12T14:05:00Z" },
        { id: "idl_story_github", connection_id: "github", created_at: "2026-11-02T09:12:00Z" },
      ],
    });
  }),
  http.get("*/users/me/passkeys", () => {
    return HttpResponse.json({
      passkeys: [
        { id: "upk_story", name: "Work laptop", created_at: "2026-10-12T14:05:00Z" },
        { id: "upk_story_phone", name: "Personal phone", created_at: "2026-11-15T07:48:00Z" },
      ],
    });
  }),
  http.get("*/users/me/password", () => {
    return HttpResponse.json({ set_at: "2026-11-01T08:00:00Z" });
  }),
  http.get("*/users/me/sessions", () => {
    return HttpResponse.json({
      sessions: [
        storySession("sess_story", "Mozilla/5.0 (Macintosh) Firefox/140.0", "203.0.113.7"),
        storySession("sess_phone", "Mozilla/5.0 (iPhone) Safari/605.1.15", "198.51.100.23"),
      ],
    });
  }),
  http.patch("*/users/me", () => {
    return HttpResponse.json({
      id: "user_story",
      schema: "sch_story",
      attributes: {},
      metadata: {},
    });
  }),
  http.put("*/users/me/password", () => {
    return new HttpResponse(null, { status: 204 });
  }),
  http.delete("*/sessions/sess_phone", () => {
    return new HttpResponse(null, { status: 204 });
  }),
  http.delete("*/users/me/identity_links/:id", () => {
    return new HttpResponse(null, { status: 204 });
  }),
  http.delete("*/users/me/consents", () => {
    return new HttpResponse(null, { status: 204 });
  }),
  http.delete("*/users/me/consents/:id", () => {
    return new HttpResponse(null, { status: 204 });
  }),
  http.delete("*/users/me/passkeys/:id", () => {
    return new HttpResponse(null, { status: 204 });
  }),
  http.delete("*/users/me", () => {
    return new HttpResponse(null, { status: 204 });
  }),
];

/**
 * `<zitadel-my-profile>` is the signed-in user's "my profile" page, and `<zitadel-my-details>` is its details tab. It fetches the
 * identity from `GET /sessions/me`; here the api-mock seeds that session. The
 * story reads from the mock, so it is excluded from the Storybook test run
 * (`no-test`).
 */
const meta: Meta = {
  title: "Orchestrator/My Profile",
  tags: ["no-test"],
  parameters: {
    layout: "fullscreen",
    msw: { handlers: [...accountHandlers, ...setupMockHandlers().handlers] },
  },
  beforeEach: () => {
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
    theme: "",
    lang: "",
  },
  argTypes: {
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
  },
  render: ({ variant, theme, lang }) =>
    html`<zitadel-my-profile variant=${variant} theme=${theme} lang=${lang}></zitadel-my-profile>`,
};

export default meta;
type Story = StoryObj;

/** The page with a signed-in user. */
export const SignedIn: Story = {};

/** The details element on its own, with the user's own attributes. */
export const Details: Story = {
  render: ({ variant, theme, lang }) =>
    html`<zitadel-my-details variant=${variant} theme=${theme} lang=${lang}></zitadel-my-details>`,
};

/** The sessions element on its own, with the places the user is signed in. */
export const Sessions: Story = {
  render: ({ variant, theme, lang }) =>
    html`<zitadel-my-sessions variant=${variant} theme=${theme} lang=${lang}></zitadel-my-sessions>`,
};

/** The accounts element on its own, with the identity provider accounts the user has linked. */
export const Accounts: Story = {
  render: ({ variant, theme, lang }) =>
    html`<zitadel-my-accounts variant=${variant} theme=${theme} lang=${lang}></zitadel-my-accounts>`,
};

/** The password element on its own, with a signed-in user who has a password to change. */
export const Password: Story = {
  render: ({ variant, theme, lang }) =>
    html`<zitadel-my-password variant=${variant} theme=${theme} lang=${lang}></zitadel-my-password>`,
};

/** The apps element on its own, with the apps the user consented to. */
export const Apps: Story = {
  render: ({ variant, theme, lang }) =>
    html`<zitadel-my-apps variant=${variant} theme=${theme} lang=${lang}></zitadel-my-apps>`,
};

/** The passkeys element on its own, with one passkey the user can remove. */
export const Passkeys: Story = {
  render: ({ variant, theme, lang }) =>
    html`<zitadel-my-passkeys variant=${variant} theme=${theme} lang=${lang}></zitadel-my-passkeys>`,
};

/** The deletion element on its own, which asks before deleting the account. */
export const Deletion: Story = {
  render: ({ variant, theme, lang }) =>
    html`<zitadel-my-deletion variant=${variant} theme=${theme} lang=${lang}></zitadel-my-deletion>`,
};
