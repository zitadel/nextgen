import { HttpNotFoundError } from "@zitadel/api/runtime/fetch";
import { createFileRoute, redirect } from "@tanstack/react-router";

import { api } from "@/api/zitadel";
import { projectScopeDeps, requireProjectScope } from "@/features/projects/project-scope";
import { fetchSchemaDetail } from "@/features/schemas/api";
import { SchemaDetailScreen } from "@/features/schemas/components/schema-detail";

/**
 * A schema by its own id, at its newest revision, as `/flow-definitions/$definitionId`
 * is a flow's. One revision has the route beside it: an older schema's id is
 * also its oldest revision's, so the id alone does not say which is meant.
 */
export const Route = createFileRoute("/_authed/schemas/$schemaId")({
  staticData: { view: "details", scope: "project", resource: "user schema" },
  loaderDeps: projectScopeDeps,
  loader: async ({ params, deps }) => {
    const projectId = requireProjectScope(deps.project);
    const entry = await api.getSchema(projectId, params.schemaId).catch((cause) => {
      if (!(cause instanceof HttpNotFoundError)) throw cause;
      // A bookmark of this path may hold the id of a later revision.
      throw redirect({
        to: "/schemas/revisions/$revisionId",
        params: { revisionId: params.schemaId },
        search: true,
        replace: true,
      });
    });
    return fetchSchemaDetail(projectId, entry);
  },
  component: SchemaScreen,
});

function SchemaScreen() {
  return <SchemaDetailScreen detail={Route.useLoaderData()} />;
}
