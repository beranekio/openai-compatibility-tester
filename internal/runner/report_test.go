package runner

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/beranekio/openai-compatibility-tester/internal/config"
	"github.com/beranekio/openai-compatibility-tester/internal/mockserver"
)

func runWithReports(t *testing.T, cfg *config.Config) ([]Result, Report) {
	t.Helper()

	if err := prepareReportPaths(cfg); err != nil {
		t.Fatalf("prepareReportPaths() error = %v", err)
	}
	runner := New(cfg)
	runner.Output = &bytes.Buffer{}
	startedAt := time.Now()
	results, err := runner.Run(context.Background())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if err := writeReports(cfg, startedAt, results); err != nil {
		t.Fatalf("writeReports() error = %v", err)
	}

	raw, err := os.ReadFile(cfg.ReportJSON)
	if err != nil {
		t.Fatalf("read JSON report error = %v", err)
	}
	if strings.Contains(string(raw), cfg.APIKey) {
		t.Fatalf("JSON report leaks the API key")
	}
	var report Report
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("JSON report is not valid JSON: %v", err)
	}
	return results, report
}

func readCSVReport(t *testing.T, path string) [][]string {
	t.Helper()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read CSV report error = %v", err)
	}
	body, ok := strings.CutPrefix(string(raw), "\xEF\xBB\xBF")
	if !ok {
		t.Fatalf("CSV report does not start with a UTF-8 byte order mark")
	}
	records, err := csv.NewReader(strings.NewReader(body)).ReadAll()
	if err != nil {
		t.Fatalf("CSV report is not valid CSV: %v", err)
	}
	return records
}

func suiteReport(t *testing.T, report Report, name string) SuiteReport {
	t.Helper()

	for _, suite := range report.Suites {
		if suite.Name == name {
			return suite
		}
	}
	t.Fatalf("report has no suite %q", name)
	return SuiteReport{}
}

func TestReportsRecordRequestsAndResponses(t *testing.T) {
	server := mockserver.New()
	t.Cleanup(server.Close)

	dir := t.TempDir()
	cfg := &config.Config{
		BaseURL:        server.BaseURL(),
		APIKey:         "report-secret-key",
		Model:          "gpt-4o-mini",
		ResponsesModel: "gpt-4o-mini",
		RequestTimeout: 30 * time.Second,
		Suites:         []string{"models", "chat_completions", "chat_completions_stream"},
		ReportJSON:     filepath.Join(dir, "nested", "report.json"),
		ReportCSV:      filepath.Join(dir, "report.csv"),
	}

	results, report := runWithReports(t, cfg)
	if code := ExitCode(results); code != 0 {
		t.Fatalf("ExitCode() = %d, want 0; summary:\n%s", code, FormatSummary(results))
	}
	if report.Total != 3 || report.Passed != 3 || report.Failed != 0 {
		t.Fatalf("report totals = %d/%d/%d, want 3 total, 3 passed, 0 failed", report.Total, report.Passed, report.Failed)
	}
	if report.BaseURL != cfg.BaseURL {
		t.Fatalf("report base_url = %q, want %q", report.BaseURL, cfg.BaseURL)
	}

	models := suiteReport(t, report, "models")
	if len(models.Exchanges) == 0 {
		t.Fatalf("models suite recorded no exchanges")
	}
	if got := models.Exchanges[0].Request; got.Method != "GET" || got.Body != nil {
		t.Fatalf("models request = %+v, want GET without a body", got)
	}

	chat := suiteReport(t, report, "chat_completions")
	if len(chat.Exchanges) != 1 {
		t.Fatalf("chat_completions recorded %d exchanges, want 1", len(chat.Exchanges))
	}
	exchange := chat.Exchanges[0]
	if exchange.Request.Method != "POST" || !strings.HasSuffix(exchange.Request.URL, "/chat/completions") {
		t.Fatalf("chat_completions request line = %s %s", exchange.Request.Method, exchange.Request.URL)
	}
	requestBody, ok := exchange.Request.Body.(map[string]any)
	if !ok || requestBody["model"] != "gpt-4o-mini" {
		t.Fatalf("chat_completions request body = %#v, want embedded JSON with the model", exchange.Request.Body)
	}
	if exchange.Response == nil || exchange.Response.Status != 200 {
		t.Fatalf("chat_completions response = %+v, want status 200", exchange.Response)
	}
	if responseBody, ok := exchange.Response.Body.(map[string]any); !ok || responseBody["choices"] == nil {
		t.Fatalf("chat_completions response body = %#v, want embedded JSON with choices", exchange.Response.Body)
	}

	stream := suiteReport(t, report, "chat_completions_stream")
	if len(stream.Exchanges) != 1 || stream.Exchanges[0].Response == nil {
		t.Fatalf("chat_completions_stream exchanges = %+v, want one exchange with a response", stream.Exchanges)
	}
	if text, ok := stream.Exchanges[0].Response.Body.(string); !ok || !strings.Contains(text, "data:") {
		t.Fatalf("chat_completions_stream response body = %#v, want the raw event stream", stream.Exchanges[0].Response.Body)
	}

	records := readCSVReport(t, cfg.ReportCSV)
	if len(records) != 4 {
		t.Fatalf("CSV report has %d records, want header plus 3 suites", len(records))
	}
	if got := strings.Join(records[0], ","); got != "suite,passed,request,response,error" {
		t.Fatalf("CSV header = %q", got)
	}
	row := records[2]
	if row[0] != "chat_completions" || row[1] != "PASS" || row[4] != "" {
		t.Fatalf("CSV chat_completions row = %q", row)
	}
	if !strings.HasPrefix(row[2], "POST ") || !strings.Contains(row[2], `"model"`) {
		t.Fatalf("CSV request cell = %q, want request line and JSON body", row[2])
	}
	if !strings.HasPrefix(row[3], "200") || !strings.Contains(row[3], `"choices"`) {
		t.Fatalf("CSV response cell = %q, want status line and JSON body", row[3])
	}
	for _, record := range records {
		for _, cell := range record {
			if strings.Contains(cell, cfg.APIKey) {
				t.Fatalf("CSV report leaks the API key")
			}
		}
	}
}

