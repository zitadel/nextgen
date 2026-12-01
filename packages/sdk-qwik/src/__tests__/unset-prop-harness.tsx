import { component$, type Signal } from "@qwik.dev/core";

import { ZitadelLogin, ZitadelLogout, ZitadelSession } from "../index";

const project = { projectId: "proj-test", proxyPath: "/__nextgen" };

/**
 * Renders one widget with a single prop bound to a signal the spec owns, so the spec can drive
 * that prop from a value back to unset and watch the element fall back to its own default.
 *
 * It lives outside the spec because Qwik loads a component's QRL by importing its module, and
 * re-importing a spec file would re-run that file's `describe` calls.
 *
 * @param props.widget - Which of the three widgets to render.
 * @param props.prop - The name of the prop to bind to `value`.
 * @param props.value - The signal holding that prop's value; the spec writes `undefined` to it.
 * @returns The chosen widget with `prop` bound to `value`.
 */
export const UnsetPropHarness = component$<{
  widget: "login" | "logout" | "session";
  prop: string;
  value: Signal<string | boolean | undefined>;
}>((props) => {
  const given = { [props.prop]: props.value.value };
  if (props.widget === "login") {
    return <ZitadelLogin project={project} {...given} />;
  }
  if (props.widget === "logout") {
    return <ZitadelLogout project={project} {...given} />;
  }
  return <ZitadelSession project={project} {...given} />;
});
