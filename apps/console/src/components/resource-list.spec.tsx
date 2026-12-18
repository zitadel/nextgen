import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { expectPinnedMenu } from "@/test/pinned-menu";

import { Table, TableBody, TableCell, TableHeader, TableRow } from "./ui/table";
import {
  RESOURCE_ROW_LINK,
  ROW_HOVER,
  ResourceHeadCell,
  ResourceIdCell,
  ResourceMenuCell,
  ResourceMenuHead,
  ResourceRow,
  ResourceScrollCard,
  RowMenu,
  opensRow,
} from "./resource-list";

/** A click as `opensRow` reads it: only the fields it inspects. */
function click(overrides: Record<string, unknown> = {}) {
  return {
    defaultPrevented: false,
    button: 0,
    metaKey: false,
    ctrlKey: false,
    shiftKey: false,
    altKey: false,
    target: document.createElement("div"),
    ...overrides,
  } as unknown as Parameters<typeof opensRow>[0];
}

describe("opensRow", () => {
  it("opens on a plain primary click", () => {
    expect(opensRow(click())).toBe(true);
  });

  it("leaves modified clicks to the link", () => {
    // The browser opens these in a new tab or window; the row navigating this
    // one as well is the bug.
    for (const modifier of ["metaKey", "ctrlKey", "shiftKey", "altKey"]) {
      expect(opensRow(click({ [modifier]: true }))).toBe(false);
    }
  });

  it("ignores non-primary buttons and handled clicks", () => {
    expect(opensRow(click({ button: 1 }))).toBe(false);
    expect(opensRow(click({ defaultPrevented: true }))).toBe(false);
  });

  it("opens when the target is not an element", () => {
    // `target` is typed `EventTarget`; anything without `closest` cannot be an
    // interactive child, so the row takes the click rather than throwing.
    expect(opensRow(click({ target: document }))).toBe(true);
    expect(opensRow(click({ target: null }))).toBe(true);
  });

  it("lets an interactive child own its own click", () => {
    for (const tag of ["a", "button", "input"]) {
      const row = document.createElement("div");
      const child = document.createElement(tag);
      row.append(child);
      expect(opensRow(click({ target: child }))).toBe(false);
    }
  });
});

describe("ResourceMenuHead", () => {
  it("keeps a wide menu column to the button's width on a phone", () => {
    render(
      <Table>
        <TableHeader>
          <TableRow>
            <ResourceMenuHead narrow="phone" />
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow>
            <ResourceMenuCell narrow="phone">menu</ResourceMenuCell>
          </TableRow>
        </TableBody>
      </Table>,
    );
    // The button and the cells' 24px either side from `sm` up; below it the
    // pinned column would cover the cells it scrolls over.
    expect(screen.getByRole("columnheader", { name: "Actions" })).toHaveClass(
      "w-[calc(var(--resource-menu,2.25rem)+3rem)]",
      "max-sm:w-[calc(var(--resource-menu,2.25rem)+1rem)]",
      "max-sm:px-2",
    );
    expect(screen.getByRole("cell")).toHaveClass("px-6", "max-sm:px-2");
  });

  it.each([false, true])("names the row-menu column for a screen reader (narrow: %s)", (narrow) => {
    // Blank on screen, but every cell under it has a header, as td-has-header asks.
    render(
      <Table>
        <TableHeader>
          <TableRow>
            <ResourceMenuHead narrow={narrow} />
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow>
            <TableCell>menu</TableCell>
          </TableRow>
        </TableBody>
      </Table>,
    );
    const head = screen.getByRole("columnheader", { name: "Actions" });
    expect(head.querySelector(".sr-only")).toHaveTextContent("Actions");
  });
});

describe("resource-list head height", () => {
  it("sizes head cells from the head variable, in muted text", () => {
    render(
      <Table>
        <TableHeader>
          <TableRow>
            <ResourceHeadCell>Name</ResourceHeadCell>
            <ResourceMenuHead />
          </TableRow>
        </TableHeader>
      </Table>,
    );
    const head = screen.getByRole("columnheader", { name: "Name" });
    expect(head).toHaveClass("h-[var(--resource-head,2.75rem)]", "text-muted-foreground");
    expect(head).not.toHaveClass("text-foreground");
    expect(screen.getByRole("columnheader", { name: "Actions" })).toHaveClass(
      "h-[var(--resource-head,2.75rem)]",
    );
  });

  it("sizes body cells from the row variable", () => {
    render(
      <Table>
        <TableBody>
          <TableRow>
            <ResourceIdCell id="user_1" name="Maya" />
          </TableRow>
        </TableBody>
      </Table>,
    );
    expect(screen.getByRole("cell")).toHaveClass("h-[var(--resource-row,3.5rem)]");
  });
});

describe("RESOURCE_ROW_LINK", () => {
  it("resource row link has no hover underline", () => {
    // jsdom loads no Tailwind stylesheet, so the utilities are the contract.
    render(
      <a href="/" className={RESOURCE_ROW_LINK}>
        Name
      </a>,
    );
    expect(screen.getByText("Name").className).not.toMatch(/underline/);
  });
});

