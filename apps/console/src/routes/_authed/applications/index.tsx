import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { AppWindow, EllipsisVertical } from "lucide-react";

import { api } from "@/api/zitadel";
import { CLI, CliCommand } from "@/components/cli-hint";
import { Page } from "@/components/layout";
import { ResourceEmpty } from "@/components/resource-empty";
import {
  LoadMore,
  RESOURCE_CELL,
  RESOURCE_CELL_MUTED,
  RESOURCE_MENU_CELL_NARROW,
  RESOURCE_ROW_ICON,
  RESOURCE_ROW_LINK,
  RESOURCE_TABLE_FIXED,
  RESOURCE_TABLE_TOP,
  RESOURCE_TABLE_WRAP,
  ResourceHeadCell,
  ResourceHeaderRow,
  ResourceMenuHead,
  ResourceRow,
  ResourceTitle,
  RowMenu,
} from "@/components/resource-list";
import { Badge } from "@/components/ui/badge";
import { DropdownMenuItem } from "@/components/ui/dropdown-menu";
import { Table, TableBody, TableCell, TableHeader } from "@/components/ui/table";
import { ClientList } from "@/features/applications/components/client-list";
import { applicationSourceLabel } from "@/features/applications/model";
import {
  projectScopeDeps,
  requireProjectScope,
  useRequiredProjectScope,
} from "@/features/projects/project-scope";
import { useLoadMore } from "@/hooks/use-load-more";
import { formatDate } from "@/lib/date";
import { DOCS_URL } from "@/lib/docs";
import { LIST_PAGE_SIZE } from "@/lib/paging";
import { cn } from "@/lib/utils";

/** Creates an application and its first client (`zitadel application create`). */
const CLI_APPLICATION_CREATE = `${CLI} application create`;

/**
 * Newest first, as Projects reads (D28). The design sorts by Last modified,
 * which the API cannot sort by, so the list sorts by creation and the column
 * carries no sort mark.
 */
const SORTING = { field: "created_at", direction: "desc" } as const;

/**
 * The applications of the selected project, declared and registered alike.
 * No Add button: an application is created from the CLI or a release.
 */
export const Route = createFileRoute("/_authed/applications/")({
  staticData: {
    view: "list",
    scope: "project",
    nav: { label: "Applications", order: 3, icon: AppWindow },
  },
  loaderDeps: projectScopeDeps,
  loader: async ({ deps }) => {
    const page = await api.queryApplications(
      { limit: LIST_PAGE_SIZE, sorting: SORTING },
      { project_id: requireProjectScope(deps.project) },
    );
    return { applications: page.applications, nextPageToken: page.next_page_token ?? undefined };
  },
  component: ApplicationsScreen,
});

type ApplicationRow = ReturnType<typeof Route.useLoaderData>["applications"][number];

function ApplicationsScreen() {
  const projectId = useRequiredProjectScope();
  const loaded = Route.useLoaderData();

  const paging = useLoadMore(
    loaded,
    async (pageToken) => {
      // The sorting the token was issued under: the server refuses a token
      // sent with another.
      const page = await api.queryApplications(
        { limit: LIST_PAGE_SIZE, sorting: SORTING, page_token: pageToken },
        { project_id: projectId },
      );
      return { items: page.applications, nextPageToken: page.next_page_token ?? undefined };
    },
    "Could not load more applications.",
  );
  const applications = [...loaded.applications, ...paging.extra];

  return (
    <Page>
      <ResourceTitle>Applications</ResourceTitle>

      <div className={RESOURCE_TABLE_TOP}>
        {applications.length === 0 ? (
          <NoApplications />
        ) : (
          <div className={RESOURCE_TABLE_WRAP}>
            {/* The design's widths; Clients takes what the others leave, at
                least 200px, and below that the table scrolls. */}
            <Table className={cn(RESOURCE_TABLE_FIXED, "min-w-[52rem]")}>
              <TableHeader>
                <ResourceHeaderRow>
                  <ResourceHeadCell className="w-57">Name</ResourceHeadCell>
                  <ResourceHeadCell>Clients</ResourceHeadCell>
                  <ResourceHeadCell className="w-44">Source</ResourceHeadCell>
                  <ResourceHeadCell className="w-45">Last modified</ResourceHeadCell>
                  <ResourceMenuHead narrow />
                </ResourceHeaderRow>
              </TableHeader>
              <TableBody>
                {applications.map((application) => (
                  <ApplicationTableRow key={application.id} application={application} />
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </div>
      <LoadMore paging={paging} />
    </Page>
  );
}

/** One application: its slug, clients, where it is written and when it last changed. */
function ApplicationTableRow({ application }: { application: ApplicationRow }) {
  const navigate = useNavigate();
  const params = { applicationId: application.id };

  return (
    <ResourceRow onOpen={() => void navigate({ to: "/applications/$applicationId", params })}>
      <TableCell className={`${RESOURCE_CELL} truncate`}>
        <Link to="/applications/$applicationId" params={params} className={RESOURCE_ROW_LINK}>
          <AppWindow aria-hidden strokeWidth={1.5} className={RESOURCE_ROW_ICON} />
          {application.slug}
        </Link>
      </TableCell>
      <TableCell className={`${RESOURCE_CELL} text-sm`}>
        <ClientList clients={application.definition.clients} />
      </TableCell>
      <TableCell className={RESOURCE_CELL}>
        <Badge variant="secondary">{applicationSourceLabel(application.declared)}</Badge>
      </TableCell>
      <TableCell className={RESOURCE_CELL_MUTED}>{formatDate(application.updated_at)}</TableCell>
      <TableCell className={`${RESOURCE_MENU_CELL_NARROW} text-right`}>
        <RowMenu name={application.slug} icon={EllipsisVertical}>
          <DropdownMenuItem asChild>
            <Link to="/applications/$applicationId" params={params}>
              View application
            </Link>
          </DropdownMenuItem>
        </RowMenu>
      </TableCell>
    </ResourceRow>
  );
}

/** The project has no application yet: how to create one. */
function NoApplications() {
  return (
    <ResourceEmpty
      icon={AppWindow}
      title="No applications yet"
      docsHref={`${DOCS_URL}/reference/api/applications`}
    >
      Create your first application using <CliCommand>{CLI_APPLICATION_CREATE}</CliCommand>
    </ResourceEmpty>
  );
}
