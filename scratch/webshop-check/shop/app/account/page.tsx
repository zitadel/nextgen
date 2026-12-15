import { getAuth } from '@zitadel/sdk-next/server';
import { Suspense } from 'react';
import { LogoutWidget } from './widget';

export default function AccountPage() {
  return (
    <Suspense>
      <Account />
    </Suspense>
  );
}

async function Account() {
  const session = await getAuth();
  if (!session.isAuthenticated) return <p>Not signed in</p>;
  return (
    <>
      <h1 data-testid="account-title">Your account</h1>
      <p data-testid="account-user">Signed in as {session.session.display ?? session.session.userId}</p>
      <p>No orders yet.</p>
      <LogoutWidget />
    </>
  );
}
