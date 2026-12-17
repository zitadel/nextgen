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
  stubPasskeyRegistration,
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
    const rename = await drawn(() => {
      return shadowOf(canvasElement, "zitadel-my-passkeys")?.querySelector<HTMLElement>(
        '[data-rename="upk_story"]',
      );
    });
    await userEvent.click(rename);
    await drawn(() => {
      return shadowOf(canvasElement, "zitadel-my-passkeys")?.querySelector("[data-rename-cancel]");
    });
  },
};

/** The passkeys element while the visitor is asked to confirm removing a passkey. */
export const Confirming: Story = {
  play: async ({ canvasElement }) => {
    const ask = await drawn(() => {
      return shadowOf(canvasElement, "zitadel-my-passkeys")?.querySelector<HTMLElement>(
        '[data-ask="upk_story"]',
      );
    });
    await userEvent.click(ask);
    await drawn(() => {
      return shadowOf(canvasElement, "zitadel-my-passkeys")?.querySelector("[data-confirm]");
    });
  },
};

/** The passkeys element after the visitor adds a passkey; the browser prompt is stubbed. */
export const Added: Story = {
  name: "Added",
  beforeEach: () => {
    return stubPasskeyRegistration();
  },
  play: async ({ canvasElement, step }) => {
    await step("Add a passkey", async () => {
      const add = await drawn(() => {
        return shadowOf(canvasElement, "zitadel-my-passkeys")?.querySelector<HTMLElement>(
          "[data-add]",
        );
      });
      await userEvent.click(add);
    });
    await step("List the new passkey", async () => {
      await drawn(() => {
        return shadowOf(canvasElement, "zitadel-my-passkeys")?.querySelector(
          '[data-passkey="upk_story_added"]',
        );
      });
    });
  },
};
