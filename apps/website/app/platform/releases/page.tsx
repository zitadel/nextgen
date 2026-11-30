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
        hood: HOODS.releases,
        docs: {
          title: "Deploy",
          href: "/docs/guides/deploy",
        },
      }}
    />
  );
}
