//go:build android || ios

package main

import (
	"crucible/internal/selfupdate"
	"log"

	_ "crucible/internal/engine/sdcpp"
	"crucible/internal/ui/mobile"
)

func main() {
	selfupdate.Updates.SetEnabled(true)
	defer selfupdate.Updates.Stop()
	if err := mobile.Launch(); err != nil {
		log.Print(err)
	}
}
