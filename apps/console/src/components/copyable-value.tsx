import { IdText } from "@/components/id-text";
import { ROW_COPY } from "@/components/resource-list";
import { MONO_VALUE } from "@/components/typography";
import { CopyButton } from "@/components/ui/copy-button";
import { cn } from "@/lib/utils";

/**
 * A value in a row or a cell with its copy beside it: the value truncates, the
 * copy does not. The copy shows on the value's hover and on its own
 * focus ({@link ROW_COPY}). `mono` sets it in the monospace face, as a value takes it and
 * a name does not; `id` sets an ID, cut in the middle so its tail stays
 * ({@link IdText}).
 */
export function CopyableValue({
  text,
  label,
  mono,
  id,
}: {
  text: string;
  /** The copy button's full accessible name, e.g. `Copy passkey ID`. */
  label: string;
  mono?: boolean;
  id?: boolean;
}) {
  return (
    <span className="group flex min-w-0 items-center gap-1.5 text-foreground">
      {id ? (
        <IdText id={text} title={text} className={MONO_VALUE} />
      ) : (
        <span className={cn("truncate", mono && MONO_VALUE)}>{text}</span>
      )}
      <CopyButton value={text} label={label} size="inline" className={ROW_COPY} />
    </span>
  );
}
