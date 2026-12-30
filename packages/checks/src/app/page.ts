/// <reference lib="dom" />
/// <reference lib="dom.iterable" />

/** A page as somebody looking at it sees it. */
export interface PageView {
  /** The path, without the query. */
  path: string;
  /** The first heading that has words in it. */
  heading: string;
  /** What the page says, a line per block. */
  lines: string[];
  /** What it announces: alerts, and messages tied to a field. */
  alerts: string[];
  fields: PageField[];
  buttons: PageButton[];
  /** It says it is working, with `aria-busy`. */
  busy: boolean;
}

/** Something a page asks for. */
export interface PageField {
  /** Its place in {@link readPage}'s elements, which is also its place on the page. */
  at: number;
  /** Which form it belongs to; fields outside of any share -1. */
  form: number;
  type: string;
  name: string;
  id: string;
  label: string;
  autocomplete: string;
  required: boolean;
  readOnly: boolean;
  value: string;
  checked: boolean;
  /** The values a choice offers, without the empty one. */
  options: string[];
  minLength?: number;
  maxLength?: number;
  /** The smallest and the largest number it takes. */
  min?: number;
  max?: number;
  /** What the browser says is wrong with the value in it. */
  invalid: string;
}

/** Something a page lets somebody press. */
export interface PageButton {
  at: number;
  form: number;
  text: string;
  /** Pressing it sends its form. */
  submits: boolean;
  /** It cannot be pressed yet. */
  disabled: boolean;
  /** Where it leads, when it is a link. */
  href?: string;
}

/**
 * Read the page as a person sees it, through open shadow roots, and keep the
 * elements it names so a click lands on the one that was read.
 *
 * It runs in the browser: Playwright sends its source there, so it can use
 * nothing from outside itself.
 */
