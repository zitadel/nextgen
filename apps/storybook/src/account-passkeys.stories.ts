import type { Meta, StoryObj } from "@storybook/web-components-vite";
import { http, HttpResponse } from "msw";

import "@zitadel/components";

import {
  accountBase,
  accountParameters,
  accountRender,
  type AccountStoryArgs,
  clickIn,
  failingRead,
  pendingRead,
  signedOut,
  stubPasskeyRegistration,
  submitIn,
} from "./account-shared.js";

const meta: Meta<AccountStoryArgs> = {
  ...accountBase,
  tags: ["no-test", "autodocs"],
  title: "Orchestrator/My Profile/Passkeys",
  render: accountRender("zitadel-my-passkeys"),
};

export default meta;
type Story = StoryObj<AccountStoryArgs>;

/** The passkeys element on its own, with the passkeys the user can remove or rename. */
export const Default: Story = {};

/** The passkeys element when the user has no passkey. */
export const Empty: Story = {
  parameters: accountParameters(
    http.get("*/users/me/passkeys", () => HttpResponse.json({ passkeys: [] })),
  ),
};

/** The passkeys element while the passkeys are still being read. */
export const Loading: Story = {
  parameters: accountParameters(pendingRead("*/users/me/passkeys")),
};

/** The passkeys element when the server refuses to list the passkeys. */
export const Failed: Story = {
  name: "Error",
  parameters: accountParameters(failingRead("*/users/me/passkeys")),
};

/** The passkeys element with nobody signed in. */
export const SignedOut: Story = {
  name: "Signed out",
  ...signedOut,
};

/** The passkeys element with the inline form open to rename the first passkey. */
export const Renaming: Story = {
  play: async ({ canvasElement }) => {
    await clickIn(canvasElement, "zitadel-my-passkeys", '[data-rename="upk_story"]');
  },
};

/** The passkeys element while the visitor is asked to confirm removing a passkey. */
export const Confirming: Story = {
  play: async ({ canvasElement }) => {
    await clickIn(canvasElement, "zitadel-my-passkeys", '[data-ask="upk_story"]');
  },
};

/** The passkeys element after the visitor adds a passkey; the browser prompt is stubbed. */
export const Added: Story = {
  name: "Added",
  beforeEach: () => {
    return stubPasskeyRegistration();
  },
  play: async ({ canvasElement }) => {
    await submitIn(canvasElement, "zitadel-my-passkeys", "[data-add-form]");
  },
};
