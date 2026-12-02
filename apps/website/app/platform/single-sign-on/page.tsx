import { FeatureSection, Points, SplitSection } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import { acmeSsoRuns } from "../../showcase/runs";
import { login, loginWithAcmeSso } from "../../showcase/sessions";
import { LoginStill, TerminalStill } from "../../stills";

export const metadata = featureMetadata("single-sign-on");

// The page tells the front page's second story (stories.tsx) in three
// statements: the login with Acme's button as the recorded run left it
// (showcase/sessions.ts, showcase/runs.ts), what the docs list the command
// writing (apps/docs/content/docs/guides/social-sign-in.mdx, What the
// command writes), and turning it off, `auth-method sso disable`, which
// keeps the connection's file and variables. Only OpenID Connect providers
// connect today, so the first statement's sentence names the protocol; SAML
// and plain OAuth 2.0 providers are on the roadmap
// (choose-version/features.ts) and not on the page.
export default function SingleSignOnPage() {
  const [withAcme] = loginWithAcmeSso.screens;
  const [without] = login.screens;
  return (
    <FeatureFrame
      slug="single-sign-on"
      docs={{
        title: "Connect an OpenID Connect provider",
        href: "/docs/guides/social-sign-in#connect-any-other-openid-connect-provider",
      }}
      wide
    >
      <SplitSection
        id="connect"
        title="Let Acme staff use their work accounts."
        line="Acme supplies its OpenID Connect issuer and client credentials. You register the callback with Acme and deploy the connection. People can then choose Acme SSO on your login."
        lead
      >
        <div className="flex flex-col gap-8">
          {withAcme && (
            <LoginStill screen={withAcme} label="The login with a Continue with Acme SSO button" />
          )}
          <TerminalStill runs={acmeSsoRuns} />
        </div>
      </SplitSection>

      <FeatureSection
        id="files"
        title="You keep the connection in your repo."
        line="The connection belongs to the project. Its button appears on the login flows that offer it, so adding Acme SSO does not by itself restrict sign-in to Acme’s team."
      >
        <Points
          mono
          items={[
            {
              lead: "idps/<slug>.json",
              line: "The connection: protocol, issuer, scopes, claim mapping, and the credentials as references.",
            },
            {
              lead: "schemas/<schema>.json",
              line: "The connection added to the user schema's single sign-on providers.",
            },
            {
              lead: "flows/<flow>.json",
              line: "The connection offered on the steps that sign in, and steps for a first sign-in.",
            },
            {
              lead: "Project variables",
              line: "The server uses the client credentials for the exchange. The secret is encrypted on the project and the repo holds only a reference.",
            },
          ]}
        />
      </FeatureSection>

      <SplitSection
        id="off"
        title="You turn it off without losing it."
        line="Its button leaves your login at the next deploy. Turning it back on won't ask for the secret again."
        flip
      >
        {without && <LoginStill screen={without} label="The login without the provider's button" />}
      </SplitSection>
    </FeatureFrame>
  );
}
