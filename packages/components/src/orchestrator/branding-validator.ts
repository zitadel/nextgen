/**
 * Lightweight paint-time validator for `Branding` payloads.
 *
 * Per `docs/design/branding/schema.md` §Shape invariants:
 *
 * 1. Every referenced URL is https, except logo/hero assets may use canonical
 *    loopback HTTP while the component itself renders on a loopback HTTP
 *    origin.
 * 2. `layout` is in the documented enum.
 * 3. `liquid_template` is not checked here. The server and the CLI check it on
 *    publish; the component renders it and falls back to the bundled default
 *    when it throws.
 *
 * Failures are non-fatal: we collect issues, log a console warning, and
 * return a sanitised payload with the offending fields stripped (set to
 * `undefined`) so the orchestrator falls back to the bundled defaults.
 */
import { CreateFlow201BrandingLayout } from "@zitadel/api/generated/model";
import { isCanonicalLoopbackHttpUrl } from "@zitadel/config/branding-url";

import type { Branding, BrandingThemeSide } from "./branding.js";

const VALID_LAYOUTS = new Set<string>(Object.values(CreateFlow201BrandingLayout));

/**
 * What checking a branding payload gives back: the branding that may be used, and the issues found in it.
 */
export type BrandingValidationResult = {
  branding: Branding | undefined;
  issues: readonly string[];
};

/**
 * What a branding check needs to know about the page that paints the branding.
 */
export type BrandingValidationContext = {
  /** Origin of the document that will paint the branding payload. */
  renderingOrigin?: string;
};

/**
 * Checks a branding payload, and drops the parts that cannot be used.
 *
 * @param input - The branding payload from the server.
 * @param context - What the check knows about the rendering page.
 * @returns The branding that may be used, and the issues found.
 */
export function validateBranding(
  input: Branding | undefined,
  context: BrandingValidationContext = {},
): BrandingValidationResult {
  if (!input) {
    return { branding: undefined, issues: [] };
  }

  const issues: string[] = [];
  const out: Branding = { ...input };
  const allowLoopbackHttp =
    context.renderingOrigin !== undefined && isCanonicalLoopbackHttpUrl(context.renderingOrigin);

  if (out.layout && !VALID_LAYOUTS.has(out.layout)) {
    issues.push(`Unknown layout "${out.layout}" — falling back to "centered".`);
    out.layout = CreateFlow201BrandingLayout.centered;
  }

  out.logo_url = sanitiseUrl(out.logo_url, "logo_url", issues, { allowed: allowLoopbackHttp });
  if (out.typography?.font_url) {
    out.typography = {
      ...out.typography,
      font_url: sanitiseUrl(out.typography.font_url, "typography.font_url", issues),
    };
  }
  out.hero_url = sanitiseUrl(out.hero_url, "hero_url", issues, { allowed: allowLoopbackHttp });
  if (out.theme?.light || out.theme?.dark) {
    out.theme = {
      ...out.theme,
      ...sanitiseSideLogo(out.theme.light, "light", issues, allowLoopbackHttp),
      ...sanitiseSideLogo(out.theme.dark, "dark", issues, allowLoopbackHttp),
    };
  }

  return { branding: out, issues };
}

// A side's mark is sanitised on the same terms as the top-level one: it is the
// same kind of asset, and a development revision points both at loopback.
function sanitiseSideLogo(
  side: BrandingThemeSide | undefined,
  name: "light" | "dark",
  issues: string[],
  allowLoopbackHttp: boolean,
): Partial<Record<"light" | "dark", BrandingThemeSide>> {
  if (!side) return {};
  return {
    [name]: {
      ...side,
      logo_url: sanitiseUrl(side.logo_url, `theme.${name}.logo_url`, issues, {
        allowed: allowLoopbackHttp,
      }),
    },
  };
}

function sanitiseUrl(
  value: string | undefined,
  field: string,
  issues: string[],
  loopbackHttp?: { allowed: boolean },
): string | undefined {
  if (value == null || value === "") {
    return undefined;
  }
  try {
    const parsed = new URL(value);
    // Only logo/hero URLs opt into this policy, and only while the containing
    // page is itself on loopback. That keeps a persisted development URL from
    // making a public login page request resources from each visitor's device.
    if (parsed.protocol === "http:" && loopbackHttp?.allowed && isCanonicalLoopbackHttpUrl(value)) {
      return parsed.toString();
    }
    if (parsed.protocol !== "https:") {
      const loopbackHint = loopbackHttp
        ? "; canonical loopback http is allowed only on loopback development pages"
        : "";
      issues.push(`${field} must use https (got "${parsed.protocol}"${loopbackHint}) — dropped.`);
      return undefined;
    }
    return parsed.toString();
  } catch {
    issues.push(`${field} is not a valid URL — dropped.`);
    return undefined;
  }
}
