# Ad Performance Aggregator — FV-SEC001

**Repository:** https://github.com/ntnm2003/ad-performance-aggregator

A high-performance Go CLI that processes a ~1 GB CSV file of advertising records and produces two ranked analytics reports.

---

## Setup Instructions

### Prerequisites

| Tool | Version |
|------|---------|
| Go   | ≥ 1.21  |
| Git LFS | any recent version |

No third-party Go packages are required — the solution uses only the Go standard library.

### 1. Install Git LFS (one-time)

```bash
# Ubuntu / Debian
sudo apt-get install git-lfs

# macOS
brew install git-lfs

# After installing:
git lfs install
```

### 2. Clone the repository

```bash
git clone https://github.com/ntnm2003/ad-performance-aggregator.git
cd ad-performance-aggregator
```

> **Note:** `ad_data.csv.zip` is stored via Git LFS and will be downloaded automatically during `git clone` (requires Git LFS to be installed first).

### 3. Unzip the dataset

```bash
unzip ad_data.csv.zip   # produces ad_data.csv (~1 GB)
```

### 4. Build the binary

```bash
go build -o ad-performance-aggregator .
```

---

## How to Run

```bash
./ad-performance-aggregator --input ad_data.csv --output results/
```

| Flag       | Default       | Description                                  |
|------------|---------------|----------------------------------------------|
| `--input`  | `ad_data.csv` | Path to the input CSV file                   |
| `--output` | `results`     | Directory where output CSV files are written |

The program creates the output directory automatically if it does not exist.

### Example output

```
Input  : ad_data.csv
Output : results
Workers: 8

Aggregating data... done (50 campaigns found, 2.51s)
Written: results/top10_ctr.csv
Written: results/top10_cpa.csv

Total processing time: 2.515s
```

### Run with `go run` (no build step)

```bash
go run . --input ad_data.csv --output results/
```

---

## Running Tests

```bash
go test -v ./...
```

To run a specific test by name:

```bash
go test -v -run TestAggregateCSV ./...
```

To run tests with race-condition detection:

```bash
go test -race ./...
```

### Test output

```
=== RUN   TestParseLine_ValidRow            --- PASS
=== RUN   TestParseLine_MissingFields       --- PASS
=== RUN   TestParseLine_NonNumericImpressions --- PASS
=== RUN   TestParseLine_NegativeValues      --- PASS
=== RUN   TestParseLine_EmptyLine           --- PASS
=== RUN   TestAggregateCSV_BasicAggregation --- PASS
=== RUN   TestAggregateCSV_CTRComputed      --- PASS
=== RUN   TestAggregateCSV_CPAComputed      --- PASS
=== RUN   TestAggregateCSV_ZeroConversionsNoCPA --- PASS
=== RUN   TestAggregateCSV_MalformedRowsSkipped --- PASS
=== RUN   TestAggregateCSV_FileNotFound     --- PASS
=== RUN   TestAggregateCSV_OnlyHeader       --- PASS
=== RUN   TestTopCTR_OrderedDescending      --- PASS
=== RUN   TestTopCTR_LimitRespected         --- PASS
=== RUN   TestTopCTR_NGreaterThanCampaigns  --- PASS
=== RUN   TestTopCPA_OrderedAscending       --- PASS
=== RUN   TestTopCPA_ExcludesZeroConversions--- PASS
=== RUN   TestTopCPA_LimitRespected         --- PASS
=== RUN   TestWriteCSV_HeaderAndRows        --- PASS
=== RUN   TestWriteCSV_NoCPAField           --- PASS
=== RUN   TestWriteCSV_EmptyList            --- PASS
=== RUN   TestWriteCSV_InvalidDir           --- PASS
=== RUN   TestEndToEnd_SampleData           --- PASS
PASS
ok      ad-performance-aggregator   0.065s
```

---

## Libraries Used

