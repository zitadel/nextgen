import type { Folder } from "@/lib/folder";
import {
  type RuntimeBackend,
  type RuntimeMetadata,
  readRuntimeMetadata,
  writeRuntimeMetadata,
} from "@/lib/server/local/runtime";
import type { ServerStore } from "./lifecycle";

/** The record type of one backend. */
type RecordOf<B extends RuntimeBackend> = Extract<RuntimeMetadata, { backend: B }>;

function isRecordOf<B extends RuntimeBackend>(
  runtime: RuntimeMetadata,
  backend: B,
): runtime is RecordOf<B> {
  return runtime.backend === backend;
}

/**
 * The directory's `.zitadel/local/runtime.json`, seen as the record of one
 * backend. A record the other backend wrote reads as nothing here: that server
 * is not this launcher's to manage, and `LocalRuntime` handles a backend switch
 * explicitly instead of by one backend mistaking the other's record for its own.
 */
export class RuntimeFileStore<B extends RuntimeBackend> implements ServerStore<RecordOf<B>> {
  private readonly folder: Folder;
  private readonly backend: B;

  /**
   * A store over the record of one backend.
   *
   * @param folder - The folder the server runs from.
   * @param backend - The backend whose record this store reads and writes.
   */
  constructor(folder: Folder, backend: B) {
    this.folder = folder;
    this.backend = backend;
  }

  async read(): Promise<RecordOf<B> | undefined> {
    const runtime = await readRuntimeMetadata(this.folder);
    if (runtime && isRecordOf(runtime, this.backend)) {
      return runtime;
    } else {
      return undefined;
    }
  }

  write(record: RecordOf<B>): Promise<void> {
    return writeRuntimeMetadata(this.folder, record);
  }
}
