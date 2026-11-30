import { FeatureStoryPage, featureMetadata } from "../../feature-story";
import { passkeyFirstRuns } from "../../showcase/runs";
import { SwitchboardFrame } from "../../switchboard-frame";

export const metadata = featureMetadata("sign-in-methods");

// Passkey-first: the page is about the ways people sign in, passkeys before
// passwords, switched on for each kind of user. The story is setup with the
// passkey-first preset, recorded and deployed (showcase/runs.ts); its
// picture is the switchboard, every set of methods it reaches deployed in
// the same recorded run, with each switch's command and the guard's own
// refusal. The ask is what the docs say works today
// (apps/docs/content/docs/guides/password-policy.mdx). Coming next is the roadmap's (choose-version/features.ts)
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
        next: ["Requiring multi-factor authentication.", "Password recovery."],
        docs: {
          title: "Turn password and passkey sign-in on and off",
          href: "/docs/guides/sign-in-methods",
        },
      }}
    />
  );
}
