import { TeamsPicture } from "../../feature-pictures";
import { FeatureStoryPage, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";
import { teamsRuns } from "../../showcase/runs";

export const metadata = featureMetadata("teams");

// The story is the recorded run (showcase/runs.ts): Acme's team created, a
// second team called "acme" refused, and the one team listed; its result says
// only that. What a team is today comes from the API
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
    <FeatureStoryPage
      slug="teams"
      content={{
        story: {
          title: "Your app just signed its first business customer.",
          ask: "Give Acme its own team.",
          result:
            "Acme is a team in your project now, and its name is Acme's alone: a second team called acme was refused.",
          runs: teamsRuns,
          picture: <TeamsPicture />,
        },
        asks: [
          {
            ask: "Who's in Acme's team?",
            outcome: "The people who belong to Acme, from your project's users.",
          },
          {
            ask: "Acme left. Turn off their team.",
            outcome:
              "Its memberships end, the users it owns are deactivated, and the team stays on record.",
          },
        ],
        points: [
          "A team for each customer, inside your one project.",
          "A name only that customer has, whatever its case.",
          "A team that leaves is switched off, not erased.",
        ],
        hood: HOODS.teams,
        next: ["Your customers administer their own people.", "Groups of users, built on teams."],
        docs: {
          title: "Teams API",
          line: "The reference in the docs: create, list, read, rename and deactivate a team.",
          href: "/docs/reference/api/teams",
        },
        questions: [
          {
            question: "Is each customer a project of its own?",
            answer:
              "No. Each customer is a team inside your one project, so one deploy reaches every customer.",
          },
          {
            question: "Can two customers have the same name?",
            answer: "No. A team's name is unique in the project, whatever its case.",
          },
          {
            question: "What happens when a customer leaves?",
            answer:
              "Deactivate its team. Its memberships end, the users it owns are deactivated, and the team stays readable.",
          },
        ],
      }}
    />
  );
}
