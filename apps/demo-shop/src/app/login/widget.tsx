"use client";

import dynamic from "next/dynamic";

/**
 * Zitadel's sign-in widget, through Shop's same-origin proxy. `recovery`
 * starts the project's password reset flow instead of sign-in; when it is
 * done the browser goes back to `/signin`.
 */
const ZitadelLogin = dynamic(
  async () => {
    const { ZitadelLogin: Login, configureZitadel } = await import("@zitadel/sdk-next/components");
    const project = configureZitadel({
      projectId: process.env.NEXT_PUBLIC_ZITADEL_PROJECT_ID ?? "proj_demo",
      proxyPath: "/__nextgen",
    });
    return function ZitadelLoginElement({ recovery }: { recovery: boolean }) {
      return recovery ? (
        <Login project={project} theme="light" purpose="recovery" postSignInUrl="/signin" />
      ) : (
        <Login project={project} theme="light" postSignInUrl="/orders" />
      );
    };
  },
  { ssr: false },
);

export function LoginWidget({ recovery = false }: { recovery?: boolean }) {
  return <ZitadelLogin recovery={recovery} />;
}
