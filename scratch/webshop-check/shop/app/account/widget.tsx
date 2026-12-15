'use client';
import dynamic from 'next/dynamic';

const ZitadelLogout = dynamic(
  async () => {
    const { ZitadelLogout: Logout, configureZitadel } = await import('@zitadel/sdk-next/components');
    const project = configureZitadel({
      projectId: process.env.NEXT_PUBLIC_ZITADEL_PROJECT_ID!,
      proxyPath: '/__nextgen',
    });
    return function ZitadelLogoutElement() {
      return <Logout project={project} theme="light" postSignOutUrl="/" />;
    };
  },
  { ssr: false },
);

export function LogoutWidget() {
  return <ZitadelLogout />;
}
