/**
 * One page of a resource list. `Load more` walks the rest, so this is a page
 * size rather than a cap on what the operator can reach (design decisions log
 * D5: a button, not pagination controls).
 */
export const LIST_PAGE_SIZE = 25;

/** The most rows the server returns in one page (`limit`), for reads that go to the end. */
export const MAX_PAGE_SIZE = 100;
