package main

import (
	"bufio"
	"os"
	"sync"
)

func process(fn string, nw int, cs int) error {
	fileReader, err := os.Open(fn)
	if err != nil {
		return err
	}
	defer fileReader.Close()

	scanner := bufio.NewScanner(fileReader)

	chunkChan := make(chan *chunk, nw)

	var wg sync.WaitGroup
	for i := range nw {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for ch := range chunkChan {
				for _, v := range ch.payloads {
					path, latency, err := parseLog(string(v.data))
					if err != nil {
						malformedLines.Add(1)
					} else {
						validLines.Add(1)
						UpdatePathStats(path, int(latency))
					}
					totalLines.Add(1)
					releasePayload(v)
				}
				releaseChunk(ch)
			}
		}(i)
	}

	go func() {
		defer close(chunkChan)
		for {
			ch := getChunk()

			for len(ch.payloads) < cs && scanner.Scan() {
				pl := getPayload()
				pl.data = pl.data[:0]
				pl.data = append(pl.data[:0], scanner.Bytes()...)
				ch.payloads = append(ch.payloads, pl)
			}

			if len(ch.payloads) == 0 {
				releaseChunk(ch)
				break
			} else {
				chunkChan <- ch
			}
		}
	}()

	wg.Wait()

	if scanner.Err() != nil {
		return scanner.Err()
	}

	return nil
}