export function readPage(): { view: PageView; elements: Element[] } {
  const elements: Element[] = [];
  const forms: Element[] = [];
  const fields: PageField[] = [];
  const buttons: PageButton[] = [];
  const alerts: string[] = [];
  const lines: string[] = [""];
  let heading = "";
  let busy = false;

  const squeeze = (text: string | null | undefined) => (text ?? "").replace(/\s+/g, " ").trim();
  const rendered = (element: Element): Node[] => {
    if (element.shadowRoot) {
      return [...element.shadowRoot.childNodes];
    }
    if (element instanceof HTMLSlotElement) {
      const assigned = element.assignedNodes({ flatten: true });
      return assigned.length > 0 ? assigned : [...element.childNodes];
    }
    return [...element.childNodes];
  };
  const textOf = (node: Node): string => {
    if (node instanceof Text) {
      return node.data;
    }
    if (node instanceof HTMLImageElement) {
      return node.alt;
    }
    if (!(node instanceof Element) || node.matches("script, style, template, noscript")) {
      return "";
    }
    return rendered(node).map(textOf).join(" ");
  };
  // What a person can see and reach: a bait for bots sits off the page, is
  // clipped to a dot, or is hidden from everybody.
  const visible = (element: Element): boolean => {
    const box = element.getBoundingClientRect();
    return (
      box.width > 1 &&
      box.height > 1 &&
      box.right + scrollX > 0 &&
      box.bottom + scrollY > 0 &&
      element.checkVisibility({ opacityProperty: true, visibilityProperty: true })
    );
  };
  const named = (element: Element): string => {
    const root = element.getRootNode() as Document | ShadowRoot;
    const ids = element.getAttribute("aria-labelledby")?.split(/\s+/) ?? [];
    const labels = "labels" in element ? (element.labels as NodeListOf<Element> | null) : null;
    return (
      squeeze(element.getAttribute("aria-label")) ||
      squeeze(ids.map((id) => root.getElementById(id)?.textContent ?? "").join(" ")) ||
      squeeze([...(labels ?? [])].map(textOf).join(" "))
    );
  };
  const keep = (element: Element): number => elements.push(element) - 1;

  const field = (element: Element, form: number): void => {
    const input = element as HTMLInputElement;
    const role = element.getAttribute("role");
    const type =
      element instanceof HTMLSelectElement
        ? "select"
        : role === "checkbox" || role === "switch"
          ? "checkbox"
          : input.type || "text";
    const label = named(element);
    // A drawn checkbox keeps its real one, see-through, under the drawing.
    const reachable =
      visible(element) ||
      ((type === "checkbox" || type === "radio") &&
        [...(input.labels ?? [])].some((candidate) => visible(candidate)));
    if (
      !reachable ||
      input.disabled ||
      element.closest('[aria-hidden="true"]') ||
      ["hidden", "submit", "button", "image", "reset", "file", "range", "color"].includes(type)
    ) {
      return;
    }
    fields.push({
      at: keep(element),
      form,
      type,
      name: input.name ?? "",
      id: element.id,
      label: label || squeeze(input.placeholder),
      autocomplete: element.getAttribute("autocomplete") ?? "",
      required: input.required === true || element.getAttribute("aria-required") === "true",
      readOnly: input.readOnly === true,
      value: input.value ?? "",
      checked: input.checked === true || element.getAttribute("aria-checked") === "true",
      options:
        element instanceof HTMLSelectElement
          ? [...element.options]
              .filter((option) => !option.disabled && option.value !== "")
              .map((option) => option.value)
          : type === "radio"
            ? [input.value]
            : [],
      ...(input.minLength > 0 ? { minLength: input.minLength } : {}),
      ...(input.maxLength > 0 ? { maxLength: input.maxLength } : {}),
      ...(type === "number" && input.min ? { min: Number(input.min) } : {}),
      ...(type === "number" && input.max ? { max: Number(input.max) } : {}),
      invalid: input.validationMessage ?? "",
    });
  };

  const button = (element: Element, form: number): void => {
    const control = element as HTMLButtonElement;
    if (!visible(element)) {
      return;
    }
    const text =
      element instanceof HTMLInputElement ? element.value || element.alt : squeeze(textOf(element));
    const sends = element.matches("input, button") && /^(submit|image)$/.test(control.type);
    // A button drawn as an icon alone still sends its form.
    const words =
      text ||
      named(element) ||
      squeeze(element.getAttribute("title")) ||
      (sends && form >= 0 ? "submit" : "");
    if (words) {
      buttons.push({
        at: keep(element),
        form,
        text: words,
        submits: form >= 0 && sends,
        disabled: control.disabled === true || element.getAttribute("aria-disabled") === "true",
        ...(element instanceof HTMLAnchorElement ? { href: element.href } : {}),
      });
    }
  };

  const visit = (node: Node, form: number, aside: boolean): void => {
    if (node instanceof Text) {
      lines[lines.length - 1] += node.data;
      return;
    }
    if (!(node instanceof Element) || node.matches("script, style, template, noscript")) {
      return;
    }
    const style = getComputedStyle(node);
    if (style.display === "none") {
      return;
    }
    const breaks = !style.display.startsWith("inline") && style.display !== "contents";
    if (breaks) {
      lines.push("");
    }
    let within = form;
    if (node instanceof HTMLFormElement) {
      within = forms.push(node) - 1;
    }
    // The site's own furniture: its menu and its footer are not the login.
    const beside =
      aside ||
      node.matches("nav, [role=navigation], [role=banner], [role=contentinfo]") ||
      (node.matches("header, footer") && !node.closest("main, article, section, form, dialog"));
    if (node.getAttribute("aria-busy") === "true") {
      busy = true;
    }
    if (!heading && !beside && node.matches("h1, h2, [role=heading]") && visible(node)) {
      heading = squeeze(textOf(node));
    }
    if (node.matches("[role=alert], [role=alertdialog], [aria-live=assertive], output")) {
      const said = visible(node) ? squeeze(textOf(node)) : "";
      if (said) {
        alerts.push(said);
      }
    }
    const isField = node.matches(
      "input:not([type=submit], [type=button], [type=image], [type=reset]), select, textarea, [role=checkbox], [role=switch]",
    );
    if (isField && !beside) {
      field(node, within);
    }
    const isButton =
      !isField &&
      node.matches(
        "button, a[href], [role=button], [role=link], input[type=submit], input[type=button], input[type=image]",
      );
    if (isButton && !beside) {
      button(node, within);
    }
    if (!node.matches("select, textarea, svg")) {
      for (const child of rendered(node)) {
        // What is inside a button is that button.
        visit(child, within, beside || isButton);
      }
    }
    if (breaks) {
      lines.push("");
    }
  };
  visit(document.body, -1, false);

  return {
    view: {
      path: location.pathname,
      heading,
      lines: lines.map(squeeze).filter((line) => line !== ""),
      alerts,
      fields,
      buttons,
      busy,
    },
    elements,
  };
}
