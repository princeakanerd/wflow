// Command openapi writes docs/openapi.json from the router's route table.
// The httpapi tests fail when the committed file differs [BFR-NXT-02].
package main

import (
	"flag"
	"log"
	"os"

	"pehli-saans/backend/internal/httpapi"
	"pehli-saans/backend/internal/openapi"
)

func main() {
	out := flag.String("o", "docs/openapi.json", "output path")
	flag.Parse()
	data, err := openapi.Marshal(httpapi.Spec())
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		log.Fatal(err)
	}
}
