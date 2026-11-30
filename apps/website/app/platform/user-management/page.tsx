import { BeforeAfterFrame } from "../../before-after-frame";
import { FeatureStoryPage, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";
import { companyRuns } from "../../showcase/runs";
import { registrationWithCompany } from "../../showcase/sessions";

export const metadata = featureMetadata("user-management");

// The story is the company the recorded run added to the schema and the
// sign-up step, committed and deployed (showcase/runs.ts), with sign-up
// before and after it. The asks are what the docs say works today: an
// invitation's link, valid 72 hours, that the inviter sends
// (apps/docs/content/docs/guides/manage-project-access.mdx), and a required
// property, which the dry run refuses while no step asks for it
// (guides/edit-login-flow.mdx).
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
            ask: "Invite Sam to the project as an admin.",
            outcome:
              "Here's Sam's link to send yourself. Whoever opens it within 72 hours gets admin on your project.",
          },
          {
            ask: "Make the company required.",
            outcome:
              "New sign-ups can't finish without a company, and the dry run stops any flow that forgets to ask for it.",
          },
        ],
        points: [
          "Your user model as a JSON Schema in your repo: its fields, the required ones, the unique ones.",
          "Sign-up asks for the fields you choose, and checks them.",
          "A schema change never touches existing users until you move them.",
        ],
        hood: HOODS["user-management"],
        docs: {
          title: "Collect a new field at sign-up",
          line: "The guide in the docs: add a field to your user model and ask for it at sign-up.",
          href: "/docs/guides/edit-login-flow#collect-a-new-field-at-sign-up",
        },
        questions: [
          {
            question: "Can I add any field I need?",
            answer:
              "Yes. Add a property to your user schema, mark it required or unique, and list it on the sign-up step.",
          },
          {
            question: "What happens to existing users when the schema changes?",
            answer:
              "Nothing until you move them. They stay on the revision they signed up with, and they still sign in.",
          },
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
