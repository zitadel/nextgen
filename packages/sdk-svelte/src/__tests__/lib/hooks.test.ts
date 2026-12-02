import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import type { ZitadelProject } from "@zitadel/api/config";
import {
  describeHookCases,
  type HookGlue,
  type HookView,
} from "@zitadel/client-sdk-contract/hooks";

import { zitadelSession, zitadelUser } from "../../lib/index";

const unsubscribes: Array<() => void> = [];

let projectId = "proj-1";

const glue: HookGlue = {
  kinds: ["session", "user"],
  reset() {
    projectId = `proj-${crypto.randomUUID()}`;
    for (const unsubscribe of unsubscribes.splice(0)) {
      unsubscribe();
    }
  },
  signIn() {
    applySession({
      project_id: projectId,
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });
  },
  async mount(kind, options): Promise<HookView> {
    let status = "";
    let name = "";
    let bind: (hookOptions: { project?: ZitadelProject }) => () => void;
    switch (kind) {
      case "session": {
        bind = (hookOptions) => {
          return zitadelSession(hookOptions).subscribe((value) => {
            status = value.status;
            name = value.session?.display ?? "";
          });
        };
        break;
      }
      case "user": {
        bind = (hookOptions) => {
          return zitadelUser(hookOptions).subscribe((value) => {
            status = value.status;
            name = value.user?.display ?? "";
          });
        };
        break;
      }
      default: {
        throw new Error(`No glue mounts the hook of the "${kind}" kind.`);
      }
    }
    const project = options.withoutProject
      ? undefined
      : { proxyPath: "/__nextgen", projectId: projectId };
    const index = unsubscribes.length;
    unsubscribes.push(bind(project ? { project } : {}));
    return {
      status: () => status,
      name: () => name,
      unmount: () => unsubscribes[index]?.(),
    };
  },
};

describeHookCases(glue, it);
