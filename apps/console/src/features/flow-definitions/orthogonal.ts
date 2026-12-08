/** A point in canvas pixels. */
export interface CanvasPoint {
  x: number;
  y: number;
}

/** The corner radius of a connector's turn, where both of its runs are long enough. */
const CORNER = 8;

/** A point the connector must pass through, level: `half` is how far either side it stays level, for its label or the column it is in. */
export interface Waypoint extends CanvasPoint {
  half?: number;
}

/** A vertical run a connector needs between two waypoints at different heights. */
export interface Riser {
  /** The waypoints it joins: `points[index]` and the one after. */
  index: number;
  /** The free span the run may stand in, `from` on the side of the first waypoint. */
  from: number;
  to: number;
}

/** The vertical runs a chain of waypoints needs: one wherever two neighbours differ in height. */
export function risers(points: Waypoint[]): Riser[] {
  const found: Riser[] = [];
  for (let index = 0; index < points.length - 1; index++) {
    const [a, b] = [points[index], points[index + 1]];
    if (!a || !b || a.y === b.y || a.x === b.x) continue;
    const direction = Math.sign(b.x - a.x);
    found.push({
      index,
      from: a.x + direction * (a.half ?? 0),
      to: b.x - direction * (b.half ?? 0),
    });
  }
  return found;
}

/**
 * The corners of the connector through `points`: level through every
 * waypoint, with one vertical run between two at different heights, standing
 * at `lanes[index]`.
 */
export function orthogonal(points: Waypoint[], lanes: ReadonlyMap<number, number>): CanvasPoint[] {
  const corners: CanvasPoint[] = [];
  const push = (point: CanvasPoint) => {
    const last = corners[corners.length - 1];
    if (!last || last.x !== point.x || last.y !== point.y) corners.push(point);
  };
  points.forEach((point, index) => {
    push({ x: point.x, y: point.y });
    const next = points[index + 1];
    const lane = lanes.get(index);
    if (!next || lane === undefined) return;
    push({ x: lane, y: point.y });
    push({ x: lane, y: next.y });
  });
  return corners;
}

/** The SVG path through `corners`, each turn rounded as far as its two runs allow. */
export function roundedPath(corners: CanvasPoint[]): string {
  const first = corners[0];
  if (!first) return "";
  const round = (value: number) => Math.round(value * 10) / 10;
  const at = (point: CanvasPoint) => `${round(point.x)},${round(point.y)}`;
  let path = `M${at(first)}`;
  for (let index = 1; index < corners.length; index++) {
    const [before, corner, after] = [corners[index - 1], corners[index], corners[index + 1]];
    if (!before || !corner) continue;
    if (!after) {
      path += ` L${at(corner)}`;
      continue;
    }
    const into = Math.hypot(corner.x - before.x, corner.y - before.y);
    const out = Math.hypot(after.x - corner.x, after.y - corner.y);
    const radius = Math.min(CORNER, into / 2, out / 2);
    if (radius < 1) {
      path += ` L${at(corner)}`;
      continue;
    }
    const enter = toward(corner, before, radius / into);
    const leave = toward(corner, after, radius / out);
    path += ` L${at(enter)} Q${at(corner)} ${at(leave)}`;
  }
  return path;
}

/** The point `t` of the way from `a` to `b`. */
function toward(a: CanvasPoint, b: CanvasPoint, t: number): CanvasPoint {
  return { x: a.x + (b.x - a.x) * t, y: a.y + (b.y - a.y) * t };
}
