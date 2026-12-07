/**
 * The invitation page, whose link carries a token (root ADR 086 §3, §10). The
 * console drops the token from the address before any third-party script
 * loads; analytics and error reporting also leave the page out, so a
 * regression there cannot leak one.
 */
export const INVITATION_PAGE = /\/invitations\/accept\/?(?:[?#]|$)/;
