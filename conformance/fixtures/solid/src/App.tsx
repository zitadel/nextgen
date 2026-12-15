// zitadel-cli: managed-file v1
import { onMount } from "solid-js";
import { ZitadelLogin, ZitadelSession, configureZitadel } from "@zitadel/sdk-solid";

const project = configureZitadel({
  projectId: import.meta.env.VITE_ZITADEL_PROJECT_ID,
  publishableKey: import.meta.env.VITE_ZITADEL_PUBLISHABLE_KEY,
  proxyPath: "/__nextgen",
});

export default function App() {
  const path = window.location.pathname;

  onMount(() => {
    if (path === "/") {
      window.location.replace("/login");
    }
  });

  if (path === "/") {
    return null;
  }
  if (path.startsWith("/profile")) {
    return (
      <div style="position:fixed;inset:0;overflow:auto;display:flex;align-items:center;justify-content:center;padding:48px;box-sizing:border-box;background:#0f0f11;color-scheme:dark">
        <ZitadelSession project={project} postSignOutUrl="/login" />
      </div>
    );
  }
  if (path.startsWith("/register")) {
    return (
      <div style="position:fixed;inset:0;overflow:auto;display:flex;align-items:center;justify-content:center;padding:48px;box-sizing:border-box;background:#0f0f11;color-scheme:dark">
        <ZitadelLogin project={project} purpose="register" postSignInUrl="/profile" />
      </div>
    );
  }
  return (
    <div style="position:fixed;inset:0;overflow:auto;display:flex;align-items:center;justify-content:center;padding:48px;box-sizing:border-box;background:#0f0f11;color-scheme:dark">
      <ZitadelLogin project={project} purpose="login" postSignInUrl="/profile" />
    </div>
  );
}
