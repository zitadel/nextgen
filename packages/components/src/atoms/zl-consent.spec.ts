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

  it("never cuts a value, since the end of a host tells one site from another", async () => {
    const element = await mount(
      `<zl-consent
        client="Acme Reports"
        document-host="trusted.example.attacker.example"
        redirect-host="trusted.example.attacker.example"
        resource="https://trusted.example.attacker.example/api/v1/mcp"
      ></zl-consent>`,
    );
    const value = (name: string) =>
      element.shadowRoot!.querySelector<HTMLElement>(`[data-testid="zitadel-consent-${name}"]`)!;

    for (const name of ["client", "document", "redirect", "resource"]) {
      // Nothing marks a value to be cut, and none needs a tooltip to be read.
      expect(value(name).className, name).toBe("");
      expect(value(name).hasAttribute("title"), name).toBe(false);
    }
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

  describe("with choices", () => {
    const choices = JSON.stringify([
      {
        name: "user.read",
        label: "View users",
        group: "user",
        group_label: "Users",
        access: "read",
        selected: true,
      },
      {
        name: "user.write",
        label: "Change users",
        group: "user",
        group_label: "Users",
        access: "change",
        selected: false,
      },
      {
        name: "user.delete",
        label: "Delete users",
        group: "user",
        group_label: "Users",
        access: "delete",
        selected: false,
      },
      {
        name: "events.read",
        label: "View the audit log",
        group: "events",
        group_label: "Audit log",
        access: "read",
        selected: true,
      },
      {
        name: "offline_access",
        label: "Stay connected",
        group: "",
        group_label: "",
        access: "offline",
        selected: true,
      },
    ]);

    async function chooser(): Promise<ZlConsent> {
      return mount(
        `<zl-consent client="Acme" redirect-host="acme.example" name="scopes" choices='${choices}' offline-hint="Untick to sign in again."></zl-consent>`,
      );
    }

    function box(element: ZlConsent, name: string): HTMLInputElement {
      return element.shadowRoot!.querySelector<HTMLInputElement>(
        `[data-testid="zitadel-consent-scope-${name}"]`,
      )!;
    }

    function part(element: ZlConsent, testid: string): HTMLElement {
      return element.shadowRoot!.querySelector<HTMLElement>(`[data-testid="${testid}"]`)!;
    }

    function section(element: ZlConsent, access: string): HTMLInputElement {
      return part(element, `zitadel-consent-access-${access}`) as HTMLInputElement;
    }

    function count(element: ZlConsent, access: string): string {
      return part(element, `zitadel-consent-count-${access}`).textContent!.trim();
    }

    function tick(input: HTMLInputElement, checked: boolean): void {
      input.checked = checked;
      input.dispatchEvent(new Event("change"));
    }

    it("sections the API's scopes by access, as native checkboxes, and keeps staying connected apart", async () => {
      const element = await chooser();
      const sections = Array.from(
        element.shadowRoot!.querySelectorAll<HTMLElement>(".zr-consent__section"),
        (group) => [
          group.dataset.access,
          element
            .shadowRoot!.querySelector(`#${group.getAttribute("aria-labelledby")}`)!
            .textContent!.trim(),
          Array.from(
            group.querySelectorAll<HTMLInputElement>(".zr-consent__choices input[type=checkbox]"),
            (input) => input.value,
          ),
        ],
      );
      expect(sections).toEqual([
        ["read", "View", ["user.read", "events.read"]],
        ["change", "Create and change", ["user.write"]],
        ["delete", "Delete", ["user.delete"]],
      ]);
      for (const group of element.shadowRoot!.querySelectorAll(".zr-consent__section")) {
        expect(group.getAttribute("role")).toBe("group");
      }
      const offline = element.shadowRoot!.querySelector(".zr-consent__offline")!;
      expect(offline.textContent).toContain("Stay connected");
      expect(offline.textContent).toContain("Untick to sign in again.");
    });

    it("starts with reading and staying connected ticked, and holds the grant as OAuth writes a scope", async () => {
      const element = await chooser();
      expect(box(element, "user.read").checked).toBe(true);
      expect(box(element, "user.write").checked).toBe(false);
      expect(box(element, "user.delete").checked).toBe(false);
      expect(element.formValue).toBe("user.read events.read offline_access");
      expect(element.grantsApiScope).toBe(true);
    });

    it("takes a tick and says so", async () => {
      const element = await chooser();
      const changes: unknown[] = [];
      element.addEventListener("zl-change", (event) => changes.push((event as CustomEvent).detail));

      tick(box(element, "user.write"), true);
      await element.updateComplete;

      expect(element.formValue).toBe("user.read user.write events.read offline_access");
      expect(changes).toEqual([
        { name: "scopes", value: "user.read user.write events.read offline_access" },
      ]);
    });

    it("grants or withdraws a whole section with its checkbox, and leaves the others as they are", async () => {
      const element = await chooser();

      tick(section(element, "change"), true);
      tick(section(element, "delete"), true);
      await element.updateComplete;
      expect(element.formValue).toBe("user.read user.write user.delete events.read offline_access");

      tick(section(element, "read"), false);
      await element.updateComplete;
      expect(element.formValue).toBe("user.write user.delete offline_access");
      expect(section(element, "read").checked).toBe(false);
      expect(section(element, "change").checked).toBe(true);
    });

    it("opens a section its checkbox grants, so every scope the one tick granted is seen", async () => {
      const element = await chooser();
      const expanded = (access: string) =>
        part(element, `zitadel-consent-toggle-${access}`).getAttribute("aria-expanded");
      expect(expanded("change")).toBe("false");

      tick(section(element, "change"), true);
      await element.updateComplete;
      expect(expanded("change")).toBe("true");
      expect(
        box(element, "user.write").closest(".zr-consent__choices")!.hasAttribute("hidden"),
      ).toBe(false);

      // Withdrawing grants nothing unseen, so it opens nothing.
      tick(section(element, "read"), false);
      await element.updateComplete;
      expect(expanded("read")).toBe("false");
    });

    it("says how much of a section is granted, and shows a part of it as mixed", async () => {
      const element = await chooser();
      expect(count(element, "read")).toBe("2 of 2");
      expect(count(element, "change")).toBe("0 of 1");
      expect(section(element, "read").checked).toBe(true);
      expect(section(element, "change").checked).toBe(false);

      tick(box(element, "events.read"), false);
      await element.updateComplete;

      expect(count(element, "read")).toBe("1 of 2");
      expect(section(element, "read").checked).toBe(false);
      expect(section(element, "read").indeterminate).toBe(true);
      // The count describes the section's checkbox, which reads it with the
      // box. It is no live region: three counts and the required line would
      // otherwise speak over each other on one tick.
      const line = part(element, "zitadel-consent-count-read");
      expect(line.hasAttribute("role")).toBe(false);
      expect(section(element, "read").getAttribute("aria-describedby")).toBe(line.id);
    });

    it("grants no API scope when only staying connected is ticked", async () => {
      const element = await chooser();
      element.formValue = "offline_access unknown.scope";
      await element.updateComplete;
      expect(element.formValue).toBe("offline_access");
      expect(element.grantsApiScope).toBe(false);
      expect(box(element, "user.read").checked).toBe(false);
    });

    it("can be allowed with nothing ticked when it offers no API scope", async () => {
      const element = await mount(
        `<zl-consent client="Acme" redirect-host="acme.example" name="scopes" choices='[{"name":"offline_access","label":"Stay connected","group":"","group_label":"","access":"offline","selected":true}]'></zl-consent>`,
      );
      element.formValue = "";
      await element.updateComplete;
      expect(element.grantsApiScope).toBe(false);
      expect(element.allowsGrant).toBe(true);
    });

    it("starts closed: a line per section, each with a button that opens its scopes", async () => {
      const element = await chooser();
      const toggle = part(element, "zitadel-consent-toggle-change");
      const panel = element.shadowRoot!.querySelector<HTMLElement>(
        `#${toggle.getAttribute("aria-controls")}`,
      )!;
      const other = element.shadowRoot!.querySelector<HTMLElement>(
        `#${part(element, "zitadel-consent-toggle-read").getAttribute("aria-controls")}`,
      )!;

      expect(toggle.getAttribute("aria-expanded")).toBe("false");
      expect(panel.hidden).toBe(true);
      // The button is named by what it does and the section it opens.
      const name = toggle
        .getAttribute("aria-labelledby")!
        .split(" ")
        .map((id) => element.shadowRoot!.querySelector(`#${id}`)!.textContent!.trim());
      expect(name).toEqual(["Show details", "Create and change"]);

      toggle.click();
      await element.updateComplete;
      expect(toggle.getAttribute("aria-expanded")).toBe("true");
      expect(panel.hidden).toBe(false);
      expect(other.hidden).toBe(true);

      toggle.click();
      await element.updateComplete;
      expect(panel.hidden).toBe(true);
    });

    it("opens every section with `open`, and closes one of them alone", async () => {
      const element = await chooser();
      element.open = true;
      await element.updateComplete;
      const panels = () =>
        Array.from(
          element.shadowRoot!.querySelectorAll<HTMLElement>(".zr-consent__choices"),
          (panel) => panel.hidden,
        );
      expect(panels()).toEqual([false, false, false]);

      part(element, "zitadel-consent-toggle-read").click();
      await element.updateComplete;
      expect(panels()).toEqual([true, false, false]);
    });

    it("says why allow waits while no API scope is ticked, as a live line that describes each section", async () => {
      const element = await chooser();
      const required = () => part(element, "zitadel-consent-required");

      expect(required().getAttribute("role")).toBe("status");
      expect(required().textContent).toBe("");

      element.formValue = "offline_access";
      await element.updateComplete;
      expect(element.allowsGrant).toBe(false);
      expect(required().textContent).toBe("Tick at least one permission to allow, or deny.");
      expect(section(element, "read").getAttribute("aria-describedby")).toBe(
        `${part(element, "zitadel-consent-count-read").id} ${required().id}`,
      );

      element.formValue = "user.read";
      await element.updateComplete;
      expect(required().textContent).toBe("");
    });

    it("opens the first section on showChoice() and puts focus on its first scope", async () => {
      const element = await chooser();
      await element.showChoice();
      expect(part(element, "zitadel-consent-toggle-read").getAttribute("aria-expanded")).toBe(
        "true",
      );
      expect(element.shadowRoot!.activeElement).toBe(box(element, "user.read"));
    });

    it("words its sections and counts as the template passes them", async () => {
      const element = await mount(
        `<zl-consent client="Acme" redirect-host="acme.example" name="scopes" choices='${choices}' view-label="Ansehen" count-label="{granted} von {requested}" details-label="Details anzeigen"></zl-consent>`,
      );
      expect(count(element, "read")).toBe("2 von 2");
      const toggle = part(element, "zitadel-consent-toggle-read");
      expect(
        toggle
          .getAttribute("aria-labelledby")!
          .split(" ")
          .map((id) => element.shadowRoot!.querySelector(`#${id}`)!.textContent!.trim()),
      ).toEqual(["Details anzeigen", "Ansehen"]);
    });

    it("gives a scope whose access it does not know a line of its own, which no section grants", async () => {
      const element = await mount(
        `<zl-consent client="Acme" redirect-host="acme.example" name="scopes" choices='[{"name":"user.write","label":"Change users","group":"user","group_label":"Users","access":"change","selected":false},{"name":"token.mint","label":"Create access tokens","group":"token","group_label":"Tokens","access":"credential","selected":false}]'></zl-consent>`,
      );
      expect(
        Array.from(
          element.shadowRoot!.querySelectorAll<HTMLInputElement>(".zr-consent__section input"),
          (input) => input.value,
        ),
      ).not.toContain("token.mint");
      const apart = element.shadowRoot!.querySelector(".zr-consent__apart")!;
      expect(apart.textContent).toContain("Create access tokens");
      expect(box(element, "token.mint").checked).toBe(false);

      tick(section(element, "change"), true);
      await element.updateComplete;
      expect(element.formValue).toBe("user.write");

      tick(box(element, "token.mint"), true);
      await element.updateComplete;
      expect(element.formValue).toBe("user.write token.mint");
    });

    it("leaves out a section nothing was asked for", async () => {
      const element = await mount(
        `<zl-consent client="Acme" redirect-host="acme.example" name="scopes" choices='[{"name":"user.write","label":"Change users","group":"user","group_label":"Users","access":"change","selected":false}]'></zl-consent>`,
      );
      expect(
        Array.from(
          element.shadowRoot!.querySelectorAll<HTMLElement>(".zr-consent__section"),
          (group) => group.dataset.access,
        ),
      ).toEqual(["change"]);
      expect(element.grantsApiScope).toBe(false);
    });
  });
});
