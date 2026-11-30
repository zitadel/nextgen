import { FeaturePlannedPage, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";
import { links } from "../../links";

export const metadata = featureMetadata("scim");

// Nothing of SCIM is built: no endpoint in the API, no command, no guide. So
// the page says what works in its place today (a customer's single sign-on
// creates each person at their first sign-in,
// apps/docs/content/docs/guides/social-sign-in.mdx, register-sso), that SCIM
// is planned, and that Zitadel v4 has it now (choose-version/features.ts,
// SCIM 2.0 provisioning under Protocols and tokens). Nothing removes a person
// when a directory does, so the last answer says how to do it by hand
// (`user delete`).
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
        questions: [
          {
            question: "Can Okta or Entra ID push users into my app?",
            answer: "Not yet: SCIM is planned for Zitadel Next. Zitadel v4 has it today.",
          },
          {
            question: "How do a customer's people get accounts until then?",
            answer:
              "Through single sign-on: the first sign-in with their work account creates their account.",
          },
          {
            question: "Do people lose access when they leave the directory?",
            answer:
              "Not on their own yet. Until SCIM ships, ask your agent to delete the user of someone who leaves.",
          },
        ],
      }}
    />
  );
}
