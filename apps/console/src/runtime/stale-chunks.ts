/**
 * Version skew after a deploy: a tab that loaded the previous console asks
 * the new server for chunks whose hashes it no longer has, and Vite reports
 * `vite:preloadError`. Reloading fetches the new index.html and its chunks.
 * One reload per minute at most, so a chunk that is missing for another
 * reason shows its error instead of reloading forever.
 */
const RELOADED_AT = "console:stale-chunk-reload";
const MIN_INTERVAL_MS = 60_000;

export function reloadOnStaleChunks(
  target: Pick<Window, "addEventListener" | "location" | "sessionStorage"> = window,
  now: () => number = Date.now,
): void {
  target.addEventListener("vite:preloadError", (event) => {
    const last = Number(target.sessionStorage.getItem(RELOADED_AT) ?? 0);
    if (now() - last < MIN_INTERVAL_MS) return;
    target.sessionStorage.setItem(RELOADED_AT, String(now()));
    event.preventDefault();
    target.location.reload();
  });
}
