import { component$, type Signal } from "@qwik.dev/core";

import { ZitadelLogin } from "../index";

const project = { projectId: "proj-test", proxyPath: "/__nextgen" };

/**
 * Renders a `ZitadelLogin` whose `suppressPasswordToggle` is bound to a signal the spec owns, so
 * the spec can drive the prop from `true` back to unset.
 *
 * It lives outside the spec because Qwik loads a component's QRL by importing its module, and
 * re-importing a spec file would re-run that file's `describe` calls.
 *
 * @param props.suppress - The signal holding the prop's value; the spec writes `undefined` to it.
 * @returns The login widget with `suppressPasswordToggle` bound to `suppress`.
 */
export const PasswordToggleHarness = component$<{
  suppress: Signal<boolean | undefined>;
}>((props) => {
  return <ZitadelLogin project={project} suppressPasswordToggle={props.suppress.value} />;
});

/**
 * Renders a `ZitadelLogin` whose `resumeAttemptId` is bound to a signal the spec owns, so the spec
 * can drive the handle from an attempt id back to unset.
 *
 * It lives outside the spec because Qwik loads a component's QRL by importing its module, and
 * re-importing a spec file would re-run that file's `describe` calls.
 *
 * @param props.handle - The signal holding the attempt id; the spec writes `undefined` to it.
 * @returns The login widget with `resumeAttemptId` bound to `handle`.
 */
export const ResumeAttemptIdHarness = component$<{
  handle: Signal<string | undefined>;
}>((props) => {
  return <ZitadelLogin project={project} resumeAttemptId={props.handle.value} />;
});
