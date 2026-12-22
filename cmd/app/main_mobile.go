//go:build android || ios

package main

import (
	"crucible/internal/selfupdate"
	"log"

	_ "crucible/internal/engine/sdcpp"
	"crucible/internal/ui/mobile"
)

func main() {
	defer selfupdate.Config().Start().Stop()
	if err := mobile.Launch(); err != nil {
		log.Print(err)
	}
}
