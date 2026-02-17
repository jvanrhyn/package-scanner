package main

import (
	"log"

	"github.com/joho/godotenv"
	"github.com/squarehole/package-scanner/cmd"
)

func main() {
	// Load .env file if it exists
	if err := godotenv.Load(); err != nil {
		log.Println("Warning: .env file not found or cannot be read. Using defaults and command line flags.")
	}

	// Execute cobra CLI
	cmd.Execute()
}
