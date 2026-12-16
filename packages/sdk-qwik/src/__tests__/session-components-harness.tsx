import { component$ } from "@qwik.dev/core";
import {
  SIGNED_IN_CONTENT,
  SIGNED_OUT_CONTENT,
} from "@zitadel/client-sdk-contract/session-components";

import { ZitadelSignedIn, ZitadelSignedOut } from "../index";

/**
 * Both session components side by side, each around the content the shared cases look for, after
 * the text in `beside`.
 *
 * The Qwik components keep their content rendered under `hidden`, so the tests read what a visitor
 * is shown: the markup outside `hidden` elements.
 */
export const SessionComponentsHarness = component$((props: { beside?: string }) => {
  return (
    <>
      {props.beside}
      <ZitadelSignedIn>{SIGNED_IN_CONTENT}</ZitadelSignedIn>
      <ZitadelSignedOut>{SIGNED_OUT_CONTENT}</ZitadelSignedOut>
    </>
  );
});
