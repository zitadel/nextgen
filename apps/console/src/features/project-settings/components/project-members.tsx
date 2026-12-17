import { ChevronDown, ChevronRight, UserCog, Users } from "lucide-react";
import { Fragment, useState } from "react";

import { RemoveMemberDialog } from "./remove-member-dialog";
import {
  RESOURCE_CELL,
  RESOURCE_CELL_MUTED,
  RESOURCE_TABLE_FIXED,
  ResourceHeadCell,
  ResourceHeaderRow,
  ResourceMenuHead,
  ResourceRow,
  RowMenu,
  ResourceMenuCell,
  ResourceScrollCard,
} from "@/components/resource-list";
import { StatusBadge } from "@/components/status-badge";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { DropdownMenuItem } from "@/components/ui/dropdown-menu";
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty";
import { Table, TableBody, TableCell, TableHeader } from "@/components/ui/table";
import {
  type Expiry,
  type RoleAssignment,
  type Member,
  type MemberRow,
  type Person,
  type RowAction,
  initials,
  toMemberRows,
} from "@/features/project-settings/members";
import { formatDate } from "@/lib/date";
import { titleCase } from "@/lib/text";

const MEMBER_CELL = `${RESOURCE_CELL} text-sm`;
/** The member cell's disclosure column, avatar and name block, 8px apart. */
const MEMBER_BLOCK = "flex min-w-0 items-center gap-2";
/**
 * The disclosure column every row keeps, so the avatars of people
 * and teams line up: 16px wide, whatever it holds.
 */
const DISCLOSURE = "flex size-4 shrink-0 items-center justify-center";
const NAME = "text-foreground truncate text-sm font-medium";
const SECONDARY = "text-muted-foreground block truncate text-xs";
/** The design's outline badge is filled with the page colour, so it reads on the card. */
const TEAM_BADGE = "bg-background";

/**
 * A project's members (#2857, root ADR 086 §6): every person and team with a
 * role on it, the role, and when it ends. A team opens to the people who hold
 * the project through it.
 *
 * The rows come from two reads (`toMemberRows`): the role assignments say what a person
 * or team holds and until when, and the members list says who holds the
 * project through a team, including the team that owns it.
 */
export function ProjectMembers({
  projectId,
  members,
  roleAssignments,
  viewerUserId,
  onChanged,
}: {
  projectId: string;
  members: Member[];
  roleAssignments: RoleAssignment[];
  /** The signed-in user, to mark their own row. */
  viewerUserId?: string;
  /** Called after access was removed, to reload the page's data. */
  onChanged: () => void;
}) {
  const rows = toMemberRows(members, roleAssignments, viewerUserId);
  const [open, setOpen] = useState<ReadonlySet<string>>(new Set());
  const toggle = (key: string) =>
    setOpen((current) => {
      const next = new Set(current);
      if (!next.delete(key)) next.add(key);
      return next;
    });

  return (
    // Labelled so the section is a landmark assistive tech can jump to. The row
    // menu stays at the card's right edge while the rest scrolls under it, so
    // it is reachable on a phone.
    <ResourceScrollCard
      as="section"
      // Keyed on which body it holds: the scroll edges are measured on the
      // table's own container, which exists only while there are rows.
      key={rows.length === 0 ? "empty" : "rows"}
      aria-label="Members"
    >
      {rows.length === 0 ? (
        // The card's empty state: 24px around the block, 16px between its
        // parts, a 16px title and a 24px glyph, and one line of guidance where
        // it fits.
        <Empty className="m-6">
          <EmptyHeader className="max-w-md gap-4">
            <EmptyMedia variant="icon" className="mb-0">
              <UserCog aria-hidden className="size-6 stroke-[1.5]" />
            </EmptyMedia>
            <EmptyTitle className="text-base leading-5">No members yet</EmptyTitle>
            <EmptyDescription className="leading-5">
              Invite a member to give them access to this project.
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <Table className={RESOURCE_TABLE_FIXED}>
          <TableHeader>
            <ResourceHeaderRow>
              <ResourceHeadCell>Member</ResourceHeadCell>
              {/* The design's 200 and 248 of 976px, so the member column keeps the rest. */}
              <ResourceHeadCell className="w-[20%]">Role</ResourceHeadCell>
              <ResourceHeadCell className="w-[25%]">Expires at</ResourceHeadCell>
              <ResourceMenuHead narrow />
            </ResourceHeaderRow>
          </TableHeader>
          <TableBody>
            {rows.map((row) => {
              const expandable = row.kind === "team" && row.members.length > 0;
              const expanded = expandable && open.has(row.key);
              return (
                <Fragment key={row.key}>
                  <ResourceRow onOpen={expandable ? () => toggle(row.key) : undefined}>
                    <TableCell className={MEMBER_CELL}>
                      {row.kind === "user" ? (
                        <PersonBlock person={row} />
                      ) : (
                        <TeamBlock
                          name={row.name}
                          owning={row.owning}
                          count={row.members.length}
                          expanded={expanded}
                          onToggle={() => toggle(row.key)}
                        />
                      )}
                    </TableCell>
                    <TableCell className={`${RESOURCE_CELL} ${NAME}`}>
                      {row.kind === "team" && row.owning && row.roles.length === 0
                        ? "By team role"
                        : row.roles.map(titleCase).join(", ")}
                    </TableCell>
                    <TableCell className={`${RESOURCE_CELL} text-foreground text-sm`}>
                      <ExpiryCell expiry={row.expiry} />
                    </TableCell>
                    <ResourceMenuCell narrow>
                      {row.action ? (
                        <RowActions
                          projectId={projectId}
                          row={row}
                          action={row.action}
                          onRemoved={onChanged}
                        />
                      ) : (
                        <NoActionNote row={row} />
                      )}
                    </ResourceMenuCell>
                  </ResourceRow>
                  {expanded &&
                    row.members.map((person) => (
                      <ResourceRow key={`${row.key}:${person.userId}`}>
                        <TableCell className={MEMBER_CELL}>
                          {/* Under its team: the avatar starts 24px past the team's. */}
                          <span className="flex min-w-0 items-center pl-6">
                            <PersonBlock person={person} self={person.userId === viewerUserId} />
                          </span>
                        </TableCell>
                        <TableCell className={`${RESOURCE_CELL_MUTED} font-medium`}>
                          Via team
                        </TableCell>
                        <TableCell className={RESOURCE_CELL} />
                        <ResourceMenuCell narrow />
                      </ResourceRow>
                    ))}
                </Fragment>
              );
            })}
          </TableBody>
        </Table>
      )}
    </ResourceScrollCard>
  );
}

