import type { Login } from "../login";
import { walkFlow } from "./walk";

/**
 * The login stored in `.zitadel/flows/`: whoever gets in walks its steps over
 * the Flow API, the way `<zitadel-login>` does, without a browser. There is
 * nothing to start for it, since the server under check serves it.
 */
export const storedFlow: Login = {
  async open(target, idp) {
    return {
      walk: (person, intent, facts) => walkFlow(target, person, intent, facts, idp),
      async close() {},
    };
  },
};
