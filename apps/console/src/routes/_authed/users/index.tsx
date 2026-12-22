import { createFileRoute, Link, useNavigate, useRouter } from "@tanstack/react-router";
import { Plus, User, UserRound } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { MONO_VALUE, SECONDARY_LINK } from "@/components/typography";
import { CLI, CliCommand } from "@/components/cli-hint";
import { FormError } from "@/components/form-error";
import { ResourceEmpty } from "@/components/resource-empty";
import { AddUserSheet } from "@/features/users/components/add-user-sheet";
import {
  LoadMore,
  RESOURCE_CELL,
  RESOURCE_CELL_MUTED,
  RESOURCE_STICKY_START,
  RESOURCE_CLAMP,
  RESOURCE_COLUMN,
  RESOURCE_TABLE,
  RESOURCE_TABLE_TOP,
  ResourceEmptyRow,
  ResourceHeadCell,
  ResourceHeaderRow,
  ResourceMenuHead,
  ResourceRow,
  ResourceTitle,
  ResourceMenuCell,
  ResourceScrollCard,
} from "@/components/resource-list";
import { StatusBadge } from "@/components/status-badge";
import {
  UserAttributesCell,
  UserIdCell,
  UserIdentityCell,
} from "@/features/users/components/user-cells";
import { IdText } from "@/components/id-text";
import { SearchField } from "@/components/search-field";
import { ResourceFilter } from "@/components/resource-filter";
import { usersFilters } from "@/features/users/filters";
import { clearedFilters, isFiltered, parseDateFilter } from "@/lib/resource-filter";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHeader } from "@/components/ui/table";
import { useLoadMore } from "@/hooks/use-load-more";
import { useRequiredProjectScope } from "@/features/projects/project-scope";
import { columnsForUsers, fetchUsers } from "@/features/users/api";
import {
  type ColumnGroup,
  type UsersSearch,
  attributeSummary,
  columnsBeyondIdentity,
  parseUserStatus,
  pinnedColumns,
  toUserRow,
} from "@/features/users/list";
import { Page } from "@/components/layout";
import { searchTerm } from "@/lib/search-params";
import { DOCS_URL } from "@/lib/docs";
import { cn } from "@/lib/utils";
import { useColumnPins } from "@/features/users/column-pins";
import { latestDocuments, loadUsers, useUserSearch } from "@/features/users/load";
import {
  ColumnsContextMenu,
  keepLinkMenu,
  keepLinkPress,
} from "@/features/users/components/columns-context-menu";
import { TeamCell } from "@/features/users/components/team-cell";
import { AddToTeamDialog } from "@/features/teams/components/add-member-dialog";
import { UserRowActions } from "@/features/users/components/user-row-actions";

/** The filter's earlier `Latest only` choice; the newest revision is picked by its id now. */
const LEGACY_LATEST = "latest";

/** The command the empty list names, with the two flags it refuses to run without. */
const CLI_USER_CREATE = `${CLI} user create --schema <schema> --attributes <key>=<value>`;

export const Route = createFileRoute("/_authed/users/")({
  // `User`, not `Users`: the single-person glyph. The plural two-person one
  // reads as a group.
  staticData: { view: "list", scope: "project", nav: { label: "Users", order: 2, icon: User } },
  // The filter lives in the URL, as the Teams tabs do: it is a server-side
  // filter, so it belongs to the request the loader makes, is linkable and
  // survives a reload. Only what the filter can send is kept: a revision
  // belongs to a schema, so it goes without one, and `latest`, which earlier
  // links carry, names no revision.
  validateSearch: (search: Record<string, unknown>): UsersSearch => {
    const schema = typeof search.schema === "string" && search.schema ? search.schema : undefined;
    const revision =
      schema &&
      typeof search.revision === "string" &&
      search.revision &&
      search.revision !== LEGACY_LATEST
        ? search.revision
        : undefined;
    // Every key, even unset: the router lays this over the raw search, so a
    // key left out would keep the URL's value.
    return {
      q: searchTerm(search.q),
      schema,
      revision,
      status: parseUserStatus(search.status),
      created: parseDateFilter(search.created),
    };
  },
  // The search term is left out of the deps, so a new term is not a new match:
  // past the router's pending delay a new match swaps the screen for the pending
  // state, and the field being typed in goes with it. Staying on a match does not
  // reload it, so the screen reads a term that comes after the load itself, once.
  // A first load keeps the delay.
  loaderDeps: ({ search: { q: _q, ...deps } }) => deps,
  // `location.search` is the URL's, which `validateSearch` has not been over.
  loader: ({ deps, location }) =>
    loadUsers({ ...deps, q: searchTerm((location.search as { q?: unknown }).q) }),
  component: UsersScreen,
});

