package runner

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/beranekio/openai-compatibility-tester/internal/config"
)

// maxCSVCellRunes keeps cells below the 32,767 character limit of common spreadsheet apps.
const maxCSVCellRunes = 32000

// Report is the machine-readable result of a run.
type Report struct {
	BaseURL   string        `json:"base_url"`
	StartedAt time.Time     `json:"started_at"`
	Total     int           `json:"total"`
	Passed    int           `json:"passed"`
	Failed    int           `json:"failed"`
	Suites    []SuiteReport `json:"suites"`
}

// SuiteReport describes one suite and the HTTP exchanges it issued.
type SuiteReport struct {
	Name      string           `json:"name"`
	Passed    bool             `json:"passed"`
	Error     string           `json:"error,omitempty"`
	ElapsedMS int64            `json:"elapsed_ms"`
	Exchanges []ExchangeReport `json:"exchanges"`
}

// ExchangeReport is one recorded HTTP request and its response.
type ExchangeReport struct {
	Request   RequestReport   `json:"request"`
	Response  *ResponseReport `json:"response,omitempty"`
	Error     string          `json:"error,omitempty"`
	ElapsedMS int64           `json:"elapsed_ms"`
}

// RequestReport holds the request line and body. Body is embedded JSON when the
// payload is valid JSON, a string for other text, and a placeholder for binary data.
type RequestReport struct {
	Method        string `json:"method"`
	URL           string `json:"url"`
	ContentType   string `json:"content_type,omitempty"`
	Body          any    `json:"body,omitempty"`
	BodyTruncated bool   `json:"body_truncated,omitempty"`
}

// ResponseReport holds the response status and body, encoded like RequestReport.Body.
type ResponseReport struct {
	Status        int    `json:"status"`
	ContentType   string `json:"content_type,omitempty"`
	Body          any    `json:"body,omitempty"`
	BodyTruncated bool   `json:"body_truncated,omitempty"`
}

// NewReport builds a report from suite results.
func NewReport(cfg *config.Config, startedAt time.Time, results []Result) Report {
	report := Report{
		BaseURL:   cfg.BaseURL,
		StartedAt: startedAt.UTC(),
		Total:     len(results),
		Suites:    make([]SuiteReport, 0, len(results)),
	}
	for _, result := range results {
		suite := SuiteReport{
			Name:      result.Name,
			Passed:    result.Passed,
			ElapsedMS: result.Elapsed.Milliseconds(),
			Exchanges: make([]ExchangeReport, 0, len(result.Exchanges)),
		}
		if result.Error != nil {
			suite.Error = result.Error.Error()
		}
		if result.Passed {
			report.Passed++
		} else {
			report.Failed++
		}
		for _, exchange := range result.Exchanges {
			entry := ExchangeReport{
				Request: RequestReport{
					Method:        exchange.Method,
					URL:           exchange.URL,
					ContentType:   exchange.RequestContentType,
					Body:          bodyValue(exchange.RequestBody, exchange.RequestTruncated),
					BodyTruncated: exchange.RequestTruncated,
				},
				Error:     exchange.Error,
				ElapsedMS: exchange.Elapsed.Milliseconds(),
			}
			if exchange.Status != 0 {
				entry.Response = &ResponseReport{
					Status:        exchange.Status,
					ContentType:   exchange.ResponseContentType,
					Body:          bodyValue(exchange.ResponseBody, exchange.ResponseTruncated),
					BodyTruncated: exchange.ResponseTruncated,
				}
			}
			suite.Exchanges = append(suite.Exchanges, entry)
		}
		report.Suites = append(report.Suites, suite)
	}
	return report
}

// WriteJSONReport writes the report as indented JSON.
func WriteJSONReport(path string, report Report) error {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		return fmt.Errorf("encode JSON report: %w", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("write JSON report: %w", err)
	}
	return nil
}

// WriteCSVReport writes one row per suite: suite, PASS/FAIL, requests, responses, error.
// The file starts with a UTF-8 byte order mark so spreadsheet apps detect the encoding.
func WriteCSVReport(path string, report Report) error {
	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF")
	writer := csv.NewWriter(&buf)
	rows := [][]string{{"suite", "passed", "request", "response", "error"}}
	for _, suite := range report.Suites {
		status := "PASS"
		if !suite.Passed {
			status = "FAIL"
		}
		requests := make([]string, 0, len(suite.Exchanges))
		responses := make([]string, 0, len(suite.Exchanges))
		for _, exchange := range suite.Exchanges {
			requests = append(requests, joinLines(
				exchange.Request.Method+" "+exchange.Request.URL,
				bodyCell(exchange.Request.Body),
			))
			responses = append(responses, responseCell(exchange))
		}
		rows = append(rows, []string{
			suite.Name,
			status,
			csvCell(strings.Join(requests, "\n\n")),
			csvCell(strings.Join(responses, "\n\n")),
			csvCell(suite.Error),
		})
	}
	if err := writer.WriteAll(rows); err != nil {
		return fmt.Errorf("encode CSV report: %w", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("write CSV report: %w", err)
	}
	return nil
}

// prepareReportPaths creates parent directories up front so a bad path fails before any suite runs.
func prepareReportPaths(cfg *config.Config) error {
	for _, path := range []string{cfg.ReportJSON, cfg.ReportCSV} {
		if path == "" {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fmt.Errorf("prepare report path %q: %w", path, err)
		}
	}
	return nil
}

func writeReports(cfg *config.Config, startedAt time.Time, results []Result) error {
	if cfg.ReportJSON == "" && cfg.ReportCSV == "" {
		return nil
	}
	report := NewReport(cfg, startedAt, results)
	if cfg.ReportJSON != "" {
		if err := WriteJSONReport(cfg.ReportJSON, report); err != nil {
			return err
		}
	}
	if cfg.ReportCSV != "" {
		if err := WriteCSVReport(cfg.ReportCSV, report); err != nil {
			return err
		}
	}
	return nil
}

func bodyValue(body []byte, truncated bool) any {
	if len(body) == 0 {
		return nil
	}
	if !truncated && json.Valid(body) {
		return json.RawMessage(body)
	}
	if text, ok := bodyText(body, truncated); ok {
		return text
	}
	return fmt.Sprintf("<%d bytes of binary data>", len(body))
}

// bodyText returns the body as text. A truncated body may end mid-rune, so trailing
// bytes of an incomplete rune are dropped before deciding whether the body is text.
func bodyText(body []byte, truncated bool) (string, bool) {
	if truncated {
		for i := 0; i < utf8.UTFMax && len(body) > 0 && !utf8.Valid(body); i++ {
			body = body[:len(body)-1]
		}
	}
	if !utf8.Valid(body) {
		return "", false
	}
	return string(body), true
}

func bodyCell(body any) string {
	switch value := body.(type) {
	case nil:
		return ""
	case json.RawMessage:
		return string(value)
	case string:
		return value
	default:
		return fmt.Sprint(value)
	}
}

func responseCell(exchange ExchangeReport) string {
	if exchange.Response == nil {
		return "error: " + exchange.Error
	}
	statusLine := fmt.Sprintf("%d", exchange.Response.Status)
	if exchange.Response.ContentType != "" {
		statusLine += " " + exchange.Response.ContentType
	}
	return joinLines(statusLine, bodyCell(exchange.Response.Body))
}

func joinLines(first, second string) string {
	if second == "" {
		return first
	}
	return first + "\n" + second
}

func csvCell(value string) string {
	if utf8.RuneCountInString(value) <= maxCSVCellRunes {
		return value
	}
	return string([]rune(value)[:maxCSVCellRunes]) + "\n[truncated]"
}
