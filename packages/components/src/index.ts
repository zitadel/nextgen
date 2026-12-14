/**
 * `@zitadel/components` — Lit-based atomic web components for the
 * Zitadel auth UI.
 *
 * Importing this module side-effect-registers every shipped `<zl-*>` atom and
 * the `<zitadel-login>`, `<zitadel-logout>`, `<zitadel-session>`, `<zitadel-my-profile>`,
 * `<zitadel-my-details>`, `<zitadel-my-sessions>`, `<zitadel-my-password>`,
 * `<zitadel-my-accounts>`, `<zitadel-my-passkeys>`, `<zitadel-my-deletion>` and `<zitadel-my-apps>` orchestrators. Tree-shake by importing the leaf
 * subpaths instead (e.g. `@zitadel/components/atoms`).
 */

import "./internal/lit-dev-mode.js";

import "./atoms/index.js";
import "./orchestrator/index.js";

export {
  ZlAccount,
  ZlAlert,
  ZlAvatar,
  ZlButton,
  ZlCard,
  ZlCheckbox,
  ZlConsent,
  ZlField,
  ZlIcon,
  ZlPageShell,
  ZlPasskey,
  ZlPill,
  ZlSelect,
  ZlSsoProviders,
  SHIPPED_BRAND_ICON_NAMES,
  SHIPPED_ICON_NAMES,
  type BrandIconName,
  type IconName,
  type IconSize,
  type IconTone,
  type ZlCheckboxChangeDetail,
  type ZlFieldInputDetail,
  type ZlFieldType,
  type ZlPasskeyErrorDetail,
  type ZlPasskeyResultDetail,
  type ZlPasskeyStartedDetail,
  type ZlSelectOption,
  type ZlSelectChangeDetail,
  type SsoProvider,
  type ZlSsoSelectDetail,
  type ZlSubmitDetail,
  zlAccountManifest,
  zlAlertManifest,
  zlAvatarManifest,
  zlButtonManifest,
  zlCardManifest,
  zlCheckboxManifest,
  zlConsentManifest,
  zlFieldManifest,
  zlIconManifest,
  zlPageShellManifest,
  zlPasskeyManifest,
  zlPillManifest,
  zlSelectManifest,
  zlSsoProvidersManifest,
} from "./atoms/index.js";

export { manifestRegistry, findManifest, listKnownTags, type AtomManifest } from "./manifests.js";

/**
 * The "Secured with Zitadel" trustmark markup. Exported because the orchestrator
 * injects it into the page shell's footer rather than the shell rendering it, so
 * a shell shown outside a flow (Storybook, a tenant preview) has no other way to
 * paint the real chrome.
 */
export {
  ZITADEL_ATTRIBUTION_LOGOTYPE_SVG,
  zitadelTrustmarkInnerHtml,
} from "./internal/attribution-markup.js";

export { tokens, cssVars, type Tokens, type CssVars } from "./tokens/index.js";
export { baseHostStyles, focusVisibleStyles, t } from "./styles/index.js";

export {
  LOGIN_PREVIEW_STATES,
  ZitadelLogin,
  loginPreviewStatesFor,
  type LoginPreviewState,
  ZitadelLogout,
  ZitadelMyDetails,
  ZitadelMyAccounts,
  ZitadelMyApps,
  ZitadelMyPasskeys,
  ZitadelMyDeletion,
  ZitadelMyPassword,
  ZitadelMySessions,
  ZitadelMyProfile,
  ZitadelSession,
  applyBrandingTokens,
  brandingDeclarations,
  buildBrandingStylesheet,
  resolveTheme,
  ThemeController,
  applyFontUrl,
  createSanitiser,
  validateBranding,
  patchMandatoryGates,
  defaultTemplate,
  layoutChromeCss,
  TEMPLATE_NAMES,
  en,
  businessLocales,
  startFlow,
  submitStep,
  getCurrentStep,
  solveSignupPow,
  publishedSides,
  resolveLogoUrl,
  type Branding,
  type BrandingAttribution,
  type BrandingPalette,
  type BrandingShape,
  type BrandingTheme,
  type BrandingThemeSide,
  type BrandingTypography,
  type BrandingValidationResult,
  type FlowError,
  type FlowIdentity,
  type FlowLayout,
  type FlowMessage,
  type LiquidContext,
  type Locale,
  type ResolvedTheme,
  type ThemeMode,
} from "./orchestrator/index.js";

export type { SessionChange, SessionChangeDetail } from "./events.js";