/** One fetched page, with the list state it carries besides its rows. */
interface UsersPage {
  items: Record<string, unknown>[];
  nextPageToken?: string;
  columns: ColumnGroup[];
  teamsExpanded: boolean;
}

function UsersScreen() {
  const projectId = useRequiredProjectScope();
  const fromRoute = Route.useLoaderData();
  const search = Route.useSearch();
  const navigate = useNavigate({ from: Route.fullPath });
  const router = useRouter();

  const { loaded, searching, searchError } = useUserSearch(search, fromRoute);
  const searchField = useRef<HTMLInputElement>(null);
  const onSearch = useCallback(
    (q: string) =>
      void navigate({
        search: (prev) => ({ ...prev, q: q || undefined }),
        // Each pause in typing is not a place to come back to.
        replace: true,
      }),
    [navigate],
  );

  const [columns, setColumns] = useState(loaded.columns);
  const [teamsExpanded, setTeamsExpanded] = useState(loaded.teamsExpanded);
  // The user the Add to team dialog is for. It outlives the dialog's closing,
  // so the dialog stays mounted and animates out.
  const [teamCandidate, setTeamCandidate] = useState<{ id: string; name: string }>();
  const [addingToTeam, setAddingToTeam] = useState(false);
  useEffect(() => {
    setColumns(loaded.columns);
    setTeamsExpanded(loaded.teamsExpanded);
  }, [loaded]);

  const paging = useLoadMore(
    loaded,
    async (pageToken): Promise<UsersPage> => {
      const page = await fetchUsers(projectId, pageToken, teamsExpanded, loaded.filter);
      return {
        items: page.users,
        nextPageToken: page.next_page_token ?? undefined,
        // A later page can carry a schema the first page never referenced, whose
        // properties the Columns menu would otherwise not offer.
        columns: await columnsForUsers(
          projectId,
          [...users, ...page.users],
          latestDocuments(loaded.options),
        ),
        teamsExpanded: page.teamsExpanded,
      };
    },
    "Could not load more users.",
    (page) => {
      setColumns(page.columns);
      // A later page can be served without the expansion the first page carried
      // — a permission revoked mid-list — and a Member of column standing over
      // blank cells would read as "these users are on no team".
      setTeamsExpanded((current) => current && page.teamsExpanded);
    },
  );

  const users = useMemo(() => [...loaded.users, ...paging.extra], [loaded.users, paging.extra]);

  const rows = useMemo(
    () => users.map((user, index) => toUserRow(user, index, columns)),
    [users, columns],
  );
  // What the Columns menu offers, per schema: each value reads once per row, so
  // a property that only repeats what the User cell already shows is not
  // offered (under the default schema, the email; D20).
  const pickable = useMemo(
    () =>
      columns
        .map((group) => ({
          ...group,
          fields: columnsBeyondIdentity(
            group.fields,
            rows.filter((row) => row.schemaId === group.schemaId),
          ),
        }))
        .filter((group) => group.fields.length > 0),
    [columns, rows],
  );
  const [pins, togglePin] = useColumnPins(projectId);
  // Schema properties are hidden until the viewer pins them (D23); everything
  // else a row holds reads in its one bounded Attributes cell.
  const pinned = useMemo(() => pinnedColumns(pickable, pins), [pickable, pins]);
  const summaries = useMemo(
    () => rows.map((row) => ({ row, summary: attributeSummary(row, pinned) })),
    [rows, pinned],
  );
  const showAttributes = summaries.some(
    ({ summary }) => summary.entries.length > 0 || summary.more > 0,
  );
  const filters = useMemo(
    () => usersFilters({ options: loaded.options, revisions: loaded.revisions, search }),
    [loaded.options, loaded.revisions, search],
  );
  // Latched for the screen's lifetime, as on Projects: a cleared search drops
  // `?q=` before the full list is back, and the field must not unmount in
  // between. A project with no users has nothing to search.
  const [searchable, setSearchable] = useState(false);
  const filtered = isFiltered(filters, search);
  if (!searchable && (rows.length > 0 || search.q || filtered)) setSearchable(true);
  // Each row's schema, for the identity card's title and the attributes
  // popover's field labels.
  const schemas = useMemo(
    () => new Map(columns.map((group) => [group.schemaId, group])),
    [columns],
  );

  return (
    <Page width="full">
      <ResourceTitle
        filter={
          searchable && (
            <SearchField
              inputRef={searchField}
              query={search.q ?? ""}
              onSearch={onSearch}
              label="Search by identifier"
              className="grow basis-48 @3xl/title-row:max-w-48"
            />
          )
        }
        below={
          <ResourceFilter
            filters={filters}
            values={search}
            onChange={(patch) => void navigate({ search: (prev) => ({ ...prev, ...patch }) })}
          />
        }
        action={
          <AddUserSheet onCreated={() => router.invalidate()}>
            {/* Named for what it adds, as its sheet is titled and as Projects'
                and Deployments' buttons are. `px-2.5!` — `Button`'s
                `has-[>svg]:px-3` out-specifies a plain `px-2.5`. */}
            <Button className="shrink-0 gap-1.5 px-2.5!">
              <Plus aria-hidden />
              Add user
            </Button>
          </AddUserSheet>
        }
      >
        Users
      </ResourceTitle>

      {/* The pinned columns give the table no fixed width. The User column
          takes what the others leave; more columns than fit scroll the table horizontally
          rather than compressing cells. The row menu (and from 640px the User
          column) stays pinned to the card's edge while the rest scrolls under
          it, so the menu is reachable at any width. Right-clicking the table
          opens the Columns menu. */}
      <FormError message={searchError} className="mb-3" />
      {rows.length === 0 && !loaded.q && !filtered ? (
        <div className={RESOURCE_TABLE_TOP}>
          <ResourceEmpty
            icon={UserRound}
            title="No users yet"
            docsHref={`${DOCS_URL}/reference/api/users`}
          >
            Create a user using <CliCommand>{CLI_USER_CREATE}</CliCommand>
          </ResourceEmpty>
        </div>
      ) : (
        <ColumnsContextMenu groups={pickable} pins={pins} onToggle={togglePin}>
          <ResourceScrollCard
            aria-busy={searching || undefined}
            className={cn(RESOURCE_TABLE_TOP, searching && "opacity-60")}
          >
            <Table
              className={RESOURCE_TABLE}
              onContextMenu={keepLinkMenu}
              onPointerDown={keepLinkPress}
            >
              <TableHeader>
                <ResourceHeaderRow>
                  <ResourceHeadCell className={`${RESOURCE_STICKY_START} sm:min-w-70`}>
                    User
                  </ResourceHeadCell>
                  {/* The revision the user is on (#1669): the schema id, since a
                      revision is a schema of its own. It opens that schema. As wide
                      as the ID column, and cut in the middle like it. */}
                  <ResourceHeadCell className="w-50 min-w-50">Revision</ResourceHeadCell>
                  {pinned.map((column) => (
                    <ResourceHeadCell key={column.key}>{column.label}</ResourceHeadCell>
                  ))}
                  {showAttributes && <ResourceHeadCell>Attributes</ResourceHeadCell>}
                  <ResourceHeadCell className={RESOURCE_COLUMN.status}>Status</ResourceHeadCell>
                  {/* After `Status`, where the design's column order puts it.
                      Memberships, not ownership: the team that owns a user's
                      lifecycle is a different relation (ADR 024), in the User
                      cell's hover card (D23). */}
                  {teamsExpanded && <ResourceHeadCell>Member of</ResourceHeadCell>}
                  <ResourceHeadCell>ID</ResourceHeadCell>
                  <ResourceMenuHead narrow />
                </ResourceHeaderRow>
              </TableHeader>
              <TableBody>
                {rows.length === 0 ? (
                  <ResourceEmptyRow
                    colSpan={pinned.length + (showAttributes ? 1 : 0) + (teamsExpanded ? 6 : 5)}
                    action={
                      <Button
                        variant="secondary"
                        size="xs"
                        onClick={() => {
                          // This button goes with the row, so focus goes first.
                          searchField.current?.focus();
                          void navigate({
                            search: (prev) => ({
                              ...prev,
                              q: undefined,
                              ...clearedFilters(filters),
                            }),
                          });
                        }}
                      >
                        Clear filters
                      </Button>
                    }
                  >
                    {loaded.q ? "No users match this search." : "No users match this filter."}
                  </ResourceEmptyRow>
                ) : (
                  summaries.map(({ row: user, summary }) => (
                    <ResourceRow
                      key={user.id}
                      onOpen={() =>
                        void navigate({ to: "/users/$userId", params: { userId: user.id } })
                      }
                    >
                      <UserIdentityCell
                        user={user}
                        sticky
                        card={{
                          schemaTitle: schemas.get(user.schemaId)?.title ?? user.schemaId,
                          teamsKnown: teamsExpanded,
                        }}
                      />
                      <TableCell className={`${RESOURCE_CELL_MUTED} max-w-0`}>
                        {user.schemaId ? (
                          <Link
                            to="/schemas/revisions/$revisionId"
                            params={{ revisionId: user.schemaId }}
                            title={user.schemaId}
                            className={`${SECONDARY_LINK} flex min-w-0`}
                          >
                            <IdText id={user.schemaId} className={MONO_VALUE} />
                          </Link>
                        ) : (
                          "—"
                        )}
                      </TableCell>
                      {pinned.map((column) => (
                        <TableCell
                          key={column.key}
                          className={`${RESOURCE_CELL_MUTED} ${RESOURCE_CLAMP}`}
                        >
                          {user.values[column.key] ?? "—"}
                        </TableCell>
                      ))}
                      {showAttributes && (
                        <UserAttributesCell
                          user={user}
                          summary={summary}
                          schema={schemas.get(user.schemaId)?.schema}
                        />
                      )}
                      <TableCell className={RESOURCE_CELL}>
                        <StatusBadge status={user.status} />
                      </TableCell>
                      {teamsExpanded && (
                        <TableCell className={`${RESOURCE_CELL_MUTED} ${RESOURCE_CLAMP}`}>
                          <TeamCell teams={user.teams} truncated={user.teamsTruncated} />
                        </TableCell>
                      )}
                      <UserIdCell user={user} />
                      <ResourceMenuCell narrow>
                        <UserRowActions
                          userId={user.id}
                          name={user.name}
                          onAddToTeam={() => {
                            setTeamCandidate({ id: user.id, name: user.name });
                            setAddingToTeam(true);
                          }}
                          onDeleted={() => router.invalidate()}
                        />
                      </ResourceMenuCell>
                    </ResourceRow>
                  ))
                )}
              </TableBody>
            </Table>
          </ResourceScrollCard>
        </ColumnsContextMenu>
      )}
      {/* Full width and `secondary`, 24px under the table, not a centred pill. */}
      <LoadMore paging={paging} />
      {/* One dialog for the list, opened by a row's menu. */}
      {teamCandidate && (
        <AddToTeamDialog
          user={teamCandidate}
          open={addingToTeam}
          onOpenChange={setAddingToTeam}
          onAdded={() => router.invalidate()}
        />
      )}
    </Page>
  );
}
