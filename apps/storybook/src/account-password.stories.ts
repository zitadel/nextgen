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
  title: "Orchestrator/My Profile/Password",
  render: accountRender("zitadel-my-password"),
};

export default meta;
type Story = StoryObj<AccountStoryArgs>;

/** The password element on its own, with a signed-in user who has a password to change. */
export const Default: Story = {};

/** The password element for a user who has no password yet, so it sets the first one. */
export const NotSet: Story = {
  name: "Not set",
  parameters: accountParameters(
    http.get("*/users/me/password", () => HttpResponse.json({ enabled: true })),
  ),
};

/** The password element when password sign-in is turned off for the user. */
export const Disabled: Story = {
  parameters: accountParameters(
    http.get("*/users/me/password", () => HttpResponse.json({ enabled: false })),
  ),
};

/** The password element while the password state is still being read. */
export const Loading: Story = {
  parameters: accountParameters(pendingRead("*/users/me/password")),
};

/** The password element when the server refuses to read the password state. */
export const Failed: Story = {
  name: "Error",
  parameters: accountParameters(failingRead("*/users/me/password")),
};

/** The password element with nobody signed in. */
export const SignedOut: Story = {
  name: "Signed out",
  ...signedOut,
};
