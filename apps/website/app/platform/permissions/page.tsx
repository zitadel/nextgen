import { InvitationsPicture } from "../../feature-pictures";
import { FeatureStoryPage, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";
import { alexInvitationRuns } from "../../showcase/runs";

export const metadata = featureMetadata("permissions");

// What ships is three fixed roles, viewer, editor and admin, on a Zitadel
// project, for the colleagues who run it
// (apps/docs/content/docs/concepts/access-and-memberships.mdx): no rules you
// write, and no roles for your app's own users (choose-version/features.ts:
// "Project administration roles only"), so it has no Coming next. The story
// is the recorded invitation (showcase/runs.ts), its link cut, since showing
// Alex accept it would take a second account; the result says only what the
// run shows. The asks are what the docs say works
// (guides/manage-project-access.mdx): `api listProjectMembers` with a
// minimum role, and `grant create --expires-at`.
export default function PermissionsPage() {
  return (
    <FeatureStoryPage
      slug="permissions"
      content={{
        story: {
          title: "A new colleague needs to see your users, not change them.",
          ask: "Give Alex read-only access to our project.",
          result:
            "There's an invitation for Alex now. Whoever opens its link gets the viewer role, and the link expires in 72 hours.",
          runs: alexInvitationRuns,
          picture: <InvitationsPicture />,
        },
        asks: [
          {
            ask: "Who can change our project?",
            outcome: "Everyone with editor access or more, and where each one's access comes from.",
          },
          {
            ask: "Give Sam admin access until Friday.",
            outcome: "Sam is an admin until Friday, and then the grant stops working.",
          },
        ],
        points: [
          "Viewer, editor or admin on your project, for each colleague.",
          "Access that ends on a date you set.",
          "One list of who has access, and where it comes from.",
        ],
        hood: HOODS.permissions,
        docs: {
          title: "Manage project access",
          line: "The guide in the docs: invite with a link, grant a role, check who has access, and revoke it.",
          href: "/docs/guides/manage-project-access",
        },
        questions: [
          {
            question: "Which roles are there?",
            answer:
              "Viewer, editor and admin on each project. Admin includes editor, and editor includes viewer.",
          },
          {
            question: "Can access run out?",
            answer:
              "Yes. A grant can carry an end date and stops working then. An invitation's link expires after 72 hours.",
          },
          {
            question: "Can I give roles to my app's own users?",
            answer:
              "Not yet. These roles decide which colleagues can read or change your Zitadel project, not what your users can do in your app.",
          },
        ],
      }}
    />
  );
}
