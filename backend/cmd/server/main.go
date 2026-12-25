package main

import (
	"log"
	"os"

	"moma/internal/app"
)

func main() {
	if err := app.Run(os.Args[1:]); err != nil {
		log.Printf("moma backend stopped: %v", err)
		os.Exit(1)
	}
}
