package collector

import (
	"fmt"
	"strings"
	"time"

	"resty.dev/v3"
)

// NewClient returns the HTTP client shared by every collector. A request that
// is not answered with JSON fails, so a broken page is not mistaken for one
// without incidents.
func NewClient() *resty.Client {
	return resty.New().
		SetTimeout(20 * time.Second). // per attempt
		SetRetryCount(3).
		SetRetryWaitTime(2 * time.Second).
		SetRetryMaxWaitTime(8 * time.Second).
		AddResponseMiddleware(requireJSON)
}

func requireJSON(_ *resty.Client, res *resty.Response) error {
	if res.Err != nil {
		return nil // already reported
	}
	if !res.IsSuccess() {
		return fmt.Errorf("%s returned status %d", res.Request.URL, res.StatusCode())
	}
	if contentType := res.Header().Get("Content-Type"); !strings.Contains(contentType, "json") {
		return fmt.Errorf("%s returned %q instead of JSON", res.Request.URL, contentType)
	}
	return nil
}
