import { Link, Outlet, createFileRoute, redirect, useRouter } from "@tanstack/react-router";

import { fetchSession, signOut } from "@/auth/session";
import { Button } from "@/components/ui/button";
import type {} from "@/nav";
import { clearInvitationToken } from "@/features/invitations/token";
import { routerRelativeHref } from "@/lib/base-path";

/**
 * Pathless layout route owning sign-in for the few screens a person still
 * sees in a browser (Console ADR 0003): their home, which says how to reach
 * Zitadel through an agent, and their account. Everything else is the
 * agent's, over MCP: the console no longer holds a project's screens.
 *
 * `fetchSession()` confirms the session cookie against `GET /sessions/me`; a
 * visitor without one goes to `/login` with the requested path in `?next=`.
 */
export const Route = createFileRoute("/_authed")({
  beforeLoad: async ({ location }) => {
    const session = await fetchSession();
    if (!session) {
      throw redirect({ to: "/login", search: { next: routerRelativeHref(location.href) } });
    }
    return { session };
  },
  component: AuthedLayout,
});

/** The console's own screens, which the header links by name. */
const OWN_SCREENS = new Set(["/_authed/", "/_authed/account/"]);

function AuthedLayout() {
  const { session } = Route.useRouteContext();
  const router = useRouter();
  // The add-on's screens (`mountAddonScreens`), such as the hosted cloud's
  // billing: each carries its entry as `staticData.nav`.
  const addonScreens = Object.values(router.routesById)
    .filter((route) => route.parentRoute?.id === "/_authed" && !OWN_SCREENS.has(route.id))
    .flatMap((route) => {
      const nav = route.options.staticData?.nav;
      return nav ? [{ path: route.fullPath, nav }] : [];
    })
    .sort((a, b) => a.nav.order - b.nav.order);

  const handleSignOut = async () => {
    await signOut();
    // An invitation link opened in this tab was the person's who just left.
    clearInvitationToken();
    await router.navigate({ to: "/login" });
  };

  return (
    <div className="flex min-h-svh flex-col bg-background">
      <header className="flex items-center justify-between gap-4 border-b px-6 py-3">
        <nav className="flex items-center gap-4 text-sm">
          <Link to="/" className="font-serif text-base text-foreground">
            Zitadel
          </Link>
          <Link to="/" className="text-muted-foreground [&.active]:text-foreground">
            Home
          </Link>
          <Link to="/account" className="text-muted-foreground [&.active]:text-foreground">
            Account
          </Link>
        </nav>
        {/* The add-on's screens, such as the hosted cloud's billing: a header
            link each, in their entries' order. */}
        {addonScreens.length > 0 && (
          <nav aria-label="Settings" className="flex items-center gap-4 text-sm">
            {addonScreens.map((screen) => (
              <Link
                key={screen.path}
                to={screen.path as never}
                className="text-muted-foreground [&.active]:text-foreground"
              >
                {screen.nav.label}
              </Link>
            ))}
          </nav>
        )}
        <div className="flex items-center gap-3 text-sm">
          <span className="text-muted-foreground">
            {session.user?.display ?? session.user?.identifier}
          </span>
          <Button variant="outline" size="sm" onClick={handleSignOut}>
            Sign out
          </Button>
        </div>
      </header>
      <main className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-6 px-6 py-10">
        <Outlet />
      </main>
    </div>
  );
}
