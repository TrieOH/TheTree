package main

import (
	"IdentityX/internal/app"

	"github.com/TrieOH/ts/kit/backend"
	libconfig "github.com/TrieOH/ts/kit/config"
	"github.com/TrieOH/ts/kit/errx"
)

func main() {
	errx.Exit(backend.Run(app.New(libconfig.Load[app.Config]())), "identityx exited with error")
}
