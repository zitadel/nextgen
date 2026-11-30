import { FeaturePlannedPage, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";
import { links } from "../../links";

export const metadata = featureMetadata("scim");

// Nothing of SCIM is built: no endpoint in the API, no command, no guide. So
// the page says what works in its place today (a customer's single sign-on
// creates each person at their first sign-in,
// apps/docs/content/docs/guides/social-sign-in.mdx, register-sso), that SCIM
// is planned, and that Zitadel v4 has it now (choose-version/features.ts,
// SCIM 2.0 provisioning under Protocols and tokens).
export default function ScimPage() {
  return (
    <FeaturePlannedPage
      slug="scim"
      content={{
        standing: HOODS.scim,
        meanwhile: [
          {
            name: "Connect a customer's single sign-on",
            line: "The guide in the docs: their people sign in with their work accounts, and the first sign-in creates each one.",
            href: "/docs/guides/social-sign-in#connect-any-other-openid-connect-provider",
          },
          {
            name: "Choose a version",
            line: "Zitadel v4 provisions people through SCIM today. Compare what each version has.",
            href: `${links.chooseVersion}#protocols`,
          },
        ],
      }}
    />
  );
}
