# Actix Web web example

A Actix Web application with a PKCE login, a protected page and logout.

You need Docker, `make` and Rust. The ports 8080 and 3000 on `localhost` must be free. Run this command in this folder:

```sh
make serve
```

Open <http://localhost:3000> and follow the link to your account. The mock login server shows a form. Type a user name, for example `alice`, and leave the second field empty. The page shows the user and a button to log out. Press Ctrl+C to stop the application and the login server.

The values in the [Makefile](Makefile) work only with the mock. For a real ZITADEL, set the variables that [.env.example](.env.example) lists, and start the program with `cargo run`.
