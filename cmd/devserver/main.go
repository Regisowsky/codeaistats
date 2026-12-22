// Command devserver is a local stand-in for the API: it prints each delivery, saves the last one to a file and returns sample numbers.
package main

import (
	"cmp"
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
	detail := flag.String("detail", cmp.Or(os.Getenv("DEVSERVER_DETAIL"), "basic"), "scope of the account: basic or advanced")
	since := flag.String("since", "2026-01-01T00:00:00Z", "when the advanced scope was last turned on")
	salt := flag.String("salt", "trial-salt", "salt of the account")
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
		body := map[string]any{"salt": *salt, "detail": *detail, "detail_since": nil}
		if *detail == "advanced" {
			body["detail_since"] = *since
		}
		answer(w, body)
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
		log.Printf("delivery of %d bytes: %s", len(raw), raw)
		answer(w, map[string]any{
			"week": map[string]int{"minutes": 754, "messages": 212}, "month": map[string]int{"minutes": 3120, "messages": 840},
			"rank": 2, "friends": 4, "language": "pl", "latest_plugin": "0.1.0", "url": "http://" + *addr,
		})
	}))
	log.Println("listening on", *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
