// Zidd: [FILE: store.go] Kontrak data & storage — mendefinisikan struct Pokemon, sentinel errors
// (errNotFound, errAlreadyExists, errIDAlreadyExists), dan interface PokemonStore agar handler terpisah dari database.
package main

import (
	"context"
	"errors"
)

// Zidd: Pokemon adalah model data utama yang merepresentasikan 1 data Pokemon.
// Tag `json:"..."` menentukan nama field saat diubah ke/dari JSON (encoding/json).
type Pokemon struct {
	ID     int      `json:"id"`
	Name   string   `json:"name"`
	BaseXP int      `json:"base_xp"`
	Type   []string `json:"types"`
}

// Zidd: Sentinel errors adalah nilai error tetap yang dipakai bersama oleh memoryStore maupun postgresStore,
// supaya HTTP handler bisa memetakan error ke status code (404 / 409) pakai errors.Is(...) tanpa tahu isi storage-nya.
var (
	errNotFound        = errors.New("pokemon not found")
	errAlreadyExists   = errors.New("pokemon already exists")
	errIDAlreadyExists = errors.New("pokemon id already exists")
)

// Zidd: PokemonStore adalah Go interface ("kontrak stopkontak") untuk semua operasi storage.
// Tipe apa pun yang memiliki 5 method dengan signature persis sama otomatis memenuhi interface ini (implicit interface di Go!).
type PokemonStore interface {
	List(ctx context.Context) ([]Pokemon, error)
	Get(ctx context.Context, name string) (Pokemon, error)
	Create(ctx context.Context, pokemon Pokemon) (Pokemon, error)
	Update(ctx context.Context, name string, baseXP int, types []string) (Pokemon, error)
	Delete(ctx context.Context, name string) error
}
