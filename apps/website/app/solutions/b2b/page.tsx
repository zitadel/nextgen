import { TeamsPicture } from "../../feature-pictures";
import { SolutionPage, solutionMetadata } from "../../solution-page";
import { SsoFrame } from "../../sso-frame";
import { DanaEvents, Deployments, SSO_HEIGHT } from "../../stories";

export const metadata = solutionMetadata("b2b");

// A business customer's journey, each step what its feature page proves
// with a recording, its picture that page's: a team for each customer,
// its name its own (Teams' recorded run); their own single sign-on on your
// login (Single sign-on's recorded Acme connection); a failed sign-in
// explained from its events (Events' recorded Dana); every change a release
// to roll back (Releases' recorded history). No roles for your app's users
// or your customers' admins, and no customer managing its own team: neither
// ships. Coming next is the roadmap's (choose-version/features.ts).
export default function B2BPage() {
  return (
    <SolutionPage
      slug="b2b"
      steps={[
        {
          title: "A team for each customer.",
          line: "Each customer is a team inside your one project, and its name is its own.",
          feature: "teams",
          picture: <TeamsPicture />,
        },
        {
          title: "Their own single sign-on.",
          line: "Connect a customer's OpenID Connect provider, and their people sign in with their work accounts.",
          feature: "single-sign-on",
          picture: <SsoFrame reserve={SSO_HEIGHT} />,
        },
        {
          title: "When someone can't sign in, ask why.",
          line: "Your agent reads the sign-in's events and tells you what failed.",
          feature: "events",
          picture: <DanaEvents all />,
        },
        {
          title: "Every change is a release.",
          line: "Changes go live as releases, each with its reason, and you can roll back to the one before.",
          feature: "releases",
          picture: <Deployments />,
        },
      ]}
      next={[
        "SCIM provisioning from your customers' directories.",
        "SAML identity providers.",
        "Access across teams.",
      ]}
    />
  );
}
