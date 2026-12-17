import { applyBranding, applySession, clearBranding, clearSession } from "@zitadel/api-mock";
import type { Meta, StoryObj } from "@storybook/web-components-vite";
import { html } from "lit";

import "@zitadel/components";
import { userEvent } from "storybook/test";

import {
  accountParameters,
  drawn,
  shadowOf,
  failingRead,
  pendingRead,
  STORY_IDENTIFIER,
} from "./account-shared.js";
import { brandingPresets } from "./branding-presets.js";

const LONG_EMAIL =
  "maximilian.alexander.montgomery-fitzgerald@an-extremely-long-company-name.example";

interface LogoutArgs {
  theme: string;
  lang: string;
}

/**
 * `<zitadel-logout>` is the user menu: an avatar button that opens the signed-in user's menu with
 * the account link and the sign-out action. It reads the identity from `GET /sessions/me`; here the
 * api-mock seeds that session, and each story overrides that read for its state. The stories open
 * the menu on play, so they are excluded from the Storybook test run (`no-test`).
 */
const meta: Meta<LogoutArgs> = {
  title: "Orchestrator/Logout",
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
  // The menu opens below its trigger, so the trigger gets room to sit away from the canvas edge.
  decorators: [
    (story) => html`<div style="display: flex; justify-content: center; padding: 96px 96px 360px;">
      ${story()}
    </div>`,
  ],
  args: {
    theme: "",
    lang: "",
  },
  argTypes: {
    lang: {
      control: { type: "select" },
      options: ["", "en", "de", "it"],
      description:
        "Host prop `lang`: the language of the texts. Unset falls back to the browser's language, then the page's.",
      table: {
        category: "Component",
        type: { summary: "string" },
        defaultValue: { summary: "unset" },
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
        "Host prop `theme`: the colour mode of the menu. `unset` defers to the branding's own mode; `light`/`dark` force a side; `auto` follows the visitor's OS.",
      table: {
        category: "Component",
        type: { summary: '"" | "light" | "dark" | "auto"' },
        defaultValue: { summary: "unset" },
      },
    },
  },
  render: ({ theme, lang }) => html`<zitadel-logout theme=${theme} lang=${lang}></zitadel-logout>`,
};

export default meta;
type Story = StoryObj<LogoutArgs>;

/** The user menu closed: the avatar button of the signed-in user. */
export const Closed: Story = {};

/** The user menu open, with the signed-in user at the top and the account and sign-out actions. */
export const Open: Story = {
  play: async ({ canvasElement }) => {
    const target = await drawn(() => {
      return shadowOf(canvasElement, "zitadel-logout")?.querySelector<HTMLElement>(
        '[part="trigger"]',
      );
    });
    await userEvent.click(target);
    await drawn(() => {
      return shadowOf(canvasElement, "zitadel-logout")?.querySelector('[part="sign-out"]');
    });
  },
};

/** The user menu while the signed-in identity is still being read. */
export const Loading: Story = {
  parameters: accountParameters(pendingRead("*/sessions/me")),
};

/** The user menu when the server refuses to read the session. */
export const MenuError: Story = {
  parameters: accountParameters(failingRead("*/sessions/me")),
};

/** The user menu with nobody signed in, which shows nothing. */
export const SignedOut: Story = {
  beforeEach: () => {
    clearSession();
  },
};

/** The user menu open with a very long identifier, to check that the menu wraps. */
export const LongIdentifier: Story = {
  beforeEach: () => {
    applySession({
      session_id: "sess_story",
      project_id: "storybook",
      user_id: "user_story",
      user: {
        user_id: "user_story",
        identifier: LONG_EMAIL,
        identifier_property: "email",
      },
    });
  },
  play: async ({ canvasElement }) => {
    const target = await drawn(() => {
      return shadowOf(canvasElement, "zitadel-logout")?.querySelector<HTMLElement>(
        '[part="trigger"]',
      );
    });
    await userEvent.click(target);
    await drawn(() => {
      return shadowOf(canvasElement, "zitadel-logout")?.querySelector('[part="sign-out"]');
    });
  },
};

/**
 * The user menu styled and filled from outside: a custom heading and extra actions in its slots,
 * and its `::part()` names for the trigger and the sign-out button.
 */
export const Customization: Story = {
  parameters: { layout: "fullscreen" },
  render: ({ theme, lang }) => html`
    <style>
      zitadel-logout::part(trigger) {
        border-radius: 999px;
      }
      zitadel-logout::part(sign-out) {
        font-weight: 700;
      }
    </style>
    <zitadel-logout theme=${theme} lang=${lang}>
      <span slot="heading">Signed in to Acme</span>
      <a slot="actions" href="https://help.example.com">Help centre</a>
    </zitadel-logout>
  `,
  play: async ({ canvasElement }) => {
    const target = await drawn(() => {
      return shadowOf(canvasElement, "zitadel-logout")?.querySelector<HTMLElement>(
        '[part="trigger"]',
      );
    });
    await userEvent.click(target);
    await drawn(() => {
      return shadowOf(canvasElement, "zitadel-logout")?.querySelector('[part="sign-out"]');
    });
  },
};
