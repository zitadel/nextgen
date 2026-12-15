import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import type { ApplicationClient } from "@/features/applications/model";

/** How many client slugs a row names before the rest fold into `+N`. */
const SHOWN = 4;

/**
 * An application's clients as its list row names them: the first four slugs,
 * then `+N` for the rest. With more than four, the row's button opens a card
 * naming every client, as the Users list's attributes do. A client has no
 * page of its own, so the names are text, not links.
 */
export function ClientList({ clients }: { clients: ApplicationClient[] }) {
  if (clients.length === 0) return <span className="text-muted-foreground">—</span>;

  const shown = clients
    .slice(0, SHOWN)
    .map((client) => client.slug)
    .join(", ");
  const rest = clients.length - SHOWN;
  if (rest <= 0) return <span className="block truncate">{shown}</span>;

  return (
    <Popover>
      <PopoverTrigger asChild>
        {/* `opensRow` leaves a button's clicks alone, so opening the card
            never opens the row. */}
        <button
          type="button"
          aria-label={`${shown} +${rest} more ${rest === 1 ? "client" : "clients"}`}
          className="flex max-w-full items-baseline gap-1 text-left"
        >
          <span className="min-w-0 truncate">{shown}</span>
          {/* Outside the truncating span: a long slug must not clip the count.
              The leading space keeps "admin +3" one phrase in the text the
              accessible name has to contain. */}
          <span className="text-muted-foreground shrink-0">{` +${rest}`}</span>
        </button>
      </PopoverTrigger>
      <PopoverContent
        align="start"
        aria-label="Clients"
        className="flex w-[min(22.5rem,calc(100vw-2rem))] flex-col gap-3"
      >
        <p className="text-xs leading-none">Clients</p>
        <div className="bg-foreground/10 h-px" />
        <ul className="flex flex-col gap-2 text-xs leading-4">
          {clients.map((client) => (
            <li key={client.slug}>{client.slug}</li>
          ))}
        </ul>
      </PopoverContent>
    </Popover>
  );
}
