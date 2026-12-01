import { FeatureSection, Points, SplitSection, Tile, Tiles } from "../../feature-sections";
import { ComingNext, FeatureFrame, featureMetadata } from "../../feature-story";
import { passkeyFirstRuns, switchboardRuns } from "../../showcase/runs";
import { ENTRY_SCREENS } from "../../showcase/sessions";
import { LoginStill, TerminalStill } from "../../stills";

export const metadata = featureMetadata("sign-in-methods");

// The page is about the ways people sign in, passkeys before passwords,
// switched on for each kind of user, in three statements over stills. The
// first shows three of the sets of methods the recorded run deployed, each
// as the login's first screen (showcase/sessions.ts); the second the
// passkey-first setup's run; the third the guard's own refusal
// (showcase/runs.ts). The points are what the docs say works today
// (apps/docs/content/docs/guides/password-policy.mdx) and what the recorded
// sign-up's events show. Coming next is the roadmap's
// (choose-version/features.ts).
export default function SignInMethodsPage() {
  return (
    <FeatureFrame
      slug="sign-in-methods"
      docs={{
        title: "Turn password and passkey sign-in on and off",
        href: "/docs/guides/sign-in-methods",
      }}
      wide
    >
      <FeatureSection
        id="methods"
        title="You choose how people sign in."
        line="Passkeys, passwords and Google are switches on each kind of user. Any mix of them is one change away."
        lead
      >
        <Tiles columns="1-1-1">
          <Tile lead="Passkeys only." line="Sign-in is one step, with no password to type." cut>
            <LoginStill screen={ENTRY_SCREENS.P} label="The login with passkeys only" />
          </Tile>
          <Tile lead="Passwords only." line="An email, then a password." cut>
            <LoginStill screen={ENTRY_SCREENS.W} label="The login with passwords only" />
          </Tile>
          <Tile
            lead="All three."
            line="A passkey first, another way under it, and Google beside them."
            cut
          >
            <LoginStill
              screen={ENTRY_SCREENS.PWG}
              label="The login with passkeys, passwords and Google"
            />
          </Tile>
        </Tiles>
      </FeatureSection>

      <SplitSection
        id="passkey-first"
        title="You put passkeys first."
        line="Sign-in opens on a passkey, and a password is one tap away for anyone without one."
        points={[
          { lead: "One ask.", line: "Setup's passkey-first preset writes the flow for you." },
          { lead: "A release.", line: "It goes live as a release you can roll back." },
        ]}
        flip
      >
        <TerminalStill runs={passkeyFirstRuns} />
      </SplitSection>

      <SplitSection
        id="guard"
        title="You can't lock everyone out."
        line="Switching off the last way to sign in is refused until another one is on."
      >
        <TerminalStill runs={[switchboardRuns.passkeyGuard]} />
      </SplitSection>

      <FeatureSection id="rules" title="The rules are yours too.">
        <Points
          items={[
            {
              lead: "Your password rules.",
              line: "Ask for 20 characters, and new passwords need them once you deploy. Passwords people already have keep working.",
            },
            {
              lead: "For each kind of user.",
              line: "Every user type has its own switches, so partners can sign in differently from customers.",
            },
            {
              lead: "Checked on the server.",
              line: "Zitadel checks every passkey and password on its server, and every sign-up for bots.",
            },
          ]}
        />
      </FeatureSection>

      <ComingNext items={["Requiring multi-factor authentication.", "Password recovery."]} />
    </FeatureFrame>
  );
}
