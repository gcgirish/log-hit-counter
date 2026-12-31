package main

import (
	"encoding/json"
	"fmt"
)

func main() {
	PathStatsMap = make(map[string]*PathStats)

	if err := process("logs.txt", 5, 5000); err != nil {
		fmt.Printf("error processing log: %v\n", err)
	}
	fmt.Println("done processing..")
	res := ComputeResult()
	jsonBytes, err := json.Marshal(res)
	if err != nil {
		fmt.Printf("error parsing to json: %v\n", err)
		return
	}

	fmt.Printf("result: %v\n", string(jsonBytes))
}
