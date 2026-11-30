package runner

import (
	"bytes"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/openai/openai-go/v3/option"
)

// maxRecordedBodyBytes caps how much of each request and response body is kept for reports.
const maxRecordedBodyBytes = 1 << 20

// Exchange is one HTTP request/response pair issued while a suite ran.
// Headers are deliberately not recorded so credentials never reach a report.
type Exchange struct {
	Method              string
	URL                 string
	RequestContentType  string
	RequestBody         []byte
	RequestTruncated    bool
	Status              int
	ResponseContentType string
	ResponseBody        []byte
	ResponseTruncated   bool
	Error               string
	// Elapsed is the time until response headers arrived (or the request failed).
	Elapsed time.Duration
}

// recorder captures the HTTP exchanges made through the SDK client.
type recorder struct {
	mu        sync.Mutex
	exchanges []*Exchange
}

func (r *recorder) middleware(req *http.Request, next option.MiddlewareNext) (*http.Response, error) {
	exchange := &Exchange{
		Method:             req.Method,
		URL:                req.URL.String(),
		RequestContentType: req.Header.Get("Content-Type"),
	}
	if req.Body != nil && req.Body != http.NoBody {
		body, err := io.ReadAll(req.Body)
		_ = req.Body.Close()
		if err != nil {
			return nil, err
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.GetBody = func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(body)), nil
		}
		exchange.RequestBody, exchange.RequestTruncated = capBody(body)
	}

	r.mu.Lock()
	r.exchanges = append(r.exchanges, exchange)
	r.mu.Unlock()

	start := time.Now()
	resp, err := next(req)

	r.mu.Lock()
	exchange.Elapsed = time.Since(start)
	if err != nil {
		exchange.Error = err.Error()
	}
	if resp != nil {
		exchange.Status = resp.StatusCode
		exchange.ResponseContentType = resp.Header.Get("Content-Type")
	}
	r.mu.Unlock()

	if resp != nil && resp.Body != nil {
		resp.Body = &recordingBody{ReadCloser: resp.Body, recorder: r, exchange: exchange}
	}
	return resp, err
}

func (r *recorder) appendResponse(exchange *Exchange, chunk []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()

	remaining := maxRecordedBodyBytes - len(exchange.ResponseBody)
	if len(chunk) > remaining {
		chunk = chunk[:remaining]
		exchange.ResponseTruncated = true
	}
	exchange.ResponseBody = append(exchange.ResponseBody, chunk...)
}

// drain returns the exchanges recorded since the previous call and resets the recorder.
func (r *recorder) drain() []Exchange {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := make([]Exchange, len(r.exchanges))
	for i, exchange := range r.exchanges {
		out[i] = *exchange
		out[i].ResponseBody = bytes.Clone(exchange.ResponseBody)
	}
	r.exchanges = nil
	return out
}

// recordingBody copies response bytes into the recorder as the SDK reads them,
// so streamed responses are captured without buffering ahead of the caller.
type recordingBody struct {
	io.ReadCloser
	recorder *recorder
	exchange *Exchange
}

func (b *recordingBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		b.recorder.appendResponse(b.exchange, p[:n])
	}
	return n, err
}

func capBody(body []byte) ([]byte, bool) {
	if len(body) > maxRecordedBodyBytes {
		return bytes.Clone(body[:maxRecordedBodyBytes]), true
	}
	return body, false
}
