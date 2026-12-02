import { BandSection, FeatureSection, Points, SplitSection } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import { SchemaDiff } from "../../schema-diff-frame";
import { historyRun } from "../../showcase/runs";
import { RowsStill } from "../../stills";
import { Deployments } from "../../stories";

export const metadata = featureMetadata("releases");

// The page leads with the recorded deployment history in a band
// (showcase/runs.ts): three deploys and a rollback, each with its message.
// The diff is User management's recorded commit (showcase/company-diff.ts),
// what `deploy --dry-run` reads against the live release
// (apps/docs/content/docs/guides/deploy.mdx); the rollback is the history's
// own newest row, and `deployment rollback` changes configuration only
// (concepts/releases-and-deployments.mdx). The files are what the docs list
// a release pinning.

// The history's newest two rows: the rollback, and the deploy it took back.
const NEWEST = historyRun.output
  .slice(2, 4)
  .map((line) => line.trim().split(/\s{2,}/) as [string, string, string]);

export default function ReleasesPage() {
  return (
    <FeatureFrame slug="releases" docs={{ title: "Deploy", href: "/docs/guides/deploy" }} wide>
      <BandSection
        id="history"
        title="You know what went live, and why."
        line="Each deployment records which configuration went live and why. Here the team added Acme SSO, then rolled it back while Acme registered the callback."
        lead
      >
        <div className="[&>div]:rounded-b-none [&>div]:border-b-0">
          <Deployments />
        </div>
      </BandSection>

      <SplitSection
        id="review"
        title="Review the diff against the live release."
        line="A dry run shows the proposed diff. Deploy it to a pull request’s preview URL to try the new login before shipping it to your primary origins."
        points={[
          {
            lead: "Preview data.",
            line: "Origins in one project share users and sessions. Use a separate project when staging needs its own user data.",
          },
        ]}
      >
        <SchemaDiff />
      </SplitSection>

      <SplitSection
        id="rollback"
        title="Restore a working login."
        line="Rollback redeploys the earlier configuration with the variable values that deployment used. Users keep their data and schema revisions."
        flip
      >
        <RowsStill rows={NEWEST.map(([reason, message]) => [reason, message])} />
      </SplitSection>

      <FeatureSection
        id="files"
        title="Keep the pieces of a login in one release."
        line="A sign-in uses the same release from its first step to its last, even if another deployment goes live halfway through."
      >
        <Points
          mono
          items={[
            { lead: "schemas/*.json", line: "Your user schemas: the fields each user has." },
            { lead: "flows/*.json", line: "Your login flows: each step and where it leads." },
            { lead: "policies/*.json", line: "The settings an operation is checked against." },
            { lead: "idps/*.json", line: "Your sign-in providers' connections." },
            { lead: "branding/", line: "The look of your login." },
          ]}
        />
      </FeatureSection>
    </FeatureFrame>
  );
}
