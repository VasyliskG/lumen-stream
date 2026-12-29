package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// item is a text, an image or a sound of a check.
type item struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Text  string `json:"text,omitempty"`
	Data  []byte `json:"data,omitempty"`
}

type finding struct {
	Analyzer    string  `json:"analyzer"`
	Category    string  `json:"category"`
	Confidence  float64 `json:"confidence"`
	Explanation string  `json:"explanation"`
	RuleID      *string `json:"ruleId"`
	Speech      *struct {
		IsExact *bool `json:"isExact"`
	} `json:"speech"`
}

type threshold struct {
	Category string  `json:"category"`
	ReviewAt float64 `json:"reviewAt"`
	RejectAt float64 `json:"rejectAt"`
}

type client struct {
	url, key string
	http     *http.Client
}

func newClient(url, key string) *client {
	// The service allows itself 30 seconds, and a request may also wait in a queue.
	return &client{url: strings.TrimRight(url, "/") + "/v1", key: key, http: &http.Client{Timeout: time.Minute}}
}

// check needs a new key every time: the service answers a repeated one from the database.
func (c *client) check(ctx context.Context, key string, items []item) (verdict string, findings []finding, err error) {
	var answer struct {
		Verdict  string    `json:"verdict"`
		Findings []finding `json:"findings"`
	}
	status, err := c.call(ctx, http.MethodPost, "/checks", key, map[string]any{"items": items}, &answer)
	if err != nil {
		return "", nil, err
	}
	if status != http.StatusCreated {
		return "", nil, fmt.Errorf("the check %s is an old one", key)
	}
	return answer.Verdict, answer.Findings, nil
}

// configure replaces all rules and thresholds of the client.
func (c *client) configure(ctx context.Context, v variant, rules []rule) error {
	var old []struct {
		ID string `json:"id"`
	}
	if _, err := c.call(ctx, http.MethodGet, "/rules", "", nil, &old); err != nil {
		return err
	}
	for _, r := range old {
		if _, err := c.call(ctx, http.MethodDelete, "/rules/"+r.ID, "", nil, nil); err != nil {
			return err
		}
	}
	if v.withRules {
		for _, r := range rules {
			if _, err := c.call(ctx, http.MethodPost, "/rules", "", r, nil); err != nil {
				return fmt.Errorf("rule %q: %w", r.Value, err)
			}
		}
	}
	thresholds := v.thresholds
	if thresholds == nil {
		thresholds = []threshold{}
	}
	_, err := c.call(ctx, http.MethodPut, "/thresholds", "", thresholds, nil)
	return err
}

func (c *client) call(ctx context.Context, method, path, key string, body, result any) (int, error) {
	var content io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		content = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.url+path, content)
	if err != nil {
		return 0, err
	}
	request.Header.Set("Authorization", "Bearer "+c.key)
	request.Header.Set("Content-Type", "application/json")
	if key != "" {
		request.Header.Set("Idempotency-Key", key)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return 0, err
	}
	defer func() { _ = response.Body.Close() }()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return 0, err
	}
	if response.StatusCode >= http.StatusMultipleChoices {
		return 0, fmt.Errorf("%s %s: status %d: %s", method, path, response.StatusCode, data)
	}
	if result == nil {
		return response.StatusCode, nil
	}
	return response.StatusCode, json.Unmarshal(data, result)
}
