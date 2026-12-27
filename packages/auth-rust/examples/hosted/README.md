# hosted

A web application with the hosted login: the web components of Zitadel on your own page, with no OIDC client. It runs on `tower` and `hyper` without a web framework. The login page is at `/login`. The home page needs a session and greets the user.

## Quick start

You need a Zitadel server of the next version and a project on it. The mock server of the other examples does not work here. The login page loads the web component from a CDN.

Copy `.env.example` to `.env` and set the values. Then run this command:

```sh
make serve
```

Open <http://localhost:3000>.
