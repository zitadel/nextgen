# Web components

In the hosted mode, the ZITADEL login component runs on your own page and the library proxies its calls under `/__nextgen`. Set `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`, map `ZitadelServletFilter` to `/*` and serve the page at `/login`:

```html
<script type="module" src="https://cdn.jsdelivr.net/npm/@zitadel/components"></script>
<zitadel-login variant="page" proxy-path="/__nextgen" project-id="YOUR_PROJECT"></zitadel-login>
```

The proxy forwards only ZITADEL cookies. The project secret stays on the server. It needs a ZITADEL server of the next version. See [example](../examples/hosted).
