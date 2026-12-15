import { createFileRoute, Link, useNavigate, useRouter } from "@tanstack/react-router";
import { Box, Plus, Users } from "lucide-react";

import { api } from "@/api/zitadel";
import { CLI, CliCommand } from "@/components/cli-hint";
import { ResourceEmpty } from "@/components/resource-empty";
import { AddTeamSheet } from "@/features/teams/components/add-team-sheet";
import {
  TEAM_STATUS_LABEL,
  TEAM_STATUSES,
  type TeamStatus,
  teamStatusLabel,
} from "@/features/teams/status";
import {
  LoadMore,
  RESOURCE_CELL,
  RESOURCE_CELL_MUTED,
  RESOURCE_HEADER,
  RESOURCE_ROW_ICON,
  RESOURCE_ROW_LINK,
  RESOURCE_TABLE,
  RESOURCE_TITLE,
  ResourceEmptyRow,
  ResourceHeadCell,
  ResourceHeaderRow,
  ResourceMenuCell,
  ResourceMenuHead,
  ResourceRow,
  ResourceScrollCard,
  RowMenu,
} from "@/components/resource-list";
import { StatusBadge } from "@/components/status-badge";
import { Button } from "@/components/ui/button";
import { DropdownMenuItem } from "@/components/ui/dropdown-menu";
import { Table, TableBody, TableCell, TableHeader } from "@/components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useLoadMore } from "@/hooks/use-load-more";
import { formatDate } from "@/lib/date";
import { DOCS_URL } from "@/lib/docs";
import { requireProjectScope, useRequiredProjectScope } from "@/features/projects/project-scope";
import { Page } from "@/components/layout";
import { PAGE_TITLE_ROW } from "@/components/typography";
import { LIST_PAGE_SIZE } from "@/lib/paging";

type TeamsSearch = { status: TeamStatus };

export const Route = createFileRoute("/_authed/teams/")({
  staticData: { view: "list", scope: "project", nav: { label: "Teams", order: 2, icon: Box } },
  // The tab lives in the URL: it is a server-side filter, so it belongs to the
  // request the loader makes rather than to component state. A filtered list
  // is then linkable, survives a reload, and moves with the back button — and
  // changing it re-runs the loader, which resets the paged-in rows the way a
  // create or a delete does.
  validateSearch: (search: Record<string, unknown>): TeamsSearch => ({
    status: TEAM_STATUSES.find((status) => status === search.status) ?? "active",
  }),
  loaderDeps: ({ search }) => search,
  loader: async ({ deps }) => {
    const page = await api.queryTeams(
      { limit: LIST_PAGE_SIZE, filter: teamFilter(deps) },
      { project_id: requireProjectScope(deps.project) },
    );
    return { teams: page.teams, nextPageToken: page.next_page_token ?? undefined };
  },
  component: TeamsScreen,
});

/**
 * The design lays this table on a fixed 248px grid, so a long team name
 * truncates rather than pushing `Status` and `Created` out of place. The fourth
 * column is the one the design reserves for the row menu, and keeps the three
 * data columns where the design puts them.
 */
const COLUMN = "w-62";

/** Creates a team by name (`zitadel team create`). */
const CLI_TEAM_CREATE = `${CLI} team create --name "My team"`;

type TeamFilter = NonNullable<Parameters<typeof api.queryTeams>[0]["filter"]>;

/** The filter both the loader and `Load more` send. */
function teamFilter({ status }: TeamsSearch): TeamFilter {
  return [{ field: "status", operation: "equals", value: status }];
}

