import { component$ } from "@qwik.dev/core";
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
