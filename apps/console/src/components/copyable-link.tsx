import { Link2 } from "lucide-react";

import { ROW_COPY } from "@/components/resource-list";
import { CopyButton } from "@/components/ui/copy-button";
import { cn } from "@/lib/utils";

/** The text line both shapes share, so a pattern keeps the links' column. */
const TARGET = "flex min-w-0 items-center gap-1 rounded-sm py-1 pr-1 text-sm leading-4";

/**
 * A URL with two actions: the icon and the text are one link that opens it in
 * a new tab, and the copy beside it copies it. The link is muted at rest and
 * foreground while the pair is hovered or holds keyboard focus, which is also
 * when the copy shows; a touch screen shows the copy always.
 *
 * Without `href` the text is not a link, for a pattern that opens nothing: it
 * is a plain value in the foreground, and keeps the link's column and its copy.
 *
 * The pair is 28px tall on a 20px line, so `-my-1` keeps a row's height.
 */
export function CopyableLink({
  url,
  href = url,
}: {
  url: string;
  /** What the link opens; `null` for a value that opens nothing. */
  href?: string | null;
}) {
  return (
    <span className="group -my-1 flex max-w-full min-w-0 items-center gap-1 py-0.5 pr-1">
      {href === null ? (
        <span className={cn(TARGET, "text-foreground")}>
          <span aria-hidden className="size-4 shrink-0" />
          <span className="truncate">{url}</span>
        </span>
      ) : (
        <a
          href={href}
          target="_blank"
          rel="noreferrer"
          className={cn(
            TARGET,
            "text-muted-foreground group-hover:text-foreground group-has-[:focus-visible]:text-foreground transition-colors outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50",
          )}
        >
          <Link2 aria-hidden className="size-4 shrink-0" />
          <span className="truncate">{url}</span>
        </a>
      )}
      <CopyButton
        value={url}
        label={`Copy ${url}`}
        className={cn(ROW_COPY, "group-has-[:focus-visible]:opacity-100")}
      />
    </span>
  );
}
