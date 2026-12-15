import type { Metadata } from 'next';
import { getAuth, ZitadelProvider } from '@zitadel/sdk-next/server';
import { Suspense, type ReactNode } from 'react';
import { Header } from './components/header';

export const metadata: Metadata = { title: 'Webshop', description: 'Zitadel test shop' };

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <body style={{ fontFamily: 'system-ui, sans-serif', margin: 0 }}>
        <Suspense>
          <AuthProvider>
            <Header />
            <main style={{ maxWidth: 720, margin: '0 auto', padding: 24 }}>{children}</main>
          </AuthProvider>
        </Suspense>
      </body>
    </html>
  );
}

async function AuthProvider({ children }: { children: ReactNode }) {
  const session = await getAuth();
  return <ZitadelProvider session={session}>{children}</ZitadelProvider>;
}
