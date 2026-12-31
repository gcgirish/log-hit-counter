package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"
)

func main() {
	fileName := flag.String("f", "logs.txt", "log file to read")
	numWorkers := flag.Int("n", runtime.GOMAXPROCS(0), "number of workers")
	chunkSize := flag.Int("c", 5000, "lines per chunk")
	flag.Parse()

	st, err := process(*fileName, *numWorkers, *chunkSize)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error processing log: %v\n", err)
		os.Exit(1)
	}
	jsonBytes, err := json.Marshal(ComputeResult(st))
	if err != nil {
		fmt.Fprintf(os.Stderr, "error encoding result: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(string(jsonBytes))
}
