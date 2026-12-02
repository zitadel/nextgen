import type { ReactNode } from "react";
import { AgentStory, AgentStrip } from "./agent-story";
import { Ask, RunsFold } from "./blocks";
import { CommandWords } from "./command-line";
import { type FeatureSlug, featureOf, featurePath } from "./platform";
import { Unbroken } from "./sections";
import { danaSignInsRun, historyRun, type Run } from "./showcase/runs";
import { login, loginWithAcmeSso } from "./showcase/sessions";
import { CARD, LoginStill } from "./stills";
import { WINDOW_INSET, Window } from "./window";

// Dana's sign-in events as her recorded run listed them (showcase/runs.ts),
// each row's columns as the terminal set them apart: when, what happened
// with its outcome, and which check.
const DANA_ROWS = danaSignInsRun.output.slice(1).map((line) => line.trim().split(/\s{2,}/));

// The rows that tell why she couldn't sign in: her three failed password
// checks, the passkey she signed up with.
const DANA_WHY = DANA_ROWS.filter(
  ([, type, check]) =>
    (type === "auth.check.failed" && check === "Password") ||
    check === "PasskeyRegistration" ||
    type === "auth.factor.passkey.enrolled",
);

// A summary of the recorded events, not a claim about all of Dana's
// credentials. Failed password checks do not prove she never set one.
export const DANA_FINDING = "Three password attempts failed. Dana enrolled a passkey.";
export const DANA_NEXT_STEP = "Ask Dana to try her passkey on the device she used to sign up.";

/**
 * Dana's sign-in events in a window titled with her, the site's rows of a
 * value in code type: when, then what happened and the check; the rows that
 * tell why, or with `all` every row of the run. Text only, so it holds its
 * height from the first paint.
 */
export function DanaEvents({ all = false }: { all?: boolean }) {
  return (
    <Window title="dana@example.com">
      <ol className="divide-y divide-window-border">
        {(all ? DANA_ROWS : DANA_WHY).map(([when, type, check]) => (
          <li
            key={`${when} ${type}`}
            className={`grid gap-x-4 gap-y-0.5 py-3.5 sm:grid-cols-[12.5rem_minmax(0,1fr)] ${WINDOW_INSET}`}
          >
            <span className="whitespace-nowrap font-mono text-text-muted text-xs leading-6">
              {when}
            </span>
            <span className="flex flex-wrap gap-x-3 font-mono text-text-primary text-xs leading-6">
              <span>{type}</span>
              {check && <span className="text-text-secondary">{check}</span>}
            </span>
          </li>
        ))}
      </ol>
    </Window>
  );
}

// The deployments since setup as their recorded run listed them
// (showcase/runs.ts), without the header and its rule: why, the message,
// and when.
const DEPLOYMENTS = historyRun.output
  .slice(2)
  .map((line) => line.trim().split(/\s{2,}/) as [string, string, string]);

/**
 * The deployments since setup in a window, the site's rows of a value in
 * code type: when, then why it was made and its message. Text only, so it
 * holds its height from the first paint.
 */
export function Deployments() {
  return (
    <Window title="Deployments">
      <ol className="divide-y divide-window-border">
        {DEPLOYMENTS.map(([reason, message, when]) => (
          <li
            key={when}
            className={`grid gap-x-4 gap-y-0.5 py-3.5 sm:grid-cols-[11rem_minmax(0,1fr)] ${WINDOW_INSET}`}
          >
            <span className="whitespace-nowrap font-mono text-text-muted text-xs leading-6">
              {when}
            </span>
            <span className="flex flex-wrap gap-x-3 text-sm leading-6">
              <span className="font-mono text-text-secondary text-xs leading-6">{reason}</span>
              <span className="text-text-primary">{message}</span>
            </span>
          </li>
        ))}
      </ol>
    </Window>
  );
}

/**
 * A moment you reach for your agent, as a feature page's lead tells it
 * (feature-story.tsx): the moment as its heading, a strip that types the
 * ask and ticks in what your agent ran (agent-story.tsx, showcase/runs.ts),
 * what came of it, a way on (`link`), and the picture of what it changed or
 * found beside it. The result says only what the run shows, and only where
 * the picture can't. A change your agent makes with no command, such as a
 * stylesheet's, shows its ask alone and names its `file` on a quiet line.
 */
