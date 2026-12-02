import { FeatureSection, Points, SECTION_TITLE, Tile, Tiles } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";
import { DANA_FINDING, DANA_NEXT_STEP, DanaEvents } from "../../stories";

export const metadata = featureMetadata("events");

// The page leads with the front page's third story (stories.tsx) as an ask
// and its answer, set large, then all of Dana's recorded events beside one
// event as the API returns it (showcase/runs.ts, hoods.tsx): her three
// failed password checks and the passkey she enrolled at sign-up. The
// points are what the CLI's skill says `event list` filters by today
// (apps/cli/skills/zitadel-cli/SKILL.md): user_id, category, actor_id,
// correlation_id, status_class and operation_id.
export default function EventsPage() {
  return (
    <FeatureFrame
      slug="events"
      docs={{ title: "Events API", href: "/docs/reference/api/events" }}
      connectAgent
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
            {DANA_FINDING}
          </h2>
          <p className="max-w-md text-pretty text-lg text-text-secondary leading-8">
            {DANA_NEXT_STEP}
          </p>
        </div>
      </section>

      <FeatureSection
        id="record"
        title="Read the evidence behind the support reply."
        line="Start with the user and the incident window. Each check records a time and outcome, and its correlation ID lets you follow the rest of that attempt."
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

      <FeatureSection id="more" title="Follow the question beyond one user.">
        <Points
          items={[
            {
              lead: "One sign-in, start to finish.",
              line: "Follow a correlation ID to see where an attempt stopped or whether it reached token issuance.",
            },
            {
              lead: "Failed API requests.",
              line: "Filter by operation and response class to see whether the same API call is failing across users.",
            },
            {
              lead: "Who changed the project?",
              line: "Filter change events by actor to investigate what someone did during an incident.",
            },
          ]}
        />
      </FeatureSection>
    </FeatureFrame>
  );
}
