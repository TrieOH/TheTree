package main

import (
	"Informd/internal/app"

	"github.com/TrieOH/ts/kit/backend"
	libconfig "github.com/TrieOH/ts/kit/config"
	"github.com/TrieOH/ts/kit/errx"
)

func main() {
	errx.Exit(backend.Run(app.New(libconfig.Load[app.Config]())), "informd exited with error")
}
