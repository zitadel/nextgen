import { createFileRoute, redirect } from "@tanstack/react-router";

/**
 * A team opened with no page named lands on its Users, the first page of its
 * list, as a project's Settings forwards to General.
 */
export const Route = createFileRoute("/_authed/teams/$teamId/")({
  staticData: { view: "none", scope: "project" },
  beforeLoad: ({ params, search }) => {
    throw redirect({ to: "/teams/$teamId/users", params, search, replace: true });
  },
});
