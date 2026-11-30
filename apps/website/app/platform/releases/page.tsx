import { FeatureStoryPage, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";
import { historyRun } from "../../showcase/runs";
import { Deployments } from "../../stories";

export const metadata = featureMetadata("releases");

// The story is the recorded deployment history (showcase/runs.ts): its
// result says only what the run lists, three deploys and a rollback, each
// with its message. The asks and the points are what the docs say works
// today (apps/docs/content/docs/guides/deploy.mdx,
// concepts/releases-and-deployments.mdx): `deploy --dry-run` prints the diff
// against the live release and writes nothing; `deployment rollback` deploys
// the release before and changes configuration only.
export default function ReleasesPage() {
  return (
    <FeatureStoryPage
      slug="releases"
      content={{
        story: {
          title: "Someone asks what changed in sign-in.",
          ask: "What went live since setup, and why?",
          result:
            "Three deploys and a rollback, each with the reason it was made. The rollback took Acme's single sign-on back out, to wait for Acme to register the callback.",
          runs: [historyRun],
          picture: <Deployments />,
        },
        asks: [
          {
            ask: "Show me what the next deploy would change.",
            outcome: "The diff against what's live, and nothing goes live until you deploy.",
          },
          {
            ask: "Roll back the last deploy.",
            outcome: "The release before is live again, and your users keep their data.",
          },
        ],
        points: [
          "Your sign-in's configuration is files in your repo, built into releases.",
          "A dry run shows the diff against what's live before anything ships.",
          "Each release records the commit it came from and why it was made.",
        ],
        hood: HOODS.releases,
        docs: {
          title: "Deploy",
          line: "The guide in the docs: preview a change, deploy it, check it's live, and roll it back.",
          href: "/docs/guides/deploy",
        },
        questions: [
          {
            question: "Can I review a change to sign-in before it goes live?",
            answer:
              "Yes. A dry run prints the diff against the live release and writes nothing. It goes live only when you deploy.",
          },
          {
            question: "How do I roll back a change to sign-in?",
            answer:
              "Ask your agent, or run deployment rollback. The release before goes live again. A rollback changes configuration only, so your users keep their data.",
          },
          {
            question: "What does a release hold?",
            answer:
              "A snapshot of your project's configuration: its user schemas, login flows, policies, provider connections and branding. A release never changes once it's built.",
          },
        ],
      }}
    />
  );
}
