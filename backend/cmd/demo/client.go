package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	requestTimeout = time.Minute
	// maxAttempts bounds the repeated requests after 429.
	maxAttempts = 5
	// minRetryWait replaces a missing or very short Retry-After.
	minRetryWait = 5 * time.Second
)

// apiError is an answer of a service with an error status.
type apiError struct {
	Method, Path string
	Status       int
	Message      string
	Fields       map[string]string
}

func (e *apiError) Error() string {
	text := fmt.Sprintf("%s %s: status %d: %s", e.Method, e.Path, e.Status, e.Message)
	if len(e.Fields) > 0 {
		text += fmt.Sprintf(" %v", e.Fields)
	}
	return text
}

func hasStatus(err error, status int) bool {
	var answer *apiError
	return errors.As(err, &answer) && answer.Status == status
}

// client calls a JSON API as one user (session cookie) or with an API key.
type client struct {
	base   string
	key    string
	http   *http.Client
	logger *slog.Logger
}

func newClient(base, key string, logger *slog.Logger) (*client, error) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("%q is not an address like http://localhost:8080", base)
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &client{
		base: strings.TrimRight(base, "/"), key: key, logger: logger,
		http: &http.Client{Jar: jar, Timeout: requestTimeout},
	}, nil
}

// call sends in as JSON and decodes the answer into out; both may be nil. When
// the service asks to slow down, the request waits and goes again.
func (c *client) call(ctx context.Context, method, path string, in, out any) error {
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return fmt.Errorf("encode %s %s: %w", method, path, err)
		}
	}
	for attempt := 1; ; attempt++ {
		wait, err := c.once(ctx, method, path, body, out)
		if !hasStatus(err, http.StatusTooManyRequests) || attempt == maxAttempts {
			return err
		}
		c.logger.Info("the limit of requests is reached, waiting", "path", path, "wait", wait)
		if err := sleep(ctx, wait); err != nil {
			return err
		}
	}
}

func (c *client) once(ctx context.Context, method, path string, body []byte, out any) (retryAfter time.Duration, err error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= http.StatusBadRequest {
		answer := struct {
			Error  string            `json:"error"`
			Fields map[string]string `json:"fields"`
		}{}
		// A proxy may answer with HTML; the status is enough then.
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&answer)
		return parseRetryAfter(resp.Header.Get("Retry-After")), &apiError{
			Method: method, Path: path, Status: resp.StatusCode, Message: answer.Error, Fields: answer.Fields,
		}
	}
	if out == nil {
		return 0, nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return 0, fmt.Errorf("decode the answer of %s %s: %w", method, path, err)
	}
	return 0, nil
}

// parseRetryAfter reads the seconds of the header.
func parseRetryAfter(value string) time.Duration {
	seconds, err := strconv.Atoi(value)
	if err != nil {
		seconds = 0
	}
	return max(time.Duration(seconds)*time.Second, minRetryWait)
}

// listAll reads all pages of a list. The path must not have a query.
func listAll[T any](ctx context.Context, c *client, path string) ([]T, error) {
	var all []T
	query := url.Values{"limit": {"100"}}
	for {
		var page struct {
			Items      []T     `json:"items"`
			NextCursor *string `json:"nextCursor"`
		}
		if err := c.call(ctx, http.MethodGet, path+"?"+query.Encode(), nil, &page); err != nil {
			return nil, err
		}
		all = slices.Concat(all, page.Items)
		if page.NextCursor == nil {
			return all, nil
		}
		query.Set("cursor", *page.NextCursor)
	}
}

// putFile uploads a file to a signed address. The address gives access to the
// storage, so it stays out of the errors. The file goes to the address via, if there is
// one: the signature covers only the name of the site, which stays in the header.
func putFile(ctx context.Context, target, via, path, contentType string) error {
	file, err := os.Open(path) //nolint:gosec // our own temporary file
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, target, file)
	if err != nil {
		return errors.New("the upload address is not valid")
	}
	if via != "" {
		to, err := url.Parse(via)
		if err != nil {
			return fmt.Errorf("the address for uploads: %w", err)
		}
		req.Host = req.URL.Host
		req.URL.Scheme, req.URL.Host = to.Scheme, to.Host
	}
	req.ContentLength = info.Size()
	req.Header.Set("Content-Type", contentType)
	site := req.URL.Scheme + "://" + req.URL.Host

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		var failed *url.Error
		if errors.As(err, &failed) {
			err = failed.Err
		}
		return fmt.Errorf("upload through %s (is the site running?): %w", site, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("upload through %s: status %d", site, resp.StatusCode)
	}
	return nil
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
