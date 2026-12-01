package main

import (
	"os"

	"github.com/Airsaid/PocketWire/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:]))
}
