package main

import (
	"encoding/json"
	"io"

	"github.com/junkerderprovinz/parleyport/kit/components"
)

// writeComponents prints the libraries this build carries that the plugin
// page lists in its Components card.
func writeComponents(w io.Writer) error {
	return json.NewEncoder(w).Encode(components.List())
}
