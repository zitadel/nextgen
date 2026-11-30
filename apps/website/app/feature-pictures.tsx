import { CodeFile } from "./blocks";
import { alexInvitationRuns, assistantRun, oauthRuns, teamsRuns } from "./showcase/runs";
import { WINDOW_FOOTER, WINDOW_INSET, Window } from "./window";

// The pictures beside the stories of Teams, Permissions, the OAuth server and
// Agent identity (feature-story.tsx), each drawn from its recorded run
// (showcase/runs.ts): lines are read from the run, never written here. Text
// only, so each holds its height from the first paint. They live here, not
// in the pages, since Next refuses extra exports from a page.tsx.

/** A recorded table's rows, without its header and rule, each split into its columns. */
function tableRows(output: readonly string[]): string[][] {
  return output.slice(2).map((line) => line.trim().split(/\s{2,}/));
}

/** What the CLI said in a footer strip: the command it answered, then its line. */
function Said({ command, line }: { command: string; line: string }) {
  return (
    <div className={`${WINDOW_FOOTER} flex flex-col gap-0.5 py-3 ${WINDOW_INSET}`}>
      <span className="font-mono text-[0.6875rem] text-text-muted leading-5">
        {command.replace("npx @zitadel/cli@latest ", "")}
      </span>
      <span className="font-mono text-text-secondary text-xs leading-5">{line}</span>
    </div>
  );
}

const [, TEAM_DUPLICATE, TEAM_LIST] = teamsRuns;

/**
 * The project's teams as the recorded list gave them, a row each: when it was
 * created, its name and its status; under them, the second team named like
 * Acme, refused.
 */
export function TeamsPicture() {
  return (
    <Window title="Teams">
      <ol className="divide-y divide-window-border">
        {tableRows(TEAM_LIST?.output ?? []).map(([id, name, status, created]) => (
          <li
            key={id}
            className={`grid gap-x-4 gap-y-0.5 py-3.5 sm:grid-cols-[12.5rem_minmax(0,1fr)] ${WINDOW_INSET}`}
          >
            <span className="whitespace-nowrap font-mono text-text-muted text-xs leading-6">
              {created}
            </span>
            <span className="flex flex-wrap items-baseline gap-x-3 leading-6">
              <span className="text-sm text-text-primary">{name}</span>
              <span className="font-mono text-text-secondary text-xs">{status}</span>
            </span>
          </li>
        ))}
      </ol>
      {TEAM_DUPLICATE && (
        <Said command={TEAM_DUPLICATE.command} line={TEAM_DUPLICATE.output[0] ?? ""} />
      )}
    </Window>
  );
}

const [INVITATION, INVITATION_LIST] = alexInvitationRuns;

/**
 * The open invitations as the recorded list gave them, a row each: who it is
 * for, the role it offers and its status, and when it expires; under them,
 * what the CLI said of the link, which is never shown.
 */
export function InvitationsPicture() {
  return (
    <Window title="Invitations">
      <ol className="divide-y divide-window-border">
        {tableRows(INVITATION_LIST?.output ?? []).map(([id, name, role, status, expires]) => (
          <li key={id} className={`flex flex-col gap-1 py-4 ${WINDOW_INSET}`}>
            <span className="flex flex-wrap items-baseline gap-x-3 leading-6">
              <span className="text-sm text-text-primary">{name}</span>
              <span className="font-mono text-text-secondary text-xs">{role}</span>
              <span className="font-mono text-text-secondary text-xs">{status}</span>
            </span>
            <span className="flex flex-wrap gap-x-2 font-mono text-text-muted text-xs leading-6">
              <span>expires_at</span>
              <span>{expires}</span>
            </span>
          </li>
        ))}
      </ol>
      {INVITATION && <Said command={INVITATION.command} line={INVITATION.output[0] ?? ""} />}
    </Window>
  );
}

const OAUTH_DEPLOY = oauthRuns[1];
// The deploy's diff of the switch, without its file header, which titles the
// window, and the release's line.
const OAUTH_DIFF = OAUTH_DEPLOY?.output.filter((line) => /^\+(?!\+\+)/.test(line)) ?? [];
const OAUTH_LIVE = OAUTH_DEPLOY?.output.at(-1) ?? "";

/**
 * The OAuth server's switch as the recorded deploy's diff added it, in a
 * window titled with its file, and the release's line under it.
 */
export function OAuthSwitchPicture() {
  return (
    <Window title=".zitadel/oauth/oauth.json">
      <pre
        className={`overflow-x-auto py-5 font-mono text-text-primary text-xs leading-5 md:text-[0.8125rem] md:leading-6 ${WINDOW_INSET}`}
      >
        {OAUTH_DIFF.join("\n")}
      </pre>
      {OAUTH_DEPLOY && <Said command={OAUTH_DEPLOY.command} line={OAUTH_LIVE} />}
    </Window>
  );
}

/**
 * The support assistant's application as the recorded call answered, cut as
 * its run is: its own client, and no secret.
 */
export function AssistantPicture() {
  return <CodeFile title="POST /api/v1/applications" code={assistantRun.output.join("\n")} />;
}
