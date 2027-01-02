// error: cannot use access (variable of struct type credential.ZitadelAccessToken) as credential.ZitadelIDToken value
package main

import "go.zitadel.com/auth/credential"

func logout(credential.ZitadelIDToken) {}

func main() {
	access, _ := credential.NewAccessToken("a")
	logout(access)
}
