import { InvitationsPicture } from "../../feature-pictures";
import { FeatureSection, Points, SplitSection } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";

export const metadata = featureMetadata("project-access");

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

export default function ProjectAccessPage() {
  return (
    <FeatureFrame
      slug="project-access"
      docs={{ title: "Manage project access", href: "/docs/guides/manage-project-access" }}
      wide
    >
      <FeatureSection
        id="roles"
        title="Three roles, each including the one before."
        line="You give each colleague just enough, and nothing they don't need."
        lead
      >
        <ol className="grid gap-4 md:grid-cols-3">
          {ROLES.map((role, index) => (
            <li
              key={role}
              className="flex flex-col rounded-3xl border border-border-primary bg-tint/[0.025] p-7 md:p-8"
            >
              <p className="font-heading text-3xl text-text-primary capitalize leading-9 tracking-[-0.02em]">
                {role}
              </p>
              {/* Every card lists the same four lines, so the eye reads what
                  each role adds: a tick where it may, a quiet dash where not. */}
              <ul className="mt-6 divide-y divide-border-primary border-border-primary border-t">
                {CAN.map(([what, from]) => {
                  const may = index >= from;
                  return (
                    <li
                      key={what}
                      className={`flex items-start gap-3 py-3.5 text-[0.9375rem] leading-6 ${may ? "text-text-primary" : "text-text-muted"}`}
                    >
                      <svg
                        aria-hidden="true"
                        viewBox="0 0 16 16"
                        fill="none"
                        stroke="currentColor"
                        strokeWidth="1.75"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                        className={`mt-1 size-4 shrink-0 ${may ? "text-step-end" : ""}`}
                      >
                        <path d={may ? "M3 8.500l3.500 3.500L13 4.500" : "M4 8h8"} />
                      </svg>
                      <span>
                        {what}
                        <span className="sr-only">{may ? ": yes" : ": no"}</span>
                      </span>
                    </li>
                  );
                })}
              </ul>
            </li>
          ))}
        </ol>
      </FeatureSection>

      <SplitSection
        id="invite"
        band
        flip
        bare
        title="You decide who gets in."
        line="Invite a colleague with a link. Whoever opens it gets the role you chose, and the link expires in 72 hours."
      >
        <InvitationsPicture />
      </SplitSection>

      <FeatureSection id="more" title="And you take it away again.">
        <Points
          as="cards"
          items={[
            {
              lead: "Access with an end date.",
              line: "Give Sam admin access until Friday, and the grant stops working then.",
            },
            {
              lead: "Who holds what.",
              line: "See everyone with editor access or more, and where each one's access comes from.",
            },
            {
              lead: "For your project, not your app.",
              line: "These roles are for the colleagues who run your Zitadel project, not for your customers' people.",
            },
          ]}
        />
      </FeatureSection>
    </FeatureFrame>
  );
}
