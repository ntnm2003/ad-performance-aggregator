package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

func main() {
	inputPath := flag.String("input", "ad_data.csv", "Path to the input CSV file")
	outputDir := flag.String("output", "results", "Directory where output CSV files will be written")
	flag.Parse()

	if *inputPath == "" {
		fmt.Fprintln(os.Stderr, "error: --input flag is required")
		flag.Usage()
		os.Exit(1)
	}

	// Ensure output directory exists.
	if err := os.MkdirAll(*outputDir, 0o755); err != nil {
		log.Fatalf("creating output directory: %v", err)
	}

	fmt.Printf("Input  : %s\n", *inputPath)
	fmt.Printf("Output : %s\n", *outputDir)
	fmt.Printf("Workers: %d\n\n", runtime.NumCPU())

	start := time.Now()

	fmt.Print("Aggregating data... ")
	stats, err := AggregateCSV(*inputPath)
	if err != nil {
		log.Fatalf("aggregating CSV: %v", err)
	}
	elapsed := time.Since(start)
	fmt.Printf("done (%d campaigns found, %.2fs)\n", len(stats), elapsed.Seconds())

	// Top-10 CTR
	topCTR := TopCTR(stats, 10)
	ctrPath := filepath.Join(*outputDir, "top10_ctr.csv")
	if err := WriteCSV(ctrPath, topCTR); err != nil {
		log.Fatalf("writing %s: %v", ctrPath, err)
	}
	fmt.Printf("Written: %s\n", ctrPath)

	// Top-10 CPA
	topCPA := TopCPA(stats, 10)
	cpaPath := filepath.Join(*outputDir, "top10_cpa.csv")
	if err := WriteCSV(cpaPath, topCPA); err != nil {
		log.Fatalf("writing %s: %v", cpaPath, err)
	}
	fmt.Printf("Written: %s\n", cpaPath)

	fmt.Printf("\nTotal processing time: %.3fs\n", time.Since(start).Seconds())
}
