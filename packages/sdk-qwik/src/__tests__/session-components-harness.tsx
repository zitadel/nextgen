import { component$ } from "@qwik.dev/core";
import {
  SIGNED_IN_CONTENT,
  SIGNED_OUT_CONTENT,
} from "@zitadel/client-sdk-contract/session-components";

import { ZitadelSignedIn, ZitadelSignedOut } from "../index";

/**
 * Both session components side by side, each around the content the shared cases look for, after
 * the text in `beside`.
 */
export const SessionComponentsHarness = component$((props: { beside?: string }) => {
  return (
    <>
      {props.beside}
      <ul>
        <ZitadelSignedIn>
          <li>{SIGNED_IN_CONTENT}</li>
        </ZitadelSignedIn>
        <ZitadelSignedOut>
          <li>{SIGNED_OUT_CONTENT}</li>
        </ZitadelSignedOut>
      </ul>
    </>
  );
});
