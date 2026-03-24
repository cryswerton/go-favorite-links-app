package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"path/filepath"

	"links-app/internal/app"
)

//go:embed web/*
var webFS embed.FS

func main() {
	addr := flag.String("addr", ":9000", "HTTP listen address")
	dataFile := flag.String("data", filepath.Join("data", "links.json"), "Path to links JSON file")
	flag.Parse()

	store := app.NewStore(*dataFile)
	preview := app.NewPreviewFetcher()
	handler := app.NewHandler(store, preview)

	webRoot, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("web assets: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api", handler.API)
	mux.HandleFunc("/download", handler.DownloadBackup)
	mux.Handle("/", http.FileServer(http.FS(webRoot)))

	log.Printf("listening on %s", *addr)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
