import { FeatureStoryPage, featureMetadata } from "../../feature-story";
import { MappingFrame } from "../../mapping-frame";
import { departmentRuns } from "../../showcase/runs";

export const metadata = featureMetadata("social-login");

// The page is about what a provider knows landing in your own fields. The
// story is the recorded run (showcase/runs.ts): a department property added
// and mapped from the made-up Acme ID, dry-run and deployed, then a first
// sign-in through it that created the user with her department and no form.
// The picture is that sign-in, editable (mapping-frame.tsx): every edit is
// worked out by the docs' rules (showcase/acme-mapping.ts). The asks are
// what the docs say works today (apps/docs/content/docs/guides/
// social-sign-in.mdx): a custom OpenID Connect provider, its secret stored on
// the project; Google by name. Coming next is the roadmap's
// (choose-version/features.ts).
export default function SocialLoginPage() {
  return (
    <FeatureStoryPage
      slug="social-login"
      content={{
        story: {
          title: "Your customers' identity provider already knows each person's department.",
          ask: "Fill the department from Acme ID.",
          result:
            "A first sign-in through Acme ID now creates the user with their department, and no form to fill. The field and its mapping are in your repo, live as a release.",
          runs: departmentRuns,
          picture: <MappingFrame />,
          stacked: true,
        },
        asks: [
          {
            ask: "Add sign-in with our own OpenID Connect provider.",
            outcome:
              "Its button joins sign-in under the name you choose, and its client secret is stored on the project, never in a file.",
          },
          {
            ask: "Let people sign in with Google.",
            outcome:
              "Sign-in and sign-up show Continue with Google once you deploy, and a first sign-in creates the account.",
          },
        ],
        next: [
          "Ready-made GitHub, GitLab, Microsoft and Apple providers.",
          "Plain OAuth 2.0 providers.",
          "SAML identity providers.",
        ],
        docs: {
          title: "Add social sign-in",
          href: "/docs/guides/social-sign-in",
        },
      }}
    />
  );
}
