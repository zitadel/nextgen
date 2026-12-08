"use client";

import dynamic from "next/dynamic";

const ZitadelLogin = dynamic(
  async () => {
    // The SDK's components entry registers the widget elements and builds the
    // project handle, so the app depends on `@zitadel/sdk-next` alone.
    const { ZitadelLogin: Login, configureZitadel } = await import("@zitadel/sdk-next/components");
    const project = configureZitadel({
      projectId: process.env.NEXT_PUBLIC_ZITADEL_PROJECT_ID ?? "proj_demo",
      proxyPath: "/__nextgen",
    });
    return function ZitadelLoginElement({ purpose }: { purpose: "login" | "invite" }) {
      // This page fixes its surface to light (see page.tsx), so declare it on
      // the widget: the element-level `theme` outranks tenant branding (the
      // dev mock pins dark), which is the documented contract for embedding
      // into a page whose colour is not negotiable.
      // `purpose=invite` is how a user-activation invitation link drives the
      // redeem step; the widget captures `#token=` from the URL itself.
      return (
        <Login project={project} theme="light" postSignInUrl="/admin" purpose={purpose} />
      );
    };
  },
  { ssr: false },
);

export function LoginWidget({ purpose = "login" }: { purpose?: "login" | "invite" }) {
  return <ZitadelLogin purpose={purpose} />;
}
