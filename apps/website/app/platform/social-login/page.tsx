import { BeforeAfterFrame } from "../../before-after-frame";
import { FeatureStoryPage, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";
import { googleRuns } from "../../showcase/runs";
import { loginWithGoogle } from "../../showcase/sessions";

export const metadata = featureMetadata("social-login");

// The story is Google, connected with a made-up client ID and deployed by
// the recorded run (showcase/runs.ts), with sign-in before and after it; no
// real Google client signed in. The asks and points are what the docs say
// works today (apps/docs/content/docs/guides/social-sign-in.mdx): Google and
// custom OpenID Connect providers only, a first sign-in that registers the
// user, `sso disable`, and the secret stored on the project. A Google
// sign-in never joins an account that has a password.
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
            ask: "Remove the Google button.",
            outcome:
              "Google's off your sign-in once you deploy. Anyone who only ever signed in with Google needs another way in.",
          },
        ],
        points: [
          "Google, or any provider that publishes OpenID Connect discovery.",
          "One change adds its button to sign-in, sign-up and the password step.",
          "The client secret is stored encrypted on your project, never in your repo.",
        ],
        hood: HOODS["social-login"],
        docs: {
          title: "Add social sign-in",
          line: "The guide in the docs: connect Google or any OpenID Connect provider, and map its claims.",
          href: "/docs/guides/social-sign-in",
        },
        questions: [
          {
            question: "Which providers work?",
            answer:
              "Google, and any provider that publishes OpenID Connect discovery. Plain OAuth providers such as GitHub can't be connected yet.",
          },
          {
            question: "Where does the client secret go?",
            answer:
              "It's stored on your project, encrypted. The connection's file in your repo holds only references.",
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
