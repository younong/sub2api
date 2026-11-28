package service

import (
	"net/http"
	"net/http/httptrace"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const openAIUpstreamTimingKey = "openai_upstream_http_timing"

func (s *OpenAIGatewayService) doTimedOpenAIUpstream(c *gin.Context, req *http.Request, proxyURL string, account *Account) (*http.Response, error) {
	var mu sync.Mutex
	var wroteRequestAt time.Time
	trace := &httptrace.ClientTrace{
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			mu.Lock()
			defer mu.Unlock()
			wroteRequestAt = time.Time{}
			if info.Err == nil {
				wroteRequestAt = time.Now()
			}
		},
	}
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
	startedAt := time.Now()
	resp, err := s.doOpenAIUpstream(req, proxyURL, account)
	returnedAt := time.Now()
	elapsed := returnedAt.Sub(startedAt).Milliseconds()
	SetOpsLatencyMs(c, OpsUpstreamLatencyMsKey, elapsed)
	if c == nil {
		return resp, err
	}

	fields := []zap.Field{zap.Int64("upstream_request_bytes", req.ContentLength)}
	mu.Lock()
	writtenAt := wroteRequestAt
	mu.Unlock()
	if !writtenAt.IsZero() && !writtenAt.After(returnedAt) {
		fields = append(fields, zap.Int64("upstream_request_written_ms", writtenAt.Sub(startedAt).Milliseconds()))
	}
	if resp != nil {
		fields = append(fields, zap.Int("upstream_status", resp.StatusCode), zap.Int64("upstream_response_headers_ms", elapsed))
		if !writtenAt.IsZero() && !writtenAt.After(returnedAt) {
			fields = append(fields, zap.Int64("upstream_written_to_headers_ms", returnedAt.Sub(writtenAt).Milliseconds()))
		}
	}
	c.Set(openAIUpstreamTimingKey, fields)
	return resp, err
}

// TakeOpenAIUpstreamTimingFields consumes the HTTP timing for the current forwarding attempt.
func TakeOpenAIUpstreamTimingFields(c *gin.Context) []zap.Field {
	value, ok := c.Get(openAIUpstreamTimingKey)
	if !ok || value == nil {
		return nil
	}
	c.Set(openAIUpstreamTimingKey, nil)
	fields, _ := value.([]zap.Field)
	return fields
}
