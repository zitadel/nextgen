import type { Meta, StoryObj } from "@storybook/web-components-vite";
import { html } from "lit";
import { http, HttpResponse } from "msw";

import "@zitadel/components";

import {
  accountBase,
  accountParameters,
  accountRender,
  type AccountStoryArgs,
  clickIn,
  signedOut,
  SIGN_IN_URL,
  typeDeletionPhrase,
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
    await clickIn(canvasElement, "zitadel-my-deletion", "[data-ask]");
  },
};

/** The deletion element with the phrase typed, so the confirm button is enabled. */
export const TypedPhrase: Story = {
  name: "Typed phrase",
  play: async ({ canvasElement }) => {
    await clickIn(canvasElement, "zitadel-my-deletion", "[data-ask]");
    await typeDeletionPhrase(canvasElement);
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
  play: async ({ canvasElement }) => {
    await clickIn(canvasElement, "zitadel-my-deletion", "[data-ask]");
    await typeDeletionPhrase(canvasElement);
    await clickIn(canvasElement, "zitadel-my-deletion", "[data-confirm]");
  },
};

/** The deletion element with nobody signed in. */
export const SignedOut: Story = {
  name: "Signed out",
  ...signedOut,
};