/**
 * Why the viewer's own row has no menu. The owning team's row needs no note:
 * its Owner badge says why.
 */
function NoActionNote({ row }: { row: MemberRow }) {
  if (row.kind !== "user" || !row.self) return null;
  return <span className="text-muted-foreground block text-center text-xs">You</span>;
}

/** `self` marks the viewer under a team, where no note says so. */
function PersonBlock({ person, self = false }: { person: Person; self?: boolean }) {
  return (
    <span className={MEMBER_BLOCK}>
      <span aria-hidden className={DISCLOSURE} />
      <Avatar size="sm" aria-hidden>
        {/* The design's muted initials on the muted disc are 4.34:1 in light, under
            AA for 10px text, so they take the foreground. */}
        <AvatarFallback className="text-foreground">{initials(person.name)}</AvatarFallback>
      </Avatar>
      <span className="min-w-0">
        <span className={`${NAME} block`}>
          {person.name}
          {self && " (you)"}
        </span>
        {person.secondary && <span className={SECONDARY}>{person.secondary}</span>}
      </span>
    </span>
  );
}

/**
 * A team's disclosure, avatar, name and badges. The whole row toggles it too;
 * the chevron is the control a keyboard or screen reader reaches.
 */
function TeamBlock({
  name,
  owning,
  count,
  expanded,
  onToggle,
}: {
  name: string;
  owning: boolean;
  count: number;
  expanded: boolean;
  onToggle: () => void;
}) {
  const Chevron = expanded ? ChevronDown : ChevronRight;
  return (
    <span className={MEMBER_BLOCK}>
      <span className={DISCLOSURE}>
        {count > 0 && (
          // A 24px target in the 16px column.
          <Button
            variant="ghost"
            size="icon-xs"
            aria-expanded={expanded}
            aria-label={`${expanded ? "Hide" : "Show"} the members of ${name}`}
            onClick={onToggle}
          >
            <Chevron aria-hidden className="size-4 stroke-[1.5]" />
          </Button>
        )}
      </span>
      <Avatar size="sm" aria-hidden>
        <AvatarFallback>
          <Users className="size-3 stroke-[1.5]" />
        </AvatarFallback>
      </Avatar>
      <span className="min-w-0">
        <span className="flex min-w-0 items-center gap-1.5">
          <span className={`${NAME} max-w-40`} title={name}>
            {name}
          </span>
          {owning && <Badge variant="secondary">Owner</Badge>}
          <Badge variant="outline" className={TEAM_BADGE}>
            Team
          </Badge>
        </span>
        <span className={SECONDARY}>
          {count === 0 ? "No members" : `${count} ${count === 1 ? "member" : "members"}`}
        </span>
      </span>
    </span>
  );
}

function ExpiryCell({ expiry }: { expiry: Expiry }) {
  if (expiry.kind === "expired") return <StatusBadge status="expired" />;
  if (expiry.kind === "on") return formatDate(expiry.at);
  return "—";
}

/** The row's one action, as the role assignments it holds allow (`toMemberRows`). */
function RowActions({
  projectId,
  row,
  action,
  onRemoved,
}: {
  projectId: string;
  row: MemberRow;
  action: RowAction;
  onRemoved: () => void;
}) {
  const [confirming, setConfirming] = useState(false);
  return (
    <>
      <RowMenu name={row.name} contentClassName="w-36">
        <DropdownMenuItem variant="destructive" onSelect={() => setConfirming(true)}>
          {action.kind === "remove-role" ? "Remove role" : "Remove access"}
        </DropdownMenuItem>
      </RowMenu>
      <RemoveMemberDialog
        projectId={projectId}
        row={row}
        action={action}
        open={confirming}
        onOpenChange={setConfirming}
        onRemoved={onRemoved}
      />
    </>
  );
}
