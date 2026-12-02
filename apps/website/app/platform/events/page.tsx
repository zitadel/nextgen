import {
  FeatureSection,
  Points,
  SECTION_TITLE,
  SplitSection,
  Tile,
  Tiles,
} from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";
import { RowsStill } from "../../stills";
import { DanaEvents } from "../../stories";

export const metadata = featureMetadata("events");

// The page is about understanding what your users do: every sign-in,
// session, change and API request is a structured event you can follow and
// ask about, as the founder asked it to be told (2026-12-02: "understand
// and querying what users do", part events, part identity observability).
// It leads with the front page's third story (stories.tsx) as an ask and its
// answer, set large, then all of Dana's recorded events beside one event as
// the API returns it (showcase/runs.ts, hoods.tsx): her three failed
// password checks and the passkey she enrolled at sign-up. Then what you
// can follow, a row per filter `event list` takes today (its `--help`:
// user_id, flow_id, session_id, team_id, actor_id, status_class), and where
// you ask.
// Webhooks are shown as a feature on the founder's word (2026-12-02:
// "webhooks will be merged once this is released"); they are draft pull
// requests today (zitadel/nextgen#2988 to #2994: signed delivery as
// Standard Webhooks, sent as soon as events are stored, and a console page).

// What you can follow, each with the filter that follows it.
const FOLLOW: readonly (readonly [filter: string, what: string])[] = [
  ["user_id", "One person, across every sign-in"],
  ["flow_id", "One sign-in, from its first step to the token"],
  ["session_id", "One session, from start to sign-out"],
  ["team_id", "One customer's people"],
  ["actor_id", "Everything one person or app did"],
  ["status_class", "Every request that failed"],
];

export default function EventsPage() {
  return (
    <FeatureFrame
      slug="events"
      docs={{ title: "Events API", href: "/docs/reference/api/events" }}
      wide
    >
      <section
        id="answer"
        aria-labelledby="answer-title"
        className="scroll-mt-20 px-6 pt-10 pb-16 md:pt-20 md:pb-28"
      >
        <div className="mx-auto flex max-w-4xl flex-col items-center gap-8 text-center">
          <p className="flex gap-3 rounded-full border border-border-primary px-5 py-2 font-mono text-[0.8125rem] text-text-primary leading-6">
            <span aria-hidden="true" className="select-none text-text-accent">
              &gt;
            </span>
            Why can't Dana sign in?
          </p>
          <h2 id="answer-title" className={SECTION_TITLE}>
            “She tried a password three times, but she signed up with a passkey and never set one.”
          </h2>
          <p className="max-w-md text-pretty text-lg text-text-secondary leading-8">
            You ask. Your agent reads her sign-in events and tells you why.
          </p>
        </div>
      </section>

      <FeatureSection
        id="record"
        title="Everything your users do is on record."
        line="Each sign-in, session, change and API request is a structured event: what happened, when, and who did it."
      >
        <Tiles columns="2-1">
          <Tile
            lead="One person's sign-ins."
            line="Dana's three failed password checks, and the passkey she signed up with."
            bare
          >
            <DanaEvents all />
          </Tile>
          <Tile lead="One event." line="A failed password check as the API returns it." bare>
            {HOODS.events.artifact}
          </Tile>
        </Tiles>
      </FeatureSection>

      <SplitSection
        id="follow"
        band
        bare
        title="You follow a person, a sign-in or a customer."
        line="Every event carries the same handles, so one question narrows to the events that answer it."
        points={[
          {
            lead: "Who acted is always named.",
            line: "A change made by a colleague, your app or your agent says so.",
          },
        ]}
        flip
      >
        <RowsStill title="Follow" rows={FOLLOW} />
      </SplitSection>

      <FeatureSection id="ask" title="You ask it your way, or send it on.">
        <Points
          as="cards"
          items={[
            {
              lead: "Your agent.",
              line: "Ask in your own words. It reads the events and tells you what happened and why.",
            },
            {
              lead: "The console, the CLI and the API.",
              line: "Browse and filter with no query to write, or take the same events as JSON for a script or a report.",
            },
            {
              lead: "Your own systems.",
              line: "Send events to your endpoints as signed webhooks, as soon as they happen.",
            },
          ]}
        />
      </FeatureSection>
    </FeatureFrame>
  );
}
