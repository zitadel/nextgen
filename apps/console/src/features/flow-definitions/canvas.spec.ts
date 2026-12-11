import { describe, expect, it } from "vitest";

import {
  CANVAS_CARD_WIDTH,
  type FlowCanvasLayout,
  edgeId,
  highlightStep,
  layoutFlowCanvas,
  stepSketch,
} from "./canvas";
import type { FlowDefinition, FlowStep } from "./model";

/** The shipped `default-login`, as `packages/config/defaults/default-login.json` writes it. */
const DEFAULT_LOGIN: FlowDefinition = {
  name: "default-login",
  user_schema: "human-user",
  purposes: { login: "identifier", register: "register" },
  steps: [
    {
      name: "identifier",
      fields: ["email"],
      actions: [
        { name: "submit", kind: "submit", primary: true },
        { name: "register", kind: "navigate" },
      ],
      transitions: {
        submit: { target: "password" },
        user_not_found: { target: "register" },
        register: { purpose: "register" },
      },
    },
    {
      name: "password",
      fields: ["x-auth-methods#password"],
      actions: [{ name: "submit", kind: "submit", primary: true }],
      transitions: { submit: { target: "done" } },
    },
    {
      name: "register",
      fields: ["email"],
      actions: [
        { name: "submit", kind: "submit", primary: true },
        { name: "sign_in", kind: "navigate" },
      ],
      transitions: {
        submit: { target: "register-password" },
        user_already_exists: { target: "password" },
        sign_in: { purpose: "login" },
      },
    },
    {
      name: "register-password",
      fields: ["x-auth-methods#password"],
      actions: [{ name: "submit", kind: "submit", primary: true }],
      on_success: "create_user",
      transitions: { submit: { target: "done" }, user_already_exists: { target: "password" } },
    },
    { name: "done", complete: "show" },
  ],
};

/** A flow whose later steps lead back to its entry step. */
const LOOPING: FlowDefinition = {
  name: "looping",
  user_schema: "human-user",
  purposes: { login: "start" },
  steps: [
    button("start", { next: "check" }),
    button("check", { next: "verify" }),
    button("verify", { next: "review", retry: "start" }),
    button("recover", { next: "review", skip: "done", restart: "start" }),
    { ...button("review", { skip: "done" }), fields: ["given_name", "family_name", "email"] },
    button("consent", { next: "done" }),
    button("done", {}),
  ],
};

/** A step with a button for each transition, by the step it leads to. */
function button(name: string, targets: Record<string, string>): FlowStep {
  return {
    name,
    actions: Object.keys(targets).map((action) => ({ name: action, kind: "submit" })),
    transitions: Object.fromEntries(
      Object.entries(targets).map(([action, target]) => [action, { target }]),
    ),
  };
}

/** The first point of an SVG path. */
function start(path: string) {
  const [x, y] = (path.match(/^M([\d.-]+),([\d.-]+)/) ?? []).slice(1).map(Number);
  return { x, y };
}

/**
 * The corners of a connector's path: where it starts, each turn (a rounded
 * one by the point its curve bends about) and where it ends.
 */
function corners(path: string) {
  const points: { x: number; y: number }[] = [];
  for (const [, command, args] of path.matchAll(/([MLQ])([^MLQ]*)/g)) {
    const coords = [...(args ?? "").matchAll(/([\d.-]+),([\d.-]+)/g)].map((match) => ({
      x: Number(match[1]),
      y: Number(match[2]),
    }));
    // A corner is cut short of its point and curved about it: keep the point.
    if (command === "Q") points.splice(-1, 1, coords[0] ?? { x: 0, y: 0 });
    else points.push(coords[0] ?? { x: 0, y: 0 });
  }
  return points;
}

/** Every run of a connector that passes over a card it does not join. */
function crossings(canvas: FlowCanvasLayout) {
  const found: string[] = [];
  for (const entry of canvas.edges) {
    const turns = corners(entry.path);
    const others = canvas.cards.filter(
      (item) => item.name !== entry.from && item.name !== entry.to,
    );
    for (let index = 1; index < turns.length; index++) {
      const [a, b] = [turns[index - 1], turns[index]];
      if (!a || !b) continue;
      for (const other of others) {
        const crosses =
          Math.max(a.x, b.x) > other.x &&
          Math.min(a.x, b.x) < other.x + CANVAS_CARD_WIDTH &&
          Math.max(a.y, b.y) > other.y &&
          Math.min(a.y, b.y) < other.y + other.height;
        if (crosses) found.push(`${entry.id} through ${other.name}`);
      }
    }
  }
  return found;
}

