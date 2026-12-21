import { Link, useNavigate } from "@tanstack/react-router";
import { Box, ChevronDown, Lock, Plus, UserRound } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";

import { CARD_ACTION_BUTTON } from "@/components/detail-page";
import { ResourceEmpty } from "@/components/resource-empty";
import {
  LoadMore,
  RESOURCE_CELL,
  RESOURCE_CELL_MUTED,
  RESOURCE_CLAMP,
  RESOURCE_TABLE,
  RESOURCE_TABLE_WRAP,
  ResourceHeadCell,
  ResourceHeaderRow,
  ResourceMenuCell,
  ResourceMenuHead,
  ResourceRow,
  RowMenu,
  RESOURCE_COLUMN,
} from "@/components/resource-list";
import { StatusBadge } from "@/components/status-badge";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Table, TableBody, TableCell, TableHeader } from "@/components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useRequiredProjectScope } from "@/features/projects/project-scope";
import { fetchTeamUsers, type TeamUserRelation, type TeamUsersPage } from "@/features/users/api";
import { AddUserSheet } from "@/features/users/components/add-user-sheet";
import { UserIdCell, UserIdentityCell } from "@/features/users/components/user-cells";
import { useLoadMore } from "@/hooks/use-load-more";
import { type LifecycleOwner, type TeamUserRow, toTeamUserRow } from "@/features/teams/model";
import { AddMemberDialog } from "./add-member-dialog";
import { RemoveMemberDialog } from "./remove-member-dialog";

const RELATIONS: {
  value: TeamUserRelation;
  label: string;
  denied: string;
  empty: { title: string; description: string };
}[] = [
  {
    value: "members",
    label: "Members",
    denied: "You don't have permission to view this team's members.",
    empty: {
      title: "No members yet",
      description: "Add an existing user or create a new one.",
    },
  },
  {
    value: "owned",
    label: "Owned",
    denied: "You don't have permission to view the users this team owns.",
    empty: {
      title: "No team-owned users yet",
      description: "Users you create with this team as lifecycle owner appear here.",
    },
  },
];

/**
 * A team's users in one of the two relations ADR 024 keeps apart: the
 * **members** who collaborate in the team, or the users whose lifecycle the
 * team **owns**. The switch picks the query rather than narrowing one list, so
 * the route keeps it in the URL and loads the chosen relation.
 *
 * Both views carry the Lifecycle owner column, so a member owned by another
 * team, or by nobody but themselves, reads as such, and the columns stay put
 * when the switch changes. On the owned view every row reads `This team`.
 *
 * Add user on Members adds an existing user of the project or creates one, and
 * a row's menu removes a member (#3413). On Owned it creates a user the team
 * owns, who the server makes a member too, and nothing else: no endpoint
 * changes an owner.
 *
 * Members are `active` memberships only: the `team_id` filter does not match a
 * pending invite.
 */
export function TeamUsers({
  team,
  relation,
  loaded,
  onRelationChange,
  onChanged,
}: {
  team: { id: string; name: string };
  relation: TeamUserRelation;
  /** The loader's first page of `relation`, `null` when it was refused. */
  loaded: TeamUsersPage | null;
  onRelationChange: (relation: TeamUserRelation) => void;
  /** Called after a user was added to the team or removed from it. */
  onChanged: () => void | Promise<void>;
}) {
  return (
    // The switch changes the table under it, so the table is its panel. The
    // toolbar is Project Members': line tabs, the small action on their row.
    <Tabs
      value={relation}
      onValueChange={(value) => onRelationChange(value as TeamUserRelation)}
      className="gap-3"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <TabsList variant="line" aria-label="Filter the team's users">
          {RELATIONS.map(({ value, label }) => (
            <TabsTrigger key={value} value={value}>
              {label}
            </TabsTrigger>
          ))}
        </TabsList>
        {relation === "members" ? (
          <AddMemberMenu team={team} onChanged={onChanged} />
        ) : (
          <AddUserSheet team={{ ...team, relation }} onCreated={onChanged}>
            <Button variant="outline" size="sm" className={CARD_ACTION_BUTTON}>
              <Plus aria-hidden />
              Add user
            </Button>
          </AddUserSheet>
        )}
      </div>

      {RELATIONS.filter(({ value }) => value === relation).map(({ value, denied, empty }) => (
        <TabsContent key={value} value={value}>
          {loaded ? (
            <UsersTable
              team={team}
              relation={value}
              loaded={loaded}
              empty={empty}
              onChanged={onChanged}
            />
          ) : (
            <ResourceEmpty icon={Lock} title="Access restricted">
              {denied}
            </ResourceEmpty>
          )}
        </TabsContent>
      ))}
    </Tabs>
  );
}

/**
 * Members' Add user: an existing user of the project, or a new one. The menu
 * unmounts with its items, so the dialog and the drawer are its siblings, and
 * hand focus back to its button.
 */
