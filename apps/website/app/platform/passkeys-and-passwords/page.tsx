import { BeforeAfterFrame } from "../../before-after-frame";
import { FeatureStoryPage, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";
import { passkeyRuns } from "../../showcase/runs";
import { loginWithPasskeys } from "../../showcase/sessions";

export const metadata = featureMetadata("passkeys-and-passwords");

// The story is the passkey actions the recorded run added to the sign-in and
// sign-up steps, committed and deployed (showcase/runs.ts), with sign-in
// before and after it. The asks are what the docs say works today
// (apps/docs/content/docs/guides/password-policy.mdx: a minimum above
// setup's 15, checked whenever a password is set; sign-in-methods.mdx:
// switching a method off, and the guard on the last one).
export default function PasskeysAndPasswordsPage() {
  return (
    <FeatureStoryPage
      slug="passkeys-and-passwords"
      content={{
        story: {
          title: "Your users are tired of typing passwords.",
          ask: "Add passkeys.",
          result:
            "Sign-in and sign-up offer a passkey now, beside the password. People who make one sign in with a touch, with no password to forget.",
          runs: passkeyRuns,
          picture: <BeforeAfterFrame {...loginWithPasskeys} reserve="28rem" />,
        },
        asks: [
          {
            ask: "Require 20-character passwords.",
            outcome:
              "New passwords need 20 characters once you deploy. Passwords people already have keep working.",
          },
          {
            ask: "Turn passwords off.",
            outcome:
              "They're off in your login once you deploy. Anyone who only has a password needs another way in first.",
          },
        ],
        points: [
          "Passkeys and passwords, each switched on or off in your user schema.",
          "A password policy in your repo, checked whenever a password is set.",
          "The last way to sign in can't be switched off without a confirmation.",
        ],
        hood: HOODS["passkeys-and-passwords"],
        docs: {
          title: "Turn password and passkey sign-in on and off",
          line: "The guide in the docs: offer passkeys, switch passwords off, and what each step offers.",
          href: "/docs/guides/sign-in-methods",
        },
        questions: [
          {
            question: "Which ways to sign in are there?",
            answer: "Passwords, passkeys, and Google or any OpenID Connect provider.",
          },
          {
            question: "What if someone forgets their password?",
            answer:
              "For now you set a new one for them through the API. The login can't send a reset email yet.",
          },
          {
            question: "Can I turn a way to sign in off?",
            answer:
              "Yes. Your agent takes it out of your login flow and your user schema, and the last way to sign in stays until you confirm.",
          },
        ],
      }}
    />
  );
}
