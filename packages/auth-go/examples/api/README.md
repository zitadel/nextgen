# api

An API that accepts access tokens with the role admin. Send a token in the Authorization header to http://localhost:3001/orders.

Copy `.env.example` to `.env` and set the values. Then load the file into the environment and start the program:

```sh
set -a; . ./.env; set +a
go run .
```

Set `API_AUDIENCE` when the audience of your tokens is not the address of this program, for example to the ID of your Zitadel project.
