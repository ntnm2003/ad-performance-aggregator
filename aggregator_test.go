package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// --------------------------------------------------------------------------
// helpers
// --------------------------------------------------------------------------

// writeTempCSV creates a temporary CSV file with the given content and returns
// its path. The caller is responsible for removing the file.
func writeTempCSV(t *testing.T, content string) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "ad_data_*.csv")
	if err != nil {
		t.Fatalf("creating temp file: %v", err)
	}
	if _, err := f.WriteString(content); err != nil {
		t.Fatalf("writing temp file: %v", err)
	}
	f.Close()
	return f.Name()
}

const sampleCSV = `campaign_id,date,impressions,clicks,spend,conversions
CMP001,2025-01-01,12000,300,45.50,12
CMP002,2025-01-01,8000,120,28.00,4
CMP001,2025-01-02,14000,340,48.20,15
CMP003,2025-01-01,5000,60,15.00,3
CMP002,2025-01-02,8500,150,31.00,5
`

// --------------------------------------------------------------------------
// parseLine
// --------------------------------------------------------------------------

func TestParseLine_ValidRow(t *testing.T) {
	line := "CMP001,2025-01-01,12000,300,45.50,12"
	id, imp, clicks, spend, conv, ok := parseLine(line)
	if !ok {
		t.Fatal("expected ok=true for valid row")
	}
	if id != "CMP001" {
		t.Errorf("campaign_id: got %q want %q", id, "CMP001")
	}
	if imp != 12000 {
		t.Errorf("impressions: got %d want 12000", imp)
	}
	if clicks != 300 {
		t.Errorf("clicks: got %d want 300", clicks)
	}
	if math.Abs(spend-45.50) > 1e-9 {
		t.Errorf("spend: got %f want 45.50", spend)
	}
	if conv != 12 {
		t.Errorf("conversions: got %d want 12", conv)
	}
}

func TestParseLine_MissingFields(t *testing.T) {
	_, _, _, _, _, ok := parseLine("CMP001,2025-01-01,12000,300")
	if ok {
		t.Error("expected ok=false for row with missing fields")
	}
}

func TestParseLine_NonNumericImpressions(t *testing.T) {
	_, _, _, _, _, ok := parseLine("CMP001,2025-01-01,abc,300,45.50,12")
	if ok {
		t.Error("expected ok=false for non-numeric impressions")
	}
}

func TestParseLine_NegativeValues(t *testing.T) {
	cases := []string{
		"CMP001,2025-01-01,-1,300,45.50,12",
		"CMP001,2025-01-01,12000,-1,45.50,12",
		"CMP001,2025-01-01,12000,300,-1.00,12",
		"CMP001,2025-01-01,12000,300,45.50,-1",
	}
	for _, line := range cases {
		_, _, _, _, _, ok := parseLine(line)
		if ok {
			t.Errorf("expected ok=false for line with negative value: %s", line)
		}
	}
}

func TestParseLine_EmptyLine(t *testing.T) {
	_, _, _, _, _, ok := parseLine("")
	if ok {
		t.Error("expected ok=false for empty line")
	}
}

// --------------------------------------------------------------------------
// AggregateCSV
// --------------------------------------------------------------------------

