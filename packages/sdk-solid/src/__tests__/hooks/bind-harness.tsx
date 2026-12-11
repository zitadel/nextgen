import { bindResource } from "../../hooks/bind-resource";

export function BindHarness() {
  const bound = bindResource("useThing", "session");
  return <span>{bound.status}</span>;
}