describe("ResourceIdCell", () => {
  it("draws the id in 12px monospace, cut in the middle, with the full id to copy", () => {
    const id = "user_01M6HBZ0P9WR314G5H7YPQFJA0";
    render(
      <Table>
        <TableBody>
          <TableRow>
            <ResourceIdCell id={id} name="Maya" />
          </TableRow>
        </TableBody>
      </Table>,
    );
    const text = screen.getByTitle(id);
    expect(text).toHaveClass("font-mono", "text-xs");
    expect(text.className).not.toMatch(/text-sm/);
    // The head gives way and the tail stays whole.
    expect(screen.getByText("PQFJA0")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Copy the ID of Maya" })).toBeInTheDocument();
  });
});

function renderRow(props: Record<string, unknown> = {}) {
  render(
    <Table>
      <TableBody>
        <ResourceRow data-testid="row" {...props}>
          <TableCell>Cell</TableCell>
        </ResourceRow>
      </TableBody>
    </Table>,
  );
  return screen.getByTestId("row");
}

describe("ResourceRow", () => {
  // jsdom loads no Tailwind stylesheet, so the utility classes are the contract.
  it("row without onOpen has no hover fill", () => {
    const row = renderRow();
    expect(row.className).not.toMatch(/(^|\s)hover:bg-/);
    expect(row.className).not.toMatch(/cursor-pointer/);
  });

  it("row with onOpen carries the hover tint and a pointer", () => {
    const row = renderRow({ onOpen: () => {} });
    for (const token of ROW_HOVER.split(" ")) expect(row.className).toContain(token);
    expect(row.className).toContain("cursor-pointer");
  });

  it("the row and its menu cell read one tint, and only an opening row hovers to it", () => {
    function rendered(onOpen?: () => void) {
      const { unmount } = render(
        <Table>
          <TableBody>
            <ResourceRow data-testid="row" onOpen={onOpen}>
              <ResourceMenuCell narrow>
                <button type="button">Actions</button>
              </ResourceMenuCell>
            </ResourceRow>
          </TableBody>
        </Table>,
      );
      const row = screen.getByTestId("row");
      const cell = screen.getByRole("cell");
      const out = { row: row.className, cell: cell.className };
      unmount();
      return out;
    }
    const opens = rendered(() => {});
    const plain = rendered();
    for (const { row, cell } of [opens, plain]) {
      expect(row).toContain("[--row-tint:");
      expect(row).toContain("has-[[aria-haspopup][aria-expanded=true]]:bg-[var(--row-tint)]");
      expect(cell).toContain(
        "group-has-[[aria-haspopup][aria-expanded=true]]:bg-[var(--row-tint)]",
      );
    }
    expect(opens.row).toContain("[--row-hover:var(--row-tint)]");
    expect(plain.row).not.toContain("--row-hover");
  });

  it("a row with a colour of its own hands it to its menu cell", () => {
    render(
      <Table>
        <TableBody>
          <ResourceRow
            data-testid="row"
            onOpen={() => {}}
            className="[--row-fill:red] [--row-tint:blue] bg-[var(--row-fill)]"
          >
            <ResourceMenuCell narrow>
              <button type="button">Actions</button>
            </ResourceMenuCell>
          </ResourceRow>
        </TableBody>
      </Table>,
    );
    const row = screen.getByTestId("row").className.split(" ");
    // The row's own tint replaces the shared one, which its hover and open menu read.
    expect(row.filter((token) => token.startsWith("[--row-tint:"))).toEqual(["[--row-tint:blue]"]);
    expect(row).toContain("hover:bg-[var(--row-tint)]");
    const cell = screen.getByRole("cell").className.split(" ");
    expect(cell).toContain("bg-[var(--row-fill,var(--color-card))]");
    expect(cell).not.toContain("bg-card");
  });

  it("row without onOpen still tints for an open menu", () => {
    const row = renderRow();
    expect(row.className).toContain(
      "has-[[aria-haspopup][aria-expanded=true]]:bg-[var(--row-tint)]",
    );
  });

  it("ResourceRow carries group", () => {
    expect(renderRow().className.split(" ")).toContain("group");
  });
});

describe("RowMenu", () => {
  it("RowMenu draws the vertical ellipsis by default", () => {
    render(
      <RowMenu name="x">
        <span />
      </RowMenu>,
    );
    expect(screen.getByRole("button", { name: "Actions for x" }).querySelector("svg")).toHaveClass(
      "lucide-ellipsis-vertical",
    );
  });
});

describe("the pinned row menu", () => {
  it("pins the head and the cell, and the card reads the edges they draw from", () => {
    render(
      <ResourceScrollCard as="section" aria-label="Rows" className="extra">
        <Table>
          <TableHeader>
            <TableRow>
              <ResourceMenuHead />
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow>
              <ResourceMenuCell narrow>
                <button type="button">Actions for one</button>
              </ResourceMenuCell>
            </TableRow>
          </TableBody>
        </Table>
      </ResourceScrollCard>,
    );
    expectPinnedMenu(
      screen.getByRole("columnheader", { name: "Actions" }),
      screen.getByRole("button", { name: "Actions for one" }),
    );
    const card = screen.getByRole("region", { name: "Rows" });
    expect(card).toHaveClass("group/scroll", "extra", "overflow-x-auto");
    expect(card.querySelector("td")).toHaveClass("bg-[var(--row-fill,var(--color-card))]", "px-2");
  });
});
