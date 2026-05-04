package main

import (
	"log"
	"net/http"
	"os"

	"visorpdf/internal/config"
	"visorpdf/internal/handlers"
	"visorpdf/internal/store"
)

func main() {
	cfg := config.Load()
	if err := cfg.EnsureDirs(); err != nil {
		log.Fatalf("directorios: %v", err)
	}

	st, err := store.OpenJSON(cfg.MetadataPath)
	if err != nil {
		log.Fatalf("base de datos: %v", err)
	}
	defer st.Close()

	logger := log.New(os.Stdout, "", log.LstdFlags)
	h, err := handlers.New(cfg, st, logger)
	if err != nil {
		log.Fatalf("handlers: %v", err)
	}

	log.Printf("DocVault (Go) escuchando en %s", cfg.ListenAddr)
	if err := http.ListenAndServe(cfg.ListenAddr, h.Routes()); err != nil {
		log.Fatal(err)
	}
}
