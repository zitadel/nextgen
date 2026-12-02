import type { ReactNode } from "react";
import { startCommand } from "../../commands";
import { FeatureSection, Points, SECTION_TITLE } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import { CARD } from "../../stills";

export const metadata = featureMetadata("self-hosting");

// The page is about where Zitadel runs: on your machine, on your own
// servers, or in Zitadel Cloud. It was added when the founder and a
// colleague discussed what enterprise buyers miss on the site (2026-12-02),
// and the founder asked for a picture.
// What backs the words (apps/docs/content/docs/concepts/databases.mdx,
// docs/quick-start/, choose-version/features.ts' Run it): `start` runs the
// server locally on SQLite; PostgreSQL is the production database, with a
// Docker Compose stack; SQLite also serves small single-node deployments;
// Zitadel Cloud runs it for you; the server is open source; and the
// configuration is files in your repo, deployed the same way to each. The
// founder asked to leave Google Cloud Spanner and Zitadel v4 off the page.
// The picture is drawn: your one configuration over the three places it
// runs. The command is the quickstart's (commands.ts).

/** A place's small mark, in the ink of its text colour. */
function Mark({ children }: { children: ReactNode }) {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 32 32"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.75"
      strokeLinecap="round"
      strokeLinejoin="round"
      className="size-8 text-text-primary"
    >
      {children}
    </svg>
  );
}

const PLACES: readonly { name: string; line: string; detail: string; mark: ReactNode }[] = [
  {
    name: "Your machine",
    line: "One command starts it, with nothing else to install.",
    detail: startCommand,
    mark: (
      <>
        <rect x="6" y="7" width="20" height="13" rx="2" />
        <path d="M3 24h26" />
      </>
    ),
  },
  {
    name: "Your servers",
    line: "Your own infrastructure and your own database.",
    detail: "PostgreSQL, or SQLite for a small setup",
    mark: (
      <>
        <rect x="6" y="5" width="20" height="9" rx="2" />
        <rect x="6" y="18" width="20" height="9" rx="2" />
        <path d="M10 9.500h.01M10 22.500h.01" />
      </>
    ),
  },
  {
    name: "Zitadel Cloud",
    line: "We run it for you, with the same files and commands.",
    detail: "Nothing to operate",
    mark: (
      <path d="M10 24h13a5 5 0 0 0 .700-9.950A8 8 0 0 0 8.200 15.500 4.300 4.300 0 0 0 10 24z" />
    ),
  },
];

/**
 * Where it runs: your one configuration on top, a line down to each of the
 * three places it runs. From a tablet up the places stand side by side under
 * a shared rail; below, one under another.
 */
function Places() {
  return (
    <div
      role="img"
      aria-label="Your one configuration, the user model, the login flow and the policies, runs in three places: your machine, your servers, or Zitadel Cloud."
      className="mx-auto w-full max-w-5xl"
    >
      <div className={`${CARD} mx-auto w-fit px-6 py-4 text-center`}>
        <p className="font-mono text-sm text-text-primary leading-6">.zitadel/</p>
        <p className="text-text-muted text-xs leading-5">
          Your user model, login flow and policies
        </p>
      </div>
      {/* The stem, then a rail from the first place's middle to the last's. */}
      <span aria-hidden="true" className="mx-auto block h-6 w-px bg-border-secondary" />
      <span aria-hidden="true" className="mx-auto hidden h-px w-2/3 bg-border-secondary md:block" />
      <ul className="grid gap-4 md:grid-cols-3">
        {PLACES.map(({ name, line, detail, mark }) => (
          <li key={name} className="flex flex-col">
            <span
              aria-hidden="true"
              className="mx-auto hidden h-6 w-px bg-border-secondary md:block"
            />
            <div className={`${CARD} flex flex-1 flex-col px-6 py-6`}>
              <Mark>{mark}</Mark>
              <p className="mt-4 font-heading text-lg text-text-primary leading-7 tracking-[-0.01em]">
                {name}
              </p>
              <p className="mt-1 text-pretty text-sm text-text-secondary leading-6">{line}</p>
              <p className="mt-auto pt-5 font-mono text-[0.6875rem] text-text-muted leading-5">
                {detail}
              </p>
            </div>
          </li>
        ))}
      </ul>
    </div>
  );
}

export default function SelfHostingPage() {
  return (
    <FeatureFrame
      slug="self-hosting"
      docs={{ title: "Run Zitadel locally", href: "/docs/guides/local-runtime" }}
      wide
    >
      <section
        id="where"
        aria-labelledby="where-title"
        className="scroll-mt-20 overflow-x-clip px-6 pt-10 pb-16 md:pt-16 md:pb-28"
      >
        <div className="brand-stage brand-noise mx-auto max-w-6xl overflow-hidden rounded-3xl border border-border-primary px-6 py-14 md:px-12 md:py-20">
          <header className="mx-auto flex max-w-2xl flex-col items-center gap-5 text-center">
            <h2 id="where-title" className={SECTION_TITLE}>
              One configuration. You choose where it runs.
            </h2>
            <p className="max-w-xl text-pretty text-lg text-text-secondary leading-8">
              The same server, the same files and the same commands, wherever you put it.
            </p>
          </header>
          <div className="mt-12 md:mt-16">
            <Places />
          </div>
        </div>
      </section>

      <FeatureSection id="yours" title="What runs your sign-in is yours to see.">
        <Points
          as="rows"
          items={[
            {
              lead: "Open source.",
              line: "Read the code that checks every sign-in, and build it yourself if you want to.",
            },
            {
              lead: "Your database.",
              line: "On your servers, your users, their sessions and your events live in a database you run.",
            },
            {
              lead: "One way of working.",
              line: "Your agent uses the same commands and reviews the same diffs on your laptop, your servers and our cloud.",
            },
          ]}
        />
      </FeatureSection>
    </FeatureFrame>
  );
}
