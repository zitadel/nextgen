import { applyBranding, applySession, clearBranding, setupMockHandlers } from "@zitadel/api-mock";
import type { Meta, StoryObj } from "@storybook/web-components-vite";
import { html } from "lit";

import "@zitadel/components";

import { brandingPresets } from "./branding-presets.js";

const STORY_IDENTIFIER = "qwertz@acme.com";

/**
 * `<zitadel-account>` is the signed-in user's "my account" area. It fetches the
 * identity from `GET /sessions/me`; here the api-mock seeds that session. The
 * story reads from the mock, so it is excluded from the Storybook test run
 * (`no-test`).
 */
const meta: Meta = {
  title: "Orchestrator/Account",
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
  render: () => html`<zitadel-account variant="page"></zitadel-account>`,
};

export default meta;
type Story = StoryObj;

/** The shell for a signed-in user. */
export const SignedIn: Story = {};
