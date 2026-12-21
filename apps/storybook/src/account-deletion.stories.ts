import type { Meta, StoryObj } from "@storybook/web-components-vite";
import { html } from "lit";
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
  signedOut,
  SIGN_IN_URL,
} from "./account-shared.js";

const meta: Meta<AccountStoryArgs> = {
  ...accountBase,
  tags: ["no-test", "autodocs"],
  title: "Orchestrator/My Profile/Delete account",
  render: accountRender("zitadel-my-deletion"),
};

export default meta;
type Story = StoryObj<AccountStoryArgs>;

/** The deletion element on its own, which asks before deleting the account. */
export const Default: Story = {};

/** The deletion element with the question open, before the visitor types the phrase. */
export const Confirming: Story = {
  play: async ({ canvasElement }) => {
    const ask = await drawn(() => {
      return shadowOf(canvasElement, "zitadel-my-deletion")?.querySelector<HTMLElement>(
        "[data-ask]",
      );
    });
    await userEvent.click(ask);
    await drawn(() => {
      return shadowOf(canvasElement, "zitadel-my-deletion")?.querySelector("[data-phrase]");
    });
  },
};

/** The deletion element with the phrase typed, so the confirm button is enabled. */
export const TypedPhrase: Story = {
  name: "Typed phrase",
  play: async ({ canvasElement, step }) => {
    await step("Ask before deleting", async () => {
      const ask = await drawn(() => {
        return shadowOf(canvasElement, "zitadel-my-deletion")?.querySelector<HTMLElement>(
          "[data-ask]",
        );
      });
      await userEvent.click(ask);
    });
    await step("Type the phrase", async () => {
      const field = await drawn(() => {
        return shadowOf(canvasElement, "zitadel-my-deletion")?.querySelector<HTMLElement>(
          "[data-phrase]",
        );
      });
      const phrase = /["„](.+?)["“]/.exec(field.getAttribute("label") ?? "")?.[1] ?? "";
      const input = await drawn(() => {
        return field.shadowRoot?.querySelector<HTMLInputElement>("input");
      });
      await userEvent.type(input, phrase);
    });
  },
};

/**
 * The deletion element after the server refuses the deletion because the visitor must sign in
 * again first. The message links to the sign-in page.
 */
export const SignInAgain: Story = {
  name: "Sign in again",
  parameters: accountParameters(
    http.delete("*/users/me", () => {
      return HttpResponse.json({ code: "user.sign_in_required" }, { status: 403 });
    }),
  ),
  render: ({ variant, theme, lang }) => html`
    <zitadel-my-deletion
      variant=${variant}
      theme=${theme}
      lang=${lang}
      sign-in-url=${SIGN_IN_URL}
    ></zitadel-my-deletion>
  `,
  play: async ({ canvasElement, step }) => {
    await step("Ask before deleting", async () => {
      const ask = await drawn(() => {
        return shadowOf(canvasElement, "zitadel-my-deletion")?.querySelector<HTMLElement>(
          "[data-ask]",
        );
      });
      await userEvent.click(ask);
    });
    await step("Type the phrase", async () => {
      const field = await drawn(() => {
        return shadowOf(canvasElement, "zitadel-my-deletion")?.querySelector<HTMLElement>(
          "[data-phrase]",
        );
      });
      const phrase = /["„](.+?)["“]/.exec(field.getAttribute("label") ?? "")?.[1] ?? "";
      const input = await drawn(() => {
        return field.shadowRoot?.querySelector<HTMLInputElement>("input");
      });
      await userEvent.type(input, phrase);
    });
    await step("Confirm the deletion", async () => {
      const confirm = await drawn(() => {
        return shadowOf(canvasElement, "zitadel-my-deletion")?.querySelector<HTMLElement>(
          "[data-confirm]",
        );
      });
      await userEvent.click(confirm);
    });
  },
};

/** The deletion element with nobody signed in. */
export const SignedOut: Story = {
  name: "Signed out",
  ...signedOut,
};
