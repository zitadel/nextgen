import { captureLoginInvitationToken } from "./invitation-token.js";

// A side-effect module, imported with `<zitadel-login>`: modules run in import
// order, so the invitation token leaves the address bar before the flow starts
// and before a host script that reports the page URL can read the fragment.
// Guard the whole side effect: default args on the helper read `window`, and
// Node SSR imports of `@zitadel/components` must not throw.
if (typeof window !== "undefined") {
  captureLoginInvitationToken();

  // A link opened in a tab that already shows the invite login page changes only
  // the fragment, which loads no new document. The token is taken out of the
  // address the same way, and the page starts over to redeem the new one.
  window.addEventListener("hashchange", () => {
    if (captureLoginInvitationToken(window.location, window.history, { reloadFollows: true })) {
      window.location.reload();
    }
  });
}
