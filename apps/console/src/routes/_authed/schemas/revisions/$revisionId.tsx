import { createFileRoute } from "@tanstack/react-router";

import { api } from "@/api/zitadel";
import { projectScopeDeps, requireProjectScope } from "@/features/projects/project-scope";
import { fetchSchemaDetail } from "@/features/schemas/api";
import { SchemaDetailScreen } from "@/features/schemas/components/schema-detail";

/** One revision of a schema, which a user and the revision picker link. */
export const Route = createFileRoute("/_authed/schemas/revisions/$revisionId")({
  staticData: { view: "details", scope: "project", resource: "user schema" },
  loaderDeps: projectScopeDeps,
  loader: async ({ params, deps }) => {
    const projectId = requireProjectScope(deps.project);
    return fetchSchemaDetail(projectId, await api.getSchemaRevision(projectId, params.revisionId));
  },
  component: SchemaRevisionScreen,
});

function SchemaRevisionScreen() {
  return <SchemaDetailScreen detail={Route.useLoaderData()} />;
}
