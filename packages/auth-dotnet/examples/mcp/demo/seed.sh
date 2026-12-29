#!/bin/sh
# Makes a store in OpenFGA, writes the model and the tuples, and prints the
# address of the decision point. OpenFGA keeps the store in memory only.
set -eu
api=${OPENFGA_API:-http://openfga:8080}
send() {
  curl --fail-with-body -sS -H 'Content-Type: application/json' --data "$2" "$api$1"
}
store=$(send /stores '{"name":"todo-demo"}' | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')
send "/stores/$store/authorization-models" @/demo/model.json >/dev/null
send "/stores/$store/write" @/demo/tuples.json >/dev/null
echo "http://localhost:8081/stores/$store"
