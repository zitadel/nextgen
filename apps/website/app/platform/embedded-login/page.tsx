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
        title="Put the login on a page you already own."
        line="Mount the login component on your sign-in route. The buttons, fields and headings take their colours, corners and type from your stylesheet."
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
        line="The component picks English, German or Italian from the browser. Override a single error message or field label and keep the rest of the translation."
        flip
      >
        {anmelden && <LoginStill screen={anmelden} label="The login in German" />}
      </SplitSection>

      <SplitSection
        id="flow"
        title="You own the flow."
        line="Choose where to ask for an email, a password or a company name by editing the steps in your login flow."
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
        title="Your app gets a verified session."
        line="Zitadel checks the credential and decides which step comes next. After sign-in, your SDK validates the session to protect routes in your app."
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