func TestReportsRecordFailures(t *testing.T) {
	server := mockserver.BrokenServer()
	t.Cleanup(server.Close)

	dir := t.TempDir()
	cfg := &config.Config{
		BaseURL:        server.BaseURL(),
		APIKey:         "report-secret-key",
		Model:          "gpt-4o-mini",
		RequestTimeout: 30 * time.Second,
		Suites:         []string{"error_responses"},
		ReportJSON:     filepath.Join(dir, "report.json"),
		ReportCSV:      filepath.Join(dir, "report.csv"),
	}

	results, report := runWithReports(t, cfg)
	if code := ExitCode(results); code != 1 {
		t.Fatalf("ExitCode() = %d, want 1; summary:\n%s", code, FormatSummary(results))
	}
	if report.Passed != 0 || report.Failed != 1 {
		t.Fatalf("report totals = %d passed, %d failed, want 0 and 1", report.Passed, report.Failed)
	}
	suite := suiteReport(t, report, "error_responses")
	if suite.Passed || suite.Error == "" {
		t.Fatalf("error_responses report = %+v, want a failure with an error message", suite)
	}
	if len(suite.Exchanges) == 0 {
		t.Fatalf("error_responses recorded no exchanges")
	}

	records := readCSVReport(t, cfg.ReportCSV)
	if len(records) != 2 || records[1][1] != "FAIL" || records[1][4] == "" {
		t.Fatalf("CSV records = %q, want one FAIL row with an error", records)
	}
}

func TestRunDoesNotRecordWithoutReport(t *testing.T) {
	server := mockserver.New()
	t.Cleanup(server.Close)

	cfg := &config.Config{
		BaseURL:        server.BaseURL(),
		APIKey:         "test-key",
		Model:          "gpt-4o-mini",
		RequestTimeout: 30 * time.Second,
		Suites:         []string{"models"},
	}

	runner := New(cfg)
	runner.Output = &bytes.Buffer{}
	results, err := runner.Run(context.Background())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(results) != 1 || results[0].Exchanges != nil {
		t.Fatalf("results = %+v, want no recorded exchanges", results)
	}
}

func TestRecorderCapsResponseBody(t *testing.T) {
	rec := &recorder{}
	exchange := &Exchange{}
	rec.exchanges = append(rec.exchanges, exchange)

	rec.appendResponse(exchange, bytes.Repeat([]byte("a"), maxRecordedBodyBytes-1))
	rec.appendResponse(exchange, []byte("bcd"))
	rec.appendResponse(exchange, []byte("e"))

	recorded := rec.drain()
	if len(recorded) != 1 {
		t.Fatalf("drain() returned %d exchanges, want 1", len(recorded))
	}
	if len(recorded[0].ResponseBody) != maxRecordedBodyBytes || !recorded[0].ResponseTruncated {
		t.Fatalf("recorded %d bytes, truncated = %v; want the cap and truncated", len(recorded[0].ResponseBody), recorded[0].ResponseTruncated)
	}
	if again := rec.drain(); len(again) != 0 {
		t.Fatalf("second drain() returned %d exchanges, want 0", len(again))
	}
}

func TestBodyValue(t *testing.T) {
	if got := bodyValue(nil, false); got != nil {
		t.Fatalf("bodyValue(empty) = %#v, want nil", got)
	}
	if got, ok := bodyValue([]byte(`{"a":1}`), false).(json.RawMessage); !ok || string(got) != `{"a":1}` {
		t.Fatalf("bodyValue(JSON) = %#v, want embedded JSON", got)
	}
	if got := bodyValue([]byte("data: hi\n\n"), false); got != "data: hi\n\n" {
		t.Fatalf("bodyValue(text) = %#v, want the text", got)
	}
	if got := bodyValue([]byte{0xff, 0xfe, 0x00}, false); got != "<3 bytes of binary data>" {
		t.Fatalf("bodyValue(binary) = %#v, want a placeholder", got)
	}
	// A truncated body may end in the middle of a multi-byte rune and must still be reported as text.
	truncated := []byte("caf\xc3")
	if got := bodyValue(truncated, true); got != "caf" {
		t.Fatalf("bodyValue(truncated text) = %#v, want %q", got, "caf")
	}
	// Truncated JSON is no longer valid JSON, so it is kept as a string.
	if got := bodyValue([]byte(`{"a":`), true); got != `{"a":` {
		t.Fatalf("bodyValue(truncated JSON) = %#v, want the raw text", got)
	}
}

func TestCSVCellTruncatesLongValues(t *testing.T) {
	short := strings.Repeat("é", maxCSVCellRunes)
	if got := csvCell(short); got != short {
		t.Fatalf("csvCell() changed a value at the limit")
	}
	long := strings.Repeat("é", maxCSVCellRunes+5)
	got := csvCell(long)
	if !strings.HasSuffix(got, "\n[truncated]") || strings.Count(got, "é") != maxCSVCellRunes {
		t.Fatalf("csvCell() kept %d runes, want %d plus a marker", strings.Count(got, "é"), maxCSVCellRunes)
	}
}
