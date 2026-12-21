import { createFileRoute, Outlet } from "@tanstack/react-router";
import { Box } from "lucide-react";
import { api } from "@/api/zitadel";
import { DETAIL_BODY, DetailHeader } from "@/components/detail-page";
import { Page } from "@/components/layout";
import { StatusBadge } from "@/components/status-badge";
import { projectScopeDeps, requireProjectScope } from "@/features/projects/project-scope";
import { fetchResidencies } from "@/features/residencies/api";
import { teamStatusLabel } from "@/features/teams/status";
import { formatDate } from "@/lib/date";
import { getPlatformProjectId } from "@/runtime/runtime";

/**
 * A team: a list of its own in the sidebar, as Project settings is (D40),
 * under a heading that leads back to Teams (Console ADR 0005 §2). Its pages
 * are the routes beneath this one: Users, where a team lands, and Team
 * settings (the rename, and a platform team's default region).
 *
 * This layout reads the team and draws its header on every page, so moving
 * between them keeps the header and reads only the page's own data.
 *
 * The header's identity line carries `Team ID` and `Created`. The design draws
 * a third value, `Primary Domain`, which is deliberately not built: a domain
 * that discovers and claims a team is security-relevant, so it needs its own model (verification,
 * and more than one domain per team) rather than a string on `team-response`.
 * That model is not defined yet, so the value is left out rather than shown
 * empty.
 */
export const Route = createFileRoute("/_authed/teams/$teamId")({
  staticData: { scope: "project", resource: "team" },
  loaderDeps: projectScopeDeps,
  loader: async ({ params, deps }) => {
    const projectId = requireProjectScope(deps.project);
    // Only a platform team has a default region (root ADR 103 §11), so only
    // its page reads the cells to choose from.
    const platformTeam = projectId === getPlatformProjectId();
    const [team, residencies] = await Promise.all([
      api.getTeam(projectId, params.teamId),
      platformTeam ? fetchResidencies() : [],
    ]);
    return { team, residencies, platformTeam };
  },
  component: TeamLayout,
});

function TeamLayout() {
  const { team } = Route.useLoaderData();

  return (
    <Page>
      <DetailHeader
        icon={Box}
        title={team.name}
        status={<StatusBadge status={team.status} label={teamStatusLabel(team.status)} />}
        meta={[
          { label: "Team ID", value: team.id, copyable: true },
          { label: "Created", value: formatDate(team.created_at) },
        ]}
      />
      <div className={DETAIL_BODY}>
        <Outlet />
      </div>
    </Page>
  );
}