describe("stepSketch", () => {
  it("draws fields, buttons, providers and links in screen order", () => {
    const step: FlowStep = {
      name: "identifier",
      fields: ["email"],
      actions: [
        { name: "register", kind: "navigate" },
        { name: "submit", kind: "submit", primary: true },
      ],
      sso_providers: ["google"],
    };
    const sketch = stepSketch(step);
    expect(sketch.rows.map((row) => [row.kind, row.label])).toEqual([
      ["field", "email"],
      ["button", "submit"],
      ["divider", "or"],
      ["provider", "google"],
      ["link", "register"],
    ]);
  });

  it("estimates a port for each action, in screen order", () => {
    const { estimate } = stepSketch(DEFAULT_LOGIN.steps[0] as FlowStep);
    expect(estimate.ports.submit).toBeLessThan(estimate.ports.register ?? 0);
    expect(estimate.height).toBeGreaterThan(estimate.ports.register ?? 0);
  });

  it("gives on_success and complete a footer", () => {
    expect(stepSketch(DEFAULT_LOGIN.steps[3] as FlowStep).footer).toEqual({
      label: "on success",
      value: "create_user",
    });
    const done = stepSketch({ name: "done", complete: "show" });
    expect(done.rows).toEqual([]);
    expect(done.footer).toEqual({ label: "complete", value: "show" });
  });
});

describe("layoutFlowCanvas", () => {
  const canvas = layoutFlowCanvas(DEFAULT_LOGIN);
  const card = (name: string) => {
    const found = canvas.cards.find((entry) => entry.name === name);
    if (!found) throw new Error(`no card ${name}`);
    return found;
  };
  const edge = (from: string, label: string) => {
    const found = canvas.edges.find((entry) => entry.id === edgeId(from, label));
    if (!found) throw new Error(`no edge ${from}.${label}`);
    return found;
  };

  it("draws a card per step and a pill per purpose", () => {
    expect(canvas.cards.map((entry) => entry.name)).toEqual([
      "identifier",
      "password",
      "register",
      "register-password",
      "done",
    ]);
    expect(canvas.pills.map((pill) => pill.purpose)).toEqual(["login", "register"]);
  });

  it("tells action, outcome and purpose arrows apart", () => {
    expect(edge("identifier", "submit")).toMatchObject({ kind: "action", label: "submit" });
    expect(edge("identifier", "user_not_found")).toMatchObject({
      kind: "outcome",
      label: "user_not_found",
    });
    // One arrow per purpose, from its badge into its entry step.
    expect(canvas.edges.filter((entry) => entry.kind === "purpose")).toHaveLength(2);
  });

  it("lays steps out left to right and keeps each pill before its entry step", () => {
    expect(card("password").x).toBeGreaterThan(card("identifier").x);
    expect(card("done").x).toBeGreaterThan(card("register-password").x);
    // `register.sign_in` points back at `identifier`; it must not drag a pill
    // away from its entry step.
    for (const [purpose, step] of Object.entries(DEFAULT_LOGIN.purposes)) {
      const pill = canvas.pills.find((entry) => entry.purpose === purpose);
      expect((pill?.x ?? Infinity) + (pill?.width ?? 0)).toBeLessThan(card(step as string).x);
    }
  });

  it("starts an action's arrow at its control", () => {
    const from = card("identifier");
    const at = start(edge("identifier", "submit").path);
    expect(at.x).toBe(from.x + CANVAS_CARD_WIDTH);
    expect(at.y).toBe(from.y + (from.sketch.estimate.ports.submit ?? 0));
  });

  it("places cards by their measured size and control", () => {
    const measured = layoutFlowCanvas(DEFAULT_LOGIN, {
      identifier: { height: 400, ports: { submit: 300 } },
    });
    const from = measured.cards.find((entry) => entry.name === "identifier");
    expect(from?.height).toBe(400);
    const at = start(
      measured.edges.find((entry) => entry.id === edgeId("identifier", "submit"))?.path ?? "",
    );
    expect(at.y).toBe((from?.y ?? 0) + 300);
  });

  it("leaves from the card's edge when the control was not found", () => {
    const measured = layoutFlowCanvas(DEFAULT_LOGIN, { identifier: { height: 400, ports: {} } });
    const from = measured.cards.find((entry) => entry.name === "identifier");
    const at = start(
      measured.edges.find((entry) => entry.id === edgeId("identifier", "submit"))?.path ?? "",
    );
    expect(at.y).not.toBe((from?.y ?? 0) + (from?.sketch.estimate.ports.submit ?? 0));
    expect(at.y).toBeGreaterThan(from?.y ?? 0);
    expect(at.y).toBeLessThan((from?.y ?? 0) + 400);
  });

  it("draws a transition to a purpose to that purpose's entry step", () => {
    const forward = edge("identifier", "register");
    expect(forward).toMatchObject({ kind: "action", to: "register" });
    // `sign_in` points back: out of the card's left, into the entry step's right.
    const back = edge("register", "sign_in");
    expect(back).toMatchObject({ kind: "action", to: "identifier" });
    const turns = corners(back.path);
    expect(turns[0]?.x).toBe(card("register").x);
    expect(turns.at(-1)?.x).toBe(card("identifier").x + CANVAS_CARD_WIDTH);
  });

  it("draws every connector square, level where it leaves and where it arrives", () => {
    for (const entry of canvas.edges) {
      const turns = corners(entry.path);
      expect(entry.path).not.toMatch(/[CA]/);
      for (let index = 1; index < turns.length; index++) {
        const [a, b] = [turns[index - 1], turns[index]];
        expect(a?.x === b?.x || a?.y === b?.y, `${entry.id}: ${entry.path}`).toBe(true);
      }
      expect(turns[0]?.y).toBe(turns[1]?.y);
      expect(turns.at(-1)?.y).toBe(turns.at(-2)?.y);
    }
  });

  it("keeps every connector out of the cards it does not join", () => {
    expect(crossings(canvas)).toEqual([]);
  });

  it("turns a purpose's arrow clear of the cards that share its column", () => {
    // `retry` and `restart` lead back to the entry step, which puts the purpose
    // in a column of cards wider than it is.
    const looping = layoutFlowCanvas(LOOPING);
    const purpose = looping.pills.find((pill) => pill.purpose === "login");
    expect(looping.cards.some((card) => card.x < (purpose?.x ?? 0))).toBe(true);
    expect(crossings(looping)).toEqual([]);
  });

  it("sets each label on a level run of its connector", () => {
    for (const entry of canvas.edges.filter((item) => item.label)) {
      const turns = corners(entry.path);
      const at = entry.labelAt ?? { x: Number.NaN, y: Number.NaN };
      const onRun = turns.some((a, index) => {
        const b = turns[index + 1];
        return (
          b !== undefined &&
          a.y === b.y &&
          Math.abs(a.y - at.y) < 0.1 &&
          Math.min(a.x, b.x) <= at.x &&
          at.x <= Math.max(a.x, b.x)
        );
      });
      expect(onRun, `${entry.id}: ${entry.path}`).toBe(true);
    }
  });

  it("lays out the same whatever order the purposes arrive in", () => {
    const reordered = layoutFlowCanvas({
      ...DEFAULT_LOGIN,
      purposes: { register: "register", login: "identifier" },
    });
    expect(reordered).toEqual(canvas);
  });

  it("skips transitions with nothing on the canvas to point at", () => {
    const sparse = layoutFlowCanvas({
      name: "sparse",
      user_schema: "human-user",
      purposes: { login: "start" },
      steps: [
        {
          name: "start",
          actions: [{ name: "submit", kind: "submit" }],
          transitions: {
            submit: { target: "other-flow", action: "switch" },
            recover: { purpose: "recovery" },
          },
        },
      ],
    });
    expect(sparse.edges.map((entry) => entry.kind)).toEqual(["purpose"]);
  });
});

