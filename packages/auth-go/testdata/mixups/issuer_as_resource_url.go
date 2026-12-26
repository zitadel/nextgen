// error: cannot use issuer (variable of string type identifier.ZitadelIssuer) as identifier.ZitadelResourceURL value
package main

import "go.zitadel.com/auth/identifier"

func protect(identifier.ZitadelResourceURL) {}

func main() {
	issuer := identifier.ZitadelIssuer("https://id.example.com")
	protect(issuer)
}
