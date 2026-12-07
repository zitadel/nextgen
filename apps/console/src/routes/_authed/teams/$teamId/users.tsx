import { createFileRoute, useLoaderData, useNavigate, useRouter } from "@tanstack/react-router";
import { User } from "lucide-react";
import { requireProjectScope } from "@/features/projects/project-scope";
import { TeamUsers } from "@/features/teams/components/team-users";
import { fetchTeamUsers, type TeamUserRelation } from "@/features/users/api";
import { nullOnForbidden } from "@/lib/api-error";

/**
 * A team's Users: the team's users in either of the two relations ADR 024
 * keeps apart, who collaborates in the team and whose lifecycle it owns. It is
 * one page with a switch rather than a page per relation. The switch picks the
 * query, so it lives in the URL as `relation` (absent for members) and the
 * loader reads that one.
 */
type TeamUsersSearch = { relation?: "owned" };

export const Route = createFileRoute("/_authed/teams/$teamId/users")({
  staticData: {
    view: "list",
    scope: "project",
    nav: { label: "Users", view: "team", order: 2, icon: User },
  },
  validateSearch: (search: Record<string, unknown>): TeamUsersSearch =>
    search.relation === "owned" ? { relation: "owned" } : {},
  loaderDeps: ({ search }: { search: TeamUsersSearch & { project?: string } }) => ({
    project: search.project,
    relation: search.relation,
  }),
  loader: async ({ params, deps }) => {
    const relation: TeamUserRelation = deps.relation ?? "members";
    // Listing members needs `team_membership.read`, which a grant on only part
    // of the project does not carry: a refusal costs the page its list, not
    // the team its pages.
    const users = await nullOnForbidden(
      fetchTeamUsers(requireProjectScope(deps.project), params.teamId, relation),
    );
    return { relation, users };
  },
  component: TeamUsersPage,
});

function TeamUsersPage() {
  const { team } = useLoaderData({ from: "/_authed/teams/$teamId" });
  const { relation, users } = Route.useLoaderData();
  const navigate = useNavigate({ from: Route.fullPath });
  const router = useRouter();
  const showRelation = (next: TeamUserRelation) =>
    navigate({
      search: (prev) => ({ ...prev, relation: next === "owned" ? ("owned" as const) : undefined }),
      replace: true,
    });

  return (
    <TeamUsers
      team={team}
      // The loader's relation, not the URL's: the rows on screen are its.
      relation={relation}
      loaded={users}
      onRelationChange={(next) => void showRelation(next)}
      onAdded={async () => {
        // Add user makes a member, so the members are where they appear.
        if (relation === "members") await router.invalidate();
        else await showRelation("members");
      }}
    />
  );
}
