import { FeatureSection, Points } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import { featureOf, featurePath } from "../../platform";

export const metadata = featureMetadata("saml");

// Prototype B: a planned feature Zitadel v4 has today, added to show how the
// In v4 tag reads on a second page. Nothing of SAML is built
// (choose-version/features.ts: SAML identity providers and SAML 2.0 identity
// provider, both on the roadmap), so the page says in the future tense what
// it will do, on both sides: a customer's SAML provider signing people in to
// your app, and your app as the SAML provider for other apps. A short page
// until the design is settled.

export default function SamlPage() {
  return (
    <FeatureFrame slug="saml" wide>
      <FeatureSection id="both-sides" title="SAML, both ways.">
        <Points
          as="cards"
          items={[
            {
              lead: "A customer's SAML provider.",
              line: "Connect a customer's SAML identity provider to its team, and its people will sign in with their work accounts.",
            },
            {
              lead: "Your app as the SAML provider.",
              line: "Apps that only speak SAML will sign people in through your app's own address.",
            },
            {
              lead: "One person, one account.",
              line: "Someone who signs in through SAML will be the same user as through any other way in.",
            },
          ]}
        />
        <p className="mt-12 max-w-3xl text-pretty text-[0.9375rem] text-text-secondary leading-6 md:mt-16">
          <strong className="font-medium text-text-primary">Until it ships.</strong> A customer's
          OpenID Connect provider works today.{" "}
          <a
            href={featurePath("enterprise-sso")}
            className="text-text-primary underline decoration-border-secondary underline-offset-4 transition-colors hover:decoration-text-primary"
          >
            See {featureOf("enterprise-sso").name}
          </a>
          .
        </p>
      </FeatureSection>
    </FeatureFrame>
  );
}
