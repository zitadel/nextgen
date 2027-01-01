import {
  Link,
  type LinkProps,
  useMatch,
  useMatches,
  useNavigate,
  useParams,
} from "@tanstack/react-router";
import { Box, Boxes, ChevronsUpDown, Hexagon, Plus, Slash } from "lucide-react";
import { useMemo, useRef, useState } from "react";

import { NewProjectSheet } from "@/features/projects/components/new-project-sheet";
import { AddTeamSheet } from "@/features/teams/components/add-team-sheet";
import { ProjectMark } from "@/components/project-mark";
import {
  Combobox,
  ComboboxAnchor,
  ComboboxContent,
  type ComboboxOption,
} from "@/components/ui/combobox";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

import { usePlatformAccess } from "@/features/platform/access";
import { queryActiveTeams } from "@/features/teams/api";
import { useAsync } from "@/hooks/use-async";
import { withoutTrailingSlash } from "@/lib/base-path";
import { byName, type ProjectRef } from "@/features/projects/model";
import { useMyProjects, useProjectSearch } from "@/features/projects/my-projects";
import {
  type SelectedProject,
  useProjectScope,
  useSelectedProject,
  useSelectProjectTarget,
} from "@/features/projects/project-scope";
import {
  openingList,
  readRecentProjects,
  useRememberRecentProject,
} from "@/features/projects/recent-projects";

import { PLATFORM, rootName } from "./root-name";

/**
 * The top bar's context, a path from the root down (D44): at the root, the
 * root's pill alone; in a project, the project's pill; on a team's page, a
 * slash and the team switcher after that. Someone who may act on the platform
 * (D42) has it before the project's pill, as the way up to its screens.
 *
 * Every screen above every project is the root's, Projects and Settings too,
 * and holds the root as the selection (the `_authed` guard): the bar names the
 * root there, never the project left behind, which the pill's list leads back
 * to.
 *
 * Both pills are the design system's searchable picker (`Combobox`). The
 * project's opens on a search field, matched on the server across every
 * project the person can act on, above the platform, the selected project and
 * the ones they opened recently, and, while all their projects fit on one
 * page, every other one by name. The row the pill stands for is checked. Its
 * footer opens the New project drawer. The team's lists the project's active
 * teams; its footer leads to Teams, the list of them, and adds a team, opening
 * the drawer and then the new team.
 */

/**
 * What the project pill says once the read has answered with nothing. Also the
 * fallback for a failed read, so neither case leaves a skeleton behind.
 */
const NO_PROJECTS = "No projects";

/** What the project pill says while projects exist but none is selected. */
const NO_SELECTION = "Select a project";

/** What tells the platform's row from a project's in the list. */
const PLATFORM_DESCRIPTION = "Above every project";

/** The project list's search field, label and placeholder alike. */
const FIND_PROJECT = "Find a project";

/** What the project list says when a search finds nothing. */
const NO_MATCHES = "No matching projects";

/** What it says while the search for what was typed is on its way. */
const SEARCHING = "Searching…";

/** What it says with nothing to open on: too many projects to list, none recent. */
const TYPE_TO_FIND = "Type to find a project";

/** What it says while the first page loads. */
const LOADING = "Loading projects…";

/** How many projects a search lists: as many as the first page. */
const PROJECT_RESULTS = 20;

/** Where choosing a row goes. */
type RowLink = Pick<LinkProps, "to" | "params" | "search">;

export function ContextSwitcher({
  userId,
  root = false,
}: {
  userId?: string;
  /**
   * The screen is the root's (D44): Projects, Settings, the person's profile,
   * or a screen drawn for the reserved platform project (D42). The bar names
   * the root alone then.
   */
  root?: boolean;
}) {
  // The pill shows the selected project (`?project=`, `src/features/projects/project-scope.ts`),
  // never `getConsoleProjectId()`: that is the project the console signs into —
  // the platform project on a platform deployment — which is not what anybody
  // means here unless it was selected. Never named from a search's matches,
  // which come and go as the person types; by its id until its name is read.
  // Read here, once, for the pill and for the person's recent projects: a
  // project selected anywhere — the switcher, Projects, search, a link — is the
  // one they opened last.
  const current = useSelectedProject();
  // The root is never one of the person's projects, nor is a project kept
  // selected above every project newly opened there.
  useRememberRecentProject(userId, root ? undefined : current);
  const selected = useProjectScope();
  const teamId = useParams({ strict: false, select: (params) => params.teamId });
  // The platform project, for someone who may act on it: the root is named
  // for it then, and its list offers it before the projects.
  const platform = usePlatformAccess();

  return (
    <nav aria-label="Context" className="flex min-w-0 items-center gap-2">
      {/* The platform heads a project's bar for someone who may act on it:
          the way up to its screens. Nobody else has a root to go up to. */}
      {!root && platform && (
        <>
          <PlatformCrumb platform={platform} />
          <CrumbSlash />
        </>
      )}
      <ProjectSwitcher userId={userId} current={current} root={root} platform={platform} />
      {/* The team switcher joins the bar once a team is open — the team is the
          context then, and following another team from the list switches it.
          Teams are not a standing selection the way projects are: no screen
          other than the team's own reads one. */}
      {teamId && selected && !root && (
        <>
          <CrumbSlash />
          {/* Keyed: another project's teams must not show while this one's load. */}
          <TeamSwitcher key={selected} projectId={selected} teamId={teamId} />
        </>
      )}
    </nav>
  );
}

