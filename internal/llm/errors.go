package llm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ProviderError is a non-2xx answer from the API.
type ProviderError struct {
	Status     int
	Body       string
	RetryAfter time.Duration
}

func (e *ProviderError) Error() string {
	return fmt.Sprintf("provider error %d: %s", e.Status, truncate(e.Body, 400))
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func newProviderError(resp *http.Response) *ProviderError {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	e := &ProviderError{Status: resp.StatusCode, Body: string(b)}
	if v := resp.Header.Get("Retry-After"); v != "" {
		if s, err := strconv.Atoi(v); err == nil {
			e.RetryAfter = time.Duration(s) * time.Second
		}
	}
	return e
}

// Retryable reports whether trying the same request again can help.
func Retryable(err error) bool {
	var pe *ProviderError
	if errors.As(err, &pe) {
		switch pe.Status {
		case 408, 409, 429, 500, 502, 503, 504, 529:
			return true
		}
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	var ne net.Error
	return errors.As(err, &ne) || errors.Is(err, io.ErrUnexpectedEOF)
}

var overflowRe = regexp.MustCompile(`(?i)(prompt is too long|exceeds the context window|maximum context length|context[_ ]length[_ ]exceeded|too many tokens|input is too long|request too large|reduce the length)`)

// IsContextOverflow recognises "the conversation does not fit" across providers.
func IsContextOverflow(err error) bool {
	var pe *ProviderError
	if errors.As(err, &pe) {
		return (pe.Status == 400 || pe.Status == 413) && overflowRe.MatchString(pe.Body)
	}
	return err != nil && overflowRe.MatchString(err.Error())
}

// BackoffBase is the first retry delay; tests shorten it.
var BackoffBase = time.Second

// Backoff is the delay before retry number attempt (0-based).
func Backoff(attempt int, err error) time.Duration {
	var pe *ProviderError
	if errors.As(err, &pe) && pe.RetryAfter > 0 {
		return min(pe.RetryAfter, time.Minute)
	}
	return min(BackoffBase<<attempt, 30*time.Second)
}

func errMessage(m Model, partial Message, err error, ctx context.Context) Message {
	partial.Role = Assistant
	partial.Origin = m.Origin()
	partial.Stop = StopError
	if ctx.Err() != nil {
		partial.Stop = StopAborted
	}
	partial.Err = strings.TrimSpace(err.Error())
	return partial
}
