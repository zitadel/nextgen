import { afterEach, beforeEach, describe, expect, it } from "vitest";

import "./zl-consent.js";
import type { ZlConsent } from "./zl-consent.js";

/**
 * Markup contract for `<zl-consent>`: one labelled row for who asks, where
 * the answer goes and what for, the lines of what is asked, and a summary
 * that takes focus without being a control.
 */
describe("<zl-consent>", () => {
  let host: HTMLDivElement;

  beforeEach(() => {
    host = document.createElement("div");
    document.body.appendChild(host);
  });

  afterEach(() => {
    host.remove();
  });

  async function mount(markup: string): Promise<ZlConsent> {
    host.innerHTML = markup;
    const element = host.querySelector("zl-consent") as ZlConsent;
    await element.updateComplete;
    return element;
  }

  function rows(element: ZlConsent): [string, string][] {
    return Array.from(element.shadowRoot!.querySelectorAll(".zr-consent__row"), (row) => [
      row.querySelector("dt")!.textContent!.trim(),
      row.querySelector("dd")!.textContent!.trim().replace(/\s+/g, " "),
    ]);
  }

  it("names who asks, where the answer goes, what for and what is asked", async () => {
    const element = await mount(
      `<zl-consent
        client="Acme Reports"
        redirect-host="reports.acme.example"
        resource="https://zitadel.example/api/v1"
        scopes='["Read users","project.read"]'
        client-label="App"
        redirect-label="Returns you to"
        resource-label="Asks for access to"
        scopes-label="Permissions"
      ></zl-consent>`,
    );

    expect(rows(element).slice(0, 3)).toEqual([
      ["App", "Acme Reports"],
      ["Returns you to", "reports.acme.example"],
      ["Asks for access to", "https://zitadel.example/api/v1"],
    ]);
    expect(rows(element)[3]?.[0]).toBe("Permissions");
    const lines = element.shadowRoot!.querySelectorAll('[data-testid="zitadel-consent-scopes"] li');
    expect(Array.from(lines, (line) => line.textContent)).toEqual(["Read users", "project.read"]);
  });

  it("is a description list, so each value is announced with its label", async () => {
    const element = await mount(
      `<zl-consent client="Acme Reports" redirect-host="reports.acme.example"></zl-consent>`,
    );
    const summary = element.shadowRoot!.querySelector("dl")!;
    expect(summary.getAttribute("part")).toBe("summary");
    expect(summary.querySelectorAll("dt")).toHaveLength(3);
    expect(summary.querySelectorAll("dd")).toHaveLength(3);
  });

  it("names who vouches for a client nobody registered, and warns under where its answer goes", async () => {
    const element = await mount(
      `<zl-consent
        client="Example Code"
        document-host="client.example"
        redirect-host="127.0.0.1:51004"
        loopback-warning="This goes to a program on your device."
        document-label="Name published by"
      ></zl-consent>`,
    );

    expect(rows(element).slice(0, 2)).toEqual([
      ["App", "Example Code"],
      ["Name published by", "client.example"],
    ]);
    const warning = element.shadowRoot!.querySelector('[data-testid="zitadel-consent-loopback"]')!;
    expect(warning.textContent?.trim()).toBe("This goes to a program on your device.");
    expect(warning.getAttribute("part")).toBe("warning");
    // It is said in the row of the host it is about.
    expect(
      warning.parentElement?.querySelector('[data-testid="zitadel-consent-redirect"]')?.textContent,
    ).toBe("127.0.0.1:51004");
  });

  it("says nothing of a document or a device for a registered client", async () => {
    const element = await mount(
      `<zl-consent client="Acme Reports" redirect-host="reports.acme.example"></zl-consent>`,
    );
    expect(
      element.shadowRoot!.querySelector('[data-testid="zitadel-consent-document"]'),
    ).toBeNull();
    expect(
      element.shadowRoot!.querySelector('[data-testid="zitadel-consent-loopback"]'),
    ).toBeNull();
  });

  it("leaves the API's row out when the client names none", async () => {
    const element = await mount(
      `<zl-consent client="Acme Reports" redirect-host="reports.acme.example"></zl-consent>`,
    );
    expect(
      element.shadowRoot!.querySelector('[data-testid="zitadel-consent-resource"]'),
    ).toBeNull();
  });

  it("says so when nothing is asked beyond the sign-in", async () => {
    const element = await mount(
      `<zl-consent
        client="Acme Reports"
        redirect-host="reports.acme.example"
        scopes="[]"
        no-scopes-label="Nichts außer dich anzumelden."
      ></zl-consent>`,
    );
    expect(element.shadowRoot!.querySelector("ul")).toBeNull();
    expect(
      element.shadowRoot!.querySelector('[data-testid="zitadel-consent-scopes"]')?.textContent,
    ).toBe("Nichts außer dich anzumelden.");
  });

  it("falls back to English labels a template forgot", async () => {
    const element = await mount(
      `<zl-consent client="Acme Reports" redirect-host="reports.acme.example"></zl-consent>`,
    );
    expect(rows(element).map(([label]) => label)).toEqual(["App", "Returns you to", "Permissions"]);
    expect(rows(element).at(-1)?.[1]).toBe("Nothing beyond signing you in.");
  });

  it("reads scopes that are no list of lines as none", async () => {
    for (const scopes of ["not json", '{"a":1}', "[1,2]", '[""]']) {
      const element = await mount(
        `<zl-consent client="Acme Reports" redirect-host="reports.acme.example"></zl-consent>`,
      );
      element.setAttribute("scopes", scopes);
      await element.updateComplete;
      expect(element.scopes, scopes).toEqual([]);
    }
  });

  it("shows what the client calls itself as text", async () => {
    const element = await mount(`<zl-consent redirect-host="reports.acme.example"></zl-consent>`);
    element.client = '<img src=x onerror="alert(1)">';
    await element.updateComplete;
    expect(element.shadowRoot!.querySelector("img")).toBeNull();
    expect(
      element.shadowRoot!.querySelector('[data-testid="zitadel-consent-client"]')?.textContent,
    ).toBe('<img src=x onerror="alert(1)">');
  });

  it("takes focus on its summary, which is no tab stop", async () => {
    const element = await mount(
      `<zl-consent client="Acme Reports" redirect-host="reports.acme.example"></zl-consent>`,
    );
    const summary = element.shadowRoot!.querySelector<HTMLElement>(".zr-consent")!;
    expect(summary.getAttribute("tabindex")).toBe("-1");

    element.focus();

    expect(element.shadowRoot!.activeElement).toBe(summary);
  });
});
