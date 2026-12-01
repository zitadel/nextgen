import { FeatureSection } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import { RevisionsFrame } from "../../revisions-frame";
import { SchemaPlaygroundFrame } from "../../schema-playground-frame";
import { companyRuns, partnerRuns, revisionRuns } from "../../showcase/runs";
import { UserTypesFrame } from "../../user-types-frame";

export const metadata = featureMetadata("user-management");

// The page is about the user model as code, in three parts rather than one
// story, each beside its picture. The schema playground opens on the
// recorded company run and works out every edit by the docs' rules
// (showcase/schema-playground.ts). The user types and the revisions are the
// partner run's, word for word (showcase/user-types.ts): the docs say users
// stay on their revision until moved
// (apps/docs/content/docs/guides/migrate-user-schema.mdx).
export default function UserManagementPage() {
  return (
    <FeatureFrame
      slug="user-management"
      line="Your users' fields live in a JSON Schema in your repo."
      docs={{
        title: "Collect a new field at sign-up",
        href: "/docs/guides/edit-login-flow#collect-a-new-field-at-sign-up",
      }}
    >
      <FeatureSection
        id="schema"
        number="01"
        title="Change the schema like code."
        line="Edit the fields, and the schema file, the sign-up and the dry run follow."
        runs={companyRuns}
      >
        <SchemaPlaygroundFrame />
      </FeatureSection>
      <FeatureSection
        id="user-types"
        number="02"
        title="A user type for every audience."
        line="Each kind of user is a schema of its own, with its own fields, sign-in and sign-up."
        runs={partnerRuns}
        flip
      >
        <UserTypesFrame />
      </FeatureSection>
      <FeatureSection
        id="revisions"
        number="03"
        title="Versions you move users through."
        line="Every change to a type is a new revision. People stay on theirs until you move them, after a dry run."
        runs={revisionRuns}
      >
        <RevisionsFrame />
      </FeatureSection>
    </FeatureFrame>
  );
}
