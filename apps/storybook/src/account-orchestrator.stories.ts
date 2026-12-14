import { applyBranding, applySession, clearBranding, clearSession } from "@zitadel/api-mock";
import type { Meta, StoryObj } from "@storybook/web-components-vite";
import { html } from "lit";
import { http, HttpResponse } from "msw";

import "@zitadel/components";

import {
  accountParameters,
  clickIn,
  failingRead,
  pendingRead,
  STORY_IDENTIFIER,
  typeDeletionPhrase,
} from "./account-shared.js";
import { brandingPresets } from "./branding-presets.js";

const SIGN_IN_URL = "https://login.example.com/ui/login/loginname";

const LONG_NAME = "Maximilian-Alexander Montgomery-Fitzgerald-Worthington III";

const LONG_EMAIL =
  "maximilian.alexander.montgomery-fitzgerald@an-extremely-long-company-name.example";

interface AccountStoryArgs {
  variant: "page" | "widget";
  theme: string;
  lang: string;
}

/**
 * `<zitadel-my-profile>` is the signed-in user's "my profile" page, and each `<zitadel-my-*>` element is one of its sections, which
 * the stories below also show on their own. It fetches the identity from `GET /sessions/me`; here
 * the api-mock seeds that session. Each story overrides the endpoint it needs, so the loading,
 * error, empty and signed-out states come from the same mock as the loaded one. The story reads
 * from the mock, so it is excluded from the Storybook test run (`no-test`).
 */
