import { createFileRoute, useLoaderData, useRouter } from "@tanstack/react-router";
import { Settings } from "lucide-react";
import { api } from "@/api/zitadel";
import { useRequiredProjectScope } from "@/features/projects/project-scope";
import { DETAIL_STACK } from "@/components/detail-page";
import { RenameCard } from "@/components/rename-card";
import { DefaultResidencyCard } from "@/features/residencies/components/default-residency-card";
import { hasCells } from "@/features/residencies/model";

/**
 * Team settings, the last page of a team's list: the team's own details, and
 * for a platform team on a deployment with cells its default region.
 */
export const Route = createFileRoute("/_authed/teams/$teamId/settings")({
  staticData: {
    view: "details",
    scope: "project",
    nav: { label: "Team settings", view: "team", order: 2, icon: Settings },
  },
  component: TeamSettings,
});

function TeamSettings() {
  const { team, residencies, platformTeam } = useLoaderData({ from: "/_authed/teams/$teamId" });
  const router = useRouter();
  const projectId = useRequiredProjectScope();

  return (
    <div className={DETAIL_STACK}>
      {/* The team's own `name`, which every team's `PATCH /teams/{team_id}` accepts. */}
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
      {platformTeam && hasCells(residencies) && (
        <DefaultResidencyCard
          teamId={team.id}
          value={team.default_residency}
          residencies={residencies}
          onSaved={() => router.invalidate()}
        />
      )}
    </div>
  );
}
