import type { ReactNode } from "react";
import { Ask, Runs } from "./blocks";
import { type PhaseSlug, phaseOf, phasePath } from "./phases";
import { Unbroken } from "./sections";
import { BrowserFrame } from "./showcase/browser-frame";
import { LoginFlow } from "./showcase/login-preview";
import { acmeSsoRuns, type Run, setupRun } from "./showcase/runs";
import { login } from "./showcase/sessions";
import { SsoFrame } from "./sso-frame";

// The height the single sign-on frame's login takes once its atoms have
// loaded, its tallest screen's, the identifier step with Acme's provider
// button (28rem at 320px, 26.75rem from 390px up), held while they load so
// nothing below moves. The sign-in frame's (25rem at most) fits the
// preview's own 26rem.
const SSO_HEIGHT = "28rem";

/**
 * A moment you reach for your agent, as How it works tells it: the moment as
 * its heading, the phase's first ask (phases.ts) and what came of it, a
 * figure where one was measured, what your agent ran in a fold, the phase's
 * page, and the page it changed, live.
 */
type Story = {
  phase: PhaseSlug;
  title: string;
  figure?: { value: string; caption: string };
  result: string;
  runs: readonly Run[];
  more: string;
  page: ReactNode;
};

const STORIES: readonly Story[] = [
  {
    phase: "get-started",
    title: "Your app needs sign-in.",
    // Measured on 2026-11-24 with CLI 0.9.0 for the login video: a cold
    // start 8.4 s, setup 21.1 s and the app's dev server 3.6 s, the build
    // clock at 0:36.1 when the app showed "Signed in". That run started in
    // an existing app, not an empty folder.
    figure: {
      value: "36 s",
      caption: "from the first command to signed in (recorded run, CLI 0.9.0)",
    },
    result:
      "Your app has login, sign-up and a profile page. Your agent signed in with a test user to check.",
    runs: [setupRun],
    more: "Read about getting started",
    page: (
      <BrowserFrame url={login.url} showResult>
        <LoginFlow screens={login.screens} />
      </BrowserFrame>
    ),
  },
  {
    // Nobody measured this one, so it has no figure.
    phase: "operate",
    title: "Your first big customer wants its own single sign-on.",
    result:
      "Acme's people sign in with their work accounts. It went live as one release you can roll back.",
    runs: acmeSsoRuns,
    more: "Read about operating",
    page: <SsoFrame reserve={SSO_HEIGHT} />,
  },
];

/**
 * A story as a row: its words on the left, the page beside them, under them
 * on a phone. The words keep three levels: the heading; the ask and the
 * result, with the figure and its caption as one unit between them; and a
 * quiet footer of the fold, closed and in the HTML without script, and the
 * phase's page on one line.
 */
function StoryRow({ story }: { story: Story }) {
  const { phase } = phaseOf(story.phase);
  return (
    <div className="grid items-center gap-10 lg:grid-cols-[minmax(0,5fr)_minmax(0,6fr)] lg:gap-16">
      <div className="flex min-w-0 flex-col">
        <h3 className="text-balance font-heading text-text-primary text-xl leading-8 tracking-[-0.01em] md:text-2xl md:leading-9">
          <Unbroken text={story.title} />
        </h3>
        <p className="mt-4">
          <Ask ask={phase.asks[0].ask} />
        </p>
        {story.figure && (
          <p className="mt-8 flex flex-col gap-1">
            <span className="font-heading text-5xl text-text-primary leading-none tracking-[-0.02em]">
              {story.figure.value}
            </span>
            <span className="text-pretty text-sm text-text-muted leading-6">
              {story.figure.caption}
            </span>
          </p>
        )}
        <p
          className={`${story.figure ? "mt-6" : "mt-4"} text-pretty text-base text-text-secondary leading-7 md:text-lg md:leading-8`}
        >
          <Unbroken text={story.result} />
        </p>
        <div className="mt-8 flex flex-wrap items-center gap-x-6 gap-y-3 text-sm leading-6">
          <details className="group open:w-full">
            <summary className="inline-flex cursor-pointer list-none items-center gap-1.5 text-text-secondary transition-colors hover:text-text-primary [&::-webkit-details-marker]:hidden">
              <svg
                aria-hidden="true"
                viewBox="0 0 16 16"
                fill="none"
                className="size-3.5 transition-transform group-open:rotate-90"
              >
                <path
                  d="M6 4l4 4-4 4"
                  stroke="currentColor"
                  strokeWidth="1.5"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
              </svg>
              What your agent ran
            </summary>
            <div className="mt-3">
              <Runs runs={story.runs} />
            </div>
          </details>
          <a
            href={phasePath(story.phase)}
            className="group inline-flex w-fit items-center gap-1.5 text-text-secondary transition-colors hover:text-text-primary"
          >
            {story.more}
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
        </div>
      </div>
      <div className="min-w-0">{story.page}</div>
    </div>
  );
}

/** How it works on the front page: the stories, a row each, far apart. */
export function Stories() {
  return (
    <div className="flex flex-col gap-24 md:gap-32">
      {STORIES.map((story) => (
        <StoryRow key={story.phase} story={story} />
      ))}
    </div>
  );
}
