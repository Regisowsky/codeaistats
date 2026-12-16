// Command devserver is a local stand-in for the API: it saves the last request body to a file and returns sample numbers.
package main

import (
	"encoding/json"
	"flag"
	"io"
	"log"
	"net/http"
	"os"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:5391", "loopback address")
	token := flag.String("token", "trial-token", "accepted token")
	out := flag.String("out", "last.json", "file for the last delivery")
	flag.Parse()

	allowed := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer "+*token {
				log.Println(r.Method, r.URL.Path, http.StatusUnauthorized)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			next(w, r)
		}
	}
	answer := func(w http.ResponseWriter, body any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/connection", allowed(func(w http.ResponseWriter, _ *http.Request) {
		answer(w, map[string]string{"salt": "trial-salt"})
	}))
	mux.HandleFunc("POST /api/v1/days", allowed(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			log.Println("body:", err)
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		if err := os.WriteFile(*out, raw, 0o600); err != nil {
			log.Println(err)
		}
		log.Println("days:", len(raw), "bytes")
		answer(w, map[string]any{
			"week": map[string]int{"minutes": 754, "messages": 212}, "month": map[string]int{"minutes": 3120, "messages": 840},
			"rank": 2, "friends": 4, "language": "pl", "latest_plugin": "0.1.0", "url": "http://" + *addr,
		})
	}))
	log.Println("listening on", *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
