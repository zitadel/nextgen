/**
 * Whether a sign-out target unloads the page: another origin, path or query, or no fragment at
 * all, since assigning the current URL without one reloads it. A target that differs only by its
 * fragment, such as `#/login`, stays on the same document.
 *
 * @param target - The app-supplied URL the sign-out navigates to.
 * @returns Whether navigating to the target leaves the current page.
 */
export function leavesDocument(target: string): boolean {
  const next = new URL(target, document.baseURI);
  const current = new URL(document.URL);
  return (
    next.origin !== current.origin ||
    next.pathname !== current.pathname ||
    next.search !== current.search ||
    !next.href.includes("#")
  );
}
