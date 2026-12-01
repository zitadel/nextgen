import { FeatureSection } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import {
  FieldsPictures,
  ManagePictures,
  RevisionsPictures,
  TypesPictures,
} from "../../user-management-pictures";

export const metadata = featureMetadata("user-management");

// The page says one thing four ways: you are in control of your users. Each
// section is a bold statement and one sentence over two or three stills
// (feature-sections.tsx, user-management-pictures.tsx), read from the
// recorded company and partner runs. Nothing on it is to be operated: the
// docs say how (apps/docs/content/docs/guides/edit-login-flow.mdx,
// migrate-user-schema.mdx).
export default function UserManagementPage() {
  return (
    <FeatureFrame
      slug="user-management"
      docs={{
        title: "Collect a new field at sign-up",
        href: "/docs/guides/edit-login-flow#collect-a-new-field-at-sign-up",
      }}
      wide
    >
      <FeatureSection
        id="fields"
        title="You define the fields."
        line="A user holds what your app needs. Add a field to the schema, and sign-up asks for it."
        lead
      >
        <FieldsPictures />
      </FeatureSection>
      <FeatureSection
        id="user-types"
        title="You define the user types."
        line="Customers and partners are not the same. Each kind of user gets a schema of its own, with its own fields and ways to sign in."
      >
        <TypesPictures />
      </FeatureSection>
      <FeatureSection
        id="revisions"
        title="You change it when you're ready."
        line="Update a schema whenever your app changes. Nobody is moved to the new version until you say so."
      >
        <RevisionsPictures />
      </FeatureSection>
      <FeatureSection
        id="manage"
        title="You manage users your way."
        line="Create, read, update and delete users from the CLI or in the console."
      >
        <ManagePictures />
      </FeatureSection>
    </FeatureFrame>
  );
}
