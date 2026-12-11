import { createFileRoute, useLoaderData, useRouter } from "@tanstack/react-router";
import { LayoutGrid } from "lucide-react";
import { api } from "@/api/zitadel";
import { RenameCard } from "@/components/rename-card";

/** A team's Overview, the first page of its list: the team's own details. */
export const Route = createFileRoute("/_authed/teams/$teamId/")({
  staticData: {
    view: "details",
    scope: "project",
    nav: { label: "Overview", view: "team", order: 1, icon: LayoutGrid },
  },
  component: TeamOverview,
});

function TeamOverview() {
  const { team } = useLoaderData({ from: "/_authed/teams/$teamId" });
  const router = useRouter();

  return (
    // The team's own `name`, the only field `PATCH /teams/{team_id}` accepts.
    <RenameCard
      id="team-detail-name"
      title="Team details"
      label="Team name"
      value={team.name}
      onSave={async (name) => {
        await api.updateTeam(team.id, { name });
        await router.invalidate();
      }}
      errorFallback="Could not save the team."
    />
  );
}