describe("highlightStep", () => {
  const canvas = layoutFlowCanvas(DEFAULT_LOGIN);

  it("lights the step, the transitions into and out of it, and their other ends", () => {
    const lit = highlightStep(canvas, "password");
    expect([...lit.nodes].sort()).toEqual([
      "done",
      "identifier",
      "password",
      "register",
      "register-password",
    ]);
    expect([...lit.edges].sort()).toEqual(
      [
        edgeId("identifier", "submit"),
        edgeId("password", "submit"),
        edgeId("register", "user_already_exists"),
        edgeId("register-password", "user_already_exists"),
      ].sort(),
    );
  });

  it("follows a transition to a purpose to its entry step", () => {
    const lit = highlightStep(canvas, "register");
    expect(lit.nodes).toContain("identifier");
    expect(lit.edges).toContain(edgeId("register", "sign_in"));
    expect(lit.edges).toContain(edgeId("identifier", "register"));
    // The purpose it leads to is another step's entry, not this one's.
    expect(lit.nodes).not.toContain("purpose:login");
  });

  it("lights the purpose the step is the entry of", () => {
    const lit = highlightStep(canvas, "register");
    expect(lit.nodes).toContain("purpose:register");
    expect(lit.edges).toContain("entry:register");
  });
});

describe("edgeId", () => {
  it("keeps names with dots apart", () => {
    expect(edgeId("a.b", "c")).not.toBe(edgeId("a", "b.c"));
  });
});
