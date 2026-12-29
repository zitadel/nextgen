import { createFileRoute, useLoaderData, useRouter } from "@tanstack/react-router";
import { SlidersHorizontal } from "lucide-react";

import { api, zitadel } from "@/api/zitadel";
import { DETAIL_STACK } from "@/components/detail-page";
import { RenameCard } from "@/components/rename-card";
import { livePrimaryDeployment } from "@/features/deployments/deployment";
import { readOriginIssuers } from "@/features/project-settings/api";
import { ProjectOrigins } from "@/features/project-settings/components/project-origins";
import { ProjectSignup } from "@/features/project-settings/components/project-signup";
import { ProjectVariables } from "@/features/project-settings/components/project-variables";
import { projectScopeDeps, requireProjectScope } from "@/features/projects/project-scope";
import { describeError } from "@/lib/api-error";

/**
 * Project Settings → General (Vercel's name for it; Overview is the project's
 * landing, D35): the project's name, its origins, its variables and secrets
 * and what signing up to it takes. The project and its origins come from the Settings layout
 * (`route.tsx`), which draws the header; this page reads the rest.
 */
export const Route = createFileRoute("/_authed/project/general")({
  staticData: {
    view: "none",
    scope: "project",
    nav: { label: "General", view: "project-settings", order: 1, icon: SlidersHorizontal },
  },
  loaderDeps: projectScopeDeps,
  loader: async ({ deps }) => {
    const projectId = requireProjectScope(deps.project);
    const [variables, signup, issuers] = await Promise.all([
      // No kind: every name with its value per kind, which is what the table
      // shows side by side.
      api.listVariables(projectId),
      // A failed read costs the card its rows, not the page its other sections.
      zitadel.signup.get({ id: projectId }).catch((cause: unknown) => ({
        error: describeError(cause, "What sign-up asks for could not be read."),
      })),
      // What each primary origin answers as an OAuth issuer. A failed read
      // costs the origin rows their issuer, not the page.
      readOriginIssuers(projectId, livePrimaryDeployment(projectId)),
    ]);
    return { variables, signup, issuers };
  },
  component: ProjectGeneral,
});

function ProjectGeneral() {
  const { project } = useLoaderData({ from: "/_authed/project" });
  const { variables, signup, issuers } = Route.useLoaderData();
  const router = useRouter();
  const reload = () => void router.invalidate();

  return (
    <div className={DETAIL_STACK}>
      <RenameCard
        id="project-name"
        title="Project details"
        label="Project name"
        value={project.name}
        onSave={async (name) => {
          await api.updateProject(project.id, { name });
          await router.invalidate();
        }}
        errorFallback="Could not save the project."
      />
      <ProjectOrigins
        projectId={project.id}
        origins={project.origins}
        issuers={issuers}
        onChanged={reload}
      />
      <ProjectVariables variables={variables} />
      <ProjectSignup
        rules={signup}
        onChange={async (change) => {
          await zitadel.signup.update(project, change);
          await router.invalidate();
        }}
      />
    </div>
  );
}
