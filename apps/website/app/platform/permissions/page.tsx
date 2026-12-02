import { InvitationsPicture } from "../../feature-pictures";
import { FeatureSection, Points, SplitSection } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";

export const metadata = featureMetadata("permissions");

// What ships is three fixed roles, viewer, editor and admin, on a Zitadel
// project, for the colleagues who run it
// (apps/docs/content/docs/concepts/access-and-memberships.mdx): no rules you
// write, and no roles for your app's own users (choose-version/features.ts:
// "Project administration roles only"), so it has no Coming next. The first
// picture is the recorded invitation (showcase/runs.ts), its link cut. The
// table is what each role adds, as the docs and the server's permission
// catalog give it (docs/design/api/system-permission-catalog.md: user.read
// needs viewer, user.write editor, user.delete admin; invitations come from
// an admin). The points are what the docs say works
// (guides/manage-project-access.mdx): `grant create --expires-at`, and
// `api listProjectMembers` with a minimum role.

const ROLES = ["viewer", "editor", "admin"] as const;
// What a colleague can do, and the first role that can.
const CAN: readonly (readonly [what: string, from: number])[] = [
  ["Read the project and its users", 0],
  ["Edit users' profiles and attributes", 1],
  ["Delete users", 2],
  ["Invite colleagues", 2],
];

export default function PermissionsPage() {
  return (
    <FeatureFrame
      slug="permissions"
      docs={{ title: "Manage project access", href: "/docs/guides/manage-project-access" }}
      wide
    >
      <SplitSection
        id="invite"
        title="Give a colleague access to a claimed project."
        line="Choose a role and share a single-use invitation privately. The recipient signs in and accepts. An unused link expires after 72 hours."
        lead
      >
        <InvitationsPicture />
      </SplitSection>

      <FeatureSection
        id="roles"
        title="You give each colleague just enough."
        line="A support engineer can inspect a user as a viewer, an editor can correct their profile, and an admin can delete the account."
      >
        <table className="w-full text-left">
          <thead>
            <tr>
              <th className="w-1/2 pb-5">
                <span className="sr-only">What a colleague can do</span>
              </th>
              {ROLES.map((role) => (
                <th key={role} className="pb-5 font-mono font-normal text-sm text-text-primary">
                  {role}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {CAN.map(([what, from]) => (
              <tr key={what} className="border-border-primary border-t">
                <th className="py-5 pr-6 font-normal text-text-secondary leading-6">{what}</th>
                {ROLES.map((role, index) => (
                  <td key={role} className="py-5">
                    <span
                      className={`block size-2.5 rounded-full ${
                        index >= from ? "bg-text-primary" : "border border-border-secondary"
                      }`}
                    />
                    <span className="sr-only">{index >= from ? "Yes" : "No"}</span>
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </FeatureSection>

      <FeatureSection id="more" title="And you take it away again.">
        <Points
          items={[
            {
              lead: "Access with an end date.",
              line: "Give an incident responder a grant that expires on Friday. You can also revoke it as soon as the incident is resolved.",
            },
            {
              lead: "Who holds what.",
              line: "See everyone with editor access or more, and where each one's access comes from.",
            },
            {
              lead: "Project administration.",
              line: "These roles govern the people administering Zitadel. Your app defines what a customer can do inside your product.",
            },
          ]}
        />
      </FeatureSection>
    </FeatureFrame>
  );
}
