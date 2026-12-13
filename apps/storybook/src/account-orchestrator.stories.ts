import { applyBranding, applySession, clearBranding, setupMockHandlers } from "@zitadel/api-mock";
import type { Meta, StoryObj } from "@storybook/web-components-vite";
import { html } from "lit";
import { http, HttpResponse } from "msw";

import "@zitadel/components";

import { brandingPresets } from "./branding-presets.js";

const STORY_IDENTIFIER = "qwertz@acme.com";

/**
 * `<zitadel-my-profile>` is the signed-in user's "my profile" page, and `<zitadel-my-details>` is its details tab. It fetches the
 * identity from `GET /sessions/me`; here the api-mock seeds that session. The
 * story reads from the mock, so it is excluded from the Storybook test run
 * (`no-test`).
 */
const meta: Meta = {
  title: "Orchestrator/My Profile",
  tags: ["no-test"],
  parameters: { layout: "fullscreen", msw: { handlers: setupMockHandlers().handlers } },
  beforeEach: () => {
    clearBranding();
    applySession({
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
  parameters: {
    msw: {
      handlers: [
        ...setupMockHandlers().handlers,
        http.get("*/users/me/identity_links", () => {
          return HttpResponse.json({
            identity_links: [
              {
                id: "idl_1",
                connection_id: "google",
                connection_name: "Google",
                email: "jane@example.com",
                created_at: "2026-10-12T14:05:00Z",
              },
            ],
          });
        }),
      ],
    },
  },
  render: ({ variant, theme, lang }) =>
    html`<zitadel-my-accounts variant=${variant} theme=${theme} lang=${lang}></zitadel-my-accounts>`,
};

/** The password element on its own, with a signed-in user who has a password to change. */
export const Password: Story = {
  parameters: {
    msw: {
      handlers: [
        ...setupMockHandlers().handlers,
        http.get("*/users/me/password", () => {
          return HttpResponse.json({
            set_at: "2026-11-01T08:00:00Z",
            enabled: true,
          });
        }),
      ],
    },
  },
  render: ({ variant, theme, lang }) =>
    html`<zitadel-my-password variant=${variant} theme=${theme} lang=${lang}></zitadel-my-password>`,
};

/** The apps element on its own, with the apps the user consented to. */
export const Apps: Story = {
  parameters: {
    msw: {
      handlers: [
        ...setupMockHandlers().handlers,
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
                id: "consent_named",
                client_id: "mail-app",
                client_name: "Mail",
                scopes: ["offline_access", "user.read"],
                declined_scopes: [],
                created_at: "2026-11-20T10:00:00Z",
                updated_at: "2026-11-20T10:00:00Z",
                expires_at: "2027-02-18T10:00:00Z",
              },
            ],
          });
        }),
      ],
    },
  },
  render: ({ variant, theme, lang }) =>
    html`<zitadel-my-apps variant=${variant} theme=${theme} lang=${lang}></zitadel-my-apps>`,
};

/** The passkeys element on its own, with one passkey the user can remove. */
export const Passkeys: Story = {
  parameters: {
    msw: {
      handlers: [
        ...setupMockHandlers().handlers,
        http.get("*/users/me/passkeys", () => {
          return HttpResponse.json({
            passkeys: [
              {
                id: "upk_story",
                name: "Work laptop",
                created_at: "2026-10-12T14:05:00Z",
                last_used_at: "2026-11-02T09:30:00Z",
              },
            ],
          });
        }),
      ],
    },
  },
  render: ({ variant, theme, lang }) =>
    html`<zitadel-my-passkeys variant=${variant} theme=${theme} lang=${lang}></zitadel-my-passkeys>`,
};

/** The deletion element on its own, which asks before deleting the account. */
export const Deletion: Story = {
  render: ({ variant, theme, lang }) =>
    html`<zitadel-my-deletion variant=${variant} theme=${theme} lang=${lang}></zitadel-my-deletion>`,
};
