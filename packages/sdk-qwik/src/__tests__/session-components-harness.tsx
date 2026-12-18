import { component$, type NoSerialize, useSignal, useTask$ } from "@qwik.dev/core";
import { applySession } from "@zitadel/api-mock";
import { sessionStore } from "@zitadel/sdk-core/session";
import {
  NESTED_CONTENT,
  SIGNED_IN_CONTENT,
  SIGNED_OUT_CONTENT,
} from "@zitadel/client-sdk-contract/session-components";

import { ZitadelSignedIn, ZitadelSignedOut } from "../index";

const SignedInText = () => {
  return <>{SIGNED_IN_CONTENT}</>;
};

const SignedOutText = () => {
  return <>{SIGNED_OUT_CONTENT}</>;
};

/**
 * Both session components side by side, each around the content the shared cases look for, after
 * the text in `beside`.
 */
export const SessionComponentsHarness = component$((props: { beside?: string }) => {
  return (
    <>
      {props.beside}
      <table>
        <tbody>
          <ZitadelSignedIn>
            <tr>
              <td>
                <SignedInText />
                <ZitadelSignedOut>{NESTED_CONTENT}</ZitadelSignedOut>
              </td>
            </tr>
          </ZitadelSignedIn>
          <ZitadelSignedOut>
            <tr>
              <td>
                <SignedOutText />
                <ZitadelSignedIn>{NESTED_CONTENT}</ZitadelSignedIn>
              </td>
            </tr>
          </ZitadelSignedOut>
        </tbody>
      </table>
    </>
  );
});

/**
 * Both session components, each around a function that reads its content through `read`.
 */
export const SessionReadingHarness = component$(
  (props: { read: NoSerialize<(content: string) => string> }) => {
    return (
      <>
        <ZitadelSignedIn>
          {() => {
            return props.read?.(SIGNED_IN_CONTENT);
          }}
        </ZitadelSignedIn>
        <ZitadelSignedOut>
          {() => {
            return props.read?.(SIGNED_OUT_CONTENT);
          }}
        </ZitadelSignedOut>
      </>
    );
  },
);

/**
 * Signs a user in after the components before it rendered and before their visible tasks run: a
 * client render waits for this task first.
 */
const LateSignIn = component$(() => {
  useTask$(async () => {
    applySession({ project_id: "session-components", user_id: "user-1" });
    await sessionStore().refresh();
  });
  return null;
});

/**
 * A page that shows both session components, then removes them, then shows them again while the
 * session changes. Each click on its button moves to the next of the three.
 *
 * The components leave through a render of the page, as they do in an app, so Qwik runs the cleanup
 * of their visible tasks.
 */
export const SessionChangesWhileMountingHarness = component$(() => {
  const step = useSignal(0);
  return (
    <>
      <button
        type="button"
        onClick$={() => {
          step.value += 1;
        }}
      >
        next
      </button>
      {step.value === 1 ? null : (
        <>
          <ZitadelSignedIn>
            <p>{SIGNED_IN_CONTENT}</p>
          </ZitadelSignedIn>
          <ZitadelSignedOut>
            <p>{SIGNED_OUT_CONTENT}</p>
          </ZitadelSignedOut>
          {step.value === 2 ? <LateSignIn /> : null}
        </>
      )}
    </>
  );
});
