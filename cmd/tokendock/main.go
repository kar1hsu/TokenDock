package main

import (
	"log"

	"github.com/kar1hsu/TokenDock/internal/desktop"
)

func main() {
	if err := desktop.Run(); err != nil {
		log.Fatal(err)
	}
}
