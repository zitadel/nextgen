import { FeatureStoryPage, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";
import { acmeSsoRuns } from "../../showcase/runs";
import { SSO_HEIGHT } from "../../stories";
import { SsoFrame } from "../../sso-frame";

export const metadata = featureMetadata("single-sign-on");

// The story is the front page's second (stories.tsx), told from the moment
// Acme's details arrive. Its result says only what the recorded run shows
// (showcase/runs.ts): the connection written to one file, and the release
// live. The asks are what the docs say works today
// (apps/docs/content/docs/guides/social-sign-in.mdx): `idp list`, and
// `auth-method sso disable`, which keeps the connection's file and variables.
export default function SingleSignOnPage() {
  return (
    <FeatureStoryPage
      slug="single-sign-on"
      content={{
        story: {
          title: "Acme sends you the details of their single sign-on.",
          ask: "Connect Acme's single sign-on with the details they sent.",
          result:
            "Your login offers Acme SSO now, so Acme's people sign in at their own provider. The connection is a file in your repo, and it went live as a release.",
          runs: acmeSsoRuns,
          picture: <SsoFrame reserve={SSO_HEIGHT} />,
        },
        asks: [
          {
            ask: "Which sign-in providers are connected?",
            outcome: "Each connection, with the name on its button and when it was added.",
          },
          {
            ask: "Turn off Acme's single sign-on.",
            outcome:
              "Its button leaves your login at the next deploy, and turning it back on won't ask for the secret again.",
          },
        ],
        hood: HOODS["single-sign-on"],
        docs: {
          title: "Connect an OpenID Connect provider",
          href: "/docs/guides/social-sign-in#connect-any-other-openid-connect-provider",
        },
        questions: [
          {
            question: "Which identity providers can my customers bring?",
            answer:
              "Any that speaks OpenID Connect and publishes its discovery document, such as Okta or Microsoft Entra ID. SAML and plain OAuth 2.0 providers can't be connected yet.",
          },
        ],
      }}
    />
  );
}
