//go:build ignore

package main

import (
	"log"
	"net/http"
	"os"
)

const defaultPort = "8072"

func main() {
	port := defaultPort
	if len(os.Args) > 1 && os.Args[1] != "" {
		port = os.Args[1]
	}
	log.Println("Serving web/ at http://localhost:" + port + " (Ctrl+C to stop) ...")
	log.Fatal(http.ListenAndServe(":"+port, http.FileServer(http.Dir("web"))))
}
