import type { LinkProps } from "@tanstack/react-router";
import { useState } from "react";

import { FormError } from "@/components/form-error";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Skeleton } from "@/components/ui/skeleton";
import { useAsync } from "@/hooks/use-async";
import { useLoadMore } from "@/hooks/use-load-more";
import { describeError } from "@/lib/api-error";

import { listProjectsPage } from "../my-projects";
import { type PinnedChoice, ProjectChoices } from "./project-picker";

type ProjectsPage = Awaited<ReturnType<typeof listProjectsPage>>;

/**
 * Every project the person can act on, to choose one from (D93): what the
 * project switcher's `All projects` opens, over the screen the person is on,
 * in place of a page of its own. It is Projects' read: newest first, the
 * search matched on the server, `Load more` for the rest, and `New project`.
 */
export function ProjectsDialog({
  open,
  onOpenChange,
  linkFor,
  pinned,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Where choosing a project goes. */
  linkFor: (projectId: string) => Pick<LinkProps, "to" | "params" | "search">;
  /**
   * The platform project, for someone who may act on it (D93): the list
   * leaves it out, so it is held above it, marked.
   */
  pinned?: PinnedChoice;
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[min(40rem,85vh)] flex-col gap-4 sm:max-w-md">
        <DialogHeader>
          <DialogTitle>All projects</DialogTitle>
          <DialogDescription>Choose the project to work in.</DialogDescription>
        </DialogHeader>
        {/* Mounted with the dialog, so each opening reads the list anew. */}
        {open && <Choices linkFor={linkFor} pinned={pinned} onChoose={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  );
}

function Choices({
  linkFor,
  pinned,
  onChoose,
}: {
  linkFor: (projectId: string) => Pick<LinkProps, "to" | "params" | "search">;
  pinned: PinnedChoice | undefined;
  onChoose: () => void;
}) {
  const [query, setQuery] = useState("");
  const q = query.trim() || undefined;
  const read = useAsync(
    () =>
      listProjectsPage(q).then(
        (page): { page?: ProjectsPage; error?: string } => ({ page }),
        (cause): { page?: ProjectsPage; error?: string } => ({
          error: describeError(cause, "Could not load the projects."),
        }),
      ),
    undefined,
    [q],
  );
  // The last answer stands, under the field, until the next one lands.
  const [shown, setShown] = useState<ProjectsPage>();
  if (read?.page && read.page !== shown) setShown(read.page);

  if (!shown) {
    return read?.error ? (
      <FormError message={read.error} />
    ) : (
      <div className="flex flex-col gap-2" aria-busy>
        <Skeleton className="h-9 w-full" />
        <Skeleton className="h-9 w-full" />
        <Skeleton className="h-9 w-full" />
      </div>
    );
  }
  return (
    <Loaded
      loaded={shown}
      error={read?.error}
      query={query}
      onSearch={setQuery}
      linkFor={linkFor}
      // Searched as a project is: by its name.
      pinned={pinned?.name.toLowerCase().includes(query.trim().toLowerCase()) ? pinned : undefined}
      onChoose={onChoose}
    />
  );
}

function Loaded({
  loaded,
  error,
  query,
  onSearch,
  linkFor,
  pinned,
  onChoose,
}: {
  loaded: ProjectsPage;
  error: string | undefined;
  query: string;
  onSearch: (q: string) => void;
  linkFor: (projectId: string) => Pick<LinkProps, "to" | "params" | "search">;
  pinned: PinnedChoice | undefined;
  onChoose: () => void;
}) {
  const paging = useLoadMore(
    loaded,
    async (pageToken) => {
      // The search the token was issued under.
      const page = await listProjectsPage(loaded.q, pageToken);
      return { items: page.projects, nextPageToken: page.nextPageToken };
    },
    "Could not load more projects.",
  );
  return (
    // The list scrolls, not the dialog: its heading stays in view.
    <div className="-mx-2 flex min-h-0 flex-col gap-3 overflow-y-auto px-2">
      <FormError message={error} />
      <ProjectChoices
        projects={[...loaded.projects, ...paging.extra]}
        query={query}
        searched={loaded.q}
        onSearch={onSearch}
        paging={paging}
        linkFor={linkFor}
        pinned={pinned}
        onChoose={onChoose}
      />
    </div>
  );
}
