import { BrandFrame } from "../../brand-frame";
import { MappingFrame } from "../../mapping-frame";
import { BrowserFrame } from "../../showcase/browser-frame";
import { LoginFlow } from "../../showcase/login-preview";
import { ENTRY_SCREENS, login, registrationWithRequiredCompany } from "../../showcase/sessions";
import { SolutionPage, solutionMetadata } from "../../solution-page";

export const metadata = solutionMetadata("b2c");

// A consumer app's journey, each step what its feature page proves with a
// recording, its picture that page's or its end state: the login in the
// app, in its own styles (Embedded login); the passkey-first sign-in
// (Sign-in methods' recorded setup); a first sign-in through an OpenID
// Connect provider filling the user's fields (Social login's recorded Acme
// ID sign-in); a field of your own asked at sign-up (User management's
// recorded company run). The sign-up protection is the docs'
// (packages/config/defaults/README-policies.md). Coming next is the
// roadmap's (choose-version/features.ts).
export default function B2CPage() {
  const signUp = registrationWithRequiredCompany.after;
  return (
    <SolutionPage
      slug="b2c"
      steps={[
        {
          title: "Sign-up inside your app.",
          line: "The sign-up and sign-in screens are components in your app, styled from your own stylesheet.",
          feature: "embedded-login",
          picture: <BrandFrame reserve="26rem" />,
        },
        {
          title: "Passkeys first.",
          line: "Sign-in opens on a passkey, with a password one tap away for anyone without one.",
          feature: "sign-in-methods",
          picture: (
            <BrowserFrame url={login.url} showResult>
              <LoginFlow screens={[ENTRY_SCREENS.PW]} />
            </BrowserFrame>
          ),
        },
        {
          title: "The accounts people already have.",
          line: "Google or any OpenID Connect provider: a first sign-in creates the user, with what the provider knows in your fields.",
          feature: "social-login",
          picture: <MappingFrame still />,
        },
        {
          title: "Your own fields at sign-up.",
          line: "Add a field to your user schema, ask for it at sign-up, and it goes live as a release.",
          feature: "user-management",
          picture: (
            <BrowserFrame url={signUp.url} showResult>
              <LoginFlow screens={signUp.screens} />
            </BrowserFrame>
          ),
        },
      ]}
      note="Every sign-up with a password or a passkey solves a proof of work before the account exists, and sign-ups are rate-limited."
      next={[
        "Password recovery.",
        "Multi-factor authentication.",
        "One-time codes by email or SMS.",
      ]}
    />
  );
}
