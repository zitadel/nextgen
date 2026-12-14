import type { Meta, StoryObj } from "@storybook/web-components-vite";
import { html } from "lit";
import { http, HttpResponse } from "msw";

import "@zitadel/components";

import {
  accountBase,
  accountParameters,
  accountRender,
  type AccountStoryArgs,
  failingRead,
  LONG_EMAIL,
  LONG_NAME,
  pendingRead,
  signedOut,
} from "./account-shared.js";

const meta: Meta<AccountStoryArgs> = {
  ...accountBase,
  tags: ["no-test", "autodocs"],
  title: "Orchestrator/My Profile/Page",
  render: accountRender("zitadel-my-profile"),
};

export default meta;
type Story = StoryObj<AccountStoryArgs>;

/** The page with a signed-in user. */
export const Default: Story = {};

/** The page while the user's own data is still being read. */
export const Loading: Story = {
  parameters: accountParameters(pendingRead("*/users/me")),
};

/** The page when the server refuses to read the user's data. */
export const Failed: Story = {
  name: "Error",
  parameters: accountParameters(failingRead("*/users/me")),
};

/** The page with nobody signed in, which shows each section's signed-out message. */
export const SignedOut: Story = {
  name: "Signed out",
  ...signedOut,
};

/** The page with a very long name and address, to check that the rows wrap. */
export const LongNames: Story = {
  name: "Long names",
  parameters: accountParameters(
    http.get("*/users/me", () => {
      return HttpResponse.json({
        id: "user_story",
        schema: "sch_story",
        attributes: {
          email: LONG_EMAIL,
          givenName: LONG_NAME,
          plan: "pro",
          newsletter: false,
          employeeNumber: "E-1815-0000-0000-0000-0000-0000-0000",
        },
        metadata: {},
      });
    }),
  ),
};

/** The page styled from outside, through the `::part()` names it exports to the page. */
export const Customized: Story = {
  render: ({ variant, theme, lang }) => html`
    <style>
      zitadel-my-profile::part(section-title) {
        letter-spacing: 0.08em;
        text-transform: uppercase;
      }
      zitadel-my-profile::part(item-title) {
        font-weight: 700;
      }
    </style>
    <zitadel-my-profile variant=${variant} theme=${theme} lang=${lang}></zitadel-my-profile>
  `,
};
