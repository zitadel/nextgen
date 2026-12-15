import { getAuth } from '@zitadel/sdk-next/server';
import { redirect } from 'next/navigation';
import { Suspense } from 'react';
import { LoginWidget } from './widget';

export default function LoginPage() {
  return (
    <Suspense>
      <SignedOutOnly />
    </Suspense>
  );
}

async function SignedOutOnly() {
  const session = await getAuth();
  if (session.isAuthenticated) redirect('/account');
  return <LoginWidget />;
}
