import { applyBranding, applySession, clearBranding, setupMockHandlers } from "@zitadel/api-mock";
import type { Meta, StoryObj } from "@storybook/web-components-vite";
import { html } from "lit";
import { http, HttpResponse } from "msw";

import "@zitadel/components";

import { brandingPresets } from "./branding-presets.js";

const STORY_IDENTIFIER = "qwertz@acme.com";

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
];

/**
 * `<zitadel-account>` is the signed-in user's "my account" area. It fetches the
 * identity from `GET /sessions/me`; here the api-mock seeds that session. The
 * story reads from the mock, so it is excluded from the Storybook test run
 * (`no-test`).
 */
const meta: Meta = {
  title: "Orchestrator/Account",
  tags: ["no-test"],
  parameters: {
    layout: "fullscreen",
    msw: { handlers: [...accountHandlers, ...setupMockHandlers().handlers] },
  },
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

/** The account area of a signed-in user, with its navigation. */
export const SignedIn: Story = {};

/** The profile section on its own. */
export const Profile: Story = {
  render: () => html`<zitadel-account variant="page" section="profile"></zitadel-account>`,
};
