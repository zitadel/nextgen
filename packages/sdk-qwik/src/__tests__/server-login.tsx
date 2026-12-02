import { renderToString } from "@qwik.dev/core/server";

import { ZitadelLogin, type ZitadelLoginProps } from "../index";
import { BindResourceHarness } from "./bind-resource-harness";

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
export async function renderBind(projectId: string): Promise<string> {
  const { html } = await renderToString(<BindResourceHarness projectId={projectId} />, {
    containerTagName: "div",
  });
  return html;
}
