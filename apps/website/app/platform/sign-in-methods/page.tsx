import { FeaturePicturePage, featureMetadata } from "../../feature-story";
import { passkeyFirstRuns } from "../../showcase/runs";
import { SwitchboardFrame } from "../../switchboard-frame";

export const metadata = featureMetadata("sign-in-methods");

// Passkey-first: the page is about the ways people sign in, passkeys before
// passwords, switched on for each kind of user. Its picture is the
// switchboard, straight under the title: every set of methods it reaches
// was deployed in one recorded run (showcase/runs.ts), with each switch's
// command and the guard's own refusal. The first ask is setup with the
// passkey-first preset, recorded and deployed, its run in the fold; the
// second is what the docs say works today
// (apps/docs/content/docs/guides/password-policy.mdx). Coming next is the
// roadmap's (choose-version/features.ts) beyond the methods the switchboard
// already greys.
export default function SignInMethodsPage() {
  return (
    <FeaturePicturePage
      slug="sign-in-methods"
      content={{
        label: "The sign-in methods as switches, beside the login they make",
        picture: <SwitchboardFrame />,
        asks: [
          {
            ask: "Make passkeys the first thing people see.",
            outcome:
              "Sign-in opens on a passkey, and a password is one tap away for anyone without one. It goes live as a release you can roll back.",
            runs: passkeyFirstRuns,
          },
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