| Library | Usage |
|---------|-------|
| `bufio` | Large-buffer buffered I/O for efficient file reading |
| `bytes` | Zero-allocation field splitting in the hot path |
| `sync`  | `WaitGroup` for coordinating worker goroutines |
| `sort`  | Sorting campaign slices by CTR / CPA |
| `flag`  | CLI flag parsing |
| `strconv`, `math`, `os`, `io`, `fmt`, `runtime`, `path/filepath`, `time` | Standard utilities |

**No third-party packages are used.**

---

## Architecture & Design Decisions

### Concurrent pipeline

```
[File Reader] ──(batches of 50 000 lines)──> [Worker Pool (N = NumCPU)]
                                                         │
                                              partial map per worker
                                                         │
                                              [Merge goroutine] ──> final map
```

* The reader fills a buffered channel with `[]string` batches.
* Each worker owns a private `map[string]*CampaignStats`; no locking is needed.
* After all workers finish, the main goroutine merges partial maps in O(campaigns × workers) time — trivial because there are only 50 unique campaigns.

### Fast line parsing

Instead of `encoding/csv`, each line is split manually with `bytes.IndexByte`.  
This avoids per-row allocations from the CSV reader and is measurably faster on
hot paths with simple, well-known schemas.

### Memory efficiency

* `bufio.NewReaderSize` with a 32 MB kernel buffer minimises system-call overhead.
* The aggregated map only ever holds one `CampaignStats` struct per campaign — independent of file size.
* Batches are garbage-collected as they are consumed.

### Error handling

* File-not-found and I/O errors are fatal and reported with context.
* Malformed rows (wrong field count, non-numeric values, negative numbers) are silently skipped so a single bad line never aborts the run.

---

## Performance (1 GB file — 26 843 544 rows, 50 campaigns)

| Metric | Value |
|--------|-------|
| Wall-clock time | **2.51 s** |
| CPU utilisation | 438 % (≈ 4.4 cores out of 8) |
| Peak RSS memory | **~120 MB** |
| Machine | Intel Core i5-1135G7 @ 2.40 GHz, 8 logical cores |

---

## Output Files

### `results/top10_ctr.csv` — Top 10 campaigns by highest CTR

| campaign_id | total_impressions | total_clicks | total_spend | total_conversions | CTR | CPA |
|-------------|-------------------|--------------|-------------|-------------------|-----|-----|
| CMP005 | 13648608306 | 375627610 | 394780333.96 | 20403485 | 0.0275 | 19.35 |
| CMP022 | 13703365735 | 377109904 | 395899684.64 | 20480486 | 0.0275 | 19.33 |
| CMP023 | 13657508417 | 375769033 | 394203576.87 | 20390213 | 0.0275 | 19.33 |
| ... | | | | | | |

### `results/top10_cpa.csv` — Top 10 campaigns by lowest CPA (campaigns with conversions only)

| campaign_id | total_impressions | total_clicks | total_spend | total_conversions | CTR | CPA |
|-------------|-------------------|--------------|-------------|-------------------|-----|-----|
| CMP016 | 13686317849 | 375883156 | 393677129.86 | 20410131 | 0.0275 | 19.29 |
| CMP049 | 13678441909 | 375790166 | 393822976.90 | 20408613 | 0.0275 | 19.30 |
| CMP032 | 13707961325 | 376277379 | 395003523.04 | 20469062 | 0.0274 | 19.30 |
| ... | | | | | | |

---

## Docker (Optional)

```dockerfile
FROM golang:1.24-alpine AS builder
WORKDIR /app
COPY . .
RUN go build -o ad-performance-aggregator .

FROM alpine:3.19
WORKDIR /app
COPY --from=builder /app/ad-performance-aggregator .
ENTRYPOINT ["./ad-performance-aggregator"]
```

```bash
# Build image
docker build -t ad-performance-aggregator .

# Run (mount current directory so the container can read the CSV)
docker run --rm -v "$(pwd)":/data ad-performance-aggregator \
  --input /data/ad_data.csv --output /data/results
```
