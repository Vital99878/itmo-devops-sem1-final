package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

const maxUploadBytes = 20 << 20 // 20 MiB

type api struct {
	store store
}

func newRouter(storage store, db *sql.DB) http.Handler {
	apiHandler := &api{store: storage}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v0/prices", apiHandler.uploadPrices)
	mux.HandleFunc("GET /api/v0/prices", apiHandler.downloadPrices)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if db != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			if err := db.PingContext(ctx); err != nil {
				http.Error(w, "database is unavailable", http.StatusServiceUnavailable)
				return
			}
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	return mux
}

func readArchiveFromRequest(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)

	if strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
		file, _, err := r.FormFile("file")
		if err != nil {
			return nil, fmt.Errorf("read multipart field file: %w", err)
		}
		defer file.Close()
		return io.ReadAll(file)
	}
	return io.ReadAll(r.Body)
}

func (a *api) uploadPrices(w http.ResponseWriter, r *http.Request) {
	parse := parseZipProducts
	if types, ok := r.URL.Query()["type"]; ok {
		if len(types) != 1 || (types[0] != "zip" && types[0] != "tar") {
			http.Error(w, "expected type=zip or type=tar", http.StatusBadRequest)
			return
		}
		if types[0] == "tar" {
			parse = parseTarProducts
		}
	}

	archive, err := readArchiveFromRequest(w, r)
	if err != nil {
		http.Error(w, "cannot read archive: "+err.Error(), http.StatusBadRequest)
		return
	}
	products, err := parse(archive)
	if err != nil {
		http.Error(w, "invalid archive or CSV: "+err.Error(), http.StatusBadRequest)
		return
	}
	stats, err := a.store.importProducts(r.Context(), products)
	if err != nil {
		log.Printf("import failed: %v", err)
		http.Error(w, "cannot save prices", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(stats); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}

func (a *api) downloadPrices(w http.ResponseWriter, r *http.Request) {
	products, err := a.store.listProducts(r.Context())
	if err != nil {
		log.Printf("query prices failed: %v", err)
		http.Error(w, "cannot read prices", http.StatusInternalServerError)
		return
	}
	data, err := buildZipProducts(products)
	if err != nil {
		log.Printf("build ZIP failed: %v", err)
		http.Error(w, "cannot create ZIP", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="prices.zip"`)
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(data); err != nil {
		log.Printf("send ZIP failed: %v", err)
	}
}