function TeamsScreen() {
  const projectId = useRequiredProjectScope();
  const loaded = Route.useLoaderData();
  const search = Route.useSearch();
  const navigate = useNavigate({ from: Route.fullPath });
  const router = useRouter();

  const paging = useLoadMore(
    loaded,
    async (pageToken) => {
      const page = await api.queryTeams(
        // The same filter the token was issued under: a page token answers one
        // question, and asking a different one with it is not a narrower list
        // but a meaningless one.
        { limit: LIST_PAGE_SIZE, page_token: pageToken, filter: teamFilter(search) },
        { project_id: projectId },
      );
      return { items: page.teams, nextPageToken: page.next_page_token ?? undefined };
    },
    "Could not load more teams.",
  );
  const teams = [...loaded.teams, ...paging.extra];

  return (
    <Page>
      {/* The tabs filter one list rather than switch between panels, so the
          table is the tab's panel: it renders under whichever tab is selected,
          which is also what keeps each trigger's `aria-controls` pointing at a
          region that exists. `gap-4` is the design's 16px from the tabs to the
          table. */}
      <Tabs
        value={search.status}
        onValueChange={(status) =>
          void navigate({ search: (prev) => ({ ...prev, status: status as TeamStatus }) })
        }
        className="gap-4"
      >
        {/* 8px from the title row to the tabs on desktop, 24px on mobile, where
            the design gives the stacked header more room. */}
        <div className={`${RESOURCE_HEADER} flex flex-col gap-6 lg:gap-2`}>
          {/* The title row, the 36px `PAGE_TITLE_ROW` every screen's title sits
              on: the Add button beside the title at every width (D19). */}
          <div className={PAGE_TITLE_ROW}>
            <h1 className={RESOURCE_TITLE}>Teams</h1>
            <AddTeamSheet onCreated={() => router.invalidate()}>
              {/* Named for what it adds, as its sheet is titled. `px-2.5!` —
                  `Button`'s `has-[>svg]:px-3` out-specifies a plain `px-2.5`. */}
              <Button className="shrink-0 gap-1.5 px-2.5!">
                <Plus aria-hidden />
                Add team
              </Button>
            </AddTeamSheet>
          </div>

          <TabsList aria-label="Filter teams by status">
            {/* `flex-none`: the triggers hug their labels; the shared component
                stretches them to share the list evenly. */}
            {TEAM_STATUSES.map((status) => (
              <TabsTrigger key={status} value={status} className="flex-none">
                {TEAM_STATUS_LABEL[status]}
              </TabsTrigger>
            ))}
          </TabsList>
        </div>

        {TEAM_STATUSES.map((status) => (
          <TabsContent key={status} value={status}>
            {teams.length === 0 && status === "active" ? (
              <NoTeams />
            ) : (
              <ResourceScrollCard>
                {/* The design lays the table on a fixed 248px grid, so a long team
                  name truncates rather than pushing `Status` and `Created` out
                  of place. The trailing column is the one the design reserves
                  for the row menu. */}
                <Table className={`table-fixed ${RESOURCE_TABLE}`}>
                  <TableHeader>
                    <ResourceHeaderRow>
                      <ResourceHeadCell className={COLUMN}>Name</ResourceHeadCell>
                      <ResourceHeadCell className={COLUMN}>Status</ResourceHeadCell>
                      <ResourceHeadCell className={COLUMN}>Created</ResourceHeadCell>
                      <ResourceMenuHead narrow="phone" className={COLUMN} />
                    </ResourceHeaderRow>
                  </TableHeader>
                  <TableBody>
                    {teams.length === 0 ? (
                      <ResourceEmptyRow colSpan={4}>No inactive teams.</ResourceEmptyRow>
                    ) : (
                      teams.map((team) => (
                        // The whole row opens the team. The name is a real link so
                        // the row is reachable by keyboard and the target shows in
                        // the status bar; the row handler is the pointer
                        // affordance on top of it, and `opensRow` keeps it out of
                        // the link's way.
                        <ResourceRow
                          key={team.id}
                          onOpen={() =>
                            void navigate({ to: "/teams/$teamId", params: { teamId: team.id } })
                          }
                        >
                          <TableCell className={`${RESOURCE_CELL} truncate`}>
                            <Link
                              to="/teams/$teamId"
                              params={{ teamId: team.id }}
                              className={RESOURCE_ROW_LINK}
                            >
                              <Box aria-hidden strokeWidth={1.5} className={RESOURCE_ROW_ICON} />
                              {team.name}
                            </Link>
                          </TableCell>
                          <TableCell className={RESOURCE_CELL}>
                            <StatusBadge
                              status={team.status}
                              label={teamStatusLabel(team.status)}
                            />
                          </TableCell>
                          <TableCell className={RESOURCE_CELL_MUTED}>
                            {formatDate(team.created_at)}
                          </TableCell>
                          <ResourceMenuCell narrow="phone">
                            <RowActions teamId={team.id} name={team.name} />
                          </ResourceMenuCell>
                        </ResourceRow>
                      ))
                    )}
                  </TableBody>
                </Table>
              </ResourceScrollCard>
            )}

            <LoadMore paging={paging} />
          </TabsContent>
        ))}
      </Tabs>
    </Page>
  );
}

/**
 * No active team yet: how to create one from the CLI, under the Add team
 * button that does it here. The Inactive tab keeps its table, whose one line
 * says nothing was deactivated.
 */
function NoTeams() {
  return (
    <ResourceEmpty icon={Users} title="No teams yet" docsHref={`${DOCS_URL}/reference/api/teams`}>
      Create your first team using <CliCommand>{CLI_TEAM_CREATE}</CliCommand>
    </ResourceEmpty>
  );
}

/**
 * The row menu.
 *
 * One item today — the same shape the schema list ships — because `View team` is
 * the only action the API can serve from here: `DELETE /teams/{team_id}`
 * deactivates rather than deletes, and deactivating is deprioritised. The row
 * itself opens the team as well; the menu is where a second action lands when
 * there is one, and it keeps this list consistent with the others.
 */
function RowActions({ teamId, name }: { teamId: string; name: string }) {
  return (
    <RowMenu name={name}>
      <DropdownMenuItem asChild>
        <Link to="/teams/$teamId" params={{ teamId }}>
          View team
        </Link>
      </DropdownMenuItem>
    </RowMenu>
  );
}
