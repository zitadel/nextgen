import { OAuthSwitchPicture } from "../../feature-pictures";
import { FeatureSection, Points, SplitSection } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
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
// (hoods.tsx). The last point says what is not there yet, since the page
// would be false without it; the roadmap's MCP authorization and dynamic
// client registration (choose-version/features.ts) are not on the page.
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
              line: "Give your dashboard its own client: a file in your repo, its secret a project variable, live with your next deploy.",
            },
            {
              lead: "Off is one change too.",
              line: "Turn the switch off, and the issuer stops answering at your next deploy.",
            },
            {
              lead: "Not yet: signing people in.",
              line: "Today it serves its metadata and holds your clients. Your other apps signing people in through it is planned.",
            },
          ]}
        />
      </FeatureSection>
    </FeatureFrame>
  );
}
