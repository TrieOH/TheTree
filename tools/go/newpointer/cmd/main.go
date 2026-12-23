// Command newpointer runs the newpointer check, alone or as a go vet tool.
package main

import (
	"golang.org/x/tools/go/analysis/multichecker"

	"tools/newpointer"
)

func main() { multichecker.Main(newpointer.Analyzer) }
