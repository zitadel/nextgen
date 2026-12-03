import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import { sessionStore, userStore } from "@zitadel/sdk-core/session";
import { render, waitFor } from "@testing-library/vue";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { applySession } from "@zitadel/api-mock";
import { describe, expect, vi } from "vitest";
import { createSSRApp, defineComponent, effectScope, h } from "vue";
import { renderToString } from "vue/server-renderer";

import { useUser } from "../index";

const PROJECT_ID = "vue-user";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

const Status = defineComponent({
  setup() {
    const { status } = useUser();
    return () => h("span", status.value);
  },
});

const Name = defineComponent({
  setup() {
    const { user } = useUser();
    return () => h("span", user.value?.display ?? "…");
  },
});

/**
 * `it` that leaves the session store forgotten after each test, so the next test starts from loading.
 *
 * A test releases its subscribers on real timers, which starts the store's one-second hold there, and the user view's after it.
 * Holding and releasing the store again on fake timers starts the hold anew, and advancing past it
 * forgets the answer without waiting.
 */
const it = mockIt.extend<{ forgetSession: undefined }>({
  forgetSession: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      await use(undefined);
      vi.useFakeTimers();
      applySession(null);
      const releaseUser = userStore().subscribe(() => {});
      const releaseSession = sessionStore().subscribe(() => {});
      releaseUser();
      releaseSession();
      await vi.advanceTimersByTimeAsync(2000);
      vi.useRealTimers();
    },
    { auto: true },
  ],
});

describe("useUser()", () => {
  it("renders loading, then the signed-out status the mock answers", async () => {
    const { container, findByText, unmount } = render(Status);

    expect(container.textContent).toBe("loading");
    expect(await findByText("unauthenticated")).toBeTruthy();
    unmount();
  });

  it("shows the same status in every component", async () => {
    const App = defineComponent({
      setup: () => () => [1, 2, 3].map(() => h(Status)),
    });

    const { findAllByText, unmount } = render(App);

    expect(await findAllByText("unauthenticated")).toHaveLength(3);
    unmount();
  });

  it("refresh() updates every component and resolves with the new snapshot", async () => {
    const first = effectScope();
    const second = effectScope();
    const a = first.run(() => useUser())!;
    const b = second.run(() => useUser())!;
    await waitFor(() => expect(b.status.value).toBe("unauthenticated"));

    applySession(SIGNED_IN);
    const snapshot = await a.refresh();

    expect(snapshot).toMatchObject({ status: "authenticated" });
    expect(a.status.value).toBe("authenticated");
    expect(b.status.value).toBe("authenticated");
    first.stop();
    second.stop();
  });

  it("renders loading, then the signed-in user the mock answers", async () => {
    applySession(SIGNED_IN);

    const { container, findByText, unmount } = render(Name);

    expect(container.textContent).toBe("…");
    expect(await findByText("Bob")).toBeTruthy();
    unmount();
  });

  it("shows the signed-in user in every component", async () => {
    applySession(SIGNED_IN);
    const App = defineComponent({
      setup: () => () => [1, 2, 3].map(() => h(Name)),
    });

    const { findAllByText, unmount } = render(App);

    expect(await findAllByText("Bob")).toHaveLength(3);
    unmount();
  });

  it("renders the loading status on the server", async () => {
    const html = await renderToString(createSSRApp(Status));

    expect(html).toContain("loading");
  });
});
