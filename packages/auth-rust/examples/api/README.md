# api

An HTTP API that accepts access tokens of users with the role `admin`, at http://localhost:3001/orders.

The [guide](../README.md) shows how to run all three programs against the mock login server.

## How it is secured

The guard in front of `/orders` checks each access token. It checks the signature against the keys of the issuer, the issuer, the lifetime and the audience. It also needs the role `admin`. A request without a valid token gets status 401, and a caller without the role gets status 403. The page `/.well-known/oauth-protected-resource` tells a client which issuer to use.

## Try it

Start the mock login server and the web application as the [guide](../README.md) shows, and set `TOKEN` as it says. Then run these commands:

```sh
curl -i http://localhost:3001/.well-known/oauth-protected-resource        # 200
curl -i http://localhost:3001/orders                                      # 401
curl -i -H "Authorization: Bearer wrong" http://localhost:3001/orders     # 401
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3001/orders    # 200, Orders of ada
```
