import { applyBranding, applySession, clearBranding, setupMockHandlers } from "@zitadel/api-mock";
import type { Meta, StoryObj } from "@storybook/web-components-vite";
import { html } from "lit";

import "@zitadel/components";

import { brandingPresets, type BrandingPresetId } from "./branding-presets.js";

const STORY_IDENTIFIER = "qwertz@acme.com";

/**
 * `<zitadel-session>` is the post-sign-in "signed in" card
 * — the companion to `<zitadel-login>` for the "go straight to /login" flow.
 *
 * It fetches the signed-in identity (the user ref's display → identifier
 * chain) from `GET /sessions/me`; here the api-mock seeds that session. The Sign out action calls the real
 * `revokeMySession` endpoint, so the story is excluded from the Storybook test
 * run (`no-test`).
 */
interface SessionArgs {
  branding: BrandingPresetId;
}

const meta: Meta<SessionArgs> = {
  title: "Orchestrator/Session",
  tags: ["no-test"],
  parameters: { layout: "fullscreen", msw: { handlers: setupMockHandlers().handlers } },
  args: { branding: "centered" },
  argTypes: {
    branding: {
      control: "select",
      options: Object.keys(brandingPresets),
      description: "Tenant branding applied to the card tokens.",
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
  render: () => html`<zitadel-session variant="page"></zitadel-session>`,
};

export default meta;
type Story = StoryObj<SessionArgs>;

/** Default signed-in card: heading, resolved identifier, and the Sign out action. */
export const SignedIn: Story = {};

/** Same card with split-layout tenant branding tokens. */
export const SplitBranding: Story = { args: { branding: "split" } };
