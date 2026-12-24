//go:build android || ios

package main

import (
	"log"

	_ "crucible/internal/engine/sdcpp"
	"crucible/internal/ui/mobile"
)

func main() {
	if err := mobile.Launch(); err != nil {
		log.Print(err)
	}
}
