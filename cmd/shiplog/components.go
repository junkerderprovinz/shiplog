package main

import (
	"encoding/json"
	"io"

	"github.com/junkerderprovinz/parleyport/kit/components"
)

// writeComponents prints the engine and the libraries this build carries, for
// the plugin page's Components card.
func writeComponents(w io.Writer) error {
	engine := components.Component{Name: "Engine", Version: version, RepoURL: "https://github.com/junkerderprovinz/shiplog"}
	return json.NewEncoder(w).Encode(append([]components.Component{engine}, components.List()...))
}