/** The slash between two levels of the bar, as the design's navbar draws it. */
function CrumbSlash() {
  return <Slash aria-hidden className="size-3.5 shrink-0 -rotate-[20deg] text-border" />;
}

/**
 * The way up from a project to the platform, in the bar: Projects, which the
 * root opens on, holding the platform rather than the project (D44). The way
 * back is the pill's list.
 */
function PlatformCrumb({ platform }: { platform: string }) {
  const { label, Icon } = rootName(platform);
  return (
    <Link
      to="/projects"
      search={{ project: platform }}
      className={cn(TRIGGER, "text-muted-foreground hover:text-foreground")}
    >
      <Icon size={16} className="shrink-0" aria-hidden />
      <span className="min-w-0 truncate leading-5">{label}</span>
    </Link>
  );
}

/**
 * The pill and its list. At the root it names the root; in a project, the
 * project. Choosing one is a navigation, as a link would be: the selection
 * lives in the URL. The list offers the platform first, for someone who may
 * act on it; then the selected and recent projects and, past the first page,
 * no more than those, since that page is only the oldest ones; the search
 * reaches the rest. Its footer opens the New project drawer, which lives
 * outside the list: the list closes as the drawer opens.
 */
function ProjectSwitcher({
  userId,
  current,
  root,
  platform,
}: {
  userId: string | undefined;
  /** The selected project, named once it is read. */
  current: SelectedProject | undefined;
  root: boolean;
  platform: string | undefined;
}) {
  // The first page says whether there are more projects than it shows, and so
  // whether the list can open on all of them.
  const mine = useMyProjects();
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const found = useProjectSearch(query, PROJECT_RESULTS);
  const [creating, setCreating] = useState(false);
  const pill = useRef<HTMLButtonElement>(null);
  const navigate = useNavigate();
  const scopeTo = useScopeTarget();
  const selected = useProjectScope();
  // Read as the list opens, so it holds what was opened since it last did.
  const recents = useMemo(() => (open ? readRecentProjects(userId) : []), [open, userId]);

  const changeOpen = (next: boolean) => {
    setOpen(next);
    // A search starts over each time the list opens.
    if (!next) setQuery("");
  };

  const term = query.trim().toLowerCase();
  // The platform is the root, not a project: first, and found by its name
  // like the rest.
  const platformRow: ComboboxOption[] =
    platform && PLATFORM.toLowerCase().includes(term)
      ? [
          {
            value: platform,
            label: PLATFORM,
            description: PLATFORM_DESCRIPTION,
            icon: <Hexagon aria-hidden />,
          },
        ]
      : [];
  // One run of rows, as the design draws the list: no captions between them.
  let options: ComboboxOption[] = [];
  let emptyLabel = LOADING;
  if (term) {
    // Re-filtered against the live query: until the next debounced read lands,
    // the last one's answer can name projects the typing has already ruled out.
    const matches = (found?.projects ?? []).filter((project) =>
      project.name.toLowerCase().includes(term),
    );
    options = [...platformRow, ...byName(matches).map(toOption)];
    emptyLabel = found?.term.toLowerCase() === term ? NO_MATCHES : SEARCHING;
  } else if (mine) {
    const named =
      root || current?.name === undefined ? undefined : { ...current, name: current.name };
    const { recent, rest } = openingList(mine, named, recents);
    options = [...platformRow, ...recent.map(toOption), ...rest.map(toOption)];
    emptyLabel = mine.projects.length === 0 && !mine.more ? NO_PROJECTS : TYPE_TO_FIND;
  }

  const label = current && (current.name ?? current.id);
  // The row the pill stands for, which the list marks: the selection, which
  // is the platform at its root and nothing at a root without it (D44).
  const marked = selected;
  const { label: rootLabel, Icon: RootIcon } = rootName(platform);
  // What the pill shows, which its name must carry for those who say it.
  const shown = root
    ? rootLabel
    : mine === undefined
      ? undefined
      : (label ?? (mine.projects.length === 0 ? NO_PROJECTS : NO_SELECTION));

  return (
    <>
      <Combobox open={open} onOpenChange={changeOpen}>
        <ComboboxAnchor asChild>
          <button
            ref={pill}
            type="button"
            aria-label={shown === undefined ? "Switch project" : `Switch project: ${shown}`}
            className={TRIGGER}
          >
            {root ? (
              <RootIcon size={16} className="shrink-0 text-foreground" aria-hidden />
            ) : selected ? (
              <ProjectMark projectId={selected} className="size-4" />
            ) : (
              <Boxes size={16} className="shrink-0 text-foreground" aria-hidden />
            )}
            {root ? (
              <span className="min-w-0 truncate leading-5 text-foreground">{rootLabel}</span>
            ) : mine === undefined ? (
              <Skeleton className="h-4 w-24" />
            ) : label === undefined ? (
              <span className="min-w-0 truncate text-muted-foreground">{shown}</span>
            ) : (
              <span className="min-w-0 truncate leading-5 text-foreground">{label}</span>
            )}
            <ChevronsUpDown size={16} className="shrink-0 text-muted-foreground" aria-hidden />
          </button>
        </ComboboxAnchor>
        <ComboboxContent
          options={options}
          selected={marked ? [marked] : []}
          searchPlaceholder={FIND_PROJECT}
          emptyLabel={emptyLabel}
          search={{ query, onQueryChange: setQuery }}
          footer={{
            label: "New project",
            icon: <Plus aria-hidden />,
            onSelect: () => setCreating(true),
          }}
          label="Projects"
          className={LIST_WIDTH}
          onSelect={(projectId) => void navigate(scopeTo(projectId, projectId === platform))}
          onClose={() => changeOpen(false)}
        />
      </Combobox>
      <NewProjectSheet open={creating} onOpenChange={setCreating} returnFocus={pill} />
    </>
  );
}

