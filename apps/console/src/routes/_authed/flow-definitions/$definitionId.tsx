import { createFileRoute, Link } from "@tanstack/react-router";

import { api } from "@/api/zitadel";
import {
  DETAIL_BODY,
  DETAIL_STACK,
  DETAIL_VALUE,
  DETAIL_VALUE_EMPTY,
  DetailHeader,
  DetailRow,
  DetailRows,
  DetailSection,
} from "@/components/detail-page";
import { DocumentViewer } from "@/components/document-viewer";
import { Page } from "@/components/layout";
import { PANEL_BODY_CELL, PANEL_HEAD_CELL, SECONDARY_LINK } from "@/components/typography";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { formatDate } from "@/lib/date";
import { fetchLatestBranding } from "@/features/branding/api";
import { FlowCanvas } from "@/features/flow-definitions/components/flow-canvas";
import {
  type FlowDefinition,
  type FlowStep,
  flowDisplayName,
  flowPurposeSummary,
  stepActionNames,
  stepFieldNames,
} from "@/features/flow-definitions/model";
import { projectScopeDeps, requireProjectScope } from "@/features/projects/project-scope";
import { RevisionLink } from "@/features/schemas/components/revision-link";
import { schemaDisplayName } from "@/features/schemas/model";

export const Route = createFileRoute("/_authed/flow-definitions/$definitionId")({
  staticData: { view: "details", scope: "project", resource: "login flow" },
  loaderDeps: projectScopeDeps,
  loader: async ({ params, deps }) => {
    const projectId = requireProjectScope(deps.project);
    const entry = await api.getFlowDefinition(projectId, params.definitionId);
    // Structurally the list's `flow_definition`; orval renames per operation.
    const definition: FlowDefinition = entry.flow_definition;
    const [schema, branding] = await Promise.all([
      // No `expand` on this endpoint, so the badge costs a second call.
      resolveSchema(definition.user_schema, projectId),
      // The canvas paints the maintained defaults without it.
      fetchLatestBranding(projectId).catch(() => undefined),
    ]);
    return {
      definition,
      revisionId: entry.revision_id,
      updatedAt: entry.updated_at,
      branding,
      ...schema,
    };
  },
  component: FlowDefinitionDetail,
});

/** The newest revision of the schema the flow names by `objectType`. */
async function resolveSchema(
  objectType: string | undefined,
  projectId: string,
): Promise<{ schemaName?: string; schemaId?: string; schemaRevisionId?: string }> {
  if (!objectType) return {};
  try {
    const page = await api.listSchemas(projectId, {
      object_type: objectType,
      limit: 1,
    });
    const latest = page.schemas[0];
    if (!latest) return {};
    return {
      schemaName: schemaDisplayName(latest.schema, objectType),
      schemaId: latest.id,
      schemaRevisionId: latest.revision_id,
    };
  } catch {
    return {};
  }
}

function FlowDefinitionDetail() {
  const { definition, revisionId, updatedAt, branding, schemaName, schemaId, schemaRevisionId } =
    Route.useLoaderData();
  const { definitionId } = Route.useParams();
  const name = flowDisplayName(definition);
  const purposes = flowPurposeSummary(definition);
  const steps = definition.steps ?? [];

  return (
    <Page>
      <DetailHeader
        title={name}
        meta={[
          { label: "Flow ID", value: definitionId, copyable: true },
          { label: "Revision ID", value: revisionId, copyable: true },
          { label: "Last change", value: formatDate(updatedAt) },
        ]}
      />

      <div className={`${DETAIL_BODY} ${DETAIL_STACK}`}>
        <DetailSection title="Flow details">
          <DetailRows>
            <DetailRow label="Purpose">
              {purposes ? (
                <span className={DETAIL_VALUE}>{purposes}</span>
              ) : (
                <span className={DETAIL_VALUE_EMPTY}>—</span>
              )}
            </DetailRow>
            <DetailRow label="User schema" align="control">
              {schemaName && schemaId && schemaRevisionId ? (
                // The name opens the schema; the box beside it opens the revision
                // the flow signs into, its newest.
                <span className="flex min-w-0 flex-wrap items-center gap-3">
                  <Link
                    to="/schemas/$schemaId"
                    params={{ schemaId }}
                    className={`text-sm leading-5 ${SECONDARY_LINK}`}
                  >
                    {schemaName}
                  </Link>
                  <RevisionLink schemaId={schemaRevisionId} name={schemaName} />
                </span>
              ) : definition.user_schema ? (
                <span className={DETAIL_VALUE}>{definition.user_schema}</span>
              ) : (
                <span className={DETAIL_VALUE_EMPTY}>—</span>
              )}
            </DetailRow>
          </DetailRows>
        </DetailSection>

        <FlowCanvas definition={definition} name={name} branding={branding} />

        <DetailSection title="Step definitions">
          {/* Side by side once the card has room for both, on its own width. */}
          <div className="@container">
            <div className="flex flex-col gap-4 @4xl:flex-row @4xl:items-start">
              <div className="min-w-0 @4xl:flex-1">
                {/* `table-fixed`: columns by share, not redistributed by content. */}
                <Table className="table-fixed" aria-label="Steps">
                  <TableHeader>
                    <TableRow>
                      <TableHead className={`${HEAD_CELL} w-[34%] pl-2 max-sm:w-[44%]`}>
                        Step
                      </TableHead>
                      <TableHead className={HEAD_CELL}>Fields</TableHead>
                      <TableHead className={`${HEAD_CELL} ${ACTIONS_CELL} w-[28%] pr-2`}>
                        Actions
                      </TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {steps.length === 0 ? (
                      <TableRow>
                        <TableCell
                          colSpan={3}
                          className="h-16 px-2 text-center text-muted-foreground"
                        >
                          This flow defines no steps.
                        </TableCell>
                      </TableRow>
                    ) : (
                      steps.map((step) => <StepRow key={step.name} step={step} />)
                    )}
                  </TableBody>
                </Table>
              </div>
              <div className="flex min-w-0 @4xl:flex-1">
                <DocumentViewer document={definition} noun="definition" />
              </div>
            </div>
          </div>
        </DetailSection>
      </div>
    </Page>
  );
}

/** A terminal step collects and offers nothing, so both cells show an em dash. */
function StepRow({ step }: { step: FlowStep }) {
  const fields = stepFieldNames(step);
  const actions = stepActionNames(step);

  return (
    <TableRow>
      <TableCell className={`${BODY_CELL} pl-2 font-mono text-foreground`}>{step.name}</TableCell>
      <TableCell className={`${BODY_CELL} text-muted-foreground`}>{fields || "—"}</TableCell>
      <TableCell className={`${BODY_CELL} ${ACTIONS_CELL} pr-2 font-mono text-muted-foreground`}>
        {actions || "—"}
      </TableCell>
    </TableRow>
  );
}

const HEAD_CELL = PANEL_HEAD_CELL;
// A phone has room for two columns; the actions read in the document below.
const ACTIONS_CELL = "max-sm:hidden";
// `whitespace-normal`: a register step's field list outruns a third of the
// panel. `wrap-anywhere` as well: a field path like `x-auth-methods#password`
// has no break point, and on a phone a third of the panel is narrower than it.
const BODY_CELL = `${PANEL_BODY_CELL} whitespace-normal wrap-anywhere`;
