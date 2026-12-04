import { LitElement } from "lit";
import { afterEach, describe, expect, it } from "vitest";

import { ConnectedWork } from "./connected-work.js";

/**
 * The smallest host a widget is: a Lit element that counts how often the controller asked it to
 * redo interrupted work.
 */
class WorkHost extends LitElement {
  resumes = 0;

  readonly work = new ConnectedWork(this, () => {
    this.resumes += 1;
  });
}

customElements.define("connected-work-host", WorkHost);

/**
 * A request that answers only when released, and rejects with the signal's reason once the
 * signal aborts, as `fetch` does.
 */
type Held<T> = { readonly answer: Promise<T>; readonly release: (value: T) => void };

/**
 * Starts a held request bound to `signal`.
 *
 * @param signal - The signal the request honours.
 * @returns The pending answer and the function that releases it.
 */
function hold<T>(signal: AbortSignal): Held<T> {
  let release: (value: T) => void = () => {};
  const answer = new Promise<T>((resolve, reject) => {
    release = resolve;
    signal.addEventListener("abort", () => {
      reject(signal.reason);
    });
  });
  return { answer, release };
}

/**
 * Attaches a fresh host to the document.
 *
 * @returns The attached host.
 */
function attach(): WorkHost {
  const host = document.createElement("connected-work-host") as WorkHost;
  document.body.appendChild(host);
  return host;
}

afterEach(() => {
  document.body.replaceChildren();
});