/** Wider than a pill: a row carries a name and, under it, a host or an id. */
const LIST_WIDTH = "w-70";

/**
 * A project as the list shows it: its mark, its name, and beneath it what
 * tells it from another of the same name — its site's host, or else its id.
 */
function toOption(project: ProjectRef): ComboboxOption {
  return {
    value: project.id,
    label: project.name,
    description: project.host ?? project.id,
    describedById: project.host === undefined,
    icon: <ProjectMark projectId={project.id} />,
  };
}

/**
 * The open team and the project's active teams, searched by name or id.
 * Choosing one is a navigation, like choosing a project. One page of teams:
 * the list is a way across, and its `All teams` opens the directory, which is
 * also the way out of the team. `New team` opens the Add team drawer, which
 * lives outside the list, and then the new team.
 */
function TeamSwitcher({ projectId, teamId }: { projectId: string; teamId: string }) {
  // The open team as its page loaded it. The page's loader re-runs after a
  // rename (`router.invalidate()`), so the label follows, and the list is
  // re-read with it.
  const openTeam = useMatch({ from: "/_authed/teams/$teamId", shouldThrow: false });
  const teams = useAsync(
    () => queryActiveTeams(projectId, { limit: TEAM_PAGE }),
    [],
    [projectId, openTeam?.updatedAt],
  );
  const [open, setOpen] = useState(false);
  const [adding, setAdding] = useState(false);
  const pill = useRef<HTMLButtonElement>(null);
  const navigate = useNavigate();
  // Switching team keeps the page of the team's list (Console ADR 0005 §2),
  // and on Users the relation it shows.
  const onUsers = useMatch({ from: "/_authed/teams/$teamId/users", shouldThrow: false });
  const onSettings = useMatch({ from: "/_authed/teams/$teamId/settings", shouldThrow: false });
  const to = onSettings ? "/teams/$teamId/settings" : "/teams/$teamId/users";
  const search = onUsers?.search.relation ? { relation: onUsers.search.relation } : undefined;
  const teamLink = (id: string): RowLink => ({ to, params: { teamId: id }, search });

  const label = openTeam?.loaderData?.team.name;

  return (
    <>
      <Combobox open={open} onOpenChange={setOpen}>
        <ComboboxAnchor asChild>
          <button
            ref={pill}
            type="button"
            // The name carries what the pill shows, for those who say it.
            aria-label={label === undefined ? "Switch team" : `Switch team: ${label}`}
            className={TRIGGER}
          >
            <Box size={16} className="shrink-0 text-foreground" aria-hidden />
            {/* Loading is the teams not having answered yet, not the label
                being absent, which is also what an empty answer looks like. */}
            {teams === undefined ? (
              <Skeleton className="h-4 w-24" />
            ) : label === undefined ? (
              <span className="min-w-0 truncate text-muted-foreground">{NO_TEAMS}</span>
            ) : (
              // The innermost context in the bar, which the design sets semibold.
              <span className="min-w-0 truncate leading-none font-semibold text-foreground">
                {label}
              </span>
            )}
            <ChevronsUpDown size={16} className="shrink-0 text-muted-foreground" aria-hidden />
          </button>
        </ComboboxAnchor>
        <ComboboxContent
          options={(teams ?? []).map((team) => ({
            value: team.id,
            label: team.name,
            // By id too: two teams may share a name.
            description: team.id,
            describedById: true,
            icon: <Box aria-hidden />,
          }))}
          selected={[teamId]}
          searchPlaceholder="Find a team"
          emptyLabel={
            teams === undefined
              ? "Loading teams…"
              : teams.length === 0
                ? NO_TEAMS
                : "No matching teams"
          }
          footer={[
            {
              label: "All teams",
              onSelect: () => void navigate({ to: "/teams", search: { status: "active" } }),
            },
            { label: "New team", icon: <Plus aria-hidden />, onSelect: () => setAdding(true) },
          ]}
          label="Teams"
          className={LIST_WIDTH}
          onSelect={(id) => void navigate(teamLink(id))}
          onClose={() => setOpen(false)}
        />
      </Combobox>
      <AddTeamSheet
        open={adding}
        onOpenChange={setAdding}
        returnFocus={pill}
        onCreated={(team) => navigate({ to: "/teams/$teamId", params: { teamId: team.id } })}
      />
    </>
  );
}

