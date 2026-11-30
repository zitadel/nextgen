import { BeforeAfterFrame } from "../../before-after-frame";
import { FeatureStoryPage, featureMetadata } from "../../feature-story";
import { companyRuns } from "../../showcase/runs";
import { registrationWithCompany } from "../../showcase/sessions";

export const metadata = featureMetadata("user-management");

// The page is about the user model: user schemas, not only the users in
// them. The story is the company the recorded run added to the schema and
// the sign-up step, committed and deployed (showcase/runs.ts), with sign-up
// before and after it. The asks and points are what the docs say works today
// (packages/config/defaults/README-schemas.md: another user type is another
// schema file, standard formats are enforced, `x-unique`; README-flows.md: a
// second flow selected by `flow-name`; apps/docs/content/docs/guides/
// migrate-user-schema.mdx: revisions, `user update --schema` and its
// `--dry-run`, one user at a time).
export default function UserManagementPage() {
  return (
    <FeatureStoryPage
      slug="user-management"
      content={{
        story: {
          title: "Sales wants to know which company each new user works for.",
          ask: "Ask for the company at sign-up.",
          result:
            "Sign-up asks for the company now, and each new user keeps it. It went live as one release you can roll back.",
          runs: companyRuns,
          picture: <BeforeAfterFrame {...registrationWithCompany} reserve="26rem" />,
        },
        asks: [
          {
            ask: "Add a partner user type with its own fields.",
            outcome:
              "Partners get a schema of their own, with their own fields and ways to sign in, and a sign-up your partner pages use.",
          },
          {
            ask: "Move our existing users to the new version.",
            outcome: "Each user moves when you say, after a dry run says the move will go through.",
          },
        ],
        points: [
          "Several kinds of user in one project, each a JSON Schema with its own fields and ways to sign in.",
          "Formats such as email and date are enforced, and a field marked unique can't repeat in the project.",
          "Every change is a new revision. Users stay on theirs until you move them.",
        ],
        docs: {
          title: "Collect a new field at sign-up",
          href: "/docs/guides/edit-login-flow#collect-a-new-field-at-sign-up",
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
