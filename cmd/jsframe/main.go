package main

import (
	"os"

	"github.com/egoist/jsframe/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
