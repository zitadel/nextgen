# hosted example

A web application with the hosted login: the web components of Zitadel on your own page, with no OIDC client. The login page is at `/login`. The home page needs a session and greets the user.

You need a Zitadel server of the next version and a project on it. The mock server of the other examples does not work here. The login page loads the web component from a CDN.

Copy `.env.example` to `.env` and set the values. Then run this command in this folder:

```sh
make serve
```

The command builds the library and starts the application. Open `http://localhost:3000`.
