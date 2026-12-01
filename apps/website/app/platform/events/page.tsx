import { FeatureSection, Points, SECTION_TITLE, Tile, Tiles } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";
import { DanaEvents } from "../../stories";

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
        title="Every check is on record."
        line="Each step of a sign-in is an event: what was checked, when, and how it went."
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

      <FeatureSection id="more" title="You can ask about anything that happened.">
        <Points
          items={[
            {
              lead: "One sign-in, start to finish.",
              line: "Every event from its first step to the token, joined by one ID.",
            },
            {
              lead: "Failed API requests.",
              line: "Each request that answered 4xx or 5xx, narrowed to one operation.",
            },
            {
              lead: "Changes, too.",
              line: "Sign-ins, changes and API requests are all recorded as events.",
            },
          ]}
        />
      </FeatureSection>
    </FeatureFrame>
  );
}
