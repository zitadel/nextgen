import { applyBranding, applySession, clearBranding, clearSession } from "@zitadel/api-mock";
import type { Meta, StoryObj } from "@storybook/web-components-vite";
import { html } from "lit";

import "@zitadel/components";

import { accountParameters, failingRead, pendingRead, STORY_IDENTIFIER } from "./account-shared.js";
import { brandingPresets, type BrandingPresetId } from "./branding-presets.js";

const LONG_EMAIL =
  "maximilian.alexander.montgomery-fitzgerald@an-extremely-long-company-name.example";

/**
 * `<zitadel-session>` is the post-sign-in "signed in" card
 * — the companion to `<zitadel-login>` for the "go straight to /login" flow.
 *
 * It fetches the signed-in identity (the user ref's display → identifier
 * chain) from `GET /sessions/me`; here the api-mock seeds that session. The Sign out action calls the real
 * `revokeMySession` endpoint, so the story is excluded from the Storybook test
 * run (`no-test`). Each state overrides that read for its story.
 */
interface SessionArgs {
  branding: BrandingPresetId;
  lang: string;
}

const meta: Meta<SessionArgs> = {
  title: "Orchestrator/Session",
  tags: ["no-test", "autodocs"],
  parameters: { layout: "fullscreen", ...accountParameters() },
  args: { branding: "centered", lang: "" },
  argTypes: {
    branding: {
      control: "select",
      options: Object.keys(brandingPresets),
      description: "Tenant branding applied to the card tokens.",
    },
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
  },
  beforeEach: ({ args }) => {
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
    applyBranding(brandingPresets[args.branding]);
  },
  // The fullscreen story shows the dedicated signed-in route, which opts
  // into the page variant — the element itself now defaults to the
  // content-sized `widget` like `<zitadel-login>`.
  render: ({ lang }) => html`<zitadel-session variant="page" lang=${lang}></zitadel-session>`,
};

export default meta;
type Story = StoryObj<SessionArgs>;

/** Default signed-in card: heading, resolved identifier, and the Sign out action. */
export const SignedIn: Story = {};

/** Same card with split-layout tenant branding tokens. */
export const SplitBranding: Story = { args: { branding: "split" } };

/** The card while the signed-in identity is still being read. */
export const Loading: Story = {
  parameters: accountParameters(pendingRead("*/sessions/me")),
};

/** The card when the server refuses to read the session. */
export const SessionError: Story = {
  parameters: accountParameters(failingRead("*/sessions/me")),
};

/** The card with nobody signed in. */
export const SignedOut: Story = {
  beforeEach: () => {
    clearSession();
  },
};

/** The card with a very long identifier, to check that the text wraps. */
export const LongIdentifier: Story = {
  beforeEach: () => {
    applySession({
      project_id: "storybook",
      user_id: "user_story",
      user: {
        user_id: "user_story",
        identifier: LONG_EMAIL,
        identifier_property: "email",
      },
    });
  },
};

/**
 * The card with its heading and extra controls filled from outside, through the `heading` and
 * `actions` slots, and styled through its `::part()` names.
 */
export const Customization: Story = {
  render: ({ lang }) => html`
    <style>
      zitadel-session::part(heading) {
        letter-spacing: 0.08em;
        text-transform: uppercase;
      }
    </style>
    <zitadel-session variant="page" lang=${lang}>
      <span slot="heading">Your Acme account</span>
      <a slot="actions" href="https://help.example.com">Help centre</a>
    </zitadel-session>
  `,
};
