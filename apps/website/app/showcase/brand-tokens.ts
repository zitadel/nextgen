// The base layer of --zl-* custom properties the login previews'
// atoms read (login-preview.tsx), dark and light, from the package's tokens.

type TokenTree = { readonly [key: string]: string | number | TokenTree };

/**
 * Every --zl-* custom property at its default, the dark side, from the
 * package's own token objects: `cssVars` names each token as the generated
 * stylesheet does (`var(--zl-card-foreground)`), `tokens` holds its value,
 * at the same place in the same tree. An atom on its own reads them from its
 * ancestors; `<zitadel-login>` would bring them itself.
 */
export function baseProperties(tokens: TokenTree, cssVars: TokenTree): Record<string, string> {
  const properties: Record<string, string> = {};
  const walk = (values: TokenTree, names: TokenTree) => {
    for (const [key, value] of Object.entries(values)) {
      const name = names[key];
      if (typeof value === "object") {
        if (typeof name === "object") {
          walk(value, name);
        }
      } else if (typeof name === "string") {
        properties[name.slice("var(".length, -")".length)] = String(value);
      }
    }
  };
  walk(tokens, cssVars);
  // The faces as an app's login shows them: Arimo, here under next/font's
  // name. The heading token names APK Futural first, a licensed face that
  // Zitadel's own sites load and an app does not (ADR 025), so an app's
  // headings fall back to Arimo too.
  const arimo = "var(--font-arimo), system-ui, sans-serif";
  properties["--zl-font-family-sans"] = arimo;
  properties["--zl-font-family-heading"] = arimo;
  return properties;
}

/**
 * The --zl-* properties the light side changes, from the package's generated
 * stylesheet: its token objects hold the dark side only. Laid over the base
 * layer, they paint the login as `<zitadel-login theme="light">` would.
 */
export function lightProperties(tokensCss: string, selector: string): Record<string, string> {
  const start = tokensCss.indexOf(`${selector} {`);
  const block = start < 0 ? "" : tokensCss.slice(start, tokensCss.indexOf("}", start));
  return Object.fromEntries(
    [...block.matchAll(/(--zl-[\w-]+):\s*([^;]+);/g)].map(([, name, value]) => [name, value]),
  );
}
