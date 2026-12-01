import type { ReactNode } from "react";
import { AgentStory, AgentStrip, ShownOnResult } from "./agent-story";
import { Ask, RunsFold } from "./blocks";
import { CommandWords } from "./command-line";
import { type FeatureSlug, featureOf, featurePath } from "./platform";
import { Unbroken } from "./sections";
import { acmeSsoRuns, danaSignInsRun, historyRun, type Run, setupRun } from "./showcase/runs";
import { SignInFrame } from "./sign-in-frame";
import { SsoFrame } from "./sso-frame";
import { WINDOW_INSET, Window } from "./window";

// The height the single sign-on frame's login takes once its atoms have
// loaded, its tallest screen's, the identifier step with Acme's provider
// button (28rem at 320px, 26.75rem from 390px up), held while they load so
// nothing below moves. The sign-in frame's (25rem at most) fits the
// preview's own 26rem.
export const SSO_HEIGHT = "28rem";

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
 * A moment you reach for your agent, as How it works and a feature page's
 * lead tell it (feature-story.tsx): the moment as its heading, a strip that
 * types the ask and ticks in what your agent ran (agent-story.tsx,
 * showcase/runs.ts), what came of it, a way on (`link`), and the picture of
 * what it changed or found beside it. The result says only what the run
 * shows, and only where the picture can't: the front page leaves it out
 * where the picture says it. A change your agent makes with no command,
 * such as a stylesheet's, shows its ask alone and names its `file` on a
 * quiet line.
 */
export type Story = {
  title: string;
  ask: string;
  result?: string;
  runs: readonly Run[];
  file?: string;
  picture: ReactNode;
  link?: { href: string; label: string };
  /**
   * On the front page, how long the result holds, in milliseconds, before
   * the story starts over (agent-story.tsx): long enough for the picture's
   * own play to finish and be read.
   */
  hold?: number;
};

/** The way on from a front-page story: its feature's page, by the feature's name. */
function featureLink(slug: FeatureSlug): Story["link"] {
  return { href: featurePath(slug), label: `See ${featureOf(slug).name}` };
}

const STORIES: readonly Story[] = [
  {
    title: "Your app needs sign-in.",
    ask: "Add sign-in to my app.",
    // The picture is the result: the login, signed in.
    runs: [setupRun],
    link: featureLink("embedded-login"),
    picture: <SignInFrame />,
    hold: 5000,
  },
  {
    // The login's before and after is the result.
    title: "Your first big customer wants its own single sign-on.",
    ask: "Connect Acme's single sign-on.",
    runs: acmeSsoRuns,
    link: featureLink("single-sign-on"),
    picture: <SsoFrame reserve={SSO_HEIGHT} />,
    // The button arrives, is chosen and comes back to rest by 4.7 s.
    hold: 6200,
  },
  {
    // Nothing was timed. The answer, the one result the events need beside
    // them, says what they show, nothing more: a passkey enrolled at sign-up,
    // failed password checks, and no password ever set.
    title: "A customer says they can't sign in.",
    ask: "Why couldn't Dana sign in yesterday?",
    result: "She signed up with a passkey and never set a password.",
    runs: [danaSignInsRun],
    link: featureLink("events"),
    picture: (
      <ShownOnResult>
        <DanaEvents />
      </ShownOnResult>
    ),
    hold: 5000,
  },
];

/**
 * A story as a row: its words on the left, the picture beside them, or from
 * a laptop up with `flip` the picture on the left, so the front page's rows
 * zig-zag; under the words on a phone either way. The words keep three
 * levels: the heading, an `h2` where the story leads its page (`lead`), else
 * an `h3`; the strip and the result; and a quiet footer. The row plays
 * (agent-story.tsx): under the heading the strip types the ask and ticks in
 * what your agent ran, then the picture plays the result. `brief`, as the
 * front page tells them, loops it and ends on the way on to the feature's
 * page; a feature page plays it once and keeps what the run printed in a
 * fold, closed and in the HTML without script.
 */
export function StoryRow({
  story,
  lead = false,
  flip = false,
  brief = false,
}: {
  story: Story;
  lead?: boolean;
  flip?: boolean;
  brief?: boolean;
}) {
  const Heading = lead ? "h2" : "h3";
  const played = story.runs.length > 0 && !story.file;
  const row = (
    <div
      className={`grid items-center gap-10 lg:gap-16 ${
        flip
          ? "lg:grid-cols-[minmax(0,6fr)_minmax(0,5fr)]"
          : "lg:grid-cols-[minmax(0,5fr)_minmax(0,6fr)]"
      }`}
    >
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
        <div
          className={`${brief ? "mt-6" : "mt-8"} flex flex-wrap items-center gap-x-6 gap-y-3 text-sm leading-6 empty:hidden`}
        >
          {played && !brief && (
            <RunsFold runs={story.runs} label="What it printed" className="open:w-full" />
          )}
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
      <div className={`min-w-0 ${flip ? "lg:order-first" : ""}`}>{story.picture}</div>
    </div>
  );
  return played ? (
    <AgentStory ask={story.ask} count={story.runs.length} hold={story.hold ?? 5000} once={!brief}>
      {row}
    </AgentStory>
  ) : (
    row
  );
}

/**
 * How it works on the front page: the stories, a row each, far apart, the
 * second's picture on the left from a laptop up, each told briefly.
 */
export function Stories() {
  return (
    <div className="flex flex-col gap-24 md:gap-32">
      {STORIES.map((story, index) => (
        <StoryRow key={story.title} story={story} flip={index % 2 === 1} brief />
      ))}
    </div>
  );
}
