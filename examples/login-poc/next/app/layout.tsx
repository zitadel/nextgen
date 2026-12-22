import "./shop.css";

export const metadata = { title: "Shop" };

export default function Layout(props: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body>
        <main>
          <p className="shop">Shop</p>
          {props.children}
        </main>
      </body>
    </html>
  );
}
