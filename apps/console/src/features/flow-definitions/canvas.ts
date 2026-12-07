import { graphlib, layout } from "@dagrejs/dagre";

import { type FlowDefinition, type FlowStep, flowPurposes } from "./model";
import { type CanvasPoint, type Waypoint, orthogonal, risers, roundedPath } from "./orthogonal";

/**
 * Geometry for the read-only flow diagram: one card per step, laid out left to
 * right, a connector per transition. A pure function of the definition and
 * the measured card sizes; nothing about the drawing is stored.
 */

export const CANVAS_CARD_WIDTH = 240;

/**
 * Card dimensions for the first layout, before the cards are measured. They
 * follow the classes in `step-card.tsx`; a drift only costs one re-layout.
 */
const HEADER_HEIGHT = 32;
const BODY_INSET = 12;
const ROW_GAP = 8;
const FOOTER_HEIGHT = 28;
const ROW_HEIGHT = { field: 56, button: 32, divider: 16, provider: 32, link: 24 } as const;

/** A purpose's badge and a connector's label: the design system's 20px Badge. */
export const CANVAS_BADGE_HEIGHT = 20;
/** One character of the badges' 12px mono text, and their padding and border, to size them before they render. */
const BADGE_CHAR = 7.3;
const BADGE_CHROME = 18;

/** How near a card's corner a connector may leave or enter it. */
const PORT_INSET = 12;
/** A waypoint this close to the one before it is levelled with it, so the connector does not jog. */
const SNAP = 8;
/** The gap between two connectors standing in the same space between columns. */
const LANE_SPACING = 12;

export type SketchRowKind = keyof typeof ROW_HEIGHT;

/** One control of a step's screen. `action` names the action it fires. */
export interface SketchRow {
  kind: SketchRowKind;
  label: string;
  primary?: boolean;
  action?: string;
}

/** A card's height, and each action's control centre from the card's top edge. */
export interface CardSize {
  height: number;
  ports: Record<string, number>;
}

/** A step drawn as the screen it renders, with a size to place it by until it is measured. */
export interface StepSketch {
  rows: SketchRow[];
  footer?: { label: string; value: string };
  estimate: CardSize;
}

/** What fires a transition; `purpose` is the arrow from a purpose into its entry step. */
export type CanvasEdgeKind = "action" | "outcome" | "purpose";

export type { CanvasPoint };

export interface CanvasEdge {
  id: string;
  kind: CanvasEdgeKind;
  /** Node ids: a step's name, or a pill's {@link CanvasPill.id}. */
  from: string;
  to: string;
  /** SVG path data. */
  path: string;
  /** The transition's name; a purpose's arrow has none. */
  label?: string;
  labelAt?: CanvasPoint;
}

/** A card's top-left corner, its height and its sketch. */
export interface CanvasCard {
  name: string;
  x: number;
  y: number;
  height: number;
  sketch: StepSketch;
}