export type Story = {
  title: string;
  ask: string;
  result?: string;
  runs: readonly Run[];
  file?: string;
  picture: ReactNode;
  link?: { href: string; label: string };
};

/**
 * A story as a row: its words on the left, the picture beside them, under
 * the words on a phone. The words keep three levels: the heading, an `h2`
 * where the story leads its page (`lead`), else an `h3`; the strip and the
 * result; and a quiet footer. The row plays once (agent-story.tsx): under
 * the heading the strip types the ask and ticks in what your agent ran,
 * then the picture plays the result, and what the run printed stays in a
 * fold, closed and in the HTML without script.
 */
export function StoryRow({ story, lead = false }: { story: Story; lead?: boolean }) {
  const Heading = lead ? "h2" : "h3";
  const played = story.runs.length > 0 && !story.file;
  const row = (
    <div className="grid items-center gap-10 lg:grid-cols-[minmax(0,5fr)_minmax(0,6fr)] lg:gap-16">
      <div className="flex min-w-0 flex-col">
        <Heading
          id={lead ? "story-title" : undefined}
          className="text-balance font-heading text-text-primary text-xl leading-8 tracking-[-0.01em] md:text-2xl md:leading-9"
        >
          <Unbroken text={story.title} />
        </Heading>
        {played ? (
          <div className="mt-5">
            <AgentStrip
              ask={story.ask}
              commands={story.runs.map((run) => (
                <CommandWords key={run.command} command={run.command} slashes />
              ))}
            />
          </div>
        ) : (
          <>
            <p className="mt-4">
              <Ask ask={story.ask} />
            </p>
            {/* A change with no command names its file on a quiet line. */}
            {story.file && (
              <p className="mt-1.5 truncate font-mono text-[0.6875rem] text-text-muted leading-5">
                {story.file}
              </p>
            )}
          </>
        )}
        {story.result && (
          <p
            className={`mt-4 text-pretty text-base text-text-secondary leading-7 md:text-lg md:leading-8`}
          >
            <Unbroken text={story.result} />
          </p>
        )}
        <div className="mt-8 flex flex-wrap items-center gap-x-6 gap-y-3 text-sm leading-6 empty:hidden">
          {played && <RunsFold runs={story.runs} label="What it printed" className="open:w-full" />}
          {story.link && (
            <a
              href={story.link.href}
              className="group inline-flex w-fit items-center gap-1.5 text-text-secondary transition-colors hover:text-text-primary"
            >
              {story.link.label}
              <svg
                aria-hidden="true"
                viewBox="0 0 16 16"
                fill="none"
                className="size-3.5 transition-transform group-hover:translate-x-0.5"
              >
                <path
                  d="M3 8h10M9 4l4 4-4 4"
                  stroke="currentColor"
                  strokeWidth="1.5"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
              </svg>
            </a>
          )}
        </div>
      </div>
      <div className="min-w-0">{story.picture}</div>
    </div>
  );
  return played ? (
    <AgentStory ask={story.ask} count={story.runs.length} hold={5000} once>
      {row}
    </AgentStory>
  ) : (
    row
  );
}

// Two supporting rows fit below the finding: the most recent password
// failure and the passkey enrollment. The Events page keeps the full run.
const DANA_TILE = [
  DANA_ROWS.find(([, type, check]) => type === "auth.check.failed" && check === "Password"),
  DANA_ROWS.find(([, type]) => type === "auth.factor.passkey.enrolled"),
].filter((row) => row !== undefined);

// The support outcome first, then a suggested response and the recorded
// evidence. Keep the event text as the CLI printed it.
function DanaRows() {
  return (
    <div className={`${CARD} overflow-hidden`}>
      <div className="space-y-3 px-4 py-4">
        <p className="font-medium text-sm text-text-primary leading-6">{DANA_FINDING}</p>
        <p className="text-sm text-text-secondary leading-6">{DANA_NEXT_STEP}</p>
      </div>
      <ol
        aria-label="Supporting events"
        className="divide-y divide-window-border border-window-border border-t"
      >
        {DANA_TILE.map(([when, type, check]) => (
          <li key={`${when} ${type}`} className="px-4 py-2.5 font-mono text-xs leading-5">
            <span className="block text-text-muted">{when}</span>
            <span className="flex flex-wrap gap-x-2 text-text-primary">
              <span>{type}</span>
              {check && <span className="text-text-secondary">{check}</span>}
            </span>
          </li>
        ))}
      </ol>
    </div>
  );
}

