import { BandSection, SplitSection } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import { COLORS } from "../../showcase/brand-tokens";
import { SIGN_IN_EVENTS, signInScreens } from "../../showcase/login-ownership";
import { LoginStill, RowsStill } from "../../stills";

export const metadata = featureMetadata("embedded-login");

// You own the experience, Zitadel owns the security: three statements of
// what is yours, each beside the login as a still, then one of what stays
// Zitadel's. The look is the app's stylesheet (guides/customize-design.mdx),
// the words the login's `locales` (guides/customize-copy.mdx), the flow a
// file (guides/edit-login-flow.mdx), each flow deployed in the recorded run
// (showcase/runs.ts); the whole template is `branding eject`
// (packages/config/defaults/README-branding.md). The band is the server's
// events of the recorded sign-in through setup's flow
// (showcase/login-ownership.ts).
export default function EmbeddedLoginPage() {
  const [signIn] = signInScreens("password-first", "en");
  const [anmelden] = signInScreens("password-first", "de");
  const [oneScreen] = signInScreens("one-screen", "en");
  return (
    <FeatureFrame
      slug="embedded-login"
      docs={{ title: "Customize the login design", href: "/docs/guides/customize-design" }}
      wide
    >
      <SplitSection
        id="look"
        title="You own the look."
        line="The login takes your colour, your corners and your type from your app's stylesheet."
        points={[
          { lead: "A few lines of CSS.", line: "No theme to build and no component to fork." },
          {
            lead: "Or the whole template.",
            line: "Eject it into your repo and change the markup itself.",
          },
        ]}
        lead
      >
        {signIn && (
          <LoginStill
            screen={signIn}
            label="The login in a brand's colour, with round corners and serif headings"
            choice={{ color: COLORS[1].value, corners: "round", headings: "serif" }}
          />
        )}
      </SplitSection>

      <SplitSection
        id="words"
        title="You own the words."
        line="Any text on any screen can be yours, in English, German or Italian."
        flip
      >
        {anmelden && <LoginStill screen={anmelden} label="The login in German" />}
      </SplitSection>

      <SplitSection
        id="flow"
        title="You own the flow."
        line="Which step comes first, and what each one asks for, is a file in your repo."
        points={[
          { lead: "Password first.", line: "The email, then the password: what setup writes." },
          { lead: "Passkey first.", line: "A passkey to start, another way under it." },
          { lead: "One screen.", line: "The email and the password together." },
        ]}
      >
        {oneScreen && (
          <LoginStill screen={oneScreen} label="The login asking for email and password at once" />
        )}
      </SplitSection>

      <BandSection
        id="security"
        title="Zitadel owns the security."
        line="Every answer is checked on Zitadel's server, which decides the next screen and issues the session."
      >
        <RowsStill
          className="rounded-b-none border-b-0"
          rows={SIGN_IN_EVENTS.map(({ type, check, caption }) => [
            <span key={type}>
              {type}
              {check && <span className="text-text-muted"> {check}</span>}
            </span>,
            caption,
          ])}
        />
      </BandSection>
    </FeatureFrame>
  );
}
