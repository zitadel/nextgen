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
      ],
    });
  }),
  http.get("*/users/me/identity_links", () => {
    return HttpResponse.json({
      identity_links: [
        { id: "idl_story", connection_id: "google", created_at: "2026-10-12T14:05:00Z" },
      ],
    });
  }),
  http.get("*/users/me/passkeys", () => {
    return HttpResponse.json({
      passkeys: [{ id: "upk_story", name: "Work laptop", created_at: "2026-10-12T14:05:00Z" }],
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

/** The sessions section on its own. */
export const Sessions: Story = {
  render: () => html`<zitadel-account variant="page" section="sessions"></zitadel-account>`,
};

/** The password section on its own. */
export const Password: Story = {
  render: () => html`<zitadel-account variant="page" section="password"></zitadel-account>`,
};

/** The linked accounts section on its own. */
export const LinkedAccounts: Story = {
  render: () => html`<zitadel-account variant="page" section="linked-accounts"></zitadel-account>`,
};

/** The connected apps section on its own. */
export const ConnectedApps: Story = {
  render: () => html`<zitadel-account variant="page" section="connected-apps"></zitadel-account>`,
};

/** The passkeys section on its own. */
export const Passkeys: Story = {
  render: () => html`<zitadel-account variant="page" section="passkeys"></zitadel-account>`,
};

/** The delete account section on its own. */
export const DeleteAccount: Story = {
  render: () => html`<zitadel-account variant="page" section="delete-account"></zitadel-account>`,
};
