import { Logo } from "./logo";

// The front page's map of trust (section 03): on the left the connections,
// what Zitadel trusts; on the right the applications, what trusts Zitadel
// (docs/design/glossary.md, upstream / downstream); in the middle your
// project, which your agent runs over MCP and whose events go to your
// webhook. Names and lines only, and a line carries nothing (AGENTS.md).
// The example is the MVP's sample product, Shop (session.ts), so the map
// shows what the MVP ships.

type Node = { name: string; note: string };

const CONNECTIONS: readonly Node[] = [
  { name: "Google", note: "for everyone" },
  { name: "Acme's Okta", note: "team Acme, Cross App Access" },
  { name: "Globex's Entra ID", note: "for team Globex" },
];

const APPLICATIONS: readonly Node[] = [
  { name: "Shop", note: "web app" },
  { name: "Shop's MCP server", note: "API" },
  { name: "Support agent", note: "agent" },
  { name: "Partner portal", note: "web app" },
];

const BOX =
  "flex min-w-0 flex-col rounded-lg border border-window-border bg-window px-4 py-2.5 shadow-(--window-shadow)";

function NodeBox({ node }: { node: Node }) {
  return (
    <li className={BOX}>
      <span className="truncate font-medium text-sm text-text-primary leading-5">{node.name}</span>
      <span className="truncate text-text-muted text-xs leading-5">{node.note}</span>
    </li>
  );
}

/**
 * The lines from each of `count` boxes, in rows of one height down one side
 * (no gap, so each box's middle is its row's), to the middle of the other:
 * drawn in a box of 100 × 100 stretched to the column, each line one pixel
 * at any size.
 */
function Fan({ count, mirrored = false }: { count: number; mirrored?: boolean }) {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 100 100"
      preserveAspectRatio="none"
      className={`h-full w-full ${mirrored ? "-scale-x-100" : ""}`}
    >
      {Array.from({ length: count }, (_, index) => {
        const y = ((index + 0.5) / count) * 100;
        return (
          <path
            // biome-ignore lint/suspicious/noArrayIndexKey: one line per box, never reordered
            key={index}
            d={`M0 ${y} C50 ${y}, 50 50, 100 50`}
            fill="none"
            stroke="var(--color-border-secondary)"
            strokeWidth="1"
            vectorEffect="non-scaling-stroke"
          />
        );
      })}
    </svg>
  );
}

/** A short line down, between the map's rows on a phone and around the project from a tablet up. */
function Drop({ className = "" }: { className?: string }) {
  return (
    <span
      aria-hidden="true"
      className={`mx-auto block h-5 w-px bg-border-secondary ${className}`}
    />
  );
}

function Heading({ title, line }: { title: string; line: string }) {
  return (
    <div className="flex flex-col">
      <h3 className="font-heading text-lg text-text-primary leading-7 tracking-[-0.01em]">
        {title}
      </h3>
      <p className="text-sm text-text-secondary leading-6">{line}</p>
    </div>
  );
}

/**
 * The map, one column on a phone (connections, the project, applications,
 * down the page) and from a tablet up three across, the lines fanning in
 * from the connections and out to the applications. One DOM for both, in
 * reading order.
 */
export function TrustMap() {
  return (
    <figure className="grid gap-x-0 gap-y-3 md:grid-cols-[minmax(0,14rem)_minmax(2rem,1fr)_minmax(0,12rem)_minmax(2rem,1fr)_minmax(0,14rem)] md:gap-y-5 lg:grid-cols-[minmax(0,17rem)_minmax(3rem,1fr)_minmax(0,14rem)_minmax(3rem,1fr)_minmax(0,17rem)]">
      <figcaption className="sr-only">
        Connections, which Zitadel trusts, lead into your project; your project leads to the
        applications that trust Zitadel. Your agent runs the project over MCP, and its events go to
        your webhook.
      </figcaption>
      <div className="md:col-start-1 md:row-start-1">
        <Heading title="Connections" line="What Zitadel trusts." />
      </div>
      <ul className="grid gap-2 md:col-start-1 md:row-start-2 md:min-h-[19rem] md:grid-rows-3 md:items-center md:gap-0">
        {CONNECTIONS.map((node) => (
          <NodeBox key={node.name} node={node} />
        ))}
      </ul>
      <div className="hidden md:col-start-2 md:row-start-2 md:block">
        <Fan count={CONNECTIONS.length} />
      </div>
      <div className="flex flex-col items-stretch md:col-start-3 md:row-start-2 md:justify-center">
        <Drop className="md:hidden" />
        <p className="text-center text-text-muted text-xs leading-5">Your agent, over MCP</p>
        <Drop />
        <div className="flex flex-col items-center gap-2 rounded-xl border border-border-secondary bg-window px-5 py-5 shadow-(--window-shadow)">
          <Logo id="trust-map-logo" className="h-5 w-auto" />
          <span className="text-sm text-text-secondary leading-5">Shop's project</span>
        </div>
        <Drop />
        <p className="text-center text-text-muted text-xs leading-5">
          Every event, to your webhook
        </p>
        <Drop className="md:hidden" />
      </div>
      <div className="hidden md:col-start-4 md:row-start-2 md:block">
        <Fan count={APPLICATIONS.length} mirrored />
      </div>
      <div className="md:col-start-5 md:row-start-1 md:text-right">
        <Heading title="Applications" line="What trusts Zitadel." />
      </div>
      <ul className="grid gap-2 md:col-start-5 md:row-start-2 md:min-h-[19rem] md:grid-rows-4 md:items-center md:gap-0">
        {APPLICATIONS.map((node) => (
          <NodeBox key={node.name} node={node} />
        ))}
      </ul>
    </figure>
  );
}
