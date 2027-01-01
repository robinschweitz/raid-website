package registration

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Limits for resync requests the server sends to Rising-Gods (SC-027).
const (
	risingGodsResyncProfileInterval = 15 * time.Minute
	risingGodsResyncGlobalWindow    = time.Hour
	risingGodsResyncGlobalMax       = 20
	// risingGodsResyncAlreadyQueued is the profiler's answer for a profile
	// that is already waiting in its queue.
	risingGodsResyncAlreadyQueued = -102
)

var (
	// ErrResyncLimited means the server already asked Rising-Gods recently,
	// for this profile or for too many profiles; no request was sent.
	ErrResyncLimited = errors.New("rising-gods resync limit reached")
	// ErrResyncRequested marks an outdated-profile error for which a resync is
	// queued at Rising-Gods, so the user can simply retry shortly.
	ErrResyncRequested = errors.New("rising-gods resync requested")
)

// ProfileResyncer asks Rising-Gods to refresh the stored snapshot of a profile.
type ProfileResyncer interface {
	RequestResync(ctx context.Context, profileID string) error
}

// RequestResync queues the profile in the Rising-Gods profiler, the same call
// its profile page makes when it is opened (FR-7.7).
func (c RisingGodsClient) RequestResync(ctx context.Context, profileID string) error {
	id := strings.TrimSpace(profileID)
	if !isProfileNumber(id) {
		return ErrExternalInvalid
	}
	if !c.sharedCache().reserveResync(id, time.Now()) {
		return ErrResyncLimited
	}
	fetchCtx, cancel := context.WithTimeout(ctx, risingGodsFetchTimeout)
	defer cancel()
	body, err := c.send(fetchCtx, http.MethodPost, c.upstreamURL()+"/?profile=resync&id="+url.QueryEscape(id))
	if err != nil {
		return err
	}
	answer := strings.TrimSpace(body)
	result, err := strconv.Atoi(answer)
	if err != nil || (result < 0 && result != risingGodsResyncAlreadyQueued) {
		if len(answer) > 40 {
			answer = answer[:40]
		}
		return fmt.Errorf("%w: resync answered %q", ErrExternalUnavailable, answer)
	}
	return nil
}

// reserveResync records a resync for the profile unless one was sent for it
// within the profile interval or the global budget is used up. A failed
// request keeps its reservation, so errors do not cause retries.
func (c *risingGodsCache) reserveResync(id string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if last, ok := c.resyncs[id]; ok && now.Sub(last) < risingGodsResyncProfileInterval {
		return false
	}
	recent := c.resyncLog[:0]
	for _, sent := range c.resyncLog {
		if now.Sub(sent) < risingGodsResyncGlobalWindow {
			recent = append(recent, sent)
		}
	}
	c.resyncLog = recent
	if len(c.resyncLog) >= risingGodsResyncGlobalMax {
		return false
	}
	for profile, sent := range c.resyncs {
		if now.Sub(sent) >= risingGodsResyncProfileInterval {
			delete(c.resyncs, profile)
		}
	}
	c.resyncs[id] = now
	c.resyncLog = append(c.resyncLog, now)
	return true
}

// ResyncOutdatedProfile asks Rising-Gods to refresh a profile whose page is
// still below level 80 and marks the error with ErrResyncRequested when the
// refresh is queued. Other errors are returned unchanged. Callers use it only
// for signed-in users (FR-7.7).
func ResyncOutdatedProfile(ctx context.Context, client ExternalClient, profileID string, err error) error {
	if !errors.Is(err, ErrExternalOutdated) {
		return err
	}
	resyncer, ok := client.(ProfileResyncer)
	if !ok {
		return err
	}
	if resyncErr := resyncer.RequestResync(ctx, profileID); resyncErr != nil && !errors.Is(resyncErr, ErrResyncLimited) {
		log.Printf("rising-gods resync failed profile_id=%s: %v", strings.TrimSpace(profileID), resyncErr)
		return err
	}
	return fmt.Errorf("%w: %w", ErrResyncRequested, err)
}

func isProfileNumber(id string) bool {
	if id == "" || len(id) > 20 {
		return false
	}
	for _, r := range id {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
