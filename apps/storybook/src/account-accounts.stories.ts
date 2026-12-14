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
  title: "Orchestrator/My Profile/Accounts",
  render: accountRender("zitadel-my-accounts"),
};

export default meta;
type Story = StoryObj<AccountStoryArgs>;

/** The accounts element on its own, with the identity provider accounts the user has linked. */
export const Default: Story = {};

/** The accounts element when no identity provider account is linked. */
export const Empty: Story = {
  parameters: accountParameters(
    http.get("*/users/me/identity_links", () => HttpResponse.json({ identity_links: [] })),
  ),
};

/** The accounts element while the linked accounts are still being read. */
export const Loading: Story = {
  parameters: accountParameters(pendingRead("*/users/me/identity_links")),
};

/** The accounts element when the server refuses to list the linked accounts. */
export const Failed: Story = {
  name: "Error",
  parameters: accountParameters(failingRead("*/users/me/identity_links")),
};

/** The accounts element with nobody signed in. */
export const SignedOut: Story = {
  name: "Signed out",
  ...signedOut,
};

/** The accounts element while the visitor is asked to confirm unlinking an account. */
export const Confirming: Story = {
  play: async ({ canvasElement }) => {
    const target = await drawn(() => {
      return shadowOf(canvasElement, "zitadel-my-accounts")?.querySelector<HTMLElement>(
        "[data-ask]",
      );
    });
    await userEvent.click(target);
    await drawn(() => {
      return shadowOf(canvasElement, "zitadel-my-accounts")?.querySelector("[data-confirm]");
    });
  },
};
