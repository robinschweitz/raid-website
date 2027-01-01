package registration

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
)

func resyncServer(t *testing.T, answer string, posts *int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Query().Get("profile") != "resync" || r.URL.Query().Get("id") == "" {
			t.Errorf("unexpected upstream call %s %s", r.Method, r.URL.String())
			http.Error(w, "unexpected", http.StatusBadRequest)
			return
		}
		atomic.AddInt32(posts, 1)
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestRequestResyncPostsOncePerProfileWindow(t *testing.T) {
	var posts int32
	client := testRisingGodsClient(resyncServer(t, "1", &posts).URL)
	ctx := context.Background()
	if err := client.RequestResync(ctx, "324920347"); err != nil {
		t.Fatalf("first resync: %v", err)
	}
	if err := client.RequestResync(ctx, "324920347"); !errors.Is(err, ErrResyncLimited) {
		t.Fatalf("second resync in window: %v", err)
	}
	if err := client.RequestResync(ctx, "7"); err != nil {
		t.Fatalf("other profile: %v", err)
	}
	if err := client.RequestResync(ctx, "7&profile=load"); !errors.Is(err, ErrExternalInvalid) {
		t.Fatalf("non-numeric id: %v", err)
	}
	if got := atomic.LoadInt32(&posts); got != 2 {
		t.Fatalf("expected 2 upstream posts, got %d", got)
	}
}

func TestRequestResyncHasAGlobalCap(t *testing.T) {
	var posts int32
	client := testRisingGodsClient(resyncServer(t, "1", &posts).URL)
	for i := 1; i <= risingGodsResyncGlobalMax; i++ {
		if err := client.RequestResync(context.Background(), strconv.Itoa(i)); err != nil {
			t.Fatalf("resync %d: %v", i, err)
		}
	}
	if err := client.RequestResync(context.Background(), "999999"); !errors.Is(err, ErrResyncLimited) {
		t.Fatalf("expected global limit, got %v", err)
	}
	if got := atomic.LoadInt32(&posts); got != risingGodsResyncGlobalMax {
		t.Fatalf("expected %d upstream posts, got %d", risingGodsResyncGlobalMax, got)
	}
}

func TestRequestResyncTreatsErrorAnswersAsUnavailable(t *testing.T) {
	for _, tc := range []struct {
		answer string
		want   error
	}{
		{answer: "-5", want: ErrExternalUnavailable},
		{answer: "<html>", want: ErrExternalUnavailable},
		{answer: "-102", want: nil}, // already queued at Rising-Gods
	} {
		var posts int32
		client := testRisingGodsClient(resyncServer(t, tc.answer, &posts).URL)
		err := client.RequestResync(context.Background(), "324920347")
		if (tc.want == nil && err != nil) || (tc.want != nil && !errors.Is(err, tc.want)) {
			t.Fatalf("answer %q: expected %v, got %v", tc.answer, tc.want, err)
		}
	}
}

type outdatedResyncFeed struct {
	resyncs *int32
	err     error
}

func (f outdatedResyncFeed) SearchCharacters(context.Context, string) ([]ExternalCharacter, error) {
	return nil, nil
}

func (f outdatedResyncFeed) LoadCharacter(context.Context, string) (ExternalCharacter, string, error) {
	return ExternalCharacter{}, "", ErrExternalOutdated
}

func (f outdatedResyncFeed) RequestResync(context.Context, string) error {
	atomic.AddInt32(f.resyncs, 1)
	return f.err
}

func TestResyncOutdatedProfileMarksTheError(t *testing.T) {
	for _, tc := range []struct {
		name      string
		resyncErr error
		requested bool
	}{
		{name: "queued", requested: true},
		{name: "already queued by us", resyncErr: ErrResyncLimited, requested: true},
		{name: "rising-gods refused", resyncErr: ErrExternalUnavailable, requested: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var resyncs int32
			feed := outdatedResyncFeed{resyncs: &resyncs, err: tc.resyncErr}
			_, _, loadErr := feed.LoadCharacter(context.Background(), "324920347")
			err := ResyncOutdatedProfile(context.Background(), feed, "324920347", loadErr)
			if !errors.Is(err, ErrExternalOutdated) || errors.Is(err, ErrResyncRequested) != tc.requested {
				t.Fatalf("unexpected error %v", err)
			}
			if resyncs != 1 {
				t.Fatalf("expected one resync call, got %d", resyncs)
			}
		})
	}
	var resyncs int32
	other := ResyncOutdatedProfile(context.Background(), outdatedResyncFeed{resyncs: &resyncs}, "1", ErrExternalInvalid)
	if !errors.Is(other, ErrExternalInvalid) || errors.Is(other, ErrResyncRequested) || resyncs != 0 {
		t.Fatalf("other errors must not resync: %v (%d calls)", other, resyncs)
	}
}