// The login's first screen as setup leaves it, and with Acme's provider.
const [SIGN_IN] = login.screens;
const [SIGN_IN_WITH_ACME] = loginWithAcmeSso.screens;

// How it works on the front page: three moments you reach for your agent.
// Each reads top to bottom as it happens, in three parts and no more: the
// moment as the heading over its frame; in the frame the ask as you would
// type it, plain, over what came of it, drawn from the recorded run
// (showcase/); and under the frame the way on to the feature's page. No
// sentence retells what the ask and the picture show; the investigation's
// picture contains its finding, suggested response and evidence. The second moment's
// picture is the first's login again with Acme's button under its action,
// whole and unmarked: the founder found a close-up of the button, ringed,
// out of place beside the whole login. Nothing types or plays.
const MOMENTS: readonly {
  title: string;
  ask: string;
  feature: FeatureSlug;
  picture: ReactNode;
}[] = [
  {
    title: "Your app needs sign-in.",
    ask: "Add sign-in to my app.",
    feature: "embedded-login",
    picture: SIGN_IN && <LoginStill screen={SIGN_IN} label="The login in your app" />,
  },
  {
    title: "Your first big customer wants SSO.",
    ask: "Connect Acme's single sign-on.",
    feature: "enterprise-sso",
    picture: SIGN_IN_WITH_ACME && (
      <LoginStill
        screen={SIGN_IN_WITH_ACME}
        label="The login with a button to continue with Acme SSO"
      />
    ),
  },
  {
    title: "A customer says they can't sign in.",
    ask: "Why couldn't Dana sign in yesterday?",
    feature: "events",
    picture: <DanaRows />,
  },
];

/**
 * How it works on the front page: the three moments side by side from a
 * laptop up, their headings standing on their frames, the frames sharing a
 * hairline and one height. The pictures are one width and start on one
 * line under their asks, so the two logins read across, title to action,
 * and the second is taller by the one button it gained; the first and the
 * last card have room for their results. One under another below, each frame as
 * tall as its picture.
 */
export function Stories() {
  return (
    <div className="grid gap-y-12 lg:grid-cols-3">
      {MOMENTS.map(({ title, ask, feature, picture }) => (
        <figure key={title} className="flex min-w-0 flex-col lg:not-first:-ml-px">
          {/* Side by side the headings stand on their frames, so one a
              narrow column breaks still lines up with the others. */}
          <figcaption className="mb-4 flex pr-6 lg:flex-1 lg:items-end">
            <h3 className="text-balance font-heading text-lg text-text-primary leading-7 tracking-[-0.01em]">
              <Unbroken text={title} />
            </h3>
          </figcaption>
          <div className="flex flex-col overflow-hidden border border-border-primary px-6 sm:px-8 lg:h-[31.5rem]">
            {/* The ask keeps two lines' room, which the longest takes, so
                the three pictures share one room. */}
            <p className="pt-6 sm:pt-8 lg:min-h-[5rem]">
              <Ask ask={ask} />
            </p>
            <div className="flex-1 pt-6 pb-8">
              <div className="mx-auto w-full min-w-0 max-w-sm">{picture}</div>
            </div>
          </div>
          <a
            href={featurePath(feature)}
            className="group mt-4 inline-flex w-fit items-center gap-1.5 text-sm text-text-secondary leading-6 transition-colors hover:text-text-primary"
          >
            See {featureOf(feature).name}
            <svg
              aria-hidden="true"
              viewBox="0 0 16 16"
              fill="none"
              className="size-3.5 transition-transform group-hover:translate-x-0.5"
            >
              <path
                d="M3 8h10M9 4l4 4-4 4"
                stroke="currentColor"
                strokeWidth="1.5"
                strokeLinecap="round"
                strokeLinejoin="round"
              />
            </svg>
          </a>
        </figure>
      ))}
    </div>
  );
}
