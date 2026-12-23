import type { StoryObj } from "@storybook/web-components-vite";

import {
  clickAction,
  holdPasskeyCeremony,
  mock,
  orchestratorArgTypes,
  orchestratorBeforeEach,
  orchestratorDefaultArgs,
  orchestratorRender,
  waitFor,
  type OrchestratorArgs,
} from "./orchestrator-shared.js";

/**
 * The passkey journeys, grouped on their own so the ordinary sign-in stories
 * stay readable: the offer on the identifier, and the dedicated ceremony step it
 * leads to. They share the sign-in group's mock and knobs -- `passkey` is on by
 * default here, which is the only difference.
 */
// Written out rather than spread from the shared base: Storybook reads a CSF
// default export statically, and a spread of an imported object left this group
// with no `parameters` at all -- so no MSW handlers, so every story here fell
// through to the dev server. The values still come from one place; only the
// shape is literal.
export default {
  title: "Orchestrator/Login/Passkeys",
  tags: ["no-test"],
  parameters: {
    layout: "fullscreen",
    msw: { handlers: mock.handlers },
  },
  args: { ...orchestratorDefaultArgs, passkey: true },
  argTypes: {
    ...orchestratorArgTypes,
    // This group is defined by passkeys being on, so lock the two controls that
    // would break it: `purpose` (the sign-up's first screen has no passkey
    // button) and `passkey` itself (turning it off removes the button these
    // stories depend on, timing out PasskeyLogin's play). The rest — steps,
    // variant, theme, branding, sso — stay.
    purpose: {
      ...orchestratorArgTypes.purpose,
      control: false,
      table: { ...orchestratorArgTypes.purpose.table, disable: true },
    },
    passkey: {
      ...orchestratorArgTypes.passkey,
      control: false,
      table: { ...orchestratorArgTypes.passkey.table, disable: true },
    },
  },
  beforeEach: orchestratorBeforeEach,
  render: orchestratorRender,
};
type Story = StoryObj<OrchestratorArgs>;

/**
 * Passkeys enabled on the project: the first screen adds a "Sign in with a
 * passkey" button alongside the email field (the `passkey` knob). Choosing it
 * leads to a screen of its own, where the WebAuthn ceremony runs via the
 * invisible `<zl-passkey>` -- see `PasskeyLogin`.
 */
export const PasskeyOffered: Story = { args: { passkey: true } };

/** The passkey button leads, and the password waits behind a link (`first="passkey"`). */
export const PasskeyFirst: Story = { args: { first: "passkey" } };

/**
 * The dedicated passkey sign-in step (`passkey`), reached by choosing "Sign
 * in with a passkey" on the first screen. That step mounts the invisible
 * `<zl-passkey>`, which fires a real `navigator.credentials.get()` ceremony -- the
 * OS passkey prompt -- the instant it renders, and that can't complete in the
 * workbench. `holdPasskeyCeremony` keeps it in flight: under Vitest a virtual
 * authenticator that never answers the touch (a real WebAuthn, nothing stubbed),
 * in the gallery `freezePasskeyCeremony`, which stubs `navigator.credentials`
 * with a promise that never settles (kept in the workbench, not on the shipped
 * component). Either way the atom stays in its in-flight state and shows the real
 * "waiting for your passkey" UI instead of raising the prompt; the returned
 * teardown restores it. This is the one story here that runs in the Storybook
 * test run (`!no-test`), on the design-system default branding, because the
 * `centered` preset's primary button misses the 4.5:1 contrast check. See
 * apps/storybook/AGENTS.md.
 */
export const PasskeyLogin: Story = {
  args: { passkey: true, branding: "none" },
  // This story drives a fixed journey to the passkey screen, so the
  // operator-preview control doesn't apply (preview freezes the entry step and
  // submits nothing). Lock it rather than let it silently no-op in the URL.
  argTypes: {
    previewState: { control: false, table: { disable: true } },
  },
  tags: ["!no-test"],
  beforeEach: () => holdPasskeyCeremony(),
  play: async ({ canvasElement }) => {
    await clickAction(canvasElement, "passkey");
    await waitFor(() =>
      canvasElement
        .querySelector("zitadel-login")
        ?.shadowRoot?.querySelector('[data-testid="zitadel-passkey-pending"]'),
    );
  },
};
