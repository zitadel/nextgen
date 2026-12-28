// Command cloud-database is the function of vercel.json's `database` service,
// which exists for its build: that migrates and seeds the deployment's
// database (apps/cloud/turbo.json) before the deployment goes live, and a
// failure keeps the previous deployment serving. The server's image cannot do
// it, because its build would need the database's credentials as build
// arguments, which stay in the image.
//
// Vercel's Go preset deploys a server whatever its build is for. No rewrite
// reaches this one, and it answers 404.
package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	log.Fatal(http.ListenAndServe(":"+os.Getenv("PORT"), http.NotFoundHandler()))
}