/** What the team pill and its list say once the read has answered with nothing. */
const NO_TEAMS = "No teams";

/** One page of the team switcher's list. */
const TEAM_PAGE = 25;

/**
 * Where selecting a project goes. A project-scoped list stays where it is and
 * re-reads under the new project, keeping its own filters (Teams' tab and
 * search). Anything else — a detail page, whose resource belongs to the
 * previous project, or an unscoped screen such as Projects — goes where a
 * Projects row would (`useSelectProjectTarget`): the screen `?next=` names, or
 * the console's landing for that project.
 *
 * The platform is the root's (D42): a list of the root's stays too, but the
 * root has no Overview, so from anywhere else it opens Projects, the root's
 * home, with the platform selected.
 */
function useScopeTarget(): (projectId: string, toRoot: boolean) => RowLink {
  const leaf = useMatches({ select: (matches) => matches[matches.length - 1] });
  const selectTarget = useSelectProjectTarget();
  const path = leaf && withoutTrailingSlash(leaf.fullPath);
  const stays =
    leaf?.staticData.scope === "project" &&
    leaf.staticData.nav !== undefined &&
    // A team's pages are a row of its list, and the team is the previous project's.
    leaf.staticData.nav.view !== "team";
  return (projectId, toRoot) => {
    if (stays && path && !(toRoot && path === OVERVIEW_PATH)) {
      return {
        to: path,
        search: (prev: Record<string, unknown>) => ({ ...prev, project: projectId }),
      };
    }
    // `_authed` retains `?project=`, so the platform is named here or the
    // previous project would stay the selection.
    return toRoot
      ? {
          to: "/projects",
          search: (prev: Record<string, unknown>) => ({ ...prev, project: projectId }),
        }
      : selectTarget(projectId);
  };
}

/** A project's home, Overview, which the root leaves out (D42). */
const OVERVIEW_PATH = "/";

/**
 * The bar's switcher: a borderless 36px button — glyph, name, chevrons — that
 * fills only on hover or while open. Height, padding, gap, radius and the
 * hover fill are the sidebar rows' (`SidebarMenuButton`), so the bar and the
 * sidebar read as one set of controls rather than two contrasts. Capped so a
 * long name truncates rather than running the bar's width.
 */
const TRIGGER =
  "flex h-9 max-w-64 min-w-0 items-center gap-2.5 rounded-md px-3 text-sm transition-colors outline-none hover:bg-sidebar-accent hover:text-sidebar-accent-foreground focus-visible:ring-2 focus-visible:ring-sidebar-ring data-[state=open]:bg-sidebar-accent";
