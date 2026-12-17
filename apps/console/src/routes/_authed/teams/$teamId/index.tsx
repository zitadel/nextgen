import { createFileRoute, useLoaderData, useRouter } from "@tanstack/react-router";
import { LayoutGrid } from "lucide-react";
import { api } from "@/api/zitadel";
import { useRequiredProjectScope } from "@/features/projects/project-scope";
import { DETAIL_STACK } from "@/components/detail-page";
import { RenameCard } from "@/components/rename-card";
import { DefaultResidencyCard } from "@/features/residencies/components/default-residency-card";
import { hasCells } from "@/features/residencies/model";

/**
 * A team's Overview, the first page of its list: the team's own details, and
 * for a platform team on a deployment with cells its default region.
 */
export const Route = createFileRoute("/_authed/teams/$teamId/")({
  staticData: {
    view: "details",
    scope: "project",
    nav: { label: "Overview", view: "team", order: 1, icon: LayoutGrid },
  },
  component: TeamOverview,
});

function TeamOverview() {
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
