package main

import (
	"os"

	"github.com/sagernet/sing-box/cmd/internal/build_shared"
	"github.com/sagernet/sing-box/log"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: stage_wintun <arch> <output directory>")
	}
	err := build_shared.StageWintun(os.Args[1], os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
}