func TestAggregateCSV_BasicAggregation(t *testing.T) {
	path := writeTempCSV(t, sampleCSV)
	stats, err := AggregateCSV(path)
	if err != nil {
		t.Fatalf("AggregateCSV error: %v", err)
	}

	if len(stats) != 3 {
		t.Errorf("expected 3 campaigns, got %d", len(stats))
	}

	// CMP001: 12000+14000=26000 imp, 300+340=640 clicks, 45.50+48.20=93.70 spend, 12+15=27 conv
	c1 := stats["CMP001"]
	if c1 == nil {
		t.Fatal("CMP001 not found")
	}
	if c1.TotalImpressions != 26000 {
		t.Errorf("CMP001 impressions: got %d want 26000", c1.TotalImpressions)
	}
	if c1.TotalClicks != 640 {
		t.Errorf("CMP001 clicks: got %d want 640", c1.TotalClicks)
	}
	if math.Abs(c1.TotalSpend-93.70) > 1e-6 {
		t.Errorf("CMP001 spend: got %.6f want 93.70", c1.TotalSpend)
	}
	if c1.TotalConversions != 27 {
		t.Errorf("CMP001 conversions: got %d want 27", c1.TotalConversions)
	}

	// CMP002: 8000+8500=16500 imp, 120+150=270 clicks, 28+31=59 spend, 4+5=9 conv
	c2 := stats["CMP002"]
	if c2 == nil {
		t.Fatal("CMP002 not found")
	}
	if c2.TotalImpressions != 16500 {
		t.Errorf("CMP002 impressions: got %d want 16500", c2.TotalImpressions)
	}

	// CMP003: single row
	c3 := stats["CMP003"]
	if c3 == nil {
		t.Fatal("CMP003 not found")
	}
	if c3.TotalImpressions != 5000 {
		t.Errorf("CMP003 impressions: got %d want 5000", c3.TotalImpressions)
	}
}

func TestAggregateCSV_CTRComputed(t *testing.T) {
	path := writeTempCSV(t, sampleCSV)
	stats, err := AggregateCSV(path)
	if err != nil {
		t.Fatalf("AggregateCSV error: %v", err)
	}

	// CMP001: CTR = 640/26000 ≈ 0.024615
	c1 := stats["CMP001"]
	expectedCTR := float64(640) / float64(26000)
	if math.Abs(c1.CTR-expectedCTR) > 1e-9 {
		t.Errorf("CMP001 CTR: got %.9f want %.9f", c1.CTR, expectedCTR)
	}
}

func TestAggregateCSV_CPAComputed(t *testing.T) {
	path := writeTempCSV(t, sampleCSV)
	stats, err := AggregateCSV(path)
	if err != nil {
		t.Fatalf("AggregateCSV error: %v", err)
	}

	// CMP001: CPA = 93.70/27 ≈ 3.470370
	c1 := stats["CMP001"]
	if !c1.HasCPA {
		t.Error("CMP001 should have CPA (conversions > 0)")
	}
	expectedCPA := 93.70 / 27.0
	if math.Abs(c1.CPA-expectedCPA) > 1e-6 {
		t.Errorf("CMP001 CPA: got %.9f want %.9f", c1.CPA, expectedCPA)
	}
}

func TestAggregateCSV_ZeroConversionsNoCPA(t *testing.T) {
	csv := `campaign_id,date,impressions,clicks,spend,conversions
CMP001,2025-01-01,10000,100,50.00,0
`
	path := writeTempCSV(t, csv)
	stats, err := AggregateCSV(path)
	if err != nil {
		t.Fatalf("AggregateCSV error: %v", err)
	}
	c := stats["CMP001"]
	if c == nil {
		t.Fatal("CMP001 not found")
	}
	if c.HasCPA {
		t.Error("expected HasCPA=false for campaign with zero conversions")
	}
}

func TestAggregateCSV_MalformedRowsSkipped(t *testing.T) {
	csv := `campaign_id,date,impressions,clicks,spend,conversions
CMP001,2025-01-01,12000,300,45.50,12
BADROW
CMP001,2025-01-02,abc,200,30.00,5
CMP002,2025-01-01,8000,120,28.00,4
`
	path := writeTempCSV(t, csv)
	stats, err := AggregateCSV(path)
	if err != nil {
		t.Fatalf("AggregateCSV error: %v", err)
	}
	// Only valid rows for CMP001 (first row) and CMP002 should be counted.
	if len(stats) != 2 {
		t.Errorf("expected 2 campaigns, got %d", len(stats))
	}
	if stats["CMP001"].TotalImpressions != 12000 {
		t.Errorf("CMP001 impressions: got %d want 12000", stats["CMP001"].TotalImpressions)
	}
}

func TestAggregateCSV_FileNotFound(t *testing.T) {
	_, err := AggregateCSV("/nonexistent/path/ad_data.csv")
	if err == nil {
		t.Error("expected an error for missing file")
	}
}