const meta: Meta<AccountStoryArgs> = {
  title: "Orchestrator/My Profile",
  tags: ["no-test", "autodocs"],
  parameters: {
    layout: "fullscreen",
    ...accountParameters(),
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
    theme: "light",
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
type Story = StoryObj<AccountStoryArgs>;

const detailsRender = ({ variant, theme, lang }: AccountStoryArgs) =>
  html`<zitadel-my-details variant=${variant} theme=${theme} lang=${lang}></zitadel-my-details>`;

const sessionsRender = ({ variant, theme, lang }: AccountStoryArgs) =>
  html`<zitadel-my-sessions variant=${variant} theme=${theme} lang=${lang}></zitadel-my-sessions>`;

const accountsRender = ({ variant, theme, lang }: AccountStoryArgs) =>
  html`<zitadel-my-accounts variant=${variant} theme=${theme} lang=${lang}></zitadel-my-accounts>`;

const passwordRender = ({ variant, theme, lang }: AccountStoryArgs) =>
  html`<zitadel-my-password variant=${variant} theme=${theme} lang=${lang}></zitadel-my-password>`;

const appsRender = ({ variant, theme, lang }: AccountStoryArgs) =>
  html`<zitadel-my-apps variant=${variant} theme=${theme} lang=${lang}></zitadel-my-apps>`;

const passkeysRender = ({ variant, theme, lang }: AccountStoryArgs) =>
  html`<zitadel-my-passkeys variant=${variant} theme=${theme} lang=${lang}></zitadel-my-passkeys>`;

const deletionRender = ({ variant, theme, lang }: AccountStoryArgs) =>
  html`<zitadel-my-deletion variant=${variant} theme=${theme} lang=${lang}></zitadel-my-deletion>`;

const signedOut = {
  beforeEach: () => {
    clearSession();
  },
};

/** The page with a signed-in user. */
export const SignedIn: Story = {};

/** The page while the user's own data is still being read. */
export const Loading: Story = {
  parameters: accountParameters(pendingRead("*/users/me")),
};

/** The page when the server refuses to read the user's data. */
export const ProfileError: Story = {
  parameters: accountParameters(failingRead("*/users/me")),
};

/** The page with nobody signed in, which shows each section's signed-out message. */
export const SignedOut: Story = signedOut;

/** The page with a very long name and address, to check that the rows wrap. */
export const LongNames: Story = {
  parameters: accountParameters(
    http.get("*/users/me", () => {
      return HttpResponse.json({
        id: "user_story",
        schema: "sch_story",
        attributes: {
          email: LONG_EMAIL,
          givenName: LONG_NAME,
          plan: "pro",
          newsletter: false,
          employeeNumber: "E-1815-0000-0000-0000-0000-0000-0000",
        },
        metadata: {},
      });
    }),
  ),
};

/** The page styled from outside, through the `::part()` names it exports to the page. */
export const Customization: Story = {
  render: ({ variant, theme, lang }) => html`
    <style>
      zitadel-my-profile::part(section-title) {
        letter-spacing: 0.08em;
        text-transform: uppercase;
      }
      zitadel-my-profile::part(item-title) {
        font-weight: 700;
      }
    </style>
    <zitadel-my-profile variant=${variant} theme=${theme} lang=${lang}></zitadel-my-profile>
  `,
};

/** The details element on its own, with the user's own attributes. */
export const Details: Story = {
  render: detailsRender,
};

/** The details element when the user schema has no attribute the user can see. */
export const DetailsEmpty: Story = {
  parameters: accountParameters(
    http.get("*/users/me/schema", () => {
      return HttpResponse.json({ id: "sch_story", schema: { properties: {} }, metadata: {} });
    }),
  ),
  render: detailsRender,
};

/** The details element while the user's attributes are still being read. */
export const DetailsLoading: Story = {
  parameters: accountParameters(pendingRead("*/users/me")),
  render: detailsRender,
};

/** The details element when the server refuses to read the attributes. */
export const DetailsError: Story = {
  parameters: accountParameters(failingRead("*/users/me")),
  render: detailsRender,
};

/** The details element with nobody signed in. */
export const DetailsSignedOut: Story = {
  ...signedOut,
  render: detailsRender,
};

/** The details element with a very long name and address. */
export const DetailsLongNames: Story = {
  parameters: accountParameters(
    http.get("*/users/me", () => {
      return HttpResponse.json({
        id: "user_story",
        schema: "sch_story",
        attributes: { email: LONG_EMAIL, givenName: LONG_NAME },
        metadata: {},
      });
    }),
  ),
  render: detailsRender,
};

/** The sessions element on its own, with the places the user is signed in. */
export const Sessions: Story = {
  render: sessionsRender,
};

/** The sessions element when the user has no session besides this one. */
export const SessionsEmpty: Story = {
  parameters: accountParameters(
    http.get("*/users/me/sessions", () => HttpResponse.json({ sessions: [] })),
  ),
  render: sessionsRender,
};

/** The sessions element while the sessions are still being read. */
export const SessionsLoading: Story = {
  parameters: accountParameters(pendingRead("*/users/me/sessions")),
  render: sessionsRender,
};

/** The sessions element when the server refuses to list the sessions. */
export const SessionsError: Story = {
  parameters: accountParameters(failingRead("*/users/me/sessions")),
  render: sessionsRender,
};

/** The sessions element with nobody signed in. */
export const SessionsSignedOut: Story = {
  ...signedOut,
  render: sessionsRender,
};

/** The sessions element while the visitor is asked to confirm signing out of a session. */
export const SessionsConfirming: Story = {
  render: sessionsRender,
  play: async ({ canvasElement }) => {
    await clickIn(canvasElement, "zitadel-my-sessions", "[data-ask]");
  },
};

/** The accounts element on its own, with the identity provider accounts the user has linked. */
export const Accounts: Story = {
  render: accountsRender,
};

/** The accounts element when no identity provider account is linked. */
export const AccountsEmpty: Story = {
  parameters: accountParameters(
    http.get("*/users/me/identity_links", () => HttpResponse.json({ identity_links: [] })),
  ),
  render: accountsRender,
};

/** The accounts element while the linked accounts are still being read. */
export const AccountsLoading: Story = {
  parameters: accountParameters(pendingRead("*/users/me/identity_links")),
  render: accountsRender,
};

/** The accounts element when the server refuses to list the linked accounts. */
export const AccountsError: Story = {
  parameters: accountParameters(failingRead("*/users/me/identity_links")),
  render: accountsRender,
};

/** The accounts element with nobody signed in. */
export const AccountsSignedOut: Story = {
  ...signedOut,
  render: accountsRender,
};

/** The accounts element while the visitor is asked to confirm unlinking an account. */
export const AccountsConfirming: Story = {
  render: accountsRender,
  play: async ({ canvasElement }) => {
    await clickIn(canvasElement, "zitadel-my-accounts", "[data-ask]");
  },
};

/** The password element on its own, with a signed-in user who has a password to change. */
export const Password: Story = {
  render: passwordRender,
};

/** The password element for a user who has no password yet, so it sets the first one. */
export const PasswordUnset: Story = {
  parameters: accountParameters(
    http.get("*/users/me/password", () => HttpResponse.json({ enabled: true })),
  ),
  render: passwordRender,
};

/** The password element when password sign-in is turned off for the user. */
export const PasswordDisabled: Story = {
  parameters: accountParameters(
    http.get("*/users/me/password", () => HttpResponse.json({ enabled: false })),
  ),
  render: passwordRender,
};

/** The password element while the password state is still being read. */
export const PasswordLoading: Story = {
  parameters: accountParameters(pendingRead("*/users/me/password")),
  render: passwordRender,
};

/** The password element when the server refuses to read the password state. */
export const PasswordError: Story = {
  parameters: accountParameters(failingRead("*/users/me/password")),
  render: passwordRender,
};

/** The password element with nobody signed in. */
export const PasswordSignedOut: Story = {
  ...signedOut,
  render: passwordRender,
};

/** The passkeys element on its own, with the passkeys the user can remove or rename. */
export const Passkeys: Story = {
  render: passkeysRender,
};

/** The passkeys element when the user has no passkey. */
export const PasskeysEmpty: Story = {
  parameters: accountParameters(
    http.get("*/users/me/passkeys", () => HttpResponse.json({ passkeys: [] })),
  ),
  render: passkeysRender,
};

/** The passkeys element while the passkeys are still being read. */
export const PasskeysLoading: Story = {
  parameters: accountParameters(pendingRead("*/users/me/passkeys")),
  render: passkeysRender,
};

/** The passkeys element when the server refuses to list the passkeys. */
export const PasskeysError: Story = {
  parameters: accountParameters(failingRead("*/users/me/passkeys")),
  render: passkeysRender,
};

/** The passkeys element with nobody signed in. */
export const PasskeysSignedOut: Story = {
  ...signedOut,
  render: passkeysRender,
};

/** The passkeys element with the inline form open to rename the first passkey. */
export const PasskeysRename: Story = {
  render: passkeysRender,
  play: async ({ canvasElement }) => {
    await clickIn(canvasElement, "zitadel-my-passkeys", '[data-rename="upk_story"]');
  },
};

/** The passkeys element while the visitor is asked to confirm removing a passkey. */
export const PasskeysConfirming: Story = {
  render: passkeysRender,
  play: async ({ canvasElement }) => {
    await clickIn(canvasElement, "zitadel-my-passkeys", '[data-ask^="remove:"]');
  },
};

/** The apps element on its own, with the apps the user consented to. */
export const Apps: Story = {
  render: appsRender,
};

/** The apps element when the user has consented to no app. */
export const AppsEmpty: Story = {
  parameters: accountParameters(
    http.get("*/users/me/consents", () => HttpResponse.json({ consents: [] })),
  ),
  render: appsRender,
};

/** The apps element while the consents are still being read. */
export const AppsLoading: Story = {
  parameters: accountParameters(pendingRead("*/users/me/consents")),
  render: appsRender,
};

/** The apps element when the server refuses to list the consents. */
export const AppsError: Story = {
  parameters: accountParameters(failingRead("*/users/me/consents")),
  render: appsRender,
};

/** The apps element with nobody signed in. */
export const AppsSignedOut: Story = {
  ...signedOut,
  render: appsRender,
};

/** The apps element while the visitor is asked to confirm revoking an app. */
export const AppsConfirming: Story = {
  render: appsRender,
  play: async ({ canvasElement }) => {
    await clickIn(canvasElement, "zitadel-my-apps", "[data-ask]");
  },
};

/** The deletion element on its own, which asks before deleting the account. */
export const Deletion: Story = {
  render: deletionRender,
};

/** The deletion element with the question open, before the visitor types the phrase. */
export const DeletionConfirming: Story = {
  render: deletionRender,
  play: async ({ canvasElement }) => {
    await clickIn(canvasElement, "zitadel-my-deletion", "[data-ask]");
  },
};

/** The deletion element with the phrase typed, so the confirm button is enabled. */
export const DeletionTypedPhrase: Story = {
  render: deletionRender,
  play: async ({ canvasElement }) => {
    await clickIn(canvasElement, "zitadel-my-deletion", "[data-ask]");
    await typeDeletionPhrase(canvasElement);
  },
};

/**
 * The deletion element after the server refuses the deletion because the visitor must sign in
 * again first. The message links to the sign-in page.
 */
export const DeletionSignInAgain: Story = {
  parameters: accountParameters(
    http.delete("*/users/me", () => {
      return HttpResponse.json({ code: "user.sign_in_required" }, { status: 403 });
    }),
  ),
  render: ({ variant, theme, lang }) => html`
    <zitadel-my-deletion
      variant=${variant}
      theme=${theme}
      lang=${lang}
      sign-in-url=${SIGN_IN_URL}
    ></zitadel-my-deletion>
  `,
  play: async ({ canvasElement }) => {
    await clickIn(canvasElement, "zitadel-my-deletion", "[data-ask]");
    await typeDeletionPhrase(canvasElement);
    await clickIn(canvasElement, "zitadel-my-deletion", "[data-confirm]");
  },
};

/** The deletion element with nobody signed in. */
export const DeletionSignedOut: Story = {
  ...signedOut,
  render: deletionRender,
};
