import Link from 'next/link';
import { products } from './products';

export default function Shop() {
  return (
    <>
      <h1>Shop</h1>
      <ul style={{ listStyle: 'none', padding: 0 }}>
        {products.map((p) => (
          <li key={p.id} style={{ display: 'flex', justifyContent: 'space-between', padding: 8, borderBottom: '1px solid #eee' }}>
            <span>{p.name}</span>
            <span>CHF {p.price}</span>
          </li>
        ))}
      </ul>
      <p><Link href="/account">Check out (needs an account)</Link></p>
    </>
  );
}
