import type { Meta } from "@storybook/web-components-vite";
import {
  applyBranding,
  applySignInSettings,
  clearBranding,
  setupMockHandlers,
  type MockProvider,
} from "@zitadel/api-mock";
import { html } from "lit";
import {
  LOGIN_PREVIEW_STATES,
  SHIPPED_BRAND_ICON_NAMES,
  type LoginPreviewState,
} from "@zitadel/components";
import { brandingPresets, type BrandingPresetId } from "./branding-presets.js";

/**
 * The `<zitadel-login>` orchestrator draws a screen for whatever the sign-in
 * calls say a person can do next. Here those calls are answered by
 * `@zitadel/api-mock`, wired through `msw-storybook-addon`.
 *
 * One component, knobs for the rest:
 * - `purpose` opens the sign-in or the sign-up, whose fields differ.
 * - `steps`, `first` and `offerPasskey` are the options a customer has for how
 *   the login looks. None of them changes what a person has to prove.
 * - `branding` swaps the tenant payload the mock overlays on every response.
 * - `sso` gives the project identity providers, as `zitadel connection add`
 *   does. A new project has none, so it is off by default.
 * - `passkey` is whether the project's user schema turns passkeys on.
 *
 * Interactive fixture emails (typed live in the rendered form):
 * - `wrong@example.com` -> inline "Wrong password." on the password
 *   step (credential failures surface there, not on the identifier)
 * - `server@example.com` -> form alert on the password step
 * - `exists@example.com` -> inline "account already exists" on Sign up
 * - any other email -> happy path to signed-in
 *
 * Excluded from the Storybook test run (`no-test`): the orchestrator drives
 * real network + the MSW worker; its behaviour is covered by the
 * `@zitadel/components` orchestrator specs. The one exception is
 * `PasskeyLogin` (`!no-test`), which gates its pending step.
 */
export interface OrchestratorArgs {
  purpose: "login" | "register";
  steps: "one" | "two";
  first: "password" | "passkey";
  offerPasskey: boolean;
  variant: "widget" | "page";
  branding: BrandingPresetId | "none";
  theme: "" | "light" | "dark" | "auto";
  sso: SsoChoice;
  passkey: boolean;
  previewState: "" | LoginPreviewState;
}

/** Whether the mocked project has identity providers — a scalar so it stays in
 * the shareable Storybook URL. */
export type SsoChoice = "off" | "on";

export const mock = setupMockHandlers();

/**
 * The providers the mock offers when `sso` is on, **derived from the component
 * library** instead of a hard-coded list: every brand mark `@zitadel/components`
 * ships (`SHIPPED_BRAND_ICON_NAMES`, e.g. `brand-google`) becomes a provider whose
 * button carries that logo. Add a glyph there and it appears here automatically,
 * with no hand-kept Google/GitHub list to drift out of sync.
 */
const BRAND_PROVIDERS: MockProvider[] = SHIPPED_BRAND_ICON_NAMES.map((brand) => {
  const template = brand.replace(/^brand-/, "");
  return { slug: template, name: template.charAt(0).toUpperCase() + template.slice(1), template };
});

/**
 * A single synthetic provider the component ships no brand mark for, appended to
 * the derived set so the stories keep demonstrating the label-only fallback:
 * `<zl-sso-providers>` renders a provider with no matching glyph as a plain
 * labelled button. Not a real provider — a deliberate UI-state fixture.
 */
const NO_MARK_PROVIDER: MockProvider = { slug: "acme", name: "Acme Corp", template: "acme" };

/** Provider set per `sso` choice. `on` = every shipped brand + the no-mark
 * fallback, so list rendering (and the glyph-less case) are both visible. */
const SSO_SETS: Record<SsoChoice, readonly MockProvider[]> = {
  off: [],
  on: [...BRAND_PROVIDERS, NO_MARK_PROVIDER],
};

