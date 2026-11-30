import { track } from "@vercel/analytics";

import {
  acmeDeployCommand,
  acmeSsoCommand,
  actorEventsCommand,
  agentPrompt,
  companyDeployCommand,
  customSsoCommand,
  danaSignInsCommand,
  deployCommand,
  deploymentHistoryCommand,
  devCommand,
  dryRunCommand,
  googleDeployCommand,
  googleDisableCommand,
  googleEnableCommand,
  googleSsoCommand,
  grantCreateCommand,
  grantDeleteCommand,
  grantListCommand,
  idpListCommand,
  invitationCommand,
  membersCommand,
  passkeyDeployCommand,
  passkeyEnableCommand,
  rollbackCommand,
  setupCommand,
  signInAsk,
  skillsCommand,
  startCommand,
  userEventsCommand,
  userListCommand,
  teamCreateCommand,
  teamListCommand,
  teamGetCommand,
  teamDeactivateCommand,
  apiListCommand,
  applicationPublishCommand,
  applicationGetCommand,
} from "./commands";
import {
  alexInvitationCommand,
  invitationListCommand,
  oauthDeployCommand,
  oauthEnableCommand,
  teamDuplicateCommand,
} from "./commands";

// The website's custom events in Vercel Web Analytics, as
// docs/product-analytics-events.yaml defines them: what page views cannot
// show, a command copied, a call to action followed and a tab chosen. The
// <Analytics /> of
// layout.tsx sends them in production and logs them in development. They go
// from the browser like the page views, so a blocker drops a visitor from
// both and the ratios between them hold.

/**
 * Where on its page a copy button or a call to action sits: `header` is the
 * bar over every page, `try_it` the Try it of an old feature page
 * (feature-page.tsx), `feature` the ways to start at the foot of a feature
 * page (feature-story.tsx), both on the page the event's `page` names,
 * `decide` the change history under the front page's You stay in charge, and
 * `closing` the front page's closing band.
 */
export type Placement = "header" | "hero" | "try_it" | "decide" | "closing" | "feature" | "footer";

/**
 * Where a call to action leads, as a stable name, never a URL: `quickstart`
 * is the docs' quickstart, `sign_up` the cloud's sign-up and `contact`
 * zitadel.com's contact page.
 */
export type Target = "quickstart" | "sign_up" | "contact";

/** A tab of the front page's start window: with your agent, or in your terminal. */
export type Tab = "with_agent" | "in_terminal";

/**
 * What a copy button copied, never its text: `all` is a whole block of
 * commands, `event_list` any `event list` a page offers, `auth_method` any
 * `auth-method` command, `ask` an ask for your agent (the start window's,
 * whichever it shows), `agent_prompt` the front page's prompt for your agent.
 */
export type Snippet =
  | "all"
  | "ask"
  | "agent_prompt"
  | "start"
  | "setup"
  | "dev"
  | "dry_run"
  | "deploy"
  | "skills"
  | "rollback"
  | "deployment_list"
  | "grant_list"
  | "grant_create"
  | "grant_delete"
  | "members"
  | "event_list"
  | "auth_method"
  | "idp_list"
  | "user_list"
  | "invitation_create"
  | "team_create"
  | "team_list"
  | "team_get"
  | "team_deactivate"
  | "api_ls"
  | "application_publish"
  | "application_get"
  | "invitation_list"
  | "oauth_enable";

const SNIPPETS = new Map<string, Snippet>([
  [startCommand, "start"],
  [setupCommand, "setup"],
  [devCommand, "dev"],
  [dryRunCommand, "dry_run"],
  [deployCommand, "deploy"],
  [skillsCommand, "skills"],
  [signInAsk, "ask"],
  [agentPrompt, "agent_prompt"],
  [rollbackCommand, "rollback"],
  [deploymentHistoryCommand, "deployment_list"],
  [acmeSsoCommand, "auth_method"],
  [acmeDeployCommand, "deploy"],
  [grantListCommand, "grant_list"],
  [grantDeleteCommand, "grant_delete"],
  [userEventsCommand, "event_list"],
  [actorEventsCommand, "event_list"],
  [danaSignInsCommand, "event_list"],
  [companyDeployCommand, "deploy"],
  [passkeyDeployCommand, "deploy"],
  [googleSsoCommand, "auth_method"],
  [googleDeployCommand, "deploy"],
  [passkeyEnableCommand, "auth_method"],
  [googleEnableCommand, "auth_method"],
  [googleDisableCommand, "auth_method"],
  [customSsoCommand, "auth_method"],
  [idpListCommand, "idp_list"],
  [grantCreateCommand, "grant_create"],
  [membersCommand, "members"],
  [userListCommand, "user_list"],
  [invitationCommand, "invitation_create"],
  [teamCreateCommand, "team_create"],
  [teamListCommand, "team_list"],
  [teamGetCommand, "team_get"],
  [teamDeactivateCommand, "team_deactivate"],
  [apiListCommand, "api_ls"],
  [applicationPublishCommand, "application_publish"],
  [applicationGetCommand, "application_get"],
  [teamDuplicateCommand, "team_create"],
  [alexInvitationCommand, "invitation_create"],
  [invitationListCommand, "invitation_list"],
  [oauthEnableCommand, "oauth_enable"],
  [oauthDeployCommand, "deploy"],
]);

/** The snippet `command` is, or `undefined` for a command the catalog has no name for. */
export function snippetOf(command: string): Snippet | undefined {
  return SNIPPETS.get(command);
}

type Events = {
  copied_command: { snippet: Snippet; placement: Placement };
  clicked_link: { target: Target; placement: Placement };
  selected_tab: { tab: Tab; placement: Placement };
};

/**
 * A page's stable name: `home` for `/`, a feature page's two segments
 * (`platform/teams`), else its first path segment.
 */
export function pageOf(pathname: string): string {
  const [, first = "", second] = pathname.split("/");
  if (first === "platform" && second) {
    return `platform/${second}`;
  }
  return first || "home";
}

/**
 * Sends `event` with the header every website event carries: `surface` and,
 * on Vercel, the commit the website was deployed from (next.config.ts).
 */
export function trackEvent<E extends keyof Events>(event: E, properties: Events[E]): void {
  const version = process.env.WEBSITE_VERSION;
  track(event, {
    surface: "website",
    ...(version ? { website_version: version } : {}),
    page: pageOf(window.location.pathname),
    ...properties,
  });
}
