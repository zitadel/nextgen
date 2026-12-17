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
  title: "Orchestrator/My Profile/Connected apps",
  render: accountRender("zitadel-my-apps"),
};

export default meta;
type Story = StoryObj<AccountStoryArgs>;

/** The apps element on its own, with the apps the user consented to. */
export const Default: Story = {};

/** The apps element when the user has consented to no app. */
export const Empty: Story = {
  parameters: accountParameters(
    http.get("*/users/me/consents", () => HttpResponse.json({ consents: [] })),
  ),
};

/** The apps element while the consents are still being read. */
export const Loading: Story = {
  parameters: accountParameters(pendingRead("*/users/me/consents")),
};

/** The apps element when the server refuses to list the consents. */
export const Failed: Story = {
  name: "Error",
  parameters: accountParameters(failingRead("*/users/me/consents")),
};

/** The apps element with nobody signed in. */
export const SignedOut: Story = {
  name: "Signed out",
  ...signedOut,
};

/** The apps element while the visitor is asked to confirm revoking an app. */
export const Confirming: Story = {
  play: async ({ canvasElement }) => {
    const target = await drawn(() => {
      return shadowOf(canvasElement, "zitadel-my-apps")?.querySelector<HTMLElement>("[data-ask]");
    });
    await userEvent.click(target);
    await drawn(() => {
      return shadowOf(canvasElement, "zitadel-my-apps")?.querySelector("[data-confirm]");
    });
  },
};
