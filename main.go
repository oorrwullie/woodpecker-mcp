package main

import (
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	repos := map[int]bool{}
	for _, s := range strings.Split(os.Getenv("WOODPECKER_REPOS"), ",") {
		n, ok := positive(s)
		if !ok {
			log.Fatal("invalid repository allowlist")
		}
		repos[n] = true
	}
	g, err := newGateway(os.Getenv("WOODPECKER_URL"), os.Getenv("WOODPECKER_TOKEN"), os.Getenv("GATEWAY_TOKEN"), repos)
	if err != nil {
		log.Fatal(err)
	}
	if err := g.configureOperations(os.Getenv("WOODPECKER_CI_REPOS"), os.Getenv("WOODPECKER_DIAGNOSTICS_TOKEN")); err != nil {
		log.Fatal(err)
	}
	s := &http.Server{Addr: "127.0.0.1:8192", Handler: g, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	log.Fatal(s.ListenAndServe())
}
