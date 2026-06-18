package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"math"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
)

const (
	readBufferSize = 32 * 1024 * 1024
	batchLines     = 50_000
)

type CampaignStats struct {
	CampaignID       string
	TotalImpressions int64
	TotalClicks      int64
	TotalSpend       float64
	TotalConversions int64
	CTR              float64
	CPA              float64
	HasCPA           bool
}

type partialMap map[string]*CampaignStats

func AggregateCSV(inputPath string) (map[string]*CampaignStats, error) {
	f, err := os.Open(inputPath)
	if err != nil {
		return nil, fmt.Errorf("opening input file: %w", err)
	}
	defer f.Close()

	numWorkers := runtime.NumCPU()
	batches := make(chan []string, numWorkers*2)
	results := make(chan partialMap, numWorkers)

	var wg sync.WaitGroup
	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			local := make(partialMap, 64)
			for batch := range batches {
				parseAndAggregate(batch, local)
			}
			results <- local
		}()
	}

	go func() {
		br := bufio.NewReaderSize(f, readBufferSize)

		// Skip header line.
		if _, err := br.ReadString('\n'); err != nil && err != io.EOF {
			close(batches)
			return
		}

		buf := make([]string, 0, batchLines)
		for {
			line, err := br.ReadString('\n')
			if len(line) > 0 {
				line = strings.TrimRight(line, "\r\n")
				if line != "" {
					buf = append(buf, line)
				}
				if len(buf) >= batchLines {
					batches <- buf
					buf = make([]string, 0, batchLines)
				}
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				break
			}
		}
		if len(buf) > 0 {
			batches <- buf
		}
		close(batches)
	}()

	go func() {
		wg.Wait()
		close(results)
	}()

	merged := make(map[string]*CampaignStats, 128)
	for partial := range results {
		for id, ps := range partial {
			if ms, ok := merged[id]; ok {
				ms.TotalImpressions += ps.TotalImpressions
				ms.TotalClicks += ps.TotalClicks
				ms.TotalSpend += ps.TotalSpend
				ms.TotalConversions += ps.TotalConversions
			} else {
				cp := *ps
				merged[id] = &cp
			}
		}
	}

	for _, s := range merged {
		if s.TotalImpressions > 0 {
			s.CTR = float64(s.TotalClicks) / float64(s.TotalImpressions)
		}
		if s.TotalConversions > 0 {
			s.CPA = s.TotalSpend / float64(s.TotalConversions)
			s.HasCPA = true
		}
	}

	return merged, nil
}

func parseAndAggregate(lines []string, local partialMap) {
	for _, line := range lines {
		campaignID, impressions, clicks, spend, conversions, ok := parseLine(line)
		if !ok {
			continue
		}
		s, exists := local[campaignID]
		if !exists {
			s = &CampaignStats{CampaignID: campaignID}
			local[campaignID] = s
		}
		s.TotalImpressions += impressions
		s.TotalClicks += clicks
		s.TotalSpend += spend
		s.TotalConversions += conversions
	}
}

func parseLine(line string) (campaignID string, impressions, clicks int64, spend float64, conversions int64, ok bool) {
	b := []byte(line)

	idx := bytes.IndexByte(b, ',')
	if idx < 0 {
		return
	}
	campaignID = string(b[:idx])
	b = b[idx+1:]

	idx = bytes.IndexByte(b, ',')
	if idx < 0 {
		return
	}
	b = b[idx+1:]

	idx = bytes.IndexByte(b, ',')
	if idx < 0 {
		return
	}
	impressions, err := strconv.ParseInt(string(b[:idx]), 10, 64)
	if err != nil || impressions < 0 {
		return
	}
	b = b[idx+1:]

	idx = bytes.IndexByte(b, ',')
	if idx < 0 {
		return
	}
	clicks, err = strconv.ParseInt(string(b[:idx]), 10, 64)
	if err != nil || clicks < 0 {
		return
	}
	b = b[idx+1:]

	idx = bytes.IndexByte(b, ',')
	if idx < 0 {
		return
	}
	spend, err = strconv.ParseFloat(string(b[:idx]), 64)
	if err != nil || spend < 0 || math.IsNaN(spend) {
		return
	}
	b = b[idx+1:]

	conversions, err = strconv.ParseInt(strings.TrimRight(string(b), "\r\n"), 10, 64)
	if err != nil || conversions < 0 {
		return
	}

	ok = true
	return
}

func TopCTR(stats map[string]*CampaignStats, n int) []*CampaignStats {
	all := toSlice(stats)
	sort.Slice(all, func(i, j int) bool {
		if all[i].CTR != all[j].CTR {
			return all[i].CTR > all[j].CTR
		}
		return all[i].CampaignID < all[j].CampaignID
	})
	return head(all, n)
}

func TopCPA(stats map[string]*CampaignStats, n int) []*CampaignStats {
	filtered := make([]*CampaignStats, 0, len(stats))
	for _, s := range stats {
		if s.HasCPA {
			filtered = append(filtered, s)
		}
	}
	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].CPA != filtered[j].CPA {
			return filtered[i].CPA < filtered[j].CPA
		}
		return filtered[i].CampaignID < filtered[j].CampaignID
	})
	return head(filtered, n)
}

func WriteCSV(outputPath string, campaigns []*CampaignStats) error {
	f, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("creating output file: %w", err)
	}
	defer f.Close()

	bw := bufio.NewWriter(f)
	defer bw.Flush()

	// Header
	_, err = fmt.Fprintln(bw, "campaign_id,total_impressions,total_clicks,total_spend,total_conversions,CTR,CPA")
	if err != nil {
		return err
	}

	for _, s := range campaigns {
		cpa := ""
		if s.HasCPA {
			cpa = strconv.FormatFloat(s.CPA, 'f', 2, 64)
		}
		_, err = fmt.Fprintf(bw, "%s,%d,%d,%.2f,%d,%.4f,%s\n",
			s.CampaignID,
			s.TotalImpressions,
			s.TotalClicks,
			s.TotalSpend,
			s.TotalConversions,
			s.CTR,
			cpa,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func toSlice(stats map[string]*CampaignStats) []*CampaignStats {
	s := make([]*CampaignStats, 0, len(stats))
	for _, v := range stats {
		s = append(s, v)
	}
	return s
}

func head(s []*CampaignStats, n int) []*CampaignStats {
	if len(s) > n {
		return s[:n]
	}
	return s
}
