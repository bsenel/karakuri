package cliagent

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/bsenel/karakuri/internal/core/providerquota"
)

var _ providerquota.Reader = (*ClaudeCode)(nil)

// The shape of a rate_limit_event line is taken from the documentation read on
// 2026-12-19 (the Phase 53 step 1 finding in docs/roadmap.md). No real line has
// been seen on this deployment, so the key naming the window is accepted in
// both spellings the two SDK references suggest.
type claudeRateLimitEvent struct {
	Type string `json:"type"`
	Info struct {
		RateLimitType      string   `json:"rateLimitType"`
		RateLimitTypeSnake string   `json:"rate_limit_type"`
		ResetsAt           *int64   `json:"resetsAt"`
		Utilization        *float64 `json:"utilization"`
	} `json:"rate_limit_info"`
}

// observeRateLimit keeps what a stream line says about a quota window, in place
// of what was known of that window. Any other line, and an event that names no
// window or says neither a share nor a reset, changes nothing.
func (c *ClaudeCode) observeRateLimit(line string) {
	var evt claudeRateLimitEvent
	if json.Unmarshal([]byte(strings.TrimSpace(line)), &evt) != nil || evt.Type != "rate_limit_event" {
		return
	}
	window := providerquota.Window{Name: evt.Info.RateLimitType, ObservedAt: c.clock()}
	if window.Name == "" {
		window.Name = evt.Info.RateLimitTypeSnake
	}
	if share := evt.Info.Utilization; share != nil && *share >= 0 && *share <= 1 {
		window.UsedShare = share
	}
	if evt.Info.ResetsAt != nil {
		reset := time.Unix(*evt.Info.ResetsAt, 0)
		window.ResetsAt = &reset
		if length, ok := windowLength(window.Name); ok {
			start := reset.Add(-length)
			window.StartsAt = &start
		}
	}
	if window.Name == "" || (window.UsedShare == nil && window.ResetsAt == nil) {
		return
	}

	c.quotaMu.Lock()
	defer c.quotaMu.Unlock()
	if c.windows == nil {
		c.windows = make(map[string]providerquota.Window)
	}
	c.windows[window.Name] = window
}

// Windows returns the quota windows the CLI's stream has reported that still
// hold, sorted by name.
func (c *ClaudeCode) Windows(context.Context) ([]providerquota.Window, error) {
	now := c.clock()

	c.quotaMu.Lock()
	defer c.quotaMu.Unlock()
	var held []providerquota.Window
	for _, window := range c.windows {
		if !now.Before(windowEnd(window)) {
			continue
		}
		// The caller gets its own values, not pointers into the adapter's state.
		if window.UsedShare != nil {
			share := *window.UsedShare
			window.UsedShare = &share
		}
		if window.StartsAt != nil {
			start := *window.StartsAt
			window.StartsAt = &start
		}
		if window.ResetsAt != nil {
			reset := *window.ResetsAt
			window.ResetsAt = &reset
		}
		held = append(held, window)
	}
	if len(held) == 0 {
		return nil, providerquota.ErrUnsupported
	}
	slices.SortFunc(held, func(a, b providerquota.Window) int { return strings.Compare(a.Name, b.Name) })
	return held, nil
}

// windowLength is the documented length of the window of that name. False means
// none is documented.
func windowLength(name string) (time.Duration, bool) {
	switch {
	case name == "five_hour":
		return 5 * time.Hour, true
	case strings.HasPrefix(name, "seven_day"):
		return 7 * 24 * time.Hour, true
	}
	return 0, false
}

// windowEnd is when an observation stops holding: at the window's reset, or,
// when none was said, one window length after it was observed. A name whose
// length is not documented gets the shortest one, so it is not believed longer
// than any window would be.
func windowEnd(window providerquota.Window) time.Time {
	if window.ResetsAt != nil {
		return *window.ResetsAt
	}
	length, ok := windowLength(window.Name)
	if !ok {
		length = 5 * time.Hour
	}
	return window.ObservedAt.Add(length)
}
