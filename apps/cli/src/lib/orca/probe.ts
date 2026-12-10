import { join } from "node:path";

import { isErrno } from "@/lib/errno";
import { File, type Folder, type FolderEntry } from "@/lib/folder";

/** The failures that mean a path may not be looked at, which a probe reads as nothing there. */
const UNREADABLE: ReadonlyArray<string> = ["ELINK", "EACCES", "EPERM", "ELOOP"];

/**
 * Describes what is at a path in the user's project, for a detector or a patcher that only asks
 * whether something is there. The path is the user's own, so every link on it is followed,
 * wherever it points. A path that may not be looked at, a link loop or a link the folder refuses
 * counts as absent, never as a failure.
 *
 * @param folder - The project folder.
 * @param path - A path relative to the folder.
 * @returns What the entry is, or `undefined` when nothing is there or it may not be looked at.
 * @throws Any other failure to look.
 */
export async function probe(folder: Folder, path: string): Promise<FolderEntry | undefined> {
  try {
    return await File.of(join(folder.rootDir, path)).stat();
  } catch (error) {
    if (
      UNREADABLE.some((code) => {
        return isErrno(error, code);
      })
    ) {
      return undefined;
    }
    throw error;
  }
}