/** A purpose's badge, by its top-left corner. */
export interface CanvasPill {
  purpose: string;
  id: string;
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface FlowCanvasLayout {
  width: number;
  height: number;
  cards: CanvasCard[];
  pills: CanvasPill[];
  edges: CanvasEdge[];
}

/** Rows in screen order: fields, buttons, SSO providers, then links. */
export function stepSketch(step: FlowStep): StepSketch {
  const actions = step.actions ?? [];
  const providers = step.sso_providers ?? [];
  const rows: SketchRow[] = [
    ...(step.fields ?? []).map((field) => ({ kind: "field" as const, label: field })),
    ...actions
      .filter((action) => action.kind !== "navigate")
      .map((action) => ({
        kind: "button" as const,
        label: action.name,
        primary: action.primary ?? false,
        action: action.name,
      })),
  ];
  if (providers.length > 0 && rows.length > 0) rows.push({ kind: "divider", label: "or" });
  rows.push(...providers.map((provider) => ({ kind: "provider" as const, label: provider })));
  rows.push(
    ...actions
      .filter((action) => action.kind === "navigate")
      .map((action) => ({ kind: "link" as const, label: action.name, action: action.name })),
  );
  const footer = step.on_success
    ? { label: "on success", value: step.on_success }
    : step.complete
      ? { label: "complete", value: step.complete }
      : undefined;
  return { rows, footer, estimate: estimateSize(rows, footer !== undefined) };
}

function estimateSize(rows: SketchRow[], footer: boolean): CardSize {
  const ports: Record<string, number> = {};
  let y = HEADER_HEIGHT + BODY_INSET;
  for (const row of rows) {
    const height = ROW_HEIGHT[row.kind];
    if (row.action) ports[row.action] = y + height / 2;
    y += height + ROW_GAP;
  }
  const body = rows.length > 0 ? y - ROW_GAP + BODY_INSET : HEADER_HEIGHT;
  return { height: body + (footer ? FOOTER_HEIGHT : 0), ports };
}

const pillId = (purpose: string) => `purpose:${purpose}`;

/** A transition's connector id. Names may hold any character, so the pair is encoded, not joined. */
export function edgeId(from: string, label: string): string {
  return JSON.stringify([from, label]);
}

/** A placed node, by its centre. */
interface PlacedNode {
  x: number;
  y: number;
  width: number;
  height: number;
}

/** A connector before its vertical runs have a place to stand. */
interface Route {
  id: string;
  kind: CanvasEdgeKind;
  from: string;
  to: string;
  label?: string;
  points: Waypoint[];
  /** The waypoint the label sits on. */
  labelPoint?: Waypoint;
}

/**
 * Positions for every card, purpose and connector. A step missing from
 * `sizes` is placed by its estimate. A transition to a purpose is drawn to
 * that purpose's entry step, where the flow goes on. dagre ranks and orders
 * the nodes and reserves a level run for each connector through every column
 * it crosses; the connectors are then drawn square through those runs.
 */
export function layoutFlowCanvas(
  definition: FlowDefinition,
  sizes: Readonly<Record<string, CardSize>> = {},
): FlowCanvasLayout {
  const steps = definition.steps ?? [];
  // In the fixed order: the ranking follows the order nodes are added in, and
  // the server's own order changes from one read to the next.
  const declared: Record<string, string | undefined> = definition.purposes ?? {};
  const purposes = flowPurposes(definition).map((purpose) => [purpose, declared[purpose]] as const);
  const stepNames = new Set(steps.map((step) => step.name));
  const sketches = new Map(steps.map((step) => [step.name, stepSketch(step)]));
  const sizeOf = (name: string): CardSize | undefined =>
    sizes[name] ?? sketches.get(name)?.estimate;
  const entryOf = new Map<string, string>();
  for (const [purpose, entry] of purposes) {
    if (entry && stepNames.has(entry)) entryOf.set(purpose, entry);
  }

  const graph = new graphlib.Graph({ multigraph: true });
  graph.setGraph({
    rankdir: "LR",
    nodesep: 44,
    ranksep: 72,
    edgesep: 28,
    marginx: 28,
    marginy: 36,
  });
  graph.setDefaultEdgeLabel(() => ({}));
  for (const [purpose] of purposes) {
    graph.setNode(pillId(purpose), { width: badgeWidth(purpose), height: CANVAS_BADGE_HEIGHT });
  }
  for (const name of sketches.keys()) {
    graph.setNode(name, { width: CANVAS_CARD_WIDTH, height: sizeOf(name)?.height ?? 0 });
  }

  const meta = new Map<string, { kind: CanvasEdgeKind; label?: string }>();
  for (const [purpose, entry] of entryOf) {
    const id = `entry:${purpose}`;
    meta.set(id, { kind: "purpose" });
    graph.setEdge(pillId(purpose), entry, {}, id);
  }
  for (const step of steps) {
    const actionNames = new Set((step.actions ?? []).map((action) => action.name));
    for (const [label, transition] of Object.entries(step.transitions ?? {})) {
      const target = transition.purpose ? entryOf.get(transition.purpose) : transition.target;
      // A cross-flow target names no step here, so there is nothing to point at.
      if (!target || !stepNames.has(target)) continue;
      const id = edgeId(step.name, label);
      meta.set(id, { kind: actionNames.has(label) ? "action" : "outcome", label });
      graph.setEdge(
        step.name,
        target,
        { width: badgeWidth(label), height: CANVAS_BADGE_HEIGHT, labelpos: "c" },
        id,
      );
    }
  }

  layout(graph);

  const node = (name: string): PlacedNode => {
    const { x = 0, y = 0, width, height } = graph.node(name);
    return { x, y, width, height };
  };
  // Half the width of the widest node in each column, by the column's centre.
  const columns = new Map<number, number>();
  for (const name of graph.nodes()) {
    const { x, width } = node(name);
    columns.set(Math.round(x), Math.max(columns.get(Math.round(x)) ?? 0, width / 2));
  }
  const columnHalf = (x: number) => columns.get(Math.round(x)) ?? 0;
  const routes: Route[] = graph.edges().map((ref) => {
    const id = ref.name ?? `${ref.v}->${ref.w}`;
    const { kind, label } = meta.get(id) ?? { kind: "purpose" as const };
    const edge = graph.edge(ref);
    const [from, to] = [node(ref.v), node(ref.w)];
    const inner: Waypoint[] = (edge.points ?? []).slice(1, -1).map(({ x, y }: CanvasPoint) => ({
      x,
      y,
    }));
    // dagre places the label on one of the points it routes the edge through.
    const labelPoint =
      label === undefined
        ? undefined
        : inner.reduce<Waypoint | undefined>(
            (nearest, point) =>
              !nearest || Math.abs(point.x - (edge.x ?? 0)) < Math.abs(nearest.x - (edge.x ?? 0))
                ? point
                : nearest,
            undefined,
          );
    if (labelPoint && label !== undefined) labelPoint.half = badgeWidth(label) / 2;
    // Passing through a column, it keeps its turns out from between the cards.
    for (const point of inner) point.half = Math.max(point.half ?? 0, columnHalf(point.x));

    // An action's connector leaves from its control, on the side it heads to;
    // any other leaves level with where it is going, as far as the card reaches.
    const first = inner[0] ?? to;
    const out = first.x >= from.x ? 1 : -1;
    const port = kind === "action" && label !== undefined ? sizeOf(ref.v)?.ports[label] : undefined;
    // A node narrower than its column, as a purpose among cards, turns past the column too.
    const start: Waypoint = {
      x: from.x + (out * from.width) / 2,
      y: port === undefined ? within(first.y, from) : from.y - from.height / 2 + port,
      half: columnHalf(from.x) - from.width / 2,
    };
    let before = start;
    for (const point of inner) {
      if (Math.abs(point.y - before.y) < SNAP) point.y = before.y;
      before = point;
    }
    const side = to.x >= before.x ? -1 : 1;
    const end: Waypoint = {
      x: to.x + (side * to.width) / 2,
      y: within(before.y, to),
      half: columnHalf(to.x) - to.width / 2,
    };
    return { id, kind, from: ref.v, to: ref.w, label, points: [start, ...inner, end], labelPoint };
  });

  const lanes = assignLanes(routes);
  const edges: CanvasEdge[] = routes.map((route, index) => ({
    id: route.id,
    kind: route.kind,
    from: route.from,
    to: route.to,
    path: roundedPath(orthogonal(route.points, lanes[index] ?? new Map())),
    label: route.label,
    labelAt: route.labelPoint && { x: route.labelPoint.x, y: route.labelPoint.y },
  }));

  return {
    width: graph.graph().width ?? 0,
    height: graph.graph().height ?? 0,
    cards: steps.map((step) => {
      const { x, y, height } = node(step.name);
      return {
        name: step.name,
        x: x - CANVAS_CARD_WIDTH / 2,
        y: y - height / 2,
        height,
        sketch: sketches.get(step.name) ?? stepSketch(step),
      };
    }),
    pills: purposes.map(([purpose]) => {
      const { x, y, width } = node(pillId(purpose));
      return {
        purpose,
        id: pillId(purpose),
        x: x - width / 2,
        y: y - CANVAS_BADGE_HEIGHT / 2,
        width,
        height: CANVAS_BADGE_HEIGHT,
      };
    }),
    edges,
  };
}

/** `y`, kept on the side of `node` and off its corners; a node too short for that is met at its middle. */
function within(y: number, node: PlacedNode): number {
  const reach = node.height / 2 - PORT_INSET;
  if (reach <= 0) return node.y;
  return Math.min(node.y + reach, Math.max(node.y - reach, y));
}

/**
 * Where each connector's vertical runs stand: per route, the x of the run
 * after each waypoint that needs one. Runs between the same two columns share
 * the space between them, spread about its middle so no two lie on one line.
 */
function assignLanes(routes: Route[]): Map<number, number>[] {
  const lanes = routes.map(() => new Map<number, number>());
  const spaces = new Map<
    string,
    { route: number; index: number; low: number; high: number; y: number }[]
  >();
  routes.forEach((route, at) => {
    for (const riser of risers(route.points)) {
      const [a, b] = [route.points[riser.index], route.points[riser.index + 1]];
      if (!a || !b) continue;
      // Waypoints of one column share an x, so the pair names the space.
      const columns = [Math.round(a.x), Math.round(b.x)].sort((one, two) => one - two).join(":");
      const runs = spaces.get(columns) ?? [];
      runs.push({
        route: at,
        index: riser.index,
        low: Math.min(riser.from, riser.to),
        high: Math.max(riser.from, riser.to),
        y: Math.min(a.y, b.y),
      });
      spaces.set(columns, runs);
    }
  });
  for (const runs of spaces.values()) {
    const low = Math.max(...runs.map((run) => run.low));
    const high = Math.min(...runs.map((run) => run.high));
    const spacing = Math.min(LANE_SPACING, Math.max(0, high - low) / (runs.length + 1));
    runs
      .sort((one, two) => one.y - two.y)
      .forEach((run, position) => {
        const middle = low < high ? (low + high) / 2 : (run.low + run.high) / 2;
        lanes[run.route]?.set(run.index, middle + (position - (runs.length - 1) / 2) * spacing);
      });
  }
  return lanes;
}

/** What stays lit while a step is hovered or focused; everything else dims. */
export interface CanvasHighlight {
  nodes: Set<string>;
  edges: Set<string>;
}

/**
 * The step, the transitions into and out of it, the steps at their other
 * ends and the purposes the step is the entry of.
 */
export function highlightStep(canvas: FlowCanvasLayout, step: string): CanvasHighlight {
  const nodes = new Set([step]);
  const edges = new Set<string>();
  for (const edge of canvas.edges) {
    if (edge.from !== step && edge.to !== step) continue;
    edges.add(edge.id);
    nodes.add(edge.from === step ? edge.to : edge.from);
  }
  return { nodes, edges };
}

/** Whether two measurements agree to the pixel, so a re-measure that changes nothing re-lays nothing. */
export function sameCardSizes(
  current: Readonly<Record<string, CardSize>>,
  next: Readonly<Record<string, CardSize>>,
): boolean {
  const names = Object.keys(next);
  if (names.length !== Object.keys(current).length) return false;
  return names.every((name) => {
    const [a, b] = [current[name], next[name]];
    if (!a || !b || Math.round(a.height) !== Math.round(b.height)) return false;
    const ports = Object.keys(b.ports);
    return (
      ports.length === Object.keys(a.ports).length &&
      ports.every((port) => Math.round(a.ports[port] ?? -1) === Math.round(b.ports[port] ?? -1))
    );
  });
}

/** The width of a badge holding `text`: a purpose's, or a connector's label. */
function badgeWidth(text: string): number {
  return Math.ceil(text.length * BADGE_CHAR + BADGE_CHROME);
}