/**
 * The shared setup every `<zitadel-login>` story group uses: one mock, one set
 * of knobs, one branding overlay. Each group spreads this and adds its own
 * `title` -- splitting the provider journeys into `Orchestrator/Login/SSO`
 * must not fork the mock, or the two groups would each know other sign-ins.
 *
 * Spread into a literal rather than returned by a helper: Storybook's CSF
 * indexer reads the default export statically and rejects a call expression.
 */
export const orchestratorBase = {
  tags: ["no-test"],
  parameters: {
    layout: "fullscreen",
    msw: { handlers: mock.handlers },
  },
  args: {
    purpose: "login",
    steps: "two",
    first: "password",
    offerPasskey: false,
    variant: "page",
    branding: "centered",
    theme: "",
    sso: "off",
    passkey: false,
    previewState: "",
  },
  argTypes: {
    // Two sections in the Controls panel: props the host sets on the
    // `<zitadel-login>` element, and the settings of the project, which the
    // server (here, the mock) answers by.
    purpose: {
      control: {
        type: "inline-radio",
        labels: { login: "login (sign in)", register: "register (sign up)" },
      },
      options: ["login", "register"],
      description:
        "Host prop `purpose`: the screen to open — `login` (sign in) or `register` (sign up).",
      table: {
        category: "Component",
        type: { summary: '"login" | "register"' },
        defaultValue: { summary: "login" },
      },
    },
    steps: {
      control: { type: "inline-radio" },
      options: ["two", "one"],
      description:
        "Host prop `steps`: how many screens a login name and a password take. `two` asks for the login name first; `one` asks for both at once.",
      table: {
        category: "Component",
        type: { summary: '"one" | "two"' },
        defaultValue: { summary: "two" },
      },
    },
    first: {
      control: { type: "inline-radio" },
      options: ["password", "passkey"],
      description:
        "Host prop `first`: the way to sign in that is offered first where the project allows both. No effect while `passkey` is off.",
      table: {
        category: "Component",
        type: { summary: '"password" | "passkey"' },
        defaultValue: { summary: "password" },
      },
    },
    offerPasskey: {
      control: "boolean",
      description:
        "Host prop `offer-passkey`: ask people who signed in with a password and have no passkey yet to add one. No effect while `passkey` is off.",
      table: { category: "Component", defaultValue: { summary: "false" } },
    },
    variant: {
      control: {
        type: "inline-radio",
        labels: { page: "page (full-page)", widget: "widget (embedded)" },
      },
      options: ["page", "widget"],
      description:
        "Host prop `variant`: how the element fills its container. `page` = fills its box and paints its own background (a full-page login; default theme `dark`). `widget` = shrinks to its content and stays transparent, to embed inside your own page (default theme `auto`).",
      table: {
        category: "Component",
        type: { summary: '"page" | "widget"' },
        // The element's own default is `widget`; these stories render `page`.
        defaultValue: { summary: "widget" },
      },
    },
    theme: {
      control: {
        type: "select",
        labels: {
          "": "unset (defer to branding)",
          light: "light",
          dark: "dark",
          auto: "auto (follow OS)",
        },
      },
      options: ["", "light", "dark", "auto"],
      description:
        "Host prop `theme`: the embedding page's colour-mode preference. `unset` defers to the branding's own mode; `light`/`dark` force a side; `auto` follows the visitor's OS. Takes precedence over the branding's mode — EXCEPT a branding that publishes only one side forces that side and ignores this (e.g. `dark`, `light-only`).",
      table: {
        category: "Component",
        type: { summary: '"" | "light" | "dark" | "auto"' },
        defaultValue: { summary: "unset" },
      },
    },
    previewState: {
      control: {
        type: "select",
        labels: { "": "unset (run the login for real)" },
      },
      options: ["", ...LOGIN_PREVIEW_STATES],
      description:
        "Host prop `preview-state` (operator preview): freeze the current step in a visual state — e.g. `validation_error`, `loading`, `success` — and submit nothing. `unset` runs the login for real.",
      table: { category: "Component", defaultValue: { summary: "unset" } },
    },
    branding: {
      control: {
        type: "select",
        // Surface the single-sided gating at point of use: a preset that ships
        // both palette sides lets `theme` toggle; a single-sided one forces its
        // side. Presets not listed here fall back to their raw key.
        labels: {
          none: "none (design-system defaults)",
          centered: "centered (both modes)",
          "two-sided": "two-sided (both modes)",
          dark: "dark (single-sided)",
          "light-only": "light-only (single-sided)",
          split: "split (single-sided)",
        },
      },
      options: ["none", ...Object.keys(brandingPresets)],
      description:
        "Backend-returned branding the mock overlays on every response (the component has no `branding` prop — it renders what the server sends). `none` = no branding, so the component uses its design-system defaults (which ship both light and dark). Presets ending in a single side (`dark`, `light-only`) demonstrate the single-sided gating on `theme`.",
      table: { category: "Project", defaultValue: { summary: "centered" } },
    },
    sso: {
      control: {
        type: "inline-radio",
        labels: { off: "off (shipped default)", on: "on (every shipped provider)" },
      },
      options: ["off", "on"],
      description:
        "The project's identity providers, as `zitadel connection add` leaves them. `off` = a new project (none). `on` = every provider `@zitadel/components` ships a brand mark for (derived from `SHIPPED_BRAND_ICON_NAMES`) plus one without a mark to show the labelled-button fallback. Rendered as `<zl-sso-providers>`.",
      table: { category: "Project", defaultValue: { summary: "off" } },
    },
    passkey: {
      control: "boolean",
      description:
        "Whether the project's user schema turns passkeys on: the first screen then offers `Sign in with a passkey`, which leads to a screen of its own. A new project has it on; it is off here to keep the other stories to one way in.",
      table: { category: "Project", defaultValue: { summary: "false" } },
    },
  },
  beforeEach: ({ args }) => {
    mock.reset();
    clearBranding();
    if (args.branding !== "none") applyBranding(brandingPresets[args.branding]);
    applySignInSettings({ providers: SSO_SETS[args.sso], passkey: args.passkey });
  },
  render: ({ purpose, steps, first, offerPasskey, variant, theme, previewState }) =>
    html`<zitadel-login
      variant=${variant}
      .purpose=${purpose}
      .steps=${steps}
      .first=${first}
      .offerPasskey=${offerPasskey}
      theme=${theme}
      preview-state=${previewState}
    ></zitadel-login>`,
} satisfies Omit<Meta<OrchestratorArgs>, "title">;

