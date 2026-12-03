import { FeatureSection, Points } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import { featureOf, featurePath } from "../../platform";

export const metadata = featureMetadata("authorization");

// Prototype B: a planned feature Zitadel v4 has today, added to show how the
// In v4 tag reads on a second page. What ships is project administration
// roles only (choose-version/features.ts: roles and grants, partial; no
// application roles yet), so the page says in the future tense what roles
// for your app's users will do. Fine-grained authorization is on the
// roadmap and not in v4, so the page doesn't promise it. A short page until
// the design is settled.

export default function AuthorizationPage() {
  return (
    <FeatureFrame slug="authorization" wide>
      <FeatureSection id="roles" title="Roles your app checks.">
        <Points
          as="cards"
          items={[
            {
              lead: "Your roles, in your repo.",
              line: "You will define your app's roles like the rest of your configuration, and review each change.",
            },
            {
              lead: "For users and whole teams.",
              line: "Give a role to one user, or to a customer's whole team at once.",
            },
            {
              lead: "In the token.",
              line: "Your app will read a user's roles from the token it already checks.",
            },
          ]}
        />
        <p className="mt-12 max-w-3xl text-pretty text-[0.9375rem] text-text-secondary leading-6 md:mt-16">
          <strong className="font-medium text-text-primary">Until it ships.</strong> Who may change
          your Zitadel project is set today.{" "}
          <a
            href={featurePath("project-access")}
            className="text-text-primary underline decoration-border-secondary underline-offset-4 transition-colors hover:decoration-text-primary"
          >
            See {featureOf("project-access").name}
          </a>
          .
        </p>
      </FeatureSection>
    </FeatureFrame>
  );
}
