import type { Meta, StoryObj } from "@storybook/web-components-vite";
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
  title: "Orchestrator/My Profile/Details",
  render: accountRender("zitadel-my-details"),
};

export default meta;
type Story = StoryObj<AccountStoryArgs>;

/** The details element on its own, with the user's own attributes. */
export const Default: Story = {};

/** The details element when the user schema has no attribute the user can see. */
export const Empty: Story = {
  parameters: accountParameters(
    http.get("*/users/me/schema", () => {
      return HttpResponse.json({ id: "sch_story", schema: { properties: {} }, metadata: {} });
    }),
  ),
};

/** The details element while the user's attributes are still being read. */
export const Loading: Story = {
  parameters: accountParameters(pendingRead("*/users/me")),
};

/** The details element when the server refuses to read the attributes. */
export const Failed: Story = {
  name: "Error",
  parameters: accountParameters(failingRead("*/users/me")),
};

/** The details element with nobody signed in. */
export const SignedOut: Story = {
  name: "Signed out",
  ...signedOut,
};

/** The details element with a very long name and address. */
export const LongNames: Story = {
  name: "Long names",
  parameters: accountParameters(
    http.get("*/users/me", () => {
      return HttpResponse.json({
        id: "user_story",
        schema: "sch_story",
        attributes: { email: LONG_EMAIL, givenName: LONG_NAME },
        metadata: {},
      });
    }),
  ),
};
