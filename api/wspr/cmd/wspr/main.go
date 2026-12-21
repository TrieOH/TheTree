// Command wspr is WSPR's client. It has no database access: the API and the
// admin commands are in cmd/wspr-server.
package main

import (
	"fmt"
	"os"
)

const usage = `wspr: secrets for your services

Usage:
  wspr <command>

Commands:
  help    show this text
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	switch os.Args[1] {
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "wspr: unknown command %q\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}
}
