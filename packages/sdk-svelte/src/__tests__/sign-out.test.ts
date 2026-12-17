import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { expect } from "vitest";

import { configureZitadel, sessionStore, signOut } from "./sign-out.entry";

/**
 * Proves that this SDK exports a working `signOut()`. How it behaves is tested in sdk-core. This
 * file is byte-identical in every SDK; `sign-out.entry.ts` beside it names the SDK's own entry.
 */
const PROJECT = configureZitadel({ projectId: "sign-out-proj", proxyPath: "/__nextgen" });

it("signOut() ends the session that the session store shows", async ({ mock: _mock }) => {
  applySession({ project_id: PROJECT.projectId, user_id: "user-1" });
  const before = (await sessionStore().refresh()).status;

  await signOut();

  expect([before, (await sessionStore().settled()).status]).toEqual([
    "authenticated",
    "unauthenticated",
  ]);
});
