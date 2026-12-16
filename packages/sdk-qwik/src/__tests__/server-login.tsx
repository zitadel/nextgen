import { renderToString } from "@qwik.dev/core/server";

import { ZitadelLogin, type ZitadelLoginProps } from "../index";
import { BindResourceHarness } from "./hooks/bind-resource-harness";
import { SessionComponentsHarness } from "./session-components-harness";

/**
 * Renders a login on the server as Qwik Router does and returns the HTML it
 * would send. It is loaded by {@link renderServerLogin}, in Node, never in the
 * browser.
 */
export async function renderLogin(props: ZitadelLoginProps): Promise<string> {
  const { html } = await renderToString(<ZitadelLogin {...props} />, {
    containerTagName: "div",
  });
  return html;
}

/**
 * Renders the bind harness on the server, as Qwik Router does, and returns the HTML. It is loaded
 * by {@link renderBindHarness}, in Node, never in the browser.
 */
export async function renderBind(): Promise<string> {
  const { html } = await renderToString(<BindResourceHarness />, {
    containerTagName: "div",
  });
  return html;
}

/**
 * Renders both session components on the server, as Qwik Router does, and returns the HTML. It is
 * loaded by {@link renderSessionComponents}, in Node, never in the browser.
 */
export async function renderSessionComponents(): Promise<string> {
  const { html } = await renderToString(<SessionComponentsHarness />, {
    containerTagName: "div",
  });
  return html;
}
