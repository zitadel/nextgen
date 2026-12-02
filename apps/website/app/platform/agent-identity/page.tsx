import { AssistantPicture } from "../../feature-pictures";
import { FeatureSection, Points, SECTION_TITLE, Tile, Tiles } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import { featureOf, featurePath } from "../../platform";
import { MapLine, MapNode } from "../../platform-map";
import { CARD } from "../../stills";

export const metadata = featureMetadata("agent-identity");

// The agents you ship, not the coding agent that runs Zitadel for you. The
// founder asked for more than one story here (2026-12-02: "we should go
// deeper than this... agents can be apps like clients or agent
// identities"), and then for pictures, so the page opens on what agent
// identity is, an agent acting for a person with both named, then the two
// ways an agent shows up, then the record. It keeps the Planned tag, and
// what is not built is told in the future tense.
// What ships is an agent registered as an application with its own
// confidential client (`publishApplication`,
// apps/api/api/openapi/endpoints/applications): the first tile is that
// call, recorded (showcase/runs.ts), with its secret cut.
// What is planned is the identity model's draft
// (docs/design/api/identity-model.md) and the roadmap
// (choose-version/features.ts: agent identities, token exchange and
// delegation, MCP authorization, dynamic client registration): an agent as
// an application's client that can be a principal, acting as itself or for
// a user by delegation; external agents vouched for through a connection,
// which accepts the token their platform issues; APIs and MCP servers as
// audiences with scopes, a token good for one; and every exchange audited
// with the holder and the user acted for. No event names an agent as its
// actor today, so nothing here says one does.
// The two diagrams are drawn, not recorded: every name in them is made up,
// and the token's four lines are what the design says a token will carry,
// in plain words, not a format.

// What the token of a delegated call will say, in plain words.
const TOKEN: readonly (readonly [term: string, value: string])[] = [
  ["Acts as", "Support assistant"],
  ["For", "Dana"],
  ["May", "Read orders"],
  ["At", "Orders API"],
];

/**
 * Delegation as a chain: a person, the agent that acts for them, and the
 * one API it may reach; under the chain, what the token of that call will
 * say. Read left to right from a laptop up, top to bottom below.
 */
function Delegation() {
  return (
    <div
      role="img"
      aria-label="Dana agrees, the support assistant acts for her, and it reaches the orders API. The token says: acts as the support assistant, for Dana, may read orders, at the orders API."
      className="mx-auto flex w-full max-w-4xl flex-col items-center gap-10"
    >
      <div className="flex flex-col lg:flex-row lg:items-center">
        <MapNode mark="Da" name="Dana" what="A person who agrees" />
        <MapLine long />
        <MapNode mark="Su" name="Support assistant" what="The agent that acts" />
        <MapLine long />
        <MapNode mark="Or" name="Orders API" what="The one API it may reach" />
      </div>
      <dl
        className={`${CARD} grid w-full max-w-2xl divide-y divide-window-border sm:grid-cols-4 sm:divide-x sm:divide-y-0`}
      >
        {TOKEN.map(([term, value]) => (
          <div key={term} className="px-5 py-4">
            <dt className="font-mono text-text-muted text-xs leading-5">{term}</dt>
            <dd className="mt-1 text-sm text-text-primary leading-6">{value}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

/**
 * An agent someone else runs: its platform's token, Zitadel checking it,
 * and the client it becomes in your project, with no secret passed along.
 */
function Vouched() {
  return (
    <div
      role="img"
      aria-label="An agent Acme runs shows the token its platform issued; Zitadel checks it, and the agent becomes a client in your project."
      className={`${CARD} flex flex-col items-start gap-0 px-6 py-8 lg:items-center`}
    >
      <MapNode mark="Ac" name="Acme's agent" what="Runs on Acme's platform" />
      <span aria-hidden="true" className="ml-6 h-6 w-px bg-border-secondary lg:ml-0" />
      <MapNode mark="Z" name="Zitadel checks its token" what="No secret changes hands" />
      <span aria-hidden="true" className="ml-6 h-6 w-px bg-border-secondary lg:ml-0" />
      <MapNode mark="+" name="A client in your project" what="With the roles you give it" dashed />
    </div>
  );
}

export default function AgentIdentityPage() {
  return (
    <FeatureFrame
      slug="agent-identity"
      docs={{ title: "Applications API", href: "/docs/reference/api/applications" }}
      wide
    >
      <section
        id="delegation"
        aria-labelledby="delegation-title"
        className="scroll-mt-20 overflow-x-clip px-6 pt-10 pb-16 md:pt-16 md:pb-28"
      >
        <div className="brand-stage brand-noise mx-auto max-w-6xl overflow-hidden rounded-3xl border border-border-primary px-6 py-14 md:px-12 md:py-20">
          <header className="mx-auto flex max-w-2xl flex-col items-center gap-5 text-center">
            <h2 id="delegation-title" className={SECTION_TITLE}>
              An agent will act for a person, and both will be named.
            </h2>
            <p className="max-w-xl text-pretty text-lg text-text-secondary leading-8">
              The person agrees first. The agent gets the authority it needs for one API, and no
              more.
            </p>
          </header>
          <div className="mt-12 md:mt-16">
            <Delegation />
          </div>
        </div>
      </section>

      <FeatureSection
        id="who"
        band
        title="An agent shows up in two ways."
        line="Either way it is never a user, and never borrows one's password."
      >
        <Tiles columns="1-1">
          <Tile
            lead="As an app of yours."
            line="Works today: register the assistant in your product as its own app, with a client apart from your app's."
            bare
          >
            <div className="flex flex-1 flex-col">
              <AssistantPicture />
            </div>
          </Tile>
          <Tile
            lead="Vouched for by someone you trust."
            line="An agent a customer or your CI runs will prove itself with the token its platform issued."
            bare
          >
            <div className="flex flex-1 flex-col justify-center">
              <Vouched />
            </div>
          </Tile>
        </Tiles>
      </FeatureSection>

      <FeatureSection id="record" title="And every action will be on record.">
        <Points
          as="rows"
          items={[
            {
              lead: "Who acted, and for whom.",
              line: "An event will name the agent and the person it acted for.",
              more: {
                href: featurePath("events"),
                label: `See ${featureOf("events").name}`,
              },
            },
            {
              lead: "Who could have.",
              line: "You will see which agents may act for a customer's people, and where that right comes from.",
            },
            {
              lead: "Taken away in one step.",
              line: "End an agent's access, and its tokens stop working.",
            },
          ]}
        />
      </FeatureSection>
    </FeatureFrame>
  );
}
