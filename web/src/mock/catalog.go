//go:build ignore

// Writes the built-in templates as the API sends them, so that the demo offers
// the real catalog. From the root of the repository:
//
//	go run web/src/mock/catalog.go > web/src/mock/catalog.json
package main

import (
	"encoding/json"
	"log"
	"os"

	"github.com/0xDxTz/game-panel/internal/template"
)

func main() {
	list, err := template.Catalog()
	if err != nil {
		log.Fatal(err)
	}
	out := json.NewEncoder(os.Stdout)
	out.SetEscapeHTML(false)
	out.SetIndent("", " ")
	if err := out.Encode(list); err != nil {
		log.Fatal(err)
	}
}
