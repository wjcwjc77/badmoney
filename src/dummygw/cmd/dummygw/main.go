package main

import (
	"flag"
	"fmt"
	"log"

	"dummygw"
)

func main() {
	var configFile string
	flag.StringVar(&configFile, "config", "workers.yml", "Path to workers configuration file")
	flag.Parse()

	// Load configuration
	config, err := dummygw.LoadConfig(configFile)
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	// Create and start gateway
	gateway := dummygw.NewGateway(config)

	fmt.Printf("Dummy Gateway starting on port %d\n", config.Port)
	fmt.Printf("Configuration loaded from: %s\n", configFile)
	fmt.Printf("Configured workers: %d\n", len(config.Workers))
	for _, worker := range config.Workers {
		fmt.Printf("  - %s: %s\n", worker.Name, worker.Address)
	}
	fmt.Printf("\nGateway will forward requests to the worker with minimum concurrency.\n")
	fmt.Printf("Try: curl -X POST http://localhost:%d/work \\\n", config.Port)
	fmt.Println("  -H 'Content-Type: application/json' \\")
	fmt.Println("  -d '{\"data\": \"test work\"}'")

	if err := gateway.Start(); err != nil {
		log.Fatalf("Failed to start gateway: %v", err)
	}
}