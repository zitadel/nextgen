import { sessionGate } from "@zitadel/sdk-core/session";
import { defineComponent } from "vue";

import { useSession } from "../hooks/session.js";

/**
 * Shows its content only while a user is signed in, for an app's own UI.
 *
 * It reads the same session as `useSession` and takes no props. It shows nothing on the server, on the
 * edge, while hydrating, while the session is loading and when the first read failed; use
 * `useSession` to render those states. A session revoked elsewhere shows after `refresh()` or a reload.
 *
 * It is for display only and is not access control: do not put private data inside it, and protect
 * pages and data on the server.
 *
 * Do not put `ZitadelLogin` inside `ZitadelSignedOut`: a signed-in user can still need the login
 * page. Code in the content runs only while it is shown. In the React and Qwik based SDKs, pass the
 * content as a function for this, such as `{() => <p>{session?.display}</p>}`, and call no hooks in it.
 *
 * @example
 * ```html
 * <script setup lang="ts">
 * import { ZitadelSignedIn } from "@zitadel/sdk-vue";
 * </script>
 *
 * <template>
 *   <ZitadelSignedIn>
 *     <a href="/profile">Profile</a>
 *   </ZitadelSignedIn>
 * </template>
 * ```
 */
const ZitadelSignedIn = defineComponent({
  name: "ZitadelSignedIn",
  setup(_props, { slots }) {
    const { status } = useSession();
    return () => {
      const shown = sessionGate({ status: status.value }) === "signed-in";
      return shown ? slots.default?.() : null;
    };
  },
});

export default ZitadelSignedIn;
