import { render, waitFor } from "@testing-library/vue";
import { _resetConfigForTesting, configureZitadel, type ZitadelProject } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { _resetSessionStoresForTesting, sessionStore } from "@zitadel/sdk-core/session";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { createSSRApp, defineComponent, effectScope, h } from "vue";
import { renderToString } from "vue/server-renderer";

import { useSession, useUser } from "../index";

const Status = defineComponent({
  props: { project: { type: Object as () => ZitadelProject, required: true } },
  setup(props) {
    const { status } = useSession({ project: props.project });
    return () => h("span", status.value);
  },
});

const Name = defineComponent({
  props: { project: { type: Object as () => ZitadelProject, required: true } },
  setup(props) {
    const { session } = useSession({ project: props.project });
    return () => h("span", session.value?.display ?? "…");
  },
});

const NoProject = defineComponent({
  setup() {
    const { status, error } = useSession();
    return () => h("span", `${status.value}:${error.value?.code ?? ""}`);
  },
});

const BOB = {
  project_id: "proj-1",
  user_id: "user-1",
  user: {
    user_id: "user-1",
    identifier: "bob@example.com",
    display: "Bob",
  },
};

beforeEach(() => {
  _resetConfigForTesting();
  _resetSessionStoresForTesting();
});

afterEach(() => {
  _resetConfigForTesting();
});

describe("useSession()", () => {
  it("renders loading, then the signed-out status the mock answers", async () => {
    const project = configureZitadel({ projectId: "proj-1" });

    const { container, findByText } = render(Status, { props: { project } });

    expect(container.textContent).toBe("loading");
    expect(await findByText("unauthenticated")).toBeTruthy();
  });

  it("renders loading, then the signed-in user the mock answers", async () => {
    applySession(BOB);
    const project = configureZitadel({ projectId: "proj-1" });

    const { container, findByText } = render(Name, { props: { project } });

    expect(container.textContent).toBe("…");
    expect(await findByText("Bob")).toBeTruthy();
  });

  it("keeps destructured refs reactive", async () => {
    applySession(BOB);
    const project = configureZitadel({ projectId: "proj-1" });
    const scope = effectScope();
    const { status, session, error, isRefreshing } = scope.run(() => useSession({ project }))!;

    expect(status.value).toBe("loading");
    await waitFor(() => expect(status.value).toBe("authenticated"));

    expect(session.value).toMatchObject({ userId: "user-1", display: "Bob" });
    expect(error.value).toBeNull();
    expect(isRefreshing.value).toBe(false);
    scope.stop();
  });

  it("reports a missing project as an error, never as signed out", async () => {
    const { findByText } = render(NoProject);

    expect(await findByText("error:session.no_project")).toBeTruthy();
  });

  it("shows the same status in every component of the same project", async () => {
    const project = configureZitadel({ projectId: "proj-1" });
    const App = defineComponent({
      setup: () => () => [1, 2, 3].map(() => h(Status, { project })),
    });

    const { findAllByText } = render(App);

    expect(await findAllByText("unauthenticated")).toHaveLength(3);
  });

  it("refresh() resolves with the new snapshot and updates the refs", async () => {
    const project = configureZitadel({ projectId: "proj-1" });
    const scope = effectScope();
    const { status, refresh } = scope.run(() => useSession({ project }))!;
    await waitFor(() => expect(status.value).toBe("unauthenticated"));

    applySession(BOB);
    const snapshot = await refresh();

    expect(snapshot).toMatchObject({ status: "authenticated" });
    expect(status.value).toBe("authenticated");
    scope.stop();
  });

  it("reads a session of another project as signed out", async () => {
    applySession({ ...BOB, project_id: "proj-other" });
    const project = configureZitadel({ projectId: "proj-1" });
    const scope = effectScope();
    const { status, session } = scope.run(() => useSession({ project }))!;

    await waitFor(() => expect(status.value).toBe("unauthenticated"));

    expect(session.value).toBeNull();
    scope.stop();
  });

  it("stops updating once its scope is destroyed", async () => {
    const project = configureZitadel({ projectId: "proj-1" });
    const scope = effectScope();
    const { status } = scope.run(() => useSession({ project }))!;
    await waitFor(() => expect(status.value).toBe("unauthenticated"));

    scope.stop();
    applySession(BOB);
    await sessionStore({ project }).refresh();

    expect(status.value).toBe("unauthenticated");
  });

  it("renders the loading status on the server", async () => {
    const project = configureZitadel({ projectId: "proj-1" });

    const html = await renderToString(createSSRApp(Status, { project }));

    expect(html).toContain("loading");
  });
});

describe("useSession() outside a component", () => {
  it("throws, because its subscription could never be removed", () => {
    const project = configureZitadel({ projectId: "proj-1" });

    expect(() => useSession({ project })).toThrow(/in an effect scope/);
  });

  it("works inside an effect scope", () => {
    const project = configureZitadel({ projectId: "proj-1" });
    const scope = effectScope();

    expect(() => scope.run(() => useSession({ project }))).not.toThrow();
    scope.stop();
  });
});

describe("useUser() outside a component", () => {
  it("throws, because its subscription could never be removed", () => {
    const project = configureZitadel({ projectId: "proj-1" });

    expect(() => useUser({ project })).toThrow(/in an effect scope/);
  });

  it("works inside an effect scope", () => {
    const project = configureZitadel({ projectId: "proj-1" });
    const scope = effectScope();

    expect(() => scope.run(() => useUser({ project }))).not.toThrow();
    scope.stop();
  });
});
