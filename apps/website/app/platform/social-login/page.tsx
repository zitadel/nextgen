import { BeforeAfterFrame } from "../../before-after-frame";
import { FeatureStoryPage, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";
import { googleRuns } from "../../showcase/runs";
import { loginWithGoogle } from "../../showcase/sessions";

export const metadata = featureMetadata("social-login");

// The story is Google, connected with a made-up client ID and deployed by
// the recorded run (showcase/runs.ts), with sign-in before and after it; no
// real Google client signed in. The asks, points and questions are what the
// docs say works today (apps/docs/content/docs/guides/social-sign-in.mdx):
// Google and custom OpenID Connect providers only; `claim_mapping` filling a
// property you add, which the dry run checks against the schema; a first
// sign-in that registers the user, without a form when the claims fill every
// required property; the secret stored on the project as a variable. A
// Google sign-in never joins an account that has a password. Coming next is
// the roadmap's (choose-version/features.ts).
export default function SocialLoginPage() {
  return (
    <FeatureStoryPage
      slug="social-login"
      content={{
        story: {
          title: "New visitors stop at “Create your password.”",
          ask: "Let people sign in with Google.",
          result:
            "Sign-in and sign-up show Continue with Google, and a first sign-in creates the account. It went live as one release you can roll back.",
          runs: googleRuns,
          picture: <BeforeAfterFrame {...loginWithGoogle} reserve="28rem" />,
        },
        asks: [
          {
            ask: "Add sign-in with our own OpenID Connect provider.",
            outcome:
              "Its button joins your sign-in under the name you choose, once the provider knows the callback and you deploy.",
          },
          {
            ask: "Fill each user's department from our provider.",
            outcome:
              "A first sign-in copies the provider's department into the user's own field. The dry run stops a mapping to a field your schema doesn't have.",
          },
        ],
        points: [
          "The provider's claims fill your own user fields. When they fill every required one, a first sign-in skips the sign-up form.",
          "Each connection is a file in your repo. Its client secret is kept on the project, never in the file.",
        ],
        hood: HOODS["social-login"],
        next: [
          "Ready-made GitHub, GitLab, Microsoft and Apple providers.",
          "Plain OAuth 2.0 providers.",
          "SAML identity providers.",
        ],
        docs: {
          title: "Add social sign-in",
          href: "/docs/guides/social-sign-in",
        },
        questions: [
          {
            question: "Which providers work?",
            answer:
              "Google, and any provider that publishes OpenID Connect discovery. Plain OAuth providers such as GitHub can't be connected yet.",
          },
          {
            question: "What if someone already has a password account with that email?",
            answer:
              "The two stay separate for now. They're asked to sign in the way they signed up.",
          },
        ],
      }}
    />
  );
}
