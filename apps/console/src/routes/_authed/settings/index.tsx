import { Navigate, createFileRoute } from "@tanstack/react-router";
import { Settings } from "lucide-react";

import { useSettingsListItems } from "@/app-shell/use-nav-items";
import { ACCOUNT_PATH } from "@/app-shell/user-menu";

/**
 * Settings: the account sidebar's row beside Projects, and a route above
 * every project. Everything beneath it is listed in Account settings' list
 * (D29): the person's Profile, the platform project's own Settings pages
 * (General, Members) for someone who may act on it, since that project is
 * the root (D42), then what the hosted cloud adds (Billing, Support, Email).
 *
 * It has no page of its own: it forwards to the list's first page past
 * Profile, which the account menu opens, and to Profile when that is all the
 * list holds.
 */
export const Route = createFileRoute("/_authed/settings/")({
  staticData: {
    view: "none",
    nav: { label: "Settings", view: "account", order: 9, icon: Settings },
  },
  component: SettingsLanding,
});

function SettingsLanding() {
  const items = useSettingsListItems();
  const first = items.find((item) => item.to !== ACCOUNT_PATH);
  if (!first) return <Navigate to={ACCOUNT_PATH} replace />;
  // A page of the platform project's selects it, as its row does.
  const search = first.project ? { project: first.project } : undefined;
  return <Navigate to={first.to} search={search} replace />;
}
