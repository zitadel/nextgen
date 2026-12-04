import { sessionStore } from "@zitadel/sdk-core/session";

import { bindResource } from "../../hooks/bind-resource";

export function BindHarness() {
  const bound = bindResource("useThing", sessionStore());
  return <span>{bound.status}</span>;
}
