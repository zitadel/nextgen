import { TeamsPicture } from "../../feature-pictures";
import { BandSection, FeatureSection, Points, SplitSection } from "../../feature-sections";
import { ComingNext, FeatureFrame, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";

export const metadata = featureMetadata("teams");

// The page leads with the recorded run as one picture in a band
// (feature-pictures.tsx, showcase/runs.ts): Acme's team in the project, a
// second team called "acme" refused. What a team is today comes from the API
// (apps/api/api/openapi/endpoints/teams): a name unique in the project
// whatever its case, and a deactivate that ends its memberships, deactivates
// the users it owns and leaves it readable. A team has no admins, sign-in or
// brand of its own (those belong to the project), and nobody can be invited
// into one yet (apps/docs/content/docs/concepts/access-and-memberships.mdx),
// so none of that is claimed. Coming next is the roadmap's
// (choose-version/features.ts): delegated administration, and user groups
// built on teams.
export default function TeamsPage() {
  return (
    <FeatureFrame
      slug="teams"
      docs={{ title: "Teams API", href: "/docs/reference/api/teams" }}
      wide
    >
      <BandSection
        id="team"
        title="You give every customer a team of its own."
        line="Each customer is a team inside your one project, with its own people."
        lead
      >
        <div className="[&>div]:rounded-b-none [&>div]:border-b-0">
          <TeamsPicture />
        </div>
      </BandSection>

      <FeatureSection id="what-a-team-is" title="A team is the customer's, start to finish.">
        <Points
          items={[
            {
              lead: "A name only it has.",
              line: "No other team in the project can take it, whatever the case: a second team called acme was refused.",
            },
            {
              lead: "Its own people.",
              line: "The people who belong to a customer, from your project's users.",
            },
            {
              lead: "A record that stays.",
              line: "Turn a team off when a customer leaves. Its memberships end, the users it owns are deactivated, and the team stays on record.",
            },
          ]}
        />
      </FeatureSection>

      <SplitSection
        id="api"
        title="You create teams from the CLI or the API."
        line="One command for you or your agent, or one request from your app when a customer signs up."
        flip
      >
        {HOODS.teams.artifact}
      </SplitSection>

      <ComingNext
        items={["Your customers administer their own people.", "Groups of users, built on teams."]}
      />
    </FeatureFrame>
  );
}