func TestAggregateCSV_OnlyHeader(t *testing.T) {
	csv := "campaign_id,date,impressions,clicks,spend,conversions\n"
	path := writeTempCSV(t, csv)
	stats, err := AggregateCSV(path)
	if err != nil {
		t.Fatalf("AggregateCSV error: %v", err)
	}
	if len(stats) != 0 {
		t.Errorf("expected 0 campaigns for header-only file, got %d", len(stats))
	}
}

// --------------------------------------------------------------------------
// TopCTR
// --------------------------------------------------------------------------

func TestTopCTR_OrderedDescending(t *testing.T) {
	path := writeTempCSV(t, sampleCSV)
	stats, _ := AggregateCSV(path)

	top := TopCTR(stats, 10)
	for i := 1; i < len(top); i++ {
		if top[i-1].CTR < top[i].CTR {
			t.Errorf("TopCTR not sorted descending at index %d: %.6f < %.6f",
				i, top[i-1].CTR, top[i].CTR)
		}
	}
}

func TestTopCTR_LimitRespected(t *testing.T) {
	path := writeTempCSV(t, sampleCSV)
	stats, _ := AggregateCSV(path)

	top := TopCTR(stats, 2)
	if len(top) != 2 {
		t.Errorf("TopCTR(n=2): got %d results, want 2", len(top))
	}
}

func TestTopCTR_NGreaterThanCampaigns(t *testing.T) {
	path := writeTempCSV(t, sampleCSV)
	stats, _ := AggregateCSV(path)

	top := TopCTR(stats, 100)
	if len(top) != len(stats) {
		t.Errorf("TopCTR(n=100): got %d results, want %d", len(top), len(stats))
	}
}

// --------------------------------------------------------------------------
// TopCPA
// --------------------------------------------------------------------------

func TestTopCPA_OrderedAscending(t *testing.T) {
	path := writeTempCSV(t, sampleCSV)
	stats, _ := AggregateCSV(path)

	top := TopCPA(stats, 10)
	for i := 1; i < len(top); i++ {
		if top[i-1].CPA > top[i].CPA {
			t.Errorf("TopCPA not sorted ascending at index %d: %.6f > %.6f",
				i, top[i-1].CPA, top[i].CPA)
		}
	}
}

func TestTopCPA_ExcludesZeroConversions(t *testing.T) {
	csv := `campaign_id,date,impressions,clicks,spend,conversions
CMP001,2025-01-01,10000,100,50.00,0
CMP002,2025-01-01,8000,80,40.00,4
CMP003,2025-01-01,6000,60,30.00,3
`
	path := writeTempCSV(t, csv)
	stats, _ := AggregateCSV(path)

	top := TopCPA(stats, 10)
	for _, s := range top {
		if !s.HasCPA {
			t.Errorf("TopCPA includes campaign with no CPA: %s", s.CampaignID)
		}
	}
	if len(top) != 2 {
		t.Errorf("TopCPA: got %d results, want 2 (CMP001 excluded)", len(top))
	}
}

func TestTopCPA_LimitRespected(t *testing.T) {
	path := writeTempCSV(t, sampleCSV)
	stats, _ := AggregateCSV(path)

	top := TopCPA(stats, 1)
	if len(top) != 1 {
		t.Errorf("TopCPA(n=1): got %d results, want 1", len(top))
	}
}

// --------------------------------------------------------------------------
// WriteCSV
// --------------------------------------------------------------------------

func TestWriteCSV_HeaderAndRows(t *testing.T) {
	campaigns := []*CampaignStats{
		{
			CampaignID:       "CMP001",
			TotalImpressions: 26000,
			TotalClicks:      640,
			TotalSpend:       93.70,
			TotalConversions: 27,
			CTR:              640.0 / 26000.0,
			CPA:              93.70 / 27.0,
			HasCPA:           true,
		},
	}

	dir := t.TempDir()
	outPath := filepath.Join(dir, "test_output.csv")

	if err := WriteCSV(outPath, campaigns); err != nil {
		t.Fatalf("WriteCSV error: %v", err)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("reading output: %v", err)
	}

	content := string(data)
	lines := strings.Split(strings.TrimSpace(content), "\n")
	if len(lines) != 2 {
		t.Errorf("expected 2 lines (header + 1 row), got %d", len(lines))
	}

	expectedHeader := "campaign_id,total_impressions,total_clicks,total_spend,total_conversions,CTR,CPA"
	if lines[0] != expectedHeader {
		t.Errorf("header mismatch:\ngot  %q\nwant %q", lines[0], expectedHeader)
	}

	if !strings.HasPrefix(lines[1], "CMP001,") {
		t.Errorf("first data row does not start with CMP001: %s", lines[1])
	}
}

