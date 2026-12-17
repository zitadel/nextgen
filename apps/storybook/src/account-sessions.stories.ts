import type { Meta, StoryObj } from "@storybook/web-components-vite";
import { http, HttpResponse } from "msw";

import "@zitadel/components";
import { userEvent } from "storybook/test";

import {
  accountBase,
  accountParameters,
  accountRender,
  type AccountStoryArgs,
  drawn,
  shadowOf,
  failingRead,
  pendingRead,
  signedOut,
} from "./account-shared.js";

const meta: Meta<AccountStoryArgs> = {
  ...accountBase,
  tags: ["no-test", "autodocs"],
  title: "Orchestrator/My Profile/Sessions",
  render: accountRender("zitadel-my-sessions"),
};

export default meta;
type Story = StoryObj<AccountStoryArgs>;

/** The sessions element on its own, with the places the user is signed in. */
export const Default: Story = {};

/** The sessions element when the user has no session besides this one. */
export const Empty: Story = {
  parameters: accountParameters(
    http.get("*/users/me/sessions", () => HttpResponse.json({ sessions: [] })),
  ),
};

/** The sessions element while the sessions are still being read. */
export const Loading: Story = {
  parameters: accountParameters(pendingRead("*/users/me/sessions")),
};

/** The sessions element when the server refuses to list the sessions. */
export const Failed: Story = {
  name: "Error",
  parameters: accountParameters(failingRead("*/users/me/sessions")),
};

/** The sessions element with nobody signed in. */
export const SignedOut: Story = {
  name: "Signed out",
  ...signedOut,
};

/** The sessions element while the visitor is asked to confirm signing out of a session. */
export const Confirming: Story = {
  play: async ({ canvasElement }) => {
    const target = await drawn(() => {
      return shadowOf(canvasElement, "zitadel-my-sessions")?.querySelector<HTMLElement>(
        "[data-ask]",
      );
    });
    await userEvent.click(target);
    await drawn(() => {
      return shadowOf(canvasElement, "zitadel-my-sessions")?.querySelector("[data-confirm]");
    });
  },
};
