'use client';
import Link from 'next/link';
import { useAuth } from '@zitadel/sdk-next/react';

export function Header() {
  const auth = useAuth();
  return (
    <header style={{ display: 'flex', justifyContent: 'space-between', padding: '12px 24px', borderBottom: '1px solid #ddd' }}>
      <Link href="/" style={{ fontWeight: 700 }}>Webshop</Link>
      <nav style={{ display: 'flex', gap: 16 }}>
        {auth.isAuthenticated ? (
          <Link href="/account" data-testid="account-link">My account ({auth.session.display ?? auth.session.userId})</Link>
        ) : (
          <Link href="/login" data-testid="signin-link">Sign in / Register</Link>
        )}
      </nav>
    </header>
  );
}
