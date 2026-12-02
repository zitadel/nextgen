import { it } from "@zitadel/api-mock/vitest-browser";
import { cleanup, render } from "@testing-library/vue";
import type { ZitadelProject } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import {
  describeHookCases,
  type HookGlue,
  type HookView,
} from "@zitadel/client-sdk-contract/hooks";
import { defineComponent, h } from "vue";

import { useSession, useUser } from "../index";

const SessionProbe = defineComponent({
  props: { project: { type: Object as () => ZitadelProject, required: false } },
  setup(props) {
    const { status, session } = useSession(props.project ? { project: props.project } : {});
    return () => [
      h("span", { "data-testid": "status" }, status.value),
      h("span", { "data-testid": "name" }, session.value?.display ?? ""),
    ];
  },
});

const UserProbe = defineComponent({
  props: { project: { type: Object as () => ZitadelProject, required: false } },
  setup(props) {
    const { status, user } = useUser(props.project ? { project: props.project } : {});
    return () => [
      h("span", { "data-testid": "status" }, status.value),
      h("span", { "data-testid": "name" }, user.value?.display ?? ""),
    ];
  },
});

let projectId = "proj-1";

const glue: HookGlue = {
  kinds: ["session", "user"],
  reset() {
    projectId = `proj-${crypto.randomUUID()}`;
    cleanup();
  },
  signIn() {
    applySession({
      project_id: projectId,
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });
  },
  async mount(kind, options): Promise<HookView> {
    let Probe: typeof SessionProbe | typeof UserProbe;
    switch (kind) {
      case "session": {
        Probe = SessionProbe;
        break;
      }
      case "user": {
        Probe = UserProbe;
        break;
      }
      default: {
        throw new Error(`No glue mounts the hook of the "${kind}" kind.`);
      }
    }
    const project = options.withoutProject
      ? undefined
      : { proxyPath: "/__nextgen", projectId: projectId };
    const { container, unmount } = render(Probe, { props: { project } });
    const text = (id: string): string | null => {
      return container.querySelector(`[data-testid="${id}"]`)?.textContent ?? null;
    };
    return {
      status: () => text("status"),
      name: () => text("name"),
      unmount,
    };
  },
};

describeHookCases(glue, it);