function AddMemberMenu({
  team,
  onChanged,
}: {
  team: { id: string; name: string };
  onChanged: () => void | Promise<void>;
}) {
  const [adding, setAdding] = useState<"existing" | "new">();
  const button = useRef<HTMLButtonElement>(null);
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button ref={button} variant="outline" size="sm" className={CARD_ACTION_BUTTON}>
            Add user
            <ChevronDown aria-hidden />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-50">
          <DropdownMenuItem onSelect={() => setAdding("existing")}>
            Add existing user
          </DropdownMenuItem>
          <DropdownMenuItem onSelect={() => setAdding("new")}>Create new user</DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      <AddMemberDialog
        team={team}
        open={adding === "existing"}
        onOpenChange={(open) => setAdding(open ? "existing" : undefined)}
        onAdded={onChanged}
        returnFocus={button}
      />
      <AddUserSheet
        team={{ ...team, relation: "members" }}
        open={adding === "new"}
        onOpenChange={(open) => setAdding(open ? "new" : undefined)}
        onCreated={onChanged}
        returnFocus={button}
      />
    </>
  );
}

/** One relation's users, paged with Load more. */
function UsersTable({
  team,
  relation,
  loaded,
  empty,
  onChanged,
}: {
  team: { id: string; name: string };
  relation: TeamUserRelation;
  /** The loader's first page; a new one resets Load more. */
  loaded: TeamUsersPage;
  empty: { title: string; description: string };
  onChanged: () => void | Promise<void>;
}) {
  const projectId = useRequiredProjectScope();
  const navigate = useNavigate();
  const [ownersExpanded, setOwnersExpanded] = useState(loaded.ownersExpanded);
  useEffect(() => setOwnersExpanded(loaded.ownersExpanded), [loaded]);

  const paging = useLoadMore(
    loaded,
    // A later page refused shows as Load more's error rather than an empty list.
    (pageToken) => fetchTeamUsers(projectId, team.id, relation, pageToken, ownersExpanded),
    "Could not load more users.",
    // A later page can be served without the expansion the first one carried;
    // the column then falls back to ids for the rest.
    (page) => setOwnersExpanded((current) => current && page.ownersExpanded),
  );

  const rows = useMemo(
    () =>
      [...loaded.items, ...paging.extra].map((user, index) => toTeamUserRow(user, index, team.id)),
    [loaded.items, paging.extra, team.id],
  );

  // A membership is what a row's menu removes, so only Members has one.
  const removable = relation === "members";

  if (rows.length === 0 && !paging.hasMore) {
    return (
      <ResourceEmpty icon={UserRound} title={empty.title}>
        {empty.description}
      </ResourceEmpty>
    );
  }

  return (
    <>
      <div className={RESOURCE_TABLE_WRAP}>
        <Table className={RESOURCE_TABLE}>
          <TableHeader>
            <ResourceHeaderRow>
              <ResourceHeadCell>User</ResourceHeadCell>
              <ResourceHeadCell className={RESOURCE_COLUMN.status}>Status</ResourceHeadCell>
              <ResourceHeadCell>Lifecycle owner</ResourceHeadCell>
              <ResourceHeadCell>ID</ResourceHeadCell>
              {removable && <ResourceMenuHead narrow />}
            </ResourceHeaderRow>
          </TableHeader>
          <TableBody>
            {rows.map((user) => (
              <ResourceRow
                key={user.id}
                onOpen={() => void navigate({ to: "/users/$userId", params: { userId: user.id } })}
              >
                <UserIdentityCell user={user} />
                <TableCell className={RESOURCE_CELL}>
                  <StatusBadge status={user.status} />
                </TableCell>
                <TableCell className={`${RESOURCE_CELL_MUTED} ${RESOURCE_CLAMP}`}>
                  <OwnerCell owner={user.owner} />
                </TableCell>
                <UserIdCell user={user} />
                {removable && (
                  <ResourceMenuCell narrow>
                    <MemberActions team={team} user={user} onRemoved={onChanged} />
                  </ResourceMenuCell>
                )}
              </ResourceRow>
            ))}
          </TableBody>
        </Table>
      </div>
      <LoadMore paging={paging} />
    </>
  );
}

/** A member row's one action. */
function MemberActions({
  team,
  user,
  onRemoved,
}: {
  team: { id: string; name: string };
  user: TeamUserRow;
  onRemoved: () => void | Promise<void>;
}) {
  const [confirming, setConfirming] = useState(false);
  return (
    <>
      <RowMenu name={user.name} contentClassName="w-36">
        <DropdownMenuItem variant="destructive" onSelect={() => setConfirming(true)}>
          Remove
        </DropdownMenuItem>
      </RowMenu>
      <RemoveMemberDialog
        team={team}
        user={user}
        open={confirming}
        onOpenChange={setConfirming}
        onRemoved={onRemoved}
      />
    </>
  );
}

/**
 * Who owns the user's lifecycle. Another team links to its page, named when
 * the expansion resolved it and shown by id when the credential could not read
 * it: the id is on every user, so the column never goes blank.
 */
function OwnerCell({ owner }: { owner: LifecycleOwner }) {
  switch (owner.kind) {
    case "self":
      return <>Self-owned</>;
    case "this":
      return <>This team</>;
    case "unknown":
      return <>—</>;
    case "other":
      return (
        <Link
          to="/teams/$teamId"
          params={{ teamId: owner.teamId }}
          className="hover:text-foreground flex items-center gap-1.5 underline-offset-2 hover:underline"
        >
          <Box aria-hidden strokeWidth={1.5} className="size-3.5 shrink-0" />
          <span className="truncate">{owner.name ?? owner.teamId}</span>
        </Link>
      );
  }
}
