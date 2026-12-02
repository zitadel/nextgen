import type { ReactNode } from "react";
import { FeatureSection, Points, SECTION_TITLE } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import { SchemaDiff } from "../../schema-diff-frame";
import { historyRun } from "../../showcase/runs";
import { RowsStill } from "../../stills";
import { Deployments } from "../../stories";

export const metadata = featureMetadata("releases");

// The page is a change's life on a rail, the page's own layout: read as a
// diff, live as a release, taken back. The history is the recorded one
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

// A change's life, a stop each: read as a diff, live as a release with its
// reason, and taken back.
const STOPS: readonly { title: string; line: string; picture: ReactNode }[] = [
  {
    title: "You read it before it ships.",
    line: "A change is a diff against what's live. Nothing goes live until you deploy.",
    picture: <SchemaDiff />,
  },
  {
    title: "It goes live with its reason.",
    line: "Every change your agent makes is a release, and the history says why each was made.",
    picture: <Deployments />,
  },
  {
    title: "You take it back in one step.",
    line: "Roll back, and the release before is live again. Your users keep their data.",
    picture: <RowsStill rows={NEWEST.map(([reason, message]) => [reason, message])} />,
  },
];

export default function ReleasesPage() {
  return (
    <FeatureFrame slug="releases" docs={{ title: "Deploy", href: "/docs/guides/deploy" }} wide>
      <section
        id="life"
        aria-labelledby="life-title"
        className="scroll-mt-20 overflow-x-clip px-6 pt-10 pb-16 md:pt-16 md:pb-28"
      >
        <div className="mx-auto max-w-6xl">
          <h2 id="life-title" className={`max-w-2xl ${SECTION_TITLE}`}>
            From a change to live, and back.
          </h2>
          {/* A change's life on a rail: a stop for each moment, its words
              beside what you see at that moment. */}
          <ol className="mt-12 md:mt-20">
            {STOPS.map(({ title, line, picture }, index) => (
              <li
                key={title}
                className="relative grid gap-x-16 gap-y-6 pb-14 pl-9 last:pb-0 lg:grid-cols-[minmax(0,4fr)_minmax(0,7fr)] lg:pb-24 lg:pl-12"
              >
                <span
                  aria-hidden="true"
                  className="absolute top-2.5 left-0 size-2.5 rounded-full bg-brand"
                />
                {index < STOPS.length - 1 && (
                  <span
                    aria-hidden="true"
                    className="absolute top-7 bottom-0 left-1 w-px bg-border-secondary"
                  />
                )}
                <div>
                  <h3 className="text-balance font-heading text-2xl text-text-primary leading-8 tracking-[-0.02em] md:text-[1.75rem] md:leading-9">
                    {title}
                  </h3>
                  <p className="mt-3 max-w-md text-pretty text-lg text-text-secondary leading-8">
                    {line}
                  </p>
                </div>
                <div className="min-w-0">{picture}</div>
              </li>
            ))}
          </ol>
        </div>
      </section>

      <FeatureSection
        id="files"
        band
        title="A release pins everything sign-in runs on."
        line="It is a snapshot of one folder in your repo, built from a commit."
      >
        <Points
          as="cards"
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
