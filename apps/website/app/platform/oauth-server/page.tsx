import { OAuthSwitchPicture } from "../../feature-pictures";
import { FeatureSection, Points, SplitSection } from "../../feature-sections";
import { ComingNext, FeatureFrame, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";

export const metadata = featureMetadata("oauth-server");

// What ships with CLI 0.10.0 (apps/cli/CHANGELOG.md, #3378, #3355, #3261;
// apps/docs/content/docs/guides/enable-oauth.mdx): `settings oauth enable`
// writes the switch, `deploy` ships it and the applications declared in
// .zitadel/applications/, and the issuer's metadata answers at the app's own
// address. Sign-in through it does not work end to end yet: the login issues
// no authorization codes (the 0.10.0 changelog entry,
// apps/website/changelog/turn-on-oauth-from-the-cli.md on main), so nothing
// here says another app signs people in today. No OpenID Connect, MCP or
// partner APIs either. The first picture is the recorded run
// (showcase/runs.ts), the second the metadata as the docs give it
// (hoods.tsx); Coming next is the roadmap's (choose-version/features.ts):
// the OpenID Connect and OAuth 2.0 provider for other apps, MCP
// authorization and dynamic client registration.
export default function OAuthServerPage() {
  return (
    <FeatureFrame
      slug="oauth-server"
      docs={{ title: "Turn on the OAuth authorization server", href: "/docs/guides/enable-oauth" }}
      wide
    >
      <SplitSection
        id="switch"
        title="You turn it on with one switch."
        line="The switch is a file in your repo, and it goes live as a release."
        lead
      >
        <OAuthSwitchPicture />
      </SplitSection>

      <SplitSection
        id="address"
        title="It answers at your app's own address."
        line="The issuer is your domain, not ours. This is the metadata it serves once the switch is live."
        flip
      >
        {HOODS["oauth-server"].artifact}
      </SplitSection>

      <FeatureSection id="clients" title="You declare what may connect.">
        <Points
          items={[
            {
              lead: "Each app is a client.",
              line: "Give your dashboard its own client: a file in your repo, live with your next deploy.",
            },
            {
              lead: "Secrets stay out of files.",
              line: "A client's secret is a project variable, never a line in your repo.",
            },
            {
              lead: "Off is one change too.",
              line: "Turn the switch off, and the issuer stops answering at your next deploy.",
            },
          ]}
        />
      </FeatureSection>

      <ComingNext
        items={[
          "Your other apps sign people in through your login, with OAuth 2.0 and OpenID Connect.",
          "Sign-in for agents calling MCP servers.",
          "Agents and MCP clients register themselves.",
        ]}
      />
    </FeatureFrame>
  );
}
