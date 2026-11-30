import { BeforeAfterFrame } from "../../before-after-frame";
import { FeatureStoryPage, featureMetadata } from "../../feature-story";
import { passkeyRuns } from "../../showcase/runs";
import { loginWithPasskeys } from "../../showcase/sessions";

export const metadata = featureMetadata("sign-in-methods");

// Passkey-first: the page is about the ways people sign in, passkeys before
// passwords. The story is the passkey actions the recorded run added to the
// sign-in and sign-up steps, committed and deployed (showcase/runs.ts), with
// sign-in before and after it. The asks, points and questions are what the
// docs say works today (apps/docs/content/docs/guides/sign-in-methods.mdx:
// `x-auth-methods` per schema, the passkey-first preset's entry step,
// switching a method off, a passkey-only flow; password-policy.mdx;
// packages/config/defaults/README-policies.md: the sign-up proof of work and
// rate limit, applied with or without the policy file). Coming next is the
// roadmap's (choose-version/features.ts): TOTP, security keys, requiring a
// second factor, one-time codes, password recovery.
export default function SignInMethodsPage() {
  return (
    <FeatureStoryPage
      slug="sign-in-methods"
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
            ask: "Make passkeys the first thing people see.",
            outcome:
              "Sign-in opens on a passkey, with email and password one tap away, once you deploy.",
          },
          {
            ask: "Turn passwords off.",
            outcome:
              "They're off in your login once you deploy. Anyone who only has a password needs another way in first.",
          },
        ],
        points: [
          "Passkeys, passwords and social sign-in, each switched on or off for each kind of user.",
          "Every sign-up with a password or a passkey solves a proof of work in the browser and is rate-limited before an account exists.",
          "A password policy in your repo, checked whenever a password is set.",
        ],
        next: [
          "Authenticator apps and security keys, and requiring a second factor.",
          "One-time codes by email or SMS.",
          "Password recovery.",
        ],
        docs: {
          title: "Turn password and passkey sign-in on and off",
          href: "/docs/guides/sign-in-methods",
        },
        questions: [
          {
            question: "Can people sign in with a passkey and no password at all?",
            answer:
              "Yes. A passkey-only flow signs people up and in with a passkey alone, and the docs show one.",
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
