import { OAuthSwitchPicture } from "../../feature-pictures";
import { FeatureStoryPage, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";
import { oauthRuns } from "../../showcase/runs";

export const metadata = featureMetadata("oauth-server");

// What ships with CLI 0.10.0 (apps/cli/CHANGELOG.md, #3378, #3355, #3261;
// apps/docs/content/docs/guides/enable-oauth.mdx): `settings oauth enable`
// writes the switch, `deploy` ships it and the applications declared in
// .zitadel/applications/, and the issuer's metadata answers at the app's own
// address. Sign-in through it does not work end to end yet: the login issues
// no authorization codes (the 0.10.0 changelog entry,
// apps/website/changelog/turn-on-oauth-from-the-cli.md on main), so nothing
// here says another app signs people in today. No OpenID Connect, MCP or
// partner APIs either. The story is the recorded run (showcase/runs.ts);
// Coming next is the roadmap's (choose-version/features.ts): the OpenID
// Connect and OAuth 2.0 provider for other apps, MCP authorization and
// dynamic client registration.
export default function OAuthServerPage() {
  return (
    <FeatureStoryPage
      slug="oauth-server"
      content={{
        story: {
          title: "Your admin dashboard should sign people in through your app.",
          ask: "Turn on our OAuth server.",
          result:
            "The switch is a file in your repo now, and it went live as a release on your app's address.",
          runs: oauthRuns,
          picture: <OAuthSwitchPicture />,
        },
        asks: [
          {
            ask: "Give our dashboard its own client.",
            outcome:
              "Its client is a file in your repo, its secret a project variable, and it goes live with your next deploy.",
          },
          {
            ask: "Turn the OAuth server off.",
            outcome:
              "The switch goes off in your repo, and the issuer stops answering at your next deploy.",
          },
        ],
        points: [
          "An authorization server for your project, its issuer your app's own address.",
          "On with one switch, a file in your repo that goes live as a release.",
          "Your other apps declared as its clients, each in a file of its own.",
        ],
        hood: HOODS["oauth-server"],
        next: [
          "Your other apps sign people in through your login, with OAuth 2.0 and OpenID Connect.",
          "Sign-in for agents calling MCP servers.",
          "Agents and MCP clients register themselves.",
        ],
        docs: {
          title: "Turn on the OAuth authorization server",
          line: "The guide in the docs: write the switch, deploy it, and check that its metadata answers.",
          href: "/docs/guides/enable-oauth",
        },
        questions: [
          {
            question: "Can my other apps sign in through it today?",
            answer:
              "Not yet end to end: the login doesn't issue authorization codes yet. The switch, the issuer's metadata and your apps' clients ship today.",
          },
          {
            question: "Where is the issuer?",
            answer:
              "At your app's own address, under /__nextgen/oauth/ and your project's ID, through your server SDK's proxy.",
          },
          {
            question: "Which flow does it serve?",
            answer:
              "The authorization code flow with PKCE, for apps that keep a secret on their server. Its metadata says so.",
          },
        ],
      }}
    />
  );
}
