import {
  Outlet,
  createFileRoute,
  redirect,
  retainSearchParams,
  useRouter,
} from "@tanstack/react-router";

import { fetchSession, signOut } from "@/auth/session";
import { AppShell } from "@/app-shell/app-shell";
import { clearInvitationToken } from "@/features/invitations/token";
import { welcomeOnce } from "@/features/onboarding/welcome";
import { routerRelativeHref, withoutTrailingSlash } from "@/lib/base-path";
import { knownPlatformAccess, readPlatformAccess } from "@/features/platform/access";
import {
  PROJECT_SCOPE_PARAM,
  isRootPath,
  leavePlatformOutOfUrl,
  resolveDefaultProjectScope,
  selectsPlatformProject,
  validateProjectScopeSearch,
} from "@/features/projects/project-scope";

/**
 * Pathless layout route owning console authentication (Console ADR 0003).
 *
 * Every console screen lives under this layout, so the guard below runs
 * before any of them load: `fetchSession()` confirms the session
 * cookie against `GET /sessions/me`, and an unauthenticated visitor is
 * redirected to `/login` with the originally requested path in `?next=` so
 * deep links survive the round trip.
 *
 * It also owns the selected project (`src/features/projects/project-scope.ts`): `?project=`
 * is validated here and retained on every navigation beneath the layout, so a
 * sidebar link or a row link keeps the selection without naming it. No
 * `?project=` is the root (D44): the reserved platform project for someone who
 * may act on it (D42), whose screens are then `/users`, `/teams` and the
 * rest, and no selection for anyone else. The URL never names the platform
 * project (`leavePlatformOutOfUrl`). The root's own screens (Projects,
 * Settings, the profile) always hold the root, so going up never leaves a
 * project selected that the bar does not name. For anyone without the
 * platform, a screen opened without a selection is redirected to itself with
 * the default one, so a single-project person gets it wherever they arrive.
 * With no default — several projects to choose from — an unscoped screen
 * renders as it is, and one declaring `staticData.scope: "project"` goes to
 * Projects, carrying the requested location in `?next=` so choosing a project
 * ends there. The landing, `/`, is a project's Overview, and the root's home
 * is Projects: arriving at the root goes on as with nothing selected, so a
 * single project is still opened, and otherwise Projects.
 *
 * The layout also renders the `AppShell` (moved here from `__root` so the
 * login screen stays shell-less) and feeds it the signed-in identity from the
 * route context plus the sign-out action.
 */
export const Route = createFileRoute("/_authed")({
  validateSearch: validateProjectScopeSearch,
  // The outer one first: a retained root is left out of the URL too.
  search: { middlewares: [leavePlatformOutOfUrl, retainSearchParams([PROJECT_SCOPE_PARAM])] },
  beforeLoad: async ({ location, search, matches }) => {
    const session = await fetchSession();
    if (!session) {
      throw redirect({ to: "/login", search: { next: routerRelativeHref(location.href) } });
    }
    // A failure before the team is made is tried again on the next navigation.
    // After it, Projects is empty and offers to create one.
    await welcomeOnce().catch(() => undefined);
    const leaf = matches[matches.length - 1];
    if (!leaf) return { session };
    const here = {
      to: withoutTrailingSlash(leaf.fullPath),
      params: leaf.params,
      replace: true,
    } as const;
    // The root (D44): the platform project for someone who may act on it
    // (D42), none for anyone else. A failed read keeps the last answer, the
    // one `validateProjectScopeSearch` fills in, so the two never disagree
    // and no redirect below repeats itself.
    const root = await readPlatformAccess().catch(() => knownPlatformAccess());
    // The URL never names the platform project: its screens are the root's
    // for someone who may act on it, and for anyone else a URL naming it goes
    // on without it, and gets the default like any project they cannot choose.
    const named = selectsPlatformProject(location.search);
    // The root's screens hold the root, never a project, and take no default.
    if (isRootPath(here.to)) {
      if (named || search.project !== root) {
        throw redirect({ ...here, search: { ...leaf.search, project: root } });
      }
      return { session };
    }
    // A selection of the platform the person no longer holds, filled in
    // before their access was read again, goes the same way.
    if (named || (!root && selectsPlatformProject(search))) {
      throw redirect({ ...here, search: { ...leaf.search, project: root } });
    }
    // `/`, a project's Overview, is where arriving at the console lands; the
    // root's home is Projects (D22), so the root goes on as with nothing
    // selected there.
    const landing = here.to === "/";
    const scope = landing && search.project === root ? undefined : search.project;
    if (!scope) {
      // The root, read only now, on a screen of its own: the same URL again,
      // which fills it in.
      if (!landing && root && knownPlatformAccess() === root) {
        throw redirect({ ...here, search: leaf.search });
      }
      const project = await resolveDefaultProjectScope();
      if (project) {
        throw redirect({ ...here, search: { ...leaf.search, project } });
      }
      if (leaf.staticData.scope === "project") {
        // The landing asked for no screen, so it is Projects itself rather
        // than the way to Overview (D22).
        throw redirect({
          to: "/projects",
          search: landing ? {} : { next: routerRelativeHref(location.href) },
          replace: true,
        });
      }
    }
    return { session };
  },
  component: AuthedLayout,
});

function AuthedLayout() {
  const { session } = Route.useRouteContext();
  const router = useRouter();

  const handleSignOut = async () => {
    await signOut();
    // An invitation link opened in this tab was the person's who just left.
    clearInvitationToken();
    await router.navigate({ to: "/login" });
  };

  return (
    <AppShell
      user={{
        display: session.user?.display,
        identifier: session.user?.identifier,
        userId: session.user_id ?? undefined,
      }}
      onSignOut={handleSignOut}
    >
      <Outlet />
    </AppShell>
  );
}