describe("ConnectedWork", () => {
  it("hands back the answer of work that settles while the host is on the page", async () => {
    const host = attach();

    const outcome = await host.work.run(async () => "step");

    expect(outcome).toStrictEqual({ current: true, value: "step" });
  });

  it("aborts the signal of running work when the host leaves the page", async () => {
    const host = attach();
    let seen: AbortSignal | undefined;
    const running = host.work.run((signal) => {
      seen = signal;
      return hold<string>(signal).answer;
    });

    host.remove();
    await running;

    expect(seen?.aborted).toBe(true);
  });

  it("drops the answer of work the host's removal aborted instead of rejecting", async () => {
    const host = attach();
    const running = host.work.run((signal) => hold<string>(signal).answer);

    host.remove();

    await expect(running).resolves.toStrictEqual({ current: false });
  });

  it("drops an answer that arrives after the host left the page", async () => {
    const host = attach();
    let held: Held<string> | undefined;
    const running = host.work.run(() => {
      held = hold<string>(new AbortController().signal);
      return held.answer;
    });

    host.remove();
    held?.release("late");

    await expect(running).resolves.toStrictEqual({ current: false });
  });

  it("rethrows a failure no abort caused", async () => {
    const host = attach();

    const running = host.work.run(async () => {
      throw new TypeError("unreachable");
    });

    await expect(running).rejects.toThrow("unreachable");
  });

  it("lets the newest run of a kind win over an older one", async () => {
    const host = attach();
    let held: Held<string> | undefined;
    const older = host.work.run((signal) => {
      held = hold<string>(signal);
      return held.answer;
    }, "flow");

    const newer = host.work.run(async () => "newer", "flow");
    held?.release("older");

    await expect(Promise.all([older, newer])).resolves.toStrictEqual([
      { current: false },
      { current: true, value: "newer" },
    ]);
  });

  it("leaves a run of another kind running", async () => {
    const host = attach();
    let held: Held<string> | undefined;
    const identity = host.work.run((signal) => {
      held = hold<string>(signal);
      return held.answer;
    }, "identity");

    await host.work.run(async () => "signed out", "signout");
    held?.release("alice");

    await expect(identity).resolves.toStrictEqual({ current: true, value: "alice" });
  });

  it("drops work started while the host is off the page without running it", async () => {
    const host = attach();
    host.remove();
    let ran = false;

    const outcome = await host.work.run(async () => {
      ran = true;
      return "step";
    });

    expect({ outcome, ran }).toStrictEqual({ outcome: { current: false }, ran: false });
  });

  it("asks the host to redo work its removal interrupted once it is attached again", async () => {
    const host = attach();
    const running = host.work.run((signal) => hold<string>(signal).answer);

    host.remove();
    document.body.appendChild(host);
    await running;

    expect(host.resumes).toBe(1);
  });

  it("asks the host to redo work it tried to start while off the page", async () => {
    const host = attach();
    host.remove();
    await host.work.run(async () => "step");

    document.body.appendChild(host);

    expect(host.resumes).toBe(1);
  });

  it("does not ask a host that had nothing in flight to redo anything", async () => {
    const host = attach();
    await host.work.run(async () => "step");

    host.remove();
    document.body.appendChild(host);

    expect(host.resumes).toBe(0);
  });

  it("runs work again with a live signal once the host is attached again", async () => {
    const host = attach();
    host.remove();
    document.body.appendChild(host);

    const outcome = await host.work.run(async (signal) => signal.aborted);

    expect(outcome).toStrictEqual({ current: true, value: false });
  });

  it("hands a parked answer that settled off the page back as current once the host is attached again", async () => {
    const host = attach();
    let held: Held<string> | undefined;
    let settled = false;
    const running = host.work
      .runParked((signal) => {
        held = hold<string>(signal);
        return held.answer;
      }, "flow")
      .finally(() => {
        settled = true;
      });

    host.remove();
    held?.release("answer");
    await new Promise((resolve) => setTimeout(resolve, 0));
    const settledOffPage = settled;
    document.body.appendChild(host);

    expect({ outcome: await running, settledOffPage, resumes: host.resumes }).toStrictEqual({
      outcome: { current: true, value: "answer" },
      settledOffPage: false,
      resumes: 0,
    });
  });

  it("never settles a parked answer for a host that stays removed", async () => {
    const host = attach();
    let settled = false;
    void host.work
      .runParked(async () => "answer")
      .finally(() => {
        settled = true;
      });

    host.remove();
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(settled).toBe(false);
  });

  it("rethrows a parked failure once the host is attached again", async () => {
    const host = attach();
    const running = host.work.runParked(async () => {
      throw new TypeError("refused");
    });

    host.remove();
    document.body.appendChild(host);

    await expect(running).rejects.toThrow("refused");
  });

  it("lets a newer run of the kind win over a parked one", async () => {
    const host = attach();
    let held: Held<string> | undefined;
    const parked = host.work.runParked((signal) => {
      held = hold<string>(signal);
      return held.answer;
    }, "flow");

    const newer = host.work.run(async () => "newer", "flow");
    held?.release("parked");

    await expect(Promise.all([parked, newer])).resolves.toStrictEqual([
      { current: false },
      { current: true, value: "newer" },
    ]);
  });

  it("reports a parked run of a key only while it is the newest run of the key in flight", async () => {
    const host = attach();
    let held: Held<string> | undefined;
    const parked = host.work.runParked((signal) => {
      held = hold<string>(signal);
      return held.answer;
    }, "flow");
    const whileParked = host.work.hasParked("flow");
    held?.release("parked");
    await parked;
    const afterAnswer = host.work.hasParked("flow");
    const superseded = host.work.runParked(() => new Promise<string>(() => {}), "flow");
    const newer = host.work.run(() => new Promise<string>(() => {}), "flow");
    const afterNewer = host.work.hasParked("flow");
    void superseded;
    void newer;

    expect({ whileParked, afterAnswer, afterNewer }).toStrictEqual({
      whileParked: true,
      afterAnswer: false,
      afterNewer: false,
    });
  });

  it("settles a wait for the host at once while it is on the page", async () => {
    const host = attach();

    await expect(host.work.whenConnected()).resolves.toBeUndefined();
  });

  it("settles a wait for the host once it is attached again", async () => {
    const host = attach();
    host.remove();
    let settledOffPage = false;
    const waiting = host.work.whenConnected().then(() => {
      settledOffPage = !host.isConnected;
    });
    await new Promise((resolve) => setTimeout(resolve, 0));

    document.body.appendChild(host);
    await waiting;

    expect(settledOffPage).toBe(false);
  });

  it("sends only while the host is on the page, even when it leaves again just after coming back", async () => {
    const sentOnPage: boolean[] = [];

    // Each round queues the removal ahead of the reconnect and one microtask deeper, so one round
    // lands between the wait for the host and the send.
    for (let hops = 0; hops < 10; hops += 1) {
      const host = attach();
      host.remove();
      const sending = host.work.sendWhenConnected(() => {
        sentOnPage.push(host.isConnected);
      });
      let removal = Promise.resolve();
      for (let hop = 0; hop < hops; hop += 1) {
        removal = removal.then(() => undefined);
      }
      const removed = removal.then(() => {
        host.remove();
      });
      document.body.appendChild(host);
      await removed;
      document.body.appendChild(host);
      await sending;
    }

    expect(sentOnPage).not.toContain(false);
  });

  it("never settles a wait for a host that stays removed", async () => {
    const host = attach();
    host.remove();
    let settled = false;
    void host.work.whenConnected().then(() => {
      settled = true;
    });

    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(settled).toBe(false);
  });

  it("ends a wait for the host when its signal aborts", async () => {
    const host = attach();
    host.remove();
    const superseded = new AbortController();
    const waiting = host.work.whenConnected(superseded.signal);

    superseded.abort();

    await expect(waiting).resolves.toBeUndefined();
  });

  it("navigates while the host is on the page", () => {
    const host = attach();
    const visited: string[] = [];

    const navigated = host.work.navigate(() => visited.push("/home"));

    expect({ navigated, visited }).toStrictEqual({ navigated: true, visited: ["/home"] });
  });

  it("does not navigate once the host left the page", () => {
    const host = attach();
    const visited: string[] = [];
    host.remove();

    const navigated = host.work.navigate(() => visited.push("/home"));

    expect({ navigated, visited }).toStrictEqual({ navigated: false, visited: [] });
  });
});
