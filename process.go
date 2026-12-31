package main

import (
	"bufio"
	"os"
	"sync"
)

func process(fn string, nw int, cs int) (*stats, error) {
	fileReader, err := os.Open(fn)
	if err != nil {
		return nil, err
	}
	defer fileReader.Close()

	scanner := bufio.NewScanner(fileReader)

	chunkChan := make(chan *chunk, nw)

	workerStats := make([]*stats, nw)
	var wg sync.WaitGroup
	for i := range nw {
		workerStats[i] = newStats()
		wg.Add(1)
		go func(st *stats) {
			defer wg.Done()
			var path []byte // reused for each line's normalized path
			for ch := range chunkChan {
				for _, v := range ch.payloads {
					st.lines++
					var latency int
					var ok bool
					path, latency, ok = parseLog(v.data, path)
					if ok {
						st.valid++
						st.add(path, latency)
					} else {
						st.malformed++
					}
				}
				releaseChunk(ch)
			}
		}(workerStats[i])
	}

	go func() {
		defer close(chunkChan)
		for {
			ch := getChunk()

			for len(ch.payloads) < cs && scanner.Scan() {
				pl := ch.nextPayload()
				pl.data = append(pl.data, scanner.Bytes()...)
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
		return nil, scanner.Err()
	}

	total := workerStats[0]
	for _, st := range workerStats[1:] {
		total.merge(st)
	}
	return total, nil
}
