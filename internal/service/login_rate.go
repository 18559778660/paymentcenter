package service

import (
	"sync"
	"time"
)

const (
	loginMaxFailsPerAccount = 5
	loginMaxFailsPerIP      = 20
	loginLockDuration       = 15 * time.Minute
)

type loginBucket struct {
	fails     int
	windowAt  time.Time
	lockUntil time.Time
}

type loginRateLimiter struct {
	mu    sync.Mutex
	byKey map[string]*loginBucket
}

func newLoginRateLimiter() *loginRateLimiter {
	return &loginRateLimiter{byKey: map[string]*loginBucket{}}
}

func (l *loginRateLimiter) allow(ip, username string) error {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pruneLocked(now)
	if l.blockedLocked(ip, now) || l.blockedLocked(ip+"|"+username, now) {
		return ErrLoginLocked
	}
	return nil
}

func (l *loginRateLimiter) fail(ip, username string) {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.hitLocked(ip, loginMaxFailsPerIP, now)
	l.hitLocked(ip+"|"+username, loginMaxFailsPerAccount, now)
}

func (l *loginRateLimiter) succeed(ip, username string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.byKey, ip+"|"+username)
}

func (l *loginRateLimiter) blockedLocked(key string, now time.Time) bool {
	b := l.byKey[key]
	return b != nil && now.Before(b.lockUntil)
}

func (l *loginRateLimiter) hitLocked(key string, maxFails int, now time.Time) {
	b := l.byKey[key]
	if b == nil || now.Sub(b.windowAt) > loginLockDuration {
		b = &loginBucket{windowAt: now}
		l.byKey[key] = b
	}
	b.fails++
	if b.fails >= maxFails {
		b.lockUntil = now.Add(loginLockDuration)
	}
}

func (l *loginRateLimiter) pruneLocked(now time.Time) {
	for key, b := range l.byKey {
		if now.After(b.lockUntil) && now.Sub(b.windowAt) > loginLockDuration {
			delete(l.byKey, key)
		}
	}
}