func TestWriteCSV_NoCPAField(t *testing.T) {
	campaigns := []*CampaignStats{
		{
			CampaignID:       "CMP001",
			TotalImpressions: 10000,
			TotalClicks:      100,
			TotalSpend:       50.00,
			TotalConversions: 0,
			CTR:              0.01,
			HasCPA:           false,
		},
	}

	dir := t.TempDir()
	outPath := filepath.Join(dir, "no_cpa.csv")

	if err := WriteCSV(outPath, campaigns); err != nil {
		t.Fatalf("WriteCSV error: %v", err)
	}

	data, _ := os.ReadFile(outPath)
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	// CPA column should be empty for zero conversions.
	if !strings.HasSuffix(lines[1], ",") {
		t.Errorf("expected CPA column to be empty (trailing comma), got: %s", lines[1])
	}
}

func TestWriteCSV_EmptyList(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "empty.csv")

	if err := WriteCSV(outPath, []*CampaignStats{}); err != nil {
		t.Fatalf("WriteCSV error: %v", err)
	}

	data, _ := os.ReadFile(outPath)
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		t.Errorf("expected 1 line (header only), got %d", len(lines))
	}
}

func TestWriteCSV_InvalidDir(t *testing.T) {
	err := WriteCSV("/nonexistent_dir/out.csv", []*CampaignStats{})
	if err == nil {
		t.Error("expected error when writing to invalid path")
	}
}

// --------------------------------------------------------------------------
// Integration: end-to-end with sample data
// --------------------------------------------------------------------------

func TestEndToEnd_SampleData(t *testing.T) {
	path := writeTempCSV(t, sampleCSV)
	stats, err := AggregateCSV(path)
	if err != nil {
		t.Fatalf("AggregateCSV: %v", err)
	}

	topCTR := TopCTR(stats, 10)
	topCPA := TopCPA(stats, 10)

	if len(topCTR) == 0 {
		t.Error("TopCTR returned empty list")
	}
	if len(topCPA) == 0 {
		t.Error("TopCPA returned empty list")
	}

	// Verify top CTR campaign has the highest CTR.
	for _, s := range topCTR[1:] {
		if s.CTR > topCTR[0].CTR {
			t.Errorf("top CTR campaign (%s=%.6f) not highest; found %.6f for %s",
				topCTR[0].CampaignID, topCTR[0].CTR, s.CTR, s.CampaignID)
		}
	}

	// Verify top CPA campaign has the lowest CPA.
	for _, s := range topCPA[1:] {
		if s.CPA < topCPA[0].CPA {
			t.Errorf("top CPA campaign (%s=%.6f) not lowest; found %.6f for %s",
				topCPA[0].CampaignID, topCPA[0].CPA, s.CPA, s.CampaignID)
		}
	}

	// Write output and verify files exist.
	dir := t.TempDir()
	if err := WriteCSV(filepath.Join(dir, "top10_ctr.csv"), topCTR); err != nil {
		t.Fatalf("WriteCSV CTR: %v", err)
	}
	if err := WriteCSV(filepath.Join(dir, "top10_cpa.csv"), topCPA); err != nil {
		t.Fatalf("WriteCSV CPA: %v", err)
	}

	for _, name := range []string{"top10_ctr.csv", "top10_cpa.csv"} {
		if _, err := os.Stat(filepath.Join(dir, name)); os.IsNotExist(err) {
			t.Errorf("output file not created: %s", name)
		}
	}
}

