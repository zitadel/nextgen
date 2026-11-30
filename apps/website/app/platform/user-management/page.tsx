import { FeatureStoryPage, featureMetadata } from "../../feature-story";
import { partnerRuns } from "../../showcase/runs";
import { UserModelFrame } from "../../user-model-frame";

export const metadata = featureMetadata("user-management");

// The page is about the user model: each kind of user a schema of its own.
// The story is the recorded run (showcase/runs.ts): a partner user type
// added beside setup's, deployed, and the types listed; its picture draws
// both types from the run's schema files and `schema list`
// (showcase/user-model.ts). The asks are what the same run did next: a user
// moved to a newer revision of its type with a dry run first, and every
// revision listed (`schema list --filter revisions=equals:all`). The points
// are what the docs say (packages/config/defaults/README-schemas.md:
// standard formats enforced, `x-unique`; apps/docs/content/docs/guides/
// migrate-user-schema.mdx: revisions, users moved one at a time).
export default function UserManagementPage() {
  return (
    <FeatureStoryPage
      slug="user-management"
      content={{
        story: {
          title: "You start selling through partners, and partners aren't customers.",
          ask: "Add a partner user type with its own fields.",
          result:
            "Partners are a user type of their own now, beside your users, with their own fields and their own way to sign in. It went live as one release you can roll back.",
          runs: partnerRuns,
          picture: <UserModelFrame />,
        },
        asks: [
          {
            ask: "Move Sam to the partner type's newest revision.",
            outcome:
              "Sam moves once a dry run says the server would accept it. Everyone else stays on their revision.",
          },
          {
            ask: "Show every revision of our user types.",
            outcome: "Each type with every revision it has had, newest first.",
          },
        ],
        points: [
          "Formats such as email and date are enforced, and a field marked unique can't repeat in the project.",
          "Every change is a new revision. Users stay on theirs until you move them.",
        ],
        docs: {
          title: "Migrate users between schema revisions",
          href: "/docs/guides/migrate-user-schema",
        },
        questions: [
          {
            question: "Can I bring my users over from Zitadel v4?",
            answer:
              "Not yet: there's no import. You can create users through the API, but not with the passwords they have.",
          },
        ],
      }}
    />
  );
}
