// error: cannot use client (variable of string type identifier.ZitadelClientID) as identifier.ZitadelUserID value
package main

import "go.zitadel.com/auth/identifier"

func block(identifier.ZitadelUserID) {}

func main() {
	client := identifier.ZitadelClientID("app")
	block(client)
}
