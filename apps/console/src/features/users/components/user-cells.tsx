import { Link } from "@tanstack/react-router";
import type { ReactNode } from "react";

import { AttributeFields } from "./attribute-fields";
import { SECONDARY_LINK } from "@/components/typography";
import { DocumentViewer } from "@/components/document-viewer";
import {
  RESOURCE_CELL,
  RESOURCE_CELL_LEAD,
  RESOURCE_CLAMP,
  RESOURCE_ROW_LINK,
  RESOURCE_STICKY_BODY,
  RESOURCE_STICKY_START,
  ResourceIdCell,
} from "@/components/resource-list";
import { TableCell } from "@/components/ui/table";
import { Button } from "@/components/ui/button";
import { HoverCard, HoverCardContent, HoverCardTrigger } from "@/components/ui/hover-card";
import { InlineCode } from "@/components/ui/inline-code";
import { Separator } from "@/components/ui/separator";
import {
  Popover,
  PopoverContent,
  PopoverDescription,
  PopoverHeader,
  PopoverTitle,
  PopoverTrigger,
} from "@/components/ui/popover";
import { formatDate } from "@/lib/date";
import type { UserSchema } from "@/features/schemas/model";
import type { AttributeSummary, UserRow } from "@/features/users/list";
import { cn } from "@/lib/utils";

/**
 * The User cell of a user table: the server-resolved identity (display →
 * identifier → id, ADR 058 §3a) as the link to the user, and the designated
 * identifier (x-identifier) beneath a display name. Schema-driven columns
 * cannot promise a meaningful leading value; this cell always can, so a
 * mixed-schema list still reads the identifier down one column.
 *
 * `sticky` pins it to the card's left edge while the other columns scroll
 * under it (the Users list); the header cell over it takes
 * `RESOURCE_STICKY_START` too. `card` adds the identity hover card.
 */
export function UserIdentityCell({
  user,
  sticky = false,
  card,
}: {
  user: UserRow;
  sticky?: boolean;
  card?: IdentityCardContext;
}) {
  const link = (
    <Link
      to="/users/$userId"
      params={{ userId: user.id }}
      className={cn(RESOURCE_ROW_LINK, "inline-block max-w-full align-middle")}
    >
      {user.name}
    </Link>
  );
  return (
    <TableCell
      className={cn(
        RESOURCE_CELL,
        RESOURCE_CELL_LEAD,
        RESOURCE_CLAMP,
        "text-sm",
        sticky && [RESOURCE_STICKY_START, RESOURCE_STICKY_BODY],
      )}
    >
      {card ? (
        <HoverCard openDelay={400} closeDelay={100}>
          <HoverCardTrigger asChild>{link}</HoverCardTrigger>
          <HoverCardContent
            align="start"
            className="w-90 max-w-[calc(100vw-2rem)] border-foreground/10"
          >
            <UserIdentityCard user={user} context={card} />
          </HoverCardContent>
        </HoverCard>
      ) : (
        link
      )}
      {user.secondary && (
        <span className="text-muted-foreground mt-0.5 block min-w-0 truncate text-xs">
          {user.secondary}
        </span>
      )}
    </TableCell>
  );
}

/** What the identity hover card knows about the list besides the row. */
interface IdentityCardContext {
  /** The title of the user's schema, else its id. */
  schemaTitle: string;
  /** False when the list was served without memberships (a 403 on `expand`). */
  teamsKnown: boolean;
}

/**
 * The identity hover card: what the user's schema designates (what they sign
 * in with, what the console calls them), their memberships and the team that
 * owns their lifecycle, which is not a membership (ADR 024).
 *
 * What the user signs in with is left out where it is the title already.
 *
 * Supplementary by design: a hover card opens on the link's hover and focus
 * but its content is not reachable by keyboard, and everything in it is on the
 * detail screen too.
 */
function UserIdentityCard({ user, context }: { user: UserRow; context: IdentityCardContext }) {
  const owner = user.lifecycleOwnerTeamId;
  const ownerName = owner && user.teams.find((team) => team.id === owner)?.name;
  return (
    <div className="flex flex-col gap-3 text-xs leading-4">
      <div className="-mt-0.5 flex flex-col gap-px">
        <p className="truncate">{user.name}</p>
        {user.schemaId ? (
          <Link
            to="/schemas/revisions/$revisionId"
            params={{ revisionId: user.schemaId }}
            className={cn(SECONDARY_LINK, "w-fit max-w-full truncate")}
          >
            {context.schemaTitle}
          </Link>
        ) : (
          <p className="text-muted-foreground">No user schema</p>
        )}
      </div>
      <Separator className="bg-foreground/10" />
      {user.identifier !== user.name && (
        <dl className="flex flex-col gap-0.75">
          <dt className="text-muted-foreground">Signs in with</dt>
          <dd className={user.identifier ? "truncate" : "text-muted-foreground"}>
            {user.identifier ?? "No identifier"}
          </dd>
        </dl>
      )}
      <dl className="-my-0.5 flex flex-col gap-1">
        {user.secondary && <IdentityCardRow label="Display name">{user.name}</IdentityCardRow>}
        <IdentityCardRow label="Member of" empty={user.teams.length === 0}>
          {!context.teamsKnown
            ? "Not readable with your access"
            : user.teams.length > 0
              ? user.teams
                  .map((team) =>
                    team.status && team.status !== "active"
                      ? `${team.name} (${team.status})`
                      : team.name,
                  )
                  .join(", ")
              : "No teams"}
        </IdentityCardRow>
        {owner !== undefined && (
          <IdentityCardRow label="Lifecycle owner">
            {owner === null ? "Self-owned" : (ownerName ?? <InlineCode>{owner}</InlineCode>)}
          </IdentityCardRow>
        )}
        {user.createdAt && (
          <IdentityCardRow label="Created">{formatDate(user.createdAt)}</IdentityCardRow>
        )}
      </dl>
    </div>
  );
}