/**
 * Wait for the orchestrator to render a field and fill it, then press the
 * primary action. The atoms live in a shadow root, so the story reaches
 * through it rather than querying the document.
 */
export async function fill(canvasElement: HTMLElement, name: string, value: string): Promise<void> {
  const login = canvasElement.querySelector("zitadel-login");
  const field = await waitFor(() => login?.shadowRoot?.querySelector(`zl-field[name="${name}"]`));
  const input = await waitFor(() => (field as HTMLElement).shadowRoot?.querySelector("input"));
  const el = input as HTMLInputElement;
  el.value = value;
  el.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
  el.dispatchEvent(new Event("change", { bubbles: true, composed: true }));
}

export async function submit(canvasElement: HTMLElement): Promise<void> {
  const login = canvasElement.querySelector("zitadel-login");
  const form = await waitFor(() => login?.shadowRoot?.querySelector("form"));
  (form as HTMLFormElement).requestSubmit();
}

/**
 * Click a named step action (e.g. `passkey`) rather than the primary
 * submit. The orchestrator renders each action as `<zl-button action="…">`; this
 * clicks its inner native button, the same path a visitor takes.
 */
export async function clickAction(canvasElement: HTMLElement, action: string): Promise<void> {
  const login = canvasElement.querySelector("zitadel-login");
  const button = await waitFor(() =>
    login?.shadowRoot?.querySelector(`zl-button[action="${action}"]`),
  );
  const inner = await waitFor(() => (button as HTMLElement).shadowRoot?.querySelector("button"));
  (inner as HTMLButtonElement).click();
}

