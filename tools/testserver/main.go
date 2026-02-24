package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	port := flag.Int("port", 8080, "server port")
	dataDir := flag.String("data-dir", ".", "directory containing JSON fixture files")
	flag.Parse()

	showtimesData, err := os.ReadFile(filepath.Join(*dataDir, "data_10022.json"))
	if err != nil {
		log.Fatalf("loading showtimes data: %v", err)
	}

	seatmapData, err := os.ReadFile(filepath.Join(*dataDir, "data_seatmap.json"))
	if err != nil {
		log.Fatalf("loading seatmap data: %v", err)
	}

	// Generate stable ETags from file content
	seatmapETag := fmt.Sprintf(`"%x"`, sha256.Sum256(seatmapData))[:18]

	mux := http.NewServeMux()

	mux.HandleFunc("GET /napi/showtimes", func(w http.ResponseWriter, r *http.Request) {
		log.Printf("showtimes request: %s", r.URL.String())
		w.Header().Set("Content-Type", "application/json")
		w.Write(showtimesData)
	})

	mux.HandleFunc("GET /napi/seatMap/", func(w http.ResponseWriter, r *http.Request) {
		hashCode := strings.TrimPrefix(r.URL.Path, "/napi/seatMap/")

		if r.Header.Get("If-None-Match") == seatmapETag {
			w.WriteHeader(http.StatusNotModified)
			log.Printf("seatmap %s: 304", hashCode)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("ETag", seatmapETag)
		w.Write(seatmapData)
		log.Printf("seatmap %s: 200 (%d bytes)", hashCode, len(seatmapData))
	})

	addr := fmt.Sprintf(":%d", *port)
	log.Printf("testserver listening on %s (showtimes: %d bytes, seatmap: %d bytes)",
		addr, len(showtimesData), len(seatmapData))
	log.Fatal(http.ListenAndServe(addr, mux))
}
