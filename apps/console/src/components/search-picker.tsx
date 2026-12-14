import { useEffect, useState } from "react";

import {
  Combobox,
  ComboboxAnchor,
  ComboboxContent,
  ComboboxPlaceholder,
  ComboboxTrigger,
  ComboboxValue,
} from "@/components/ui/combobox";
import { TYPING_PAUSE_MS, useDebounced } from "@/hooks/use-debounced";

/** A row as a picker names it. */
export interface PickerItem {
  id: string;
  name: string;
  /** A second line, such as the identifier under a display name. */
  secondary?: string;
}

/** One answer to what is typed. */
export interface PickerResult<Item> {
  items: Item[];
  /** True when the read held rows the picker leaves out. */
  leftOut: boolean;
}

/**
 * Picks one row out of a list too long to load whole: the rows are the
 * server's answer to what is typed, read again after each pause in typing.
 * `search` must keep its identity between renders, or every render reads.
 */
export function SearchPicker<Item extends PickerItem>({
  id,
  label,
  placeholder,
  searchPlaceholder,
  empty,
  search,
  selected,
  onSelect,
}: {
  id: string;
  /** The field's name, and the list's. */
  label: string;
  placeholder: string;
  searchPlaceholder: string;
  /** What the list says while it has no rows. */
  empty: { loading: string; failed: string; none: string; leftOut: (searching: boolean) => string };
  search: (typed: string) => Promise<PickerResult<Item>>;
  selected: Item | undefined;
  onSelect: (item: Item) => void;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const typed = useDebounced(query.trim(), TYPING_PAUSE_MS);
  const [found, setFound] = useState<PickerResult<Item> | "failed">();

  useEffect(() => {
    if (!open) return;
    let cancelled = false;
    search(typed).then(
      (result) => {
        if (!cancelled) setFound(result);
      },
      () => {
        if (!cancelled) setFound("failed");
      },
    );
    return () => {
      cancelled = true;
    };
  }, [open, search, typed]);

  const items = found && found !== "failed" ? found.items : [];
  let emptyLabel = empty.none;
  if (found === undefined) emptyLabel = empty.loading;
  else if (found === "failed") emptyLabel = empty.failed;
  else if (found.leftOut) emptyLabel = empty.leftOut(typed !== "");

  return (
    <Combobox open={open} onOpenChange={setOpen}>
      <ComboboxAnchor asChild>
        <ComboboxTrigger
          id={id}
          label={label}
          open={open}
          className="w-full"
          onOpen={() => setOpen(true)}
        >
          {selected ? (
            <ComboboxValue>{selected.name}</ComboboxValue>
          ) : (
            <ComboboxPlaceholder>{placeholder}</ComboboxPlaceholder>
          )}
        </ComboboxTrigger>
      </ComboboxAnchor>
      <ComboboxContent
        options={items.map((item) => ({
          value: item.id,
          label: item.name,
          description: item.secondary,
        }))}
        selected={selected ? [selected.id] : []}
        searchPlaceholder={searchPlaceholder}
        label={label}
        emptyLabel={emptyLabel}
        search={{ query, onQueryChange: setQuery }}
        onSelect={(value) => {
          const item = items.find((candidate) => candidate.id === value);
          if (item) onSelect(item);
        }}
        onClose={() => setOpen(false)}
      />
    </Combobox>
  );
}
