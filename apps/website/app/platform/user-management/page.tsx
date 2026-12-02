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
        title="Collect the fields your product needs."
        line="To collect a company name, add it to the user schema and put it on the registration step. Make it required and the server validates it when the account is created."
        lead
      >
        <FieldsPictures />
      </FeatureSection>
      <FeatureSection
        id="user-types"
        title="You define the user types."
        line="Give customers and partners separate schemas in one project. Partners can provide their company and use passwords while customers sign up with a passkey."
      >
        <TypesPictures />
      </FeatureSection>
      <FeatureSection
        id="revisions"
        title="Roll out a new profile without rewriting existing users."
        line="New registrations use the deployed revision. To require a region for existing partners, find users on the older revision and supply a valid region as you migrate each one."
      >
        <RevisionsPictures />
        <a
          className="mt-8 inline-block text-sm text-text-secondary underline underline-offset-4 hover:text-text-primary"
          href="/docs/guides/migrate-user-schema"
        >
          See which schema changes need data during migration
        </a>
      </FeatureSection>
      <FeatureSection
        id="manage"
        title="You manage users your way."
        line="Support can look up one account in the console. An engineer can list users by schema revision in the CLI to see who still needs migrating."
      >
        <ManagePictures />
      </FeatureSection>
    </FeatureFrame>
  );
}
