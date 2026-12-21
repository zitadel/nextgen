import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { Workflow } from "lucide-react";

import { SECONDARY_LINK } from "@/components/typography";
import { api } from "@/api/zitadel";
import {
  LoadMore,
  RESOURCE_CELL,
  RESOURCE_CELL_MUTED,
  RESOURCE_ROW_ICON,
  RESOURCE_ROW_LINK,
  RESOURCE_TABLE_FIXED,
  RESOURCE_TABLE_TOP,
  ResourceHeadCell,
  ResourceHeaderRow,
  ResourceMenuHead,
  ResourceRow,
  ResourceTitle,
  RowMenu,
  ResourceMenuCell,
  ResourceScrollCard,
  RESOURCE_COLUMN,
} from "@/components/resource-list";
import { DropdownMenuItem } from "@/components/ui/dropdown-menu";
import { CLI_DEPLOY, CliCommand } from "@/components/cli-hint";
import { ResourceEmpty } from "@/components/resource-empty";
import { Table, TableBody, TableCell, TableHeader } from "@/components/ui/table";
import { formatDate } from "@/lib/date";
import { cn } from "@/lib/utils";
import {
  type FlowDefinition,
  type FlowDefinitionEntry,
  flowDisplayName,
  flowPurposeSummary,
} from "@/features/flow-definitions/model";
import { useLoadMore } from "@/hooks/use-load-more";
import { LIST_PAGE_SIZE } from "@/lib/paging";
import {
  projectScopeDeps,
  requireProjectScope,
  useRequiredProjectScope,
} from "@/features/projects/project-scope";
import { schemaDisplayName } from "@/features/schemas/model";
import { Page } from "@/components/layout";
import { DOCS_URL } from "@/lib/docs";

export const Route = createFileRoute("/_authed/flow-definitions/")({
  staticData: {
    view: "list",
    scope: "project",
    nav: { label: "Login flows", order: 7, icon: Workflow },
  },
  loaderDeps: projectScopeDeps,
  loader: async ({ deps }) => {
    // Without the embed the row has only the schema's objectType.
    // `latest` because this is a directory of flows, not a revision history:
    // publishing under an existing name generates a new row, and only the newest
    // one is the flow.
    const page = await api.listFlowDefinitions(requireProjectScope(deps.project), {
      revisions: "latest",
      expand: ["user_schema"],
      limit: LIST_PAGE_SIZE,
    });
    return {
      flows: page.flow_definitions.map(toFlowRow),
      nextPageToken: page.next_page_token ?? undefined,
    };
  },
  component: LoginFlowsScreen,
});

/** Exported because the generated route tree names it in the loader's type. */
export interface FlowRow {
  id: string;
  definition: FlowDefinition;
  updatedAt: string;
  /** The schema's name and the revision the row links to; `undefined` when it does not resolve for this caller. */
  schema: { id: string; name: string } | undefined;
}

// Mapped rather than spread so the wire's snake_case stops at the loader.
function toFlowRow(entry: FlowDefinitionEntry): FlowRow {
  const definition = entry.flow_definition;
  // The embed is the `GET /schemas/{schema_id}` envelope, so the document is one level in.
  const embed = entry.user_schema;
  return {
    id: entry.id,
    definition,
    updatedAt: entry.updated_at,
    schema: embed
      ? {
          id: embed.id,
          name: schemaDisplayName(embed.schema, definition.user_schema),
        }
      : undefined,
  };
}

function LoginFlowsScreen() {
  const projectId = useRequiredProjectScope();
  const loaded = Route.useLoaderData();

  const paging = useLoadMore(
    loaded,
    async (pageToken) => {
      // Same `revisions` and `expand` as the loader: the cursor only pins the
      // ordering, so a filter drift between pages would page over another set.
      const page = await api.listFlowDefinitions(projectId, {
        revisions: "latest",
        expand: ["user_schema"],
        limit: LIST_PAGE_SIZE,
        page_token: pageToken,
      });
      return {
        items: page.flow_definitions.map(toFlowRow),
        nextPageToken: page.next_page_token ?? undefined,
      };
    },
    "Could not load more login flows.",
  );
  const flows = [...loaded.flows, ...paging.extra];

  return (
    <Page>
      <ResourceTitle>Login flows</ResourceTitle>

      <div className={RESOURCE_TABLE_TOP}>
        {flows.length === 0 ? (
          <ResourceEmpty
            icon={Workflow}
            title="No login flows yet"
            docsHref={`${DOCS_URL}/guides/edit-login-flow`}
          >
            Create a login flow locally, then deploy it with{" "}
            <span className="whitespace-nowrap">
              <CliCommand>{CLI_DEPLOY}</CliCommand>.
            </span>
          </ResourceEmpty>
        ) : (
          // The same resource table as the other directories (D17). 56rem keeps
          // Name the widest; below it the table scrolls.
          <ResourceScrollCard>
            <Table className={cn(RESOURCE_TABLE_FIXED, "min-w-[56rem]")}>
              <TableHeader>
                <ResourceHeaderRow>
                  <ResourceHeadCell>Name</ResourceHeadCell>
                  <ResourceHeadCell className="w-1/5">Purpose</ResourceHeadCell>
                  <ResourceHeadCell className="w-1/4">User schema</ResourceHeadCell>
                  <ResourceHeadCell className={RESOURCE_COLUMN.date}>Last change</ResourceHeadCell>
                  <ResourceMenuHead narrow="phone" />
                </ResourceHeaderRow>
              </TableHeader>
              <TableBody>
                {flows.map((flow) => (
                  <FlowRowItem key={flow.id} {...flow} />
                ))}
              </TableBody>
            </Table>
          </ResourceScrollCard>
        )}
      </div>
      <LoadMore paging={paging} />
    </Page>
  );
}

/** One row of the flows directory. The whole row opens the flow. */
function FlowRowItem({ id, definition, updatedAt, schema }: FlowRow) {
  const navigate = useNavigate();
  const name = flowDisplayName(definition);
  const purposes = flowPurposeSummary(definition);

  return (
    <ResourceRow
      onOpen={() =>
        void navigate({ to: "/flow-definitions/$definitionId", params: { definitionId: id } })
      }
    >
      <TableCell className={`${RESOURCE_CELL} truncate`}>
        <div className="flex min-w-0 items-center gap-2">
          <Link
            to="/flow-definitions/$definitionId"
            params={{ definitionId: id }}
            className={RESOURCE_ROW_LINK}
          >
            <Workflow aria-hidden strokeWidth={1.5} className={RESOURCE_ROW_ICON} />
            {name}
          </Link>
        </div>
      </TableCell>
      <TableCell className={RESOURCE_CELL_MUTED}>{purposes}</TableCell>
      <TableCell className={`${RESOURCE_CELL} truncate text-sm`}>
        {schema && (
          <Link to="/schemas/$schemaId" params={{ schemaId: schema.id }} className={SECONDARY_LINK}>
            {schema.name}
          </Link>
        )}
      </TableCell>
      <TableCell className={RESOURCE_CELL_MUTED}>{formatDate(updatedAt)}</TableCell>
      <ResourceMenuCell narrow="phone">
        <RowMenu name={name}>
          <DropdownMenuItem asChild>
            <Link to="/flow-definitions/$definitionId" params={{ definitionId: id }}>
              View flow
            </Link>
          </DropdownMenuItem>
        </RowMenu>
      </ResourceMenuCell>
    </ResourceRow>
  );
}
