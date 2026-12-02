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

    function press(element: ZlConsent, preset: string): void {
      element
        .shadowRoot!.querySelector<HTMLButtonElement>(
          `[data-testid="zitadel-consent-preset-${preset}"]`,
        )!
        .click();
    }

    it("groups the API's scopes by resource, as native checkboxes, and keeps staying connected apart", async () => {
      const element = await chooser();
      const groups = Array.from(element.shadowRoot!.querySelectorAll("fieldset"), (group) => [
        group.querySelector("legend")!.textContent!.trim(),
        Array.from(
          group.querySelectorAll("input[type=checkbox]"),
          (input) => (input as HTMLInputElement).value,
        ),
      ]);
      expect(groups).toEqual([
        ["Users", ["user.read", "user.write", "user.delete"]],
        ["Audit log", ["events.read"]],
      ]);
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

      const write = box(element, "user.write");
      write.checked = true;
      write.dispatchEvent(new Event("change"));
      await element.updateComplete;

      expect(element.formValue).toBe("user.read user.write events.read offline_access");
      expect(changes).toEqual([
        { name: "scopes", value: "user.read user.write events.read offline_access" },
      ]);
    });

    it("sets every API scope with a preset, and leaves staying connected as it is", async () => {
      const element = await chooser();
      const offline = box(element, "offline_access");
      offline.checked = false;
      offline.dispatchEvent(new Event("change"));

      press(element, "all");
      await element.updateComplete;
      expect(element.formValue).toBe("user.read user.write user.delete events.read");
      expect(
        element
          .shadowRoot!.querySelector('[data-testid="zitadel-consent-preset-all"]')!
          .getAttribute("aria-pressed"),
      ).toBe("true");

      press(element, "read");
      await element.updateComplete;
      expect(element.formValue).toBe("user.read events.read");
      expect(
        element
          .shadowRoot!.querySelector('[data-testid="zitadel-consent-preset-read"]')!
          .getAttribute("aria-pressed"),
      ).toBe("true");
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

    it("starts closed: one line of what is granted, and a button that opens the choice", async () => {
      const element = await chooser();
      const change = element.shadowRoot!.querySelector<HTMLButtonElement>(
        '[data-testid="zitadel-consent-change"]',
      )!;
      const panel = element.shadowRoot!.querySelector<HTMLElement>(
        `#${change.getAttribute("aria-controls")}`,
      )!;
      const granted = () =>
        element
          .shadowRoot!.querySelector('[data-testid="zitadel-consent-granted"]')!
          .textContent!.trim();

      const groups = () =>
        [
          ...element.shadowRoot!.querySelectorAll(
            '[data-testid="zitadel-consent-granted-groups"] > div',
          ),
        ].map((line) => line.textContent!.trim());

      // Closed, it still names the groups allow reaches, by access.
      expect(granted()).toBe("Read only · Stay connected");
      expect(groups()).toEqual(["View: Users, Audit log"]);
      expect(change.getAttribute("aria-expanded")).toBe("false");
      expect(panel.hidden).toBe(true);

      change.click();
      await element.updateComplete;
      expect(element.open).toBe(true);
      expect(change.getAttribute("aria-expanded")).toBe("true");
      expect(panel.hidden).toBe(false);

      element.formValue = "user.read user.write user.delete events.read";
      await element.updateComplete;
      expect(granted()).toBe("Everything requested");
      expect(groups()).toEqual(["View: Users, Audit log", "Edit: Users", "Delete: Users"]);
      element.formValue = "user.write";
      await element.updateComplete;
      expect(granted()).toBe("1 of 4 permissions");
      expect(groups()).toEqual(["Edit: Users"]);
      element.formValue = "offline_access";
      await element.updateComplete;
      expect(granted()).toBe("No permissions · Stay connected");
      expect(groups()).toEqual([]);
    });

    it("says why allow waits while no API scope is ticked, as a live line that describes Change", async () => {
      const element = await chooser();
      const required = () =>
        element.shadowRoot!.querySelector<HTMLElement>('[data-testid="zitadel-consent-required"]')!;
      const change = element.shadowRoot!.querySelector<HTMLButtonElement>(
        '[data-testid="zitadel-consent-change"]',
      )!;
      const granted = element.shadowRoot!.querySelector<HTMLElement>(
        '[data-testid="zitadel-consent-granted"]',
      )!;
      const groups = element.shadowRoot!.querySelector<HTMLElement>(
        '[data-testid="zitadel-consent-granted-groups"]',
      )!;

      // A tick that changes the lines is announced, and they describe the
      // button a visitor passes on the way to allow.
      expect(granted.getAttribute("role")).toBe("status");
      expect(groups.getAttribute("role")).toBe("status");
      expect(required().getAttribute("role")).toBe("status");
      expect(required().textContent).toBe("");
      expect(change.getAttribute("aria-describedby")).toBe(`${granted.id} ${groups.id}`);

      element.formValue = "offline_access";
      await element.updateComplete;
      expect(element.allowsGrant).toBe(false);
      expect(required().textContent).toBe("Tick at least one permission to allow, or deny.");
      expect(change.getAttribute("aria-describedby")).toBe(
        `${granted.id} ${groups.id} ${required().id}`,
      );

      element.formValue = "user.read";
      await element.updateComplete;
      expect(required().textContent).toBe("");
    });

    it("opens on showChoice() and puts focus on the first scope", async () => {
      const element = await chooser();
      await element.showChoice();
      expect(element.open).toBe(true);
      expect(element.shadowRoot!.activeElement).toBe(
        element.shadowRoot!.querySelector('[data-testid="zitadel-consent-scope-user.read"]'),
      );
    });

    it("names a scope outside any group by its own line, and every group however many", async () => {
      const many = Array.from({ length: 17 }, (_, index) => ({
        name: `g${index}.read`,
        label: `Read g${index}`,
        group: `g${index}`,
        group_label: `Group ${index}`,
        access: "read",
        selected: true,
      }));
      const loose = {
        name: "reports",
        label: "Run reports",
        group: "",
        group_label: "",
        access: "change",
        selected: true,
      };
      const element = await mount(
        `<zl-consent client="Acme" redirect-host="acme.example" name="scopes" choices='${JSON.stringify([...many, loose])}'></zl-consent>`,
      );
      const lines = [
        ...element.shadowRoot!.querySelectorAll(
          '[data-testid="zitadel-consent-granted-groups"] > div',
        ),
      ].map((line) => line.textContent!.trim());

      expect(lines).toEqual([
        `View: ${many.map((choice) => choice.group_label).join(", ")}`,
        "Edit: Run reports",
      ]);
    });

    it("offers no read-only preset when nothing asked for reads", async () => {
      const element = await mount(
        `<zl-consent client="Acme" redirect-host="acme.example" name="scopes" choices='[{"name":"user.write","label":"Change users","group":"user","group_label":"Users","access":"change","selected":false}]'></zl-consent>`,
      );
      expect(
        element.shadowRoot!.querySelector('[data-testid="zitadel-consent-preset-read"]'),
      ).toBeNull();
      expect(element.grantsApiScope).toBe(false);
    });
  });
});
