import type { ReactNode } from "react";

// Multi-tenancy's map (platform/multi-tenancy/page.tsx): small nodes joined by
// hairlines, read left to right from a laptop up and top to bottom below,
// each column named over its first node. Only names and lines: nothing on a
// line, since the founder found a tag there confusing.

const EDGE = "border-border-secondary";

/** A column's name over its first node, from a laptop up. */
export function MapLayer({ children }: { children: ReactNode }) {
  return (
    <span className="absolute bottom-full left-0 mb-2.5 hidden whitespace-nowrap font-mono text-[0.6875rem] text-text-muted leading-4 lg:block">
      {children}
    </span>
  );
}

/**
 * A node: a mark, a name and what it is; dashed for the next one, which is
 * not there yet. `fill` stretches it to its column's width.
 */
export function MapNode({
  mark,
  name,
  what,
  dashed = false,
  fill = false,
}: {
  mark: ReactNode;
  name: string;
  what: string;
  dashed?: boolean;
  fill?: boolean;
}) {
  return (
    <span
      className={`flex items-center gap-3 rounded-lg border py-2 pr-4 pl-2 xl:py-2.5 xl:pr-5 xl:pl-2.5 ${
        fill ? "w-full" : "w-fit"
      } ${dashed ? "border-text-muted/40 border-dashed" : "border-border-primary bg-window"}`}
    >
      <span
        className={`flex size-8 shrink-0 items-center justify-center rounded-md font-mono text-xs xl:size-9 ${
          dashed ? "text-text-muted" : "bg-tint/[0.07] text-text-primary"
        }`}
      >
        {mark}
      </span>
      <span className="flex flex-col">
        <span
          className={`whitespace-nowrap text-sm leading-5 xl:text-[0.9375rem] ${
            dashed ? "text-text-muted" : "text-text-primary"
          }`}
        >
          {name}
        </span>
        <span className="whitespace-nowrap text-text-muted text-xs leading-4">{what}</span>
      </span>
    </span>
  );
}

/** A node of the map's own shape, such as a logo, as tall as the others. */
export function MapBadge({ children }: { children: ReactNode }) {
  return (
    <span className="flex h-[3.375rem] w-fit items-center rounded-lg border border-border-primary bg-window px-4 xl:h-[3.625rem] xl:px-5">
      {children}
    </span>
  );
}

/** A node's place in the row, with its column's name over it. */
export function MapStop({ layer, children }: { layer: string; children: ReactNode }) {
  return (
    <span className="relative w-fit">
      <MapLayer>{layer}</MapLayer>
      {children}
    </span>
  );
}

/** The line from one node to the next: across from a laptop up, down below. */
export function MapLine({ long = false }: { long?: boolean }) {
  return (
    <span
      aria-hidden="true"
      className={`ml-6 h-5 w-px bg-border-secondary lg:ml-0 lg:h-px ${
        long ? "lg:w-16 xl:w-24" : "lg:w-10 xl:w-14"
      }`}
    />
  );
}

/** The nodes one node branches into, one under another. */
export function MapFork({ children }: { children: ReactNode }) {
  return <ul className="ml-6 lg:ml-0">{children}</ul>;
}

/**
 * One node on its branch of a fork. From a laptop up the first and the last
 * branch turn a corner and the ones between cross; below, the fork hangs on
 * a rail under the node before it, ending in a corner at the last one.
 * `layer` names the column over the first branch; `children` come after the
 * node, such as a team's people.
 */
export function MapBranch({
  at,
  layer,
  node,
  children,
}: {
  at: "first" | "middle" | "last";
  layer?: string;
  node: ReactNode;
  children?: ReactNode;
}) {
  // Below a laptop: a rail down the left with a stub to each node.
  const rail = at === "last" ? "bottom-1/2 rounded-bl-xl border-b" : "bottom-0";
  // From a laptop up: corners at the ends, a crossing between.
  const corner = {
    first: "lg:top-1/2 lg:bottom-0 lg:rounded-tl-xl lg:border-t",
    middle: "",
    last: "",
  }[at];
  return (
    <li className="relative flex flex-col gap-2 py-2.5 pl-8 lg:flex-row lg:items-center lg:gap-0 lg:py-3">
      <span
        aria-hidden="true"
        className={`absolute top-0 left-0 w-8 border-l ${EDGE} ${rail} ${corner}`}
      />
      {at !== "last" && (
        <span
          aria-hidden="true"
          className={`absolute top-1/2 left-0 w-8 border-t ${EDGE} ${at === "first" ? "lg:hidden" : ""}`}
        />
      )}
      <span className="relative">
        {layer && <MapLayer>{layer}</MapLayer>}
        {node}
      </span>
      {children}
    </li>
  );
}
