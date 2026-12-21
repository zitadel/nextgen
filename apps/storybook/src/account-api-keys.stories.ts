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
  failingRead,
  pendingRead,
  shadowOf,
  signedOut,
} from "./account-shared.js";

const meta: Meta<AccountStoryArgs> = {
  ...accountBase,
  tags: ["no-test", "autodocs"],
  title: "Orchestrator/My Profile/API keys",
  render: accountRender("zitadel-my-api-keys"),
};

export default meta;
type Story = StoryObj<AccountStoryArgs>;

/** One personal access token of the list. */
const KEY = {
  id: "pat_ci",
  name: "CI",
  scopes: ["openid"],
  created_at: "2026-11-20T10:00:00Z",
  expires_at: "2027-02-18T10:00:00Z",
};

/** The API keys element on its own, with one key and the create form. */
export const Default: Story = {
  parameters: accountParameters(
    http.get("*/users/me/personal_access_tokens", () =>
      HttpResponse.json({ personal_access_tokens: [KEY] }),
    ),
  ),
};

/** The API keys element when the user holds no key. */
export const Empty: Story = {
  parameters: accountParameters(
    http.get("*/users/me/personal_access_tokens", () =>
      HttpResponse.json({ personal_access_tokens: [] }),
    ),
  ),
};

/** The API keys element while the keys are still being read. */
export const Loading: Story = {
  parameters: accountParameters(pendingRead("*/users/me/personal_access_tokens")),
};

/** The API keys element when the server refuses to list the keys. */
export const Failed: Story = {
  name: "Error",
  parameters: accountParameters(failingRead("*/users/me/personal_access_tokens")),
};

/** The API keys element with nobody signed in. */
export const SignedOut: Story = {
  name: "Signed out",
  ...signedOut,
};

/** The API keys element right after a key was created, showing its secret once with Copy and Done. */
export const Created: Story = {
  parameters: accountParameters(
    http.get("*/users/me/personal_access_tokens", () =>
      HttpResponse.json({ personal_access_tokens: [KEY] }),
    ),
    http.post("*/users/me/personal_access_tokens", () =>
      HttpResponse.json(
        { ...KEY, id: "pat_deploy", name: "Deploy", token: "zit_example_secret_token" },
        { status: 201 },
      ),
    ),
  ),
  play: async ({ canvasElement }) => {
    const name = await drawn(() => {
      return shadowOf(canvasElement, "zitadel-my-api-keys")?.querySelector<HTMLInputElement>(
        "input[name=name]",
      );
    });
    await userEvent.type(name, "Deploy");
    const submit = await drawn(() => {
      return shadowOf(canvasElement, "zitadel-my-api-keys")?.querySelector<HTMLElement>(
        "[data-api-key-form] button[type=submit]",
      );
    });
    await userEvent.click(submit);
    await drawn(() => {
      return shadowOf(canvasElement, "zitadel-my-api-keys")?.querySelector(
        "[data-api-key-created]",
      );
    });
  },
};

/** The API keys element while the visitor is asked to confirm revoking a key. */
export const Confirming: Story = {
  parameters: accountParameters(
    http.get("*/users/me/personal_access_tokens", () =>
      HttpResponse.json({ personal_access_tokens: [KEY] }),
    ),
  ),
  play: async ({ canvasElement }) => {
    const target = await drawn(() => {
      return shadowOf(canvasElement, "zitadel-my-api-keys")?.querySelector<HTMLElement>(
        "[data-ask]",
      );
    });
    await userEvent.click(target);
    await drawn(() => {
      return shadowOf(canvasElement, "zitadel-my-api-keys")?.querySelector("[data-confirm]");
    });
  },
};
