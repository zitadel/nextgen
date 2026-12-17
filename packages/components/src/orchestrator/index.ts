/**
 * Orchestrator surface: the `<zitadel-login>`, `<zitadel-logout>`, `<zitadel-session>`,
 * `<zitadel-my-profile>`, `<zitadel-my-details>`, `<zitadel-my-sessions>`,
 * `<zitadel-my-password>`, `<zitadel-my-passkeys>`, `<zitadel-my-accounts>` and `<zitadel-my-apps>` elements and their
 * supporting primitives. Importing this barrel side-effect-registers the elements.
 */

import "../internal/lit-dev-mode.js";

import "./zitadel-login.js";
import "./zitadel-logout.js";
import "./zitadel-my-details.js";
import "./zitadel-my-accounts.js";
import "./zitadel-my-apps.js";
import "./zitadel-my-passkeys.js";
import "./zitadel-my-deletion.js";
import "./zitadel-my-password.js";
import "./zitadel-my-sessions.js";
import "./zitadel-my-profile.js";
import "./zitadel-session.js";

export {
  LOGIN_PREVIEW_STATES,
  ZitadelLogin,
  loginPreviewStatesFor,
  type LoginPreviewState,
} from "./zitadel-login.js";
export { ZitadelLogout } from "./zitadel-logout.js";
export { ZitadelMyDetails } from "./zitadel-my-details.js";
export { ZitadelMyAccounts } from "./zitadel-my-accounts.js";
export { ZitadelMyApps } from "./zitadel-my-apps.js";
export { ZitadelMyPasskeys } from "./zitadel-my-passkeys.js";
export { ZitadelMyDeletion } from "./zitadel-my-deletion.js";
export { ZitadelMyPassword } from "./zitadel-my-password.js";
export { ZitadelMySessions } from "./zitadel-my-sessions.js";
export { ZitadelMyProfile } from "./zitadel-my-profile.js";
export { ZitadelSession } from "./zitadel-session.js";
export {
  applyBrandingTokens,
  brandingDeclarations,
  buildBrandingStylesheet,
  resolveTheme,
} from "./branding-to-tokens.js";
export { ThemeController, type ResolvedTheme, type ThemeMode } from "./theme-controller.js";
export { applyFontUrl } from "./font-loader.js";
// `createLiquidEngine` is intentionally NOT re-exported: it returns LiquidJS'
// `Liquid` type, whose declarations reference Node ambient types (`NodeJS`),
// which would force every browser consumer of this package to install
// `@types/node` under `skipLibCheck: false`. It's an internal rendering detail
// of `<zitadel-login>` — import it directly from `./liquid.js` within the
// package. `TEMPLATE_NAMES` is sourced from its own liquidjs-free module for
// the same reason (re-exporting it from `liquid.js` would pull that `Liquid`
// import back into the public declaration bundle).
export { TEMPLATE_NAMES } from "./template-names.js";
export { en, businessLocales, type Locale } from "./locales/index.js";
export {
  patchMandatoryGates,
  mandatoryGatesMarkerComment,
  MANDATORY_GATES_MARKER,
} from "./mandatory-gates.js";
import defaultTemplateSource from "./templates/default.liquid";
import layoutChromeCssSource from "./templates/layout-chrome.css?inline";
export { createSanitiser } from "./sanitiser/index.js";
/**
 * The default template of the login page, as HTML.
 */
export const defaultTemplate: string = defaultTemplateSource;
/**
 * The CSS of the page chrome that wraps a flow.
 */
export const layoutChromeCss: string = layoutChromeCssSource;
export { startFlow, submitStep, getCurrentStep } from "./api-client.js";
export { solveSignupPow } from "./signup-pow.js";
export {
  validateBranding,
  type BrandingValidationContext,
  type BrandingValidationResult,
} from "./branding-validator.js";
export { publishedSides, resolveLogoUrl } from "./branding.js";
export type {
  Branding,
  BrandingAttribution,
  BrandingPalette,
  BrandingShape,
  BrandingTheme,
  BrandingThemeSide,
  BrandingTypography,
  FlowLayout,
  PublishedSides,
  ResolvableSide,
} from "./branding.js";
export type { FlowError, FlowIdentity, FlowMessage, LiquidContext } from "./template-context.js";