/**
 * Freeze the WebAuthn ceremony so a passkey step can be shown in the workbench.
 *
 * `<zl-passkey>` auto-runs a real `navigator.credentials` ceremony the instant it
 * mounts — the OS passkey prompt — which can never complete here. This swaps the
 * two ceremony entry points for a promise that never settles (`Promise.race([])`,
 * the same stub the component's own specs use), so the atom stays `pending` and
 * renders its real "waiting for your passkey" UI instead of raising the platform
 * prompt. It mocks a browser API exactly as `msw` mocks the network, and keeps the
 * suppression in the workbench rather than on the shipped component. Returns a
 * restore function for Storybook `beforeEach` teardown.
 */
export function freezePasskeyCeremony(): () => void {
  const never = (): Promise<Credential | null> => Promise.race<Credential | null>([]);
  const originalCredentials = Object.getOwnPropertyDescriptor(navigator, "credentials");
  const originalPublicKeyCredential = Object.getOwnPropertyDescriptor(
    window,
    "PublicKeyCredential",
  );
  // The ceremony guards on `window.PublicKeyCredential` before it starts; only
  // define a stub when the browser has none, so real Chrome's own class stays.
  if (!("PublicKeyCredential" in window)) {
    Object.defineProperty(window, "PublicKeyCredential", {
      configurable: true,
      value: class PublicKeyCredentialStub {},
    });
  }
  Object.defineProperty(navigator, "credentials", {
    configurable: true,
    value: { get: never, create: never },
  });
  return () => {
    // `navigator.credentials` is normally an accessor on `Navigator.prototype`,
    // so there is no OWN descriptor to restore — defining the stub created one
    // that shadows the prototype. Delete it (don't just skip), or the
    // never-settling stub leaks into every later story.
    if (originalCredentials) {
      Object.defineProperty(navigator, "credentials", originalCredentials);
    } else {
      delete (navigator as unknown as Record<string, unknown>).credentials;
    }
    if (originalPublicKeyCredential) {
      Object.defineProperty(window, "PublicKeyCredential", originalPublicKeyCredential);
    } else {
      delete (window as unknown as Record<string, unknown>).PublicKeyCredential;
    }
  };
}

/**
 * Hold the WebAuthn ceremony open so a passkey step can be shown, with a real
 * authenticator wherever one can be had.
 *
 * Under Vitest, Playwright drives Chromium and the DevTools protocol is
 * reachable, so a virtual authenticator that never answers the touch keeps the
 * ceremony genuinely in flight: `<zl-passkey>` talks to the browser's own
 * WebAuthn and shows its real pending UI, with nothing stubbed. In the gallery
 * a person's own Chrome has no protocol client, so it falls back to
 * `freezePasskeyCeremony`. Returns the teardown for Storybook `beforeEach`.
 */
export async function holdPasskeyCeremony(): Promise<() => void | Promise<void>> {
  const mode = (import.meta as ImportMeta & { env?: { MODE?: string } }).env?.MODE;
  if (mode !== "test") {
    return freezePasskeyCeremony();
  }
  const { cdp } = await import("vitest/browser");
  await cdp().send("WebAuthn.enable");
  const { authenticatorId } = await cdp().send("WebAuthn.addVirtualAuthenticator", {
    options: {
      protocol: "ctap2",
      transport: "internal",
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
      automaticPresenceSimulation: false,
    },
  });
  return async () => {
    await cdp().send("WebAuthn.removeVirtualAuthenticator", { authenticatorId });
    await cdp().send("WebAuthn.disable");
  };
}

export async function waitFor<T>(probe: () => T | null | undefined, timeout = 4000): Promise<T> {
  const start = Date.now();
  for (;;) {
    const value = probe();
    if (value) return value;
    if (Date.now() - start > timeout) throw new Error("waitFor timed out");
    await new Promise((resolve) => setTimeout(resolve, 24));
  }
}

export const orchestratorDefaultArgs = orchestratorBase.args;
export const orchestratorArgTypes = orchestratorBase.argTypes;
export const orchestratorBeforeEach = orchestratorBase.beforeEach;
export const orchestratorRender = orchestratorBase.render;
