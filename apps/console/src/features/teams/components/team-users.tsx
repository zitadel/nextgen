import { Link } from "@tanstack/react-router";
import { Box, Plus } from "lucide-react";
import { useEffect, useMemo, useState } from "react";

import {
  LoadMore,
  RESOURCE_CELL,
  RESOURCE_CELL_MUTED,
  RESOURCE_TABLE_WRAP,
  ResourceEmptyRow,
  ResourceHeadCell,
  ResourceHeaderRow,
  ResourceRow,
} from "@/components/resource-list";
import { StatusBadge } from "@/components/status-badge";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHeader } from "@/components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useRequiredProjectScope } from "@/features/projects/project-scope";
import { fetchTeamUsers, type TeamUserRelation, type TeamUsersPage } from "@/features/users/api";
import { AddUserSheet } from "@/features/users/components/add-user-sheet";
import { USER_CLAMP, UserIdCell, UserIdentityCell } from "@/features/users/components/user-cells";
import { useLoadMore } from "@/hooks/use-load-more";
import { type LifecycleOwner, toTeamUserRow } from "../model";

const RELATIONS: { value: TeamUserRelation; label: string; denied: string; empty: string }[] = [
  {
    value: "members",
    label: "Members",
    denied: "Your access does not include this team's members.",
    empty: "No members yet.",
  },
  {
    value: "owned",
    label: "Owned",
    denied: "Your access does not include the users this team owns.",
    empty: "This team owns no users.",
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
 * **Add user always makes a member.** `POST /users?team_id=` creates a
 * membership and no endpoint sets a lifecycle owner, so `onAdded` is the
 * route's cue to show the members, where the new user appears.
 *
 * Members are `active` memberships only: the `team_id` filter does not match a
 * pending invite.
 */
export function TeamUsers({
  team,
  relation,
  loaded,
  onRelationChange,
  onAdded,
}: {
  team: { id: string; name: string };
  relation: TeamUserRelation;
  /** The loader's first page of `relation`, `null` when it was refused. */
  loaded: TeamUsersPage | null;
  onRelationChange: (relation: TeamUserRelation) => void;
  /** Called after a user was added to the team. */
  onAdded: () => void | Promise<void>;
}) {
  return (
    // The switch changes the table under it, so the table is its panel, as on
    // the Teams list's status tabs. `gap-4` is the 16px from toolbar to table.
    <Tabs
      value={relation}
      onValueChange={(value) => onRelationChange(value as TeamUserRelation)}
      className="gap-4"
    >
      <div className="flex items-center justify-between gap-3">
        <TabsList aria-label="Filter the team's users">
          {RELATIONS.map(({ value, label }) => (
            // `muted`: a filter inside the page's own tabs, drawn apart from them.
            <TabsTrigger key={value} value={value} variant="muted">
              {label}
            </TabsTrigger>
          ))}
        </TabsList>
        <AddUserSheet team={team} onCreated={onAdded}>
          {/* `px-2.5!`: `Button`'s `has-[>svg]:px-3` out-specifies a plain `px-2.5`. */}
          <Button className="shrink-0 gap-1.5 px-2.5!">
            <Plus aria-hidden />
            Add user
          </Button>
        </AddUserSheet>
      </div>

      {RELATIONS.filter(({ value }) => value === relation).map(({ value, denied, empty }) => (
        <TabsContent key={value} value={value}>
          {loaded ? (
            <UsersTable team={team} relation={value} loaded={loaded} empty={empty} />
          ) : (
            <p className="text-sm text-muted-foreground">{denied}</p>
          )}
        </TabsContent>
      ))}
    </Tabs>
  );
}

/** One relation's users, paged with Load more. */
function UsersTable({
  team,
  relation,
  loaded,
  empty,
}: {
  team: { id: string; name: string };
  relation: TeamUserRelation;
  /** The loader's first page; a new one resets Load more. */
  loaded: TeamUsersPage;
  empty: string;
}) {
  const projectId = useRequiredProjectScope();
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

  return (
    <>
      <div className={RESOURCE_TABLE_WRAP}>
        <Table className="text-xs">
          <TableHeader>
            <ResourceHeaderRow>
              <ResourceHeadCell>User</ResourceHeadCell>
              <ResourceHeadCell>Status</ResourceHeadCell>
              <ResourceHeadCell>Lifecycle owner</ResourceHeadCell>
              <ResourceHeadCell>ID</ResourceHeadCell>
            </ResourceHeaderRow>
          </TableHeader>
          <TableBody>
            {rows.length === 0 ? (
              <ResourceEmptyRow colSpan={4}>{empty}</ResourceEmptyRow>
            ) : (
              rows.map((user) => (
                <ResourceRow key={user.id} className="group">
                  <UserIdentityCell user={user} />
                  <TableCell className={RESOURCE_CELL}>
                    <StatusBadge status={user.status} />
                  </TableCell>
                  <TableCell className={`${RESOURCE_CELL_MUTED} ${USER_CLAMP}`}>
                    <OwnerCell owner={user.owner} />
                  </TableCell>
                  <UserIdCell user={user} />
                </ResourceRow>
              ))
            )}
          </TableBody>
        </Table>
      </div>
      <LoadMore paging={paging} />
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
