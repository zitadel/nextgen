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
// revision with a dry run first.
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
        docs: {
          title: "Collect a new field at sign-up",
          href: "/docs/guides/edit-login-flow#collect-a-new-field-at-sign-up",
        },
      }}
    />
  );
}
