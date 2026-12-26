// Command studypal-server runs studyPal's API over HTTP on the loopback
// interface. It is for development, and for comparing with the old server; the
// app calls the same API in-process through the bridge.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/BurstWhite/studyPal/core/internal/api"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "development"

func main() {
	port := flag.Int("port", 47823, "loopback port to listen on")
	dataDir := flag.String("data", "", "directory for studypal.sqlite and the other files (required)")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println(version)
		return
	}
	if *dataDir == "" {
		fmt.Fprintln(os.Stderr, "-data is required")
		flag.Usage()
		os.Exit(2)
	}
	if err := os.MkdirAll(*dataDir, 0o700); err != nil {
		log.Fatal(err)
	}

	h, err := newDevHost(filepath.Join(*dataDir, "secrets.json"))
	if err != nil {
		log.Fatal(err)
	}
	handler, err := api.New(api.Config{
		DatabasePath: filepath.Join(*dataDir, "studypal.sqlite"),
		SupportDir:   *dataDir,
		Version:      version,
		Desktop:      true,
	}, h)
	if err != nil {
		log.Fatal(err)
	}

	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)))
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("studyPal server listening on http://127.0.0.1:%d", *port)
	log.Fatal(http.Serve(listener, loopbackOnly(handler, *port)))
}

// loopbackOnly refuses requests that are not addressed to this server by a
// loopback name. Otherwise a page under a DNS name that points at 127.0.0.1
// could call the API, and so could any other site's page through its Origin.
func loopbackOnly(next http.Handler, port int) http.Handler {
	var hosts []string
	for _, name := range []string{"127.0.0.1", "localhost", "::1"} {
		hosts = append(hosts, net.JoinHostPort(name, strconv.Itoa(port)))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !slices.Contains(hosts, r.Host) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
