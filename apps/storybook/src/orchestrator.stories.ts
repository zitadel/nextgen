import type { StoryObj } from "@storybook/web-components-vite";
import { applySignInSettings } from "@zitadel/api-mock";
import { html } from "lit";

import {
  fill,
  mock,
  orchestratorArgTypes,
  orchestratorBeforeEach,
  orchestratorDefaultArgs,
  orchestratorRender,
  submit,
  waitFor,
  type OrchestratorArgs,
} from "./orchestrator-shared.js";

// Written out rather than spread from the shared base: Storybook reads a CSF
// default export statically, so a spread of an imported object silently loses
// everything but `title` -- no `msw` handlers and, worse, no `beforeEach`, so
// the branding overlay never ran and the `branding` knob did nothing on a cold
// load. It only looked like it worked when another group had already set the
// overlay as module state. The values still come from one place.
export default {
  title: "Orchestrator/Login",
  tags: ["no-test"],
  parameters: {
    layout: "fullscreen",
    msw: { handlers: mock.handlers },
  },
  args: orchestratorDefaultArgs,
  argTypes: orchestratorArgTypes,
  beforeEach: orchestratorBeforeEach,
  render: orchestratorRender,
};
type Story = StoryObj<OrchestratorArgs>;

/**
 * Sign-in, first step: it collects the email only, and submitting it leads to
 * the password step.
 */
export const SignIn: Story = {};

/** The email and the password on one screen (`steps="one"`). */
export const SignInOnOneScreen: Story = { args: { steps: "one" } };

/**
 * The widget default: no `variant` means content-sized and transparent —
 * the embedding page owns layout, background, and typography. Rendered
 * here inside a constrained light-page card, with `theme="light"` pinning
 * the colour mode the way an app with a fixed light surface would (the
 * unset default follows the visitor's `prefers-color-scheme`).
 */
export const WidgetEmbed: Story = {
  parameters: { layout: "padded" },
  render: () => html`
    <div
      style="max-width: 420px; margin: 2rem auto; padding: 1.5rem; border: 1px solid #d7d7e0; border-radius: 12px; background: #ffffff;"
    >
      <p style="margin: 0 0 1rem; font-family: sans-serif; color: #333;">
        Your app's own page content around the login widget:
      </p>
      <zitadel-login theme="light"></zitadel-login>
    </div>
  `,
};

/**
 * A sign-in an application asked for: the OAuth authorization endpoint sent
 * the browser here with the request's handle in `?auth_request=`, so every
 * answer names the client and the first step says which application the
 * visitor continues to. The story opens the request on the mock and puts the
 * handle in the frame's own URL, where the element reads it.
 */
export const SignInToAnApplication: Story = {
  beforeEach: () => {
    mock.openAuthRequest({
      id: "authreq_story",
      client: { client_id: "client_story", name: "Acme Reports", first_party: true },
      redirect_uri: "https://reports.acme.example/callback",
    });
    const opened = new URL(window.location.href);
    opened.searchParams.set("auth_request", "authreq_story");
    history.replaceState(history.state, "", opened);
    return () => {
      const left = new URL(window.location.href);
      left.searchParams.delete("auth_request");
      history.replaceState(history.state, "", left);
    };
  },
};

/** Sign-up step: a new project asks for an email address only. */
export const SignUp: Story = { args: { purpose: "register" } };

/**
 * Sign-up in a project whose user schema asks for more. The story sets the
 * fields on the mock, after the shared `beforeEach` has set the rest.
 */
export const SignUpWithMoreFields: Story = {
  args: { purpose: "register" },
  beforeEach: () => {
    applySignInSettings({
      passkey: false,
      fields: [
        { name: "email", type: "email", required: true, autocomplete: "username" },
        { name: "given_name", type: "text", required: true, autocomplete: "given-name" },
        { name: "family_name", type: "text", required: true, autocomplete: "family-name" },
        { name: "date_of_birth", type: "date", required: false, autocomplete: "bday" },
      ],
    });
  },
};

/** The same sign-in, split-layout tenant branding. */
export const SplitBranding: Story = { args: { branding: "split" } };

/**
 * The second step of an ordinary sign-in, where the credential is asked for.
 * The identifier collects the email on its own, so this step is only ever
 * reached by submitting one — the story does that rather than faking a step,
 * so it is the sign-in a visitor drives.
 */
export const PasswordStep: Story = {
  play: async ({ canvasElement }) => {
    await fill(canvasElement, "email", "ada@example.com");
    await submit(canvasElement);
    await waitFor(() =>
      canvasElement
        .querySelector("zitadel-login")
        ?.shadowRoot?.querySelector('zl-field[name="password"]'),
    );
  },
};

/**
 * Sign-up, second step: set a password — the sibling of `PasswordStep` on the
 * sign-up. Reached by submitting the first screen, the way a visitor does.
 */
export const RegisterPasswordStep: Story = {
  args: { purpose: "register" },
  play: async ({ canvasElement }) => {
    await fill(canvasElement, "email", "ada@example.com");
    await submit(canvasElement);
    await waitFor(() =>
      canvasElement
        .querySelector("zitadel-login")
        ?.shadowRoot?.querySelector('zl-field[name="password"]'),
    );
  },
};

/**
 * The terminal "you're signed in" step (`complete: "show"`), reached by walking
 * a full sign-in. A hosted surface with a `post-sign-in-url` would redirect
 * instead; without one the completion screen stays put.
 */
export const SignedIn: Story = {
  play: async ({ canvasElement }) => {
    await fill(canvasElement, "email", "ada@example.com");
    await submit(canvasElement);
    await waitFor(() =>
      canvasElement
        .querySelector("zitadel-login")
        ?.shadowRoot?.querySelector('zl-field[name="password"]'),
    );
    await fill(canvasElement, "password", "hunter2password");
    await submit(canvasElement);
    await waitFor(() => {
      const sr = canvasElement.querySelector("zitadel-login")?.shadowRoot;
      return (
        sr != null && sr.querySelector("zl-field") == null && sr.querySelector("zl-button") != null
      );
    });
  },
};
