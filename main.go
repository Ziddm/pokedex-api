package main

import "net/http"

// Zidd: main adalah entrypoint aplikasi: membuat server dengan in-memory store lalu mendengarkan HTTP di :8080.
func main() {
	srv := &server{store: newPokemonStore()}
	_ = http.ListenAndServe(":8080", srv.routes())
}
