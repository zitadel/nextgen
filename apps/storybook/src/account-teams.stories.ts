import type { Meta, StoryObj } from "@storybook/web-components-vite";
import { http, HttpResponse } from "msw";

import "@zitadel/components";

import {
  accountBase,
  accountParameters,
  accountRender,
  type AccountStoryArgs,
  failingRead,
  pendingRead,
  signedOut,
} from "./account-shared.js";

const meta: Meta<AccountStoryArgs> = {
  ...accountBase,
  tags: ["no-test", "autodocs"],
  title: "Orchestrator/My Profile/Teams",
  render: accountRender("zitadel-my-teams"),
};

export default meta;
type Story = StoryObj<AccountStoryArgs>;

/** The teams element on its own, with the teams the user belongs to. */
export const Default: Story = {
  parameters: accountParameters(
    http.get("*/users/me/teams", () =>
      HttpResponse.json({
        teams: [
          {
            id: "team_platform",
            name: "Platform",
            membership_status: "active",
            personal: false,
            role: "editor",
            created_at: "2026-11-20T10:00:00Z",
            updated_at: "2026-11-20T10:00:00Z",
          },
        ],
      }),
    ),
  ),
};

/** The teams element when the user is in no team. */
export const Empty: Story = {
  parameters: accountParameters(
    http.get("*/users/me/teams", () => HttpResponse.json({ teams: [] })),
  ),
};

/** The teams element while the teams are still being read. */
export const Loading: Story = {
  parameters: accountParameters(pendingRead("*/users/me/teams")),
};

/** The teams element when the server refuses to list the teams. */
export const Failed: Story = {
  name: "Error",
  parameters: accountParameters(failingRead("*/users/me/teams")),
};

/** The teams element with nobody signed in. */
export const SignedOut: Story = {
  name: "Signed out",
  ...signedOut,
};
