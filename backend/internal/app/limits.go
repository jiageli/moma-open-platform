package app

import (
	"sync"
	"time"
)

type limitWindow struct {
	start time.Time
	rpm   int
	tpm   int
}

type RateLimiter struct {
	mu      sync.Mutex
	windows map[string]*limitWindow
}

func NewRateLimiter() *RateLimiter {
	return &RateLimiter{windows: map[string]*limitWindow{}}
}

type LimitDecision struct {
	Allowed       bool
	Dimension     string
	Current       int
	Limit         int
	RetryAfterSec int
}

func (l *RateLimiter) Check(key string, rpmLimit, tpmLimit *int, estimatedTokens int, now time.Time) LimitDecision {
	l.mu.Lock()
	defer l.mu.Unlock()
	w, ok := l.windows[key]
	if !ok || now.Sub(w.start) >= time.Minute {
		w = &limitWindow{start: now}
		l.windows[key] = w
	}
	retry := 60 - int(now.Sub(w.start).Seconds())
	if retry < 1 {
		retry = 1
	}
	if rpmLimit != nil && *rpmLimit >= 0 {
		if w.rpm+1 > *rpmLimit {
			return LimitDecision{Allowed: false, Dimension: "RPM", Current: w.rpm + 1, Limit: *rpmLimit, RetryAfterSec: retry}
		}
	}
	if tpmLimit != nil && *tpmLimit >= 0 {
		if w.tpm+estimatedTokens > *tpmLimit {
			return LimitDecision{Allowed: false, Dimension: "TPM", Current: w.tpm + estimatedTokens, Limit: *tpmLimit, RetryAfterSec: retry}
		}
	}
	w.rpm++
	if estimatedTokens < 1 {
		estimatedTokens = 1
	}
	w.tpm += estimatedTokens
	return LimitDecision{Allowed: true}
}

func (l *RateLimiter) AdjustTokens(key string, delta int, now time.Time) {
	if delta == 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	w, ok := l.windows[key]
	if !ok || now.Sub(w.start) >= time.Minute {
		return
	}
	w.tpm += delta
	if w.tpm < 0 {
		w.tpm = 0
	}
}

func (l *RateLimiter) Reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.windows = map[string]*limitWindow{}
}
