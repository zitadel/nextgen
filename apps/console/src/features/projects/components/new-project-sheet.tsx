import type { ReactNode, RefObject } from "react";

import { FormSheet, FormSheetHeader } from "@/components/form-sheet";
import { InlineCode } from "@/components/ui/inline-code";
import { SheetDescription } from "@/components/ui/sheet";

import { ProjectLifecycle } from "./project-lifecycle";
import { ProjectCreateCommand } from "./project-create-command";

/**
 * The New project drawer, opened from beside the Projects title and from the
 * project switcher (decisions log D15, D19, D27).
 *
 * A project is created from the app it signs people in to: the CLI's
 * `project create` creates it and writes its keys into the app's folder, and
 * the console holds nothing that could do the second half. So the drawer
 * hands over that command rather than a form, and under it how a project goes
 * from that command to production. What follows depends on the deployment (on
 * the hosted cloud the project is claimed next), so the drawer leaves that to
 * the steps the CLI prints.
 */
export function NewProjectSheet({
  children,
  open,
  onOpenChange,
  returnFocus,
}: {
  /** The trigger: the Projects title's `New project` button. */
  children?: ReactNode;
  /** For an opener that is no trigger, as a menu's row that closes first. */
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  /** What holds focus once it closes, for an opener that is no trigger. */
  returnFocus?: RefObject<HTMLElement | null>;
}) {
  return (
    <FormSheet trigger={children} open={open} onOpenChange={onOpenChange} returnFocus={returnFocus}>
      {() => (
        <>
          <FormSheetHeader title="New project" />
          <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-6 text-sm">
            <SheetDescription className="text-foreground">
              A project is created from the app it signs people in to. Run this in your app’s
              folder, with your app’s own URL as the origin:
            </SheetDescription>
            <ProjectCreateCommand />
            <p className="text-muted-foreground">
              It creates the project and writes its keys to your app’s folder. Run the{" "}
              <InlineCode>deploy</InlineCode> it prints next, then add the SDK for your framework.
            </p>
            <ProjectLifecycle className="mt-4 border-t border-border pt-8" />
          </div>
        </>
      )}
    </FormSheet>
  );
}
