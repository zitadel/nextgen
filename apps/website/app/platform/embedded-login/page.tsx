import { BandSection, FeatureSection, Points, Tile, Tiles } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import { FRAMEWORKS } from "../../frameworks";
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
      <FeatureSection
        id="yours"
        title="One login, made yours three ways."
        line="The same component sits in your app each time. What changes is what you decide."
        lead
      >
        <Tiles columns="1-1-1">
          <Tile
            lead="Your look."
            line="Your colour, your corners and your type, from your app's stylesheet."
            top
            tall
          >
            {signIn && (
              <LoginStill
                screen={signIn}
                label="The login in a brand's colour, with round corners and serif headings"
                choice={{ color: COLORS[1].value, corners: "round", headings: "serif" }}
              />
            )}
          </Tile>
          <Tile
            lead="Your words."
            line="Any text on any screen, in English, German or Italian."
            top
            tall
          >
            {anmelden && <LoginStill screen={anmelden} label="The login in German" />}
          </Tile>
          <Tile
            lead="Your flow."
            line="Which step comes first and what each asks. Here, email and password on one screen."
            top
            tall
          >
            {oneScreen && (
              <LoginStill
                screen={oneScreen}
                label="The login asking for email and password at once"
              />
            )}
          </Tile>
        </Tiles>
      </FeatureSection>

      <FeatureSection id="depth" title="As deep as you want to go." band>
        <Points
          as="rows"
          items={[
            {
              lead: "In your framework.",
              line: `Components for ${FRAMEWORKS.length} frameworks, ${FRAMEWORKS.slice(0, 3).join(", ")} among them.`,
            },
            {
              lead: "A few lines of CSS, or the whole template.",
              line: "No theme to build and no component to fork. If you want more, eject the template into your repo and change the markup itself.",
            },
            {
              lead: "A flow that is a file.",
              line: "Password first, passkey first or everything on one screen: the steps are a file in your repo.",
            },
          ]}
        />
      </FeatureSection>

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
