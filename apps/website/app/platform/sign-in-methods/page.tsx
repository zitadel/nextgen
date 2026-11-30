import { FeatureStoryPage, featureMetadata } from "../../feature-story";
import { passkeyFirstRuns } from "../../showcase/runs";
import { SwitchboardFrame } from "../../switchboard-frame";

export const metadata = featureMetadata("sign-in-methods");

// Passkey-first: the page is about the ways people sign in, passkeys before
// passwords, switched on for each kind of user. The story is setup with the
// passkey-first preset, recorded and deployed (showcase/runs.ts); its
// picture is the switchboard, every set of methods it reaches deployed in
// the same recorded run, with each switch's command and the guard's own
// refusal. The asks and the point are what the docs say works today
// (apps/docs/content/docs/guides/sign-in-methods.mdx; password-policy.mdx;
// packages/config/defaults/README-policies.md: the sign-up proof of work and
// rate limit). Coming next is the roadmap's (choose-version/features.ts)
// beyond the methods the switchboard already greys.
export default function SignInMethodsPage() {
  return (
    <FeatureStoryPage
      slug="sign-in-methods"
      content={{
        story: {
          title: "Your users are tired of typing passwords.",
          ask: "Make passkeys the first thing people see.",
          result:
            "Sign-in opens on a passkey now, and a password is one tap away for anyone without one. It went live as a release you can roll back.",
          runs: passkeyFirstRuns,
          picture: <SwitchboardFrame />,
          stacked: true,
        },
        asks: [
          {
            ask: "Require 20-character passwords.",
            outcome:
              "New passwords need 20 characters once you deploy. Passwords people already have keep working.",
          },
        ],
        points: [
          "Every sign-up with a password or a passkey solves a proof of work in the browser and is rate-limited before an account exists.",
          "A password policy in your repo, checked whenever a password is set.",
        ],
        next: ["Requiring multi-factor authentication.", "Password recovery."],
        docs: {
          title: "Turn password and passkey sign-in on and off",
          href: "/docs/guides/sign-in-methods",
        },
        questions: [
          {
            question: "Can people sign in with a passkey and no password at all?",
            answer: "Yes. Switch passwords off, and people sign up and in with a passkey alone.",
          },
          {
            question: "What if someone forgets their password?",
            answer:
              "For now you set a new one for them through the API. The login can't send a reset email yet.",
          },
        ],
      }}
    />
  );
}
