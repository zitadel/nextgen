import { FeatureStoryPage, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";
import { danaSignInsRun } from "../../showcase/runs";
import { DanaEvents } from "../../stories";

export const metadata = featureMetadata("events");

// The story is the front page's third (stories.tsx), with all of Dana's
// recorded events beside it (showcase/runs.ts): her three failed password
// checks and the passkey she enrolled at sign-up. The asks and points are
// what the CLI's skill says `event list` filters by today
// (apps/cli/skills/zitadel-cli/SKILL.md): user_id, category, actor_id,
// correlation_id, status_class and operation_id.
export default function EventsPage() {
  return (
    <FeatureStoryPage
      slug="events"
      content={{
        story: {
          title: "Dana writes in: she can't sign in.",
          ask: "Why can't Dana sign in?",
          result:
            "She tried a password three times, but she signed up with a passkey and never set one. Each failed check is in her sign-in events.",
          runs: [danaSignInsRun],
          picture: <DanaEvents all />,
        },
        asks: [
          {
            ask: "Show everything that one sign-in wrote.",
            outcome: "Every event from its first step to the token, joined by one ID.",
          },
          {
            ask: "Which API requests failed?",
            outcome: "Each one that answered 4xx or 5xx, and you can narrow it to one operation.",
          },
        ],
        points: [
          "Sign-ins, sessions, changes and API requests, recorded as events.",
          "Filter by user, by who acted, by one sign-in, or by failed requests.",
          "Passwords, secrets and token values never appear in an event.",
        ],
        hood: HOODS.events,
        docs: {
          title: "Events API",
          line: "The reference in the docs: list and read your project's events.",
          href: "/docs/reference/api/events",
        },
        questions: [
          {
            question: "Does Zitadel have an audit log?",
            answer:
              "Yes. Sign-ins, sessions, changes and API requests are recorded as events. Your agent reads them with the CLI's event list, or your code calls the events API.",
          },
          {
            question: "Can I find everything one sign-in did?",
            answer: "Yes. The events of one sign-in share an ID, so one filter finds them all.",
          },
          {
            question: "Can I send events to my own tools?",
            answer:
              "Yes, when you run Zitadel on your servers: it can send each event to a webhook.",
          },
        ],
      }}
    />
  );
}
