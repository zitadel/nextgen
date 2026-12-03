import { track } from "@vercel/analytics";

import {
  acmeDeployCommand,
  acmeSsoCommand,
  agentPrompt,
  alexInvitationCommand,
  applicationPublishCommand,
  danaSignInsCommand,
  deployCommand,
  departmentDeployCommand,
  deploymentHistoryCommand,
  devCommand,
  dryRunCommand,
  eventListCommand,
  googleSsoCommand,
  invitationListCommand,
  oauthDeployCommand,
  oauthEnableCommand,
  rollbackCommand,
  setupCommand,
  signInAsk,
  skillsCommand,
  startCommand,
  teamCreateCommand,
  companyDeployCommand,
  teamDuplicateCommand,
  teamListCommand,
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
 * bar over every page, `feature` the ways to start at the foot of a feature
 * page (feature-story.tsx), on the page the event's `page` names, `decide`
 * the change history under the front page's You stay in charge, and
 * `closing` the front page's closing band.
 */
export type Placement =
  | "header"
  | "hero"
  | "decide"
  | "closing"
  | "feature"
  | "footer"
  | "planned"
  | "choose_version"
  | "v4_page";

/**
 * Where a call to action leads, as a stable name, never a URL: `quickstart`
 * is the docs' quickstart, `sign_up` the cloud's sign-up and `contact`
 * zitadel.com's contact page; `connect_agent` is the MCP connection guide;
 * `sign_in` the console's sign-in; `feature_request` a Planned page's Tell us
 * you need it; `v4_sign_in` and `v4_register` Zitadel v4's own sign-in and
 * registration. `planned` is a Planned page's request line, `choose_version`
 * the Choose a version page and `v4_page` the page for v4 customers.
 */
export type Target =
  | "quickstart"
  | "sign_up"
  | "sign_in"
  | "contact"
  | "connect_agent"
  | "feature_request"
  | "v4_sign_in"
  | "v4_register";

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
  | "event_list"
  | "auth_method"
  | "invitation_create"
  | "invitation_list"
  | "team_create"
  | "team_list"
  | "application_publish"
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
  [danaSignInsCommand, "event_list"],
  [eventListCommand, "event_list"],
  [companyDeployCommand, "deploy"],
  [googleSsoCommand, "auth_method"],
  [departmentDeployCommand, "deploy"],
  [teamCreateCommand, "team_create"],
  [teamListCommand, "team_list"],
  [applicationPublishCommand, "application_publish"],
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
  /** `feature`: the Planned feature a `feature_request` asks for, its platform.ts slug. */
  clicked_link: { target: Target; placement: Placement; feature?: string };
  selected_tab: { tab: Tab; placement: Placement };
};

/**
 * A page's stable name: `home` for `/`, a platform page's two segments
 * (`platform/multi-tenancy`), else its first path segment.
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
