package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"wspr/internal/app"

	"github.com/TrieOH/ts/kit/backend"
	libconfig "github.com/TrieOH/ts/kit/config"
	"github.com/TrieOH/ts/kit/errx"
)

func main() {
	err := setDefaults()
	if err != nil {
		fmt.Fprintln(os.Stderr, "wspr-server:", err)
		os.Exit(1)
	}
	if len(os.Args) > 1 {
		err = run(context.Background(), os.Args[1:])
		if errors.Is(err, errCancelled) {
			os.Exit(130)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "wspr-server:", err)
			os.Exit(1)
		}
		return
	}
	errx.Exit(backend.Run(app.New(libconfig.Load[app.Config]())), "wspr-server exited with error")
}

func run(ctx context.Context, args []string) error {
	switch {
	case args[0] == "admin":
		return runAdmin(ctx, args[1:])
	case args[0] == "migrate" && len(args) == 1:
		return runMigrate(ctx)
	}
	return errors.New("with no arguments it runs the API\n" + usage)
}
