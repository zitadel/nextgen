# Permission

Roles and scopes come from the token. Questions about an action or an object go to a `ZitadelDecider`, such as `ZitadelAuthZenDecider`. Every failure means no.


`can` and `canAll` return a `Bool`. `decide` and `decideAll` return `ZitadelAnswer` with the reason.
