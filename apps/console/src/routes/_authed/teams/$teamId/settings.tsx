import { createFileRoute, useLoaderData, useRouter } from "@tanstack/react-router";
import { Settings } from "lucide-react";
import { api } from "@/api/zitadel";
import { useRequiredProjectScope } from "@/features/projects/project-scope";
import { RenameCard } from "@/components/rename-card";

/** Team settings, the last page of a team's list: the team's own details. */
export const Route = createFileRoute("/_authed/teams/$teamId/settings")({
  staticData: {
    view: "details",
    scope: "project",
    nav: { label: "Team settings", view: "team", order: 2, icon: Settings },
  },
  component: TeamSettings,
});

function TeamSettings() {
  const { team } = useLoaderData({ from: "/_authed/teams/$teamId" });
  const router = useRouter();
  const projectId = useRequiredProjectScope();

  return (
    // The team's own `name`, the only field `PATCH /teams/{team_id}` accepts.
    <RenameCard
      id="team-detail-name"
      title="Team details"
      label="Team name"
      value={team.name}
      onSave={async (name) => {
        await api.updateTeam(projectId, team.id, { name });
        await router.invalidate();
      }}
      errorFallback="Could not save the team."
    />
  );
}