/** One labelled fact of the identity card; `empty` mutes a value that is none. */
function IdentityCardRow({
  label,
  empty = false,
  children,
}: {
  label: string;
  empty?: boolean;
  children: ReactNode;
}) {
  return (
    <div className="flex gap-3">
      <dt className="text-muted-foreground w-29 shrink-0">{label}</dt>
      <dd className={cn("min-w-0 wrap-anywhere", empty && "text-muted-foreground")}>{children}</dd>
    </div>
  );
}

/** The ID cell of a user table: the shared one (`ResourceIdCell`). */
export function UserIdCell({ user }: { user: UserRow }) {
  return <ResourceIdCell id={user.id} name={user.name} />;
}

/**
 * The Attributes cell of the Users list: one muted line naming the first
 * attributes no column shows, and a count of the rest. It is a fixed 280px
 * wherever a schema has more properties than that, which is what keeps the
 * table's width bounded (D23).
 *
 * The line opens the user's whole `attributes` tree in a popover, objects and
 * arrays included, which a cell never stringifies (`toUserRow`). A row with
 * nothing left to summarise reads as an em dash, like any empty cell.
 */
export function UserAttributesCell({
  user,
  summary,
  schema,
}: {
  user: UserRow;
  summary: AttributeSummary;
  /** The user's schema document, for the Fields tab's labels and formats. */
  schema?: UserSchema;
}) {
  const empty = summary.entries.length === 0 && summary.more === 0;
  return (
    <TableCell
      className={cn(RESOURCE_CELL, "w-70", RESOURCE_CLAMP, "text-muted-foreground text-sm")}
    >
      {empty ? (
        "—"
      ) : (
        <Popover>
          <PopoverTrigger asChild>
            {/* Ghost, pulled out by its own inset so the text aligns with the
                column's other cells and only the hover fill reaches past them. */}
            <Button
              variant="ghost"
              size="sm"
              className="-mx-2 w-[calc(100%+1rem)] justify-start gap-1.5 px-2! font-normal text-muted-foreground hover:text-foreground"
            >
              <span className="sr-only">Attributes of {user.name}: </span>
              <span className="min-w-0 truncate">
                {summary.entries.map((entry) => `${entry.key}: ${entry.value}`).join(" · ")}
              </span>
              {/* Outside the truncating span, as the Team cell's `+more` is: a
                  long first value must not clip the count of the rest. */}
              {summary.more > 0 && (
                <span className="shrink-0">
                  {summary.entries.length > 0
                    ? `· +${summary.more}`
                    : `${summary.more} ${summary.more === 1 ? "attribute" : "attributes"}`}
                </span>
              )}
            </Button>
          </PopoverTrigger>
          {/* Focus lands on the popover itself, not on its first tab: an
              auto-focused tab would open with its focus ring drawn. Tab still
              walks on to View user, the tabs and Copy. */}
          <PopoverContent
            align="start"
            aria-label={`Attributes of ${user.name}`}
            tabIndex={-1}
            onOpenAutoFocus={(event) => {
              event.preventDefault();
              (event.currentTarget as HTMLElement).focus();
            }}
            className="max-h-(--radix-popover-content-available-height) w-[min(28rem,calc(100vw-2rem))] overflow-y-auto p-0"
          >
            {/* 16px inset, the same as the viewer's tab labels and Fields list. */}
            <div className="flex items-start justify-between gap-3 px-4 py-3">
              <PopoverHeader className="min-w-0">
                <PopoverTitle>Attributes</PopoverTitle>
                <PopoverDescription className="truncate text-xs">{user.name}</PopoverDescription>
              </PopoverHeader>
              <Link
                to="/users/$userId"
                params={{ userId: user.id }}
                className="shrink-0 text-sm underline-offset-2 hover:underline"
              >
                View user
              </Link>
            </div>
            <DocumentViewer
              document={user.attributes}
              noun="attributes"
              compact
              fields={
                <AttributeFields attributes={user.attributes} schema={schema} userId={user.id} />
              }
            />
          </PopoverContent>
        </Popover>
      )}
    </TableCell>
  );
}
