import { FeatureStoryPage, featureMetadata } from "../../feature-story";
import { SchemaDiffFrame } from "../../schema-diff-frame";
import { companyRuns } from "../../showcase/runs";

export const metadata = featureMetadata("user-management");

// The page is about the user model as code. The story is the recorded run
// (showcase/runs.ts): the company added to the user schema and required, the
// sign-up step asking for it, dry-run and deployed. Its picture is that
// commit's diff (showcase/company-diff.ts), the sign-up after it and the
// release bar, full width under the words. The asks are what an earlier run
// did with the same CLI 0.10.0: a partner user type added beside setup's,
// with its own fields and sign-in methods, and a partner moved to a newer
// revision with a dry run first. The points are what the docs say
// (packages/config/defaults/README-schemas.md: standard formats enforced,
// `x-unique`; apps/docs/content/docs/guides/migrate-user-schema.mdx:
// revisions, users moved one at a time).
export default function UserManagementPage() {
  return (
    <FeatureStoryPage
      slug="user-management"
      content={{
        story: {
          title: "Sales wants to know which company each new user works for.",
          ask: "Ask for the company at sign-up, and make it required.",
          result:
            "Sign-up asks for the company now, and a new user can't finish without one. It went live as one release you can roll back.",
          runs: companyRuns,
          picture: <SchemaDiffFrame />,
          stacked: true,
        },
        asks: [
          {
            ask: "Add a partner user type with its own fields.",
            outcome:
              "Partners get a schema of their own beside your users, with their own fields and way to sign in.",
          },
          {
            ask: "Move Sam to the partner type's newest revision.",
            outcome:
              "Sam moves once a dry run says the server would accept it. Everyone else stays on their revision.",
          },
        ],
        points: [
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
