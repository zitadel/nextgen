import { basename, dirname } from "node:path";

import { Folder } from "@/lib/folder";

/**
 * One remembered answer, kept so a caller can tell how old it is and what it said
 * without asking again.
 */
export type CacheEntry = Readonly<{
  /**
   * When the answer was asked for, in milliseconds since the epoch. A caller
   * judges the entry's age from it.
   */
  checked_at: number;

  /**
   * What the answer was. Absent when nothing has ever been known.
   */
  version?: string | undefined;

  /**
   * Whether the asking failed, so `version` is only what was known before it.
   * A failure is remembered as well, so an offline machine does not ask again on
   * every run, and a caller can give it a shorter life than an answer.
   */
  failed?: boolean | undefined;
}>;

/**
 * How long an entry is kept, so keys for registries and dist-tags no longer in
 * use do not pile up in the file.
 */
const RETENTION_MS = 30 * 24 * 60 * 60 * 1000;

/**
 * Whether a value read from the file is an entry. The file is as much an answer
 * from outside as a network response is, so nothing in it is trusted: a `null`,
 * a scalar or an object without a timestamp, such as a key left behind by the
 * flat format an older release wrote, is not an entry.
 *
 * @param value - Anything the file held under a key.
 * @returns `true` when it is an entry.
 */
function isEntry(value: unknown): value is CacheEntry {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  return typeof (value as { checked_at?: unknown }).checked_at === "number";
}

/**
 * A small key-value cache kept in one JSON file, so an answer outlives the run
 * that asked for it. It is a class of its own, rather than a few functions in
 * its caller, so a caller takes it as a collaborator and a test hands it a
 * temporary file, or no file at all.
 */
export class Cache {
  /**
   * The file entries are kept in, or `undefined` when there is nowhere to keep
   * them.
   */
  private readonly file: string | undefined;

  /**
   * What the file held when it was first read, and every key kept since, so one
   * run reads the file once and concurrent keeps in it build on each other.
   */
  private entries: Promise<Record<string, CacheEntry>> | undefined;

  /**
   * The write in flight, so the next one waits for it.
   */
  private writing: Promise<void> = Promise.resolve();

  /**
   * @param file - Where entries are kept. Without one the cache remembers only
   * for the life of this instance.
   */
  constructor(file: string | undefined) {
    this.file = file;
  }

  /**
   * Looks an answer up. Only entries that pass {@link isEntry} are ever
   * returned, so a caller never has to guard against a corrupt file.
   *
   * @param key - What the answer is for.
   * @returns The entry, or `undefined` when there is none or it cannot be trusted.
   */
  async get(key: string): Promise<CacheEntry | undefined> {
    const entries = await this.load();
    return entries[key];
  }

  /**
   * Keeps an answer next to the others in the file. The cache is only an
   * optimisation, so a home that cannot be written costs one more question next
   * time and is never an error. Entries older than {@link RETENTION_MS}, or dated in the future, are left
   * out of the rewrite.
   *
   * The file is written to a temporary name of its own, removed again if the
   * write fails, and renamed over the real one, so a
   * run that reads while another writes sees the old file or the new one and
   * never half of either. Writes from one cache happen one after another, each
   * of the whole remembered state, so none of them loses another's key or lands
   * out of order. Two runs that write at the same moment can still lose one
   * entry, which only costs that lookup being asked again. Entries that are not
   * valid are left out of the rewrite, so keys from an older format disappear
   * the first time anything is kept.
   *
   * @param key - What the answer is for.
   * @param entry - The answer.
   */
  async set(key: string, entry: CacheEntry): Promise<void> {
    this.entries = this.retain(key, entry);
    const { file } = this;
    if (file === undefined) {
      return;
    }
    this.writing = this.persistAfter(this.writing, file);
    await this.writing;
  }

  /**
   * Writes the remembered state to the file, and never throws.
   *
   * @param file - Where entries are kept.
   */
  private async persist(file: string): Promise<void> {
    try {
      const entries = await this.load();
      const folder = await Folder.create(dirname(file));
      await folder.writeText(basename(file), `${JSON.stringify(entries)}\n`);
    } catch {
      // The cache is only an optimisation: a file that cannot be written costs one more question.
    }
  }

  /**
   * The remembered entries that are still fresh, with one more.
   *
   * @param key - What the answer is for.
   * @param entry - The answer.
   * @returns The entries by key.
   */
  private async retain(key: string, entry: CacheEntry): Promise<Record<string, CacheEntry>> {
    const entries = await this.load();
    const kept: Record<string, CacheEntry> = {};
    for (const [name, held] of Object.entries(entries)) {
      const age = Date.now() - held.checked_at;
      if (age >= 0 && age < RETENTION_MS) {
        kept[name] = held;
      }
    }
    return { ...kept, [key]: entry };
  }

  /**
   * Writes the remembered state once the write before it has finished.
   *
   * @param previous - The write in flight. It never rejects.
   * @param file - Where entries are kept.
   */
  private async persistAfter(previous: Promise<void>, file: string): Promise<void> {
    await previous;
    await this.persist(file);
  }

  /**
   * The entries, read from the file the first time and remembered after.
   *
   * @returns The entries by key, or none.
   */
  private load(): Promise<Record<string, CacheEntry>> {
    this.entries ??= this.read();
    return this.entries;
  }

  /**
   * Reads every valid entry in the file. A missing file, text that is not JSON
   * and JSON that is not an object all mean the same thing: nothing is
   * remembered. Values that are not entries are dropped.
   *
   * @returns The entries by key, or none.
   */
  private async read(): Promise<Record<string, CacheEntry>> {
    if (this.file === undefined) {
      return {};
    }
    try {
      const text = await new Folder(dirname(this.file)).readIfExists(basename(this.file));
      const parsed: unknown = JSON.parse(text ?? "");
      if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
        return {};
      }
      const entries: Record<string, CacheEntry> = {};
      for (const [key, value] of Object.entries(parsed)) {
        if (isEntry(value)) {
          entries[key] = value;
        }
      }
      return entries;
    } catch {
      return {};
    }
  }
}
