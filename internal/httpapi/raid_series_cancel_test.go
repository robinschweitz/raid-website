package httpapi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"raid-website/internal/raid"
	"raid-website/internal/validation"
)

// FR-9.7, FR-9.11 (ADR 137): cancelling continues a series, and only an Admin
// ends it by editing it.
func TestCancelContinuesSeriesUntilAdminEndsIt(t *testing.T) {
	for _, window := range []int{0, 3} {
		t.Run(fmt.Sprintf("window %d", window), func(t *testing.T) {
			srv, db := setupServer(t)
			client := srv.Client()
			adminID := seedAccount(t, db, "cancel-admin", "password", validation.RoleAdmin)
			seedAccount(t, db, "cancel-assistant", "password", validation.RoleRaidassistent)
			admin := login(t, client, srv, "cancel-admin", "password")
			assistant := login(t, client, srv, "cancel-assistant", "password")
			call := func(token, method, path string, body any, want int) []byte {
				t.Helper()
				status, out := do(t, client, method, srv.URL+path, token, body)
				if status != want {
					t.Fatalf("%s %s: want %d got %d: %s", method, path, want, status, out)
				}
				return out
			}
			var created struct{ Data struct{ ID int64 } }
			body := call(admin, http.MethodPost, "/api/v1/raid-series", map[string]any{"name": "Donnerstag", "name_template": "HC-{number}", "next_raid_number": 1, "raid_leader_id": adminID, "weekdays": []int{4}, "interval_weeks": 1, "start_time": "20:00", "plan_weeks_ahead": window}, http.StatusCreated)
			if err := json.Unmarshal(body, &created); err != nil {
				t.Fatal(err)
			}
			seriesPath := fmt.Sprintf("/api/v1/raid-series/%d", created.Data.ID)
			if window == 0 {
				call(assistant, http.MethodPost, seriesPath+"/plan", map[string]any{"until": time.Now().UTC().AddDate(0, 0, 8).Format("2006-01-02")}, http.StatusOK)
			}
			all := func() []raid.Raid {
				t.Helper()
				rows, err := raid.NewRepo(db).ListBySeries(t.Context(), created.Data.ID)
				if err != nil {
					t.Fatal(err)
				}
				return rows
			}
			upcoming := func() []raid.Raid {
				t.Helper()
				rows := []raid.Raid{}
				for _, row := range all() {
					if row.Status == validation.RaidStatusPlanned {
						rows = append(rows, row)
					}
				}
				return rows
			}
			cancel := func(id int64) {
				t.Helper()
				call(assistant, http.MethodPost, fmt.Sprintf("/api/v1/raids/%d/cancel", id), nil, http.StatusOK)
			}

			start := upcoming()
			if len(start) == 0 {
				t.Fatal("no raids planned")
			}
			if window == 0 {
				for _, row := range start[1:] {
					cancel(row.ID)
				}
				if got := upcoming(); len(got) != 1 {
					t.Fatalf("one raid is still upcoming, nothing may be added: %+v", got)
				}
				start = upcoming()
			}
			cancel(start[0].ID)
			after := upcoming()
			if len(after) != len(start) {
				t.Fatalf("cancelled raid not replaced: %d before, %d after", len(start), len(after))
			}
			added := after[len(after)-1]
			if !added.ScheduledStart.After(*start[len(start)-1].ScheduledStart) || added.ScheduledStart.In(mustLocation(t, "Europe/Berlin")).Weekday() != time.Thursday {
				t.Fatalf("replacement is not a later thursday: %+v", added)
			}

			// Undoing and cancelling again adds nothing more.
			count := len(all())
			call(assistant, http.MethodPost, fmt.Sprintf("/api/v1/raids/%d/uncancel", start[0].ID), nil, http.StatusOK)
			cancel(start[0].ID)
			if len(all()) != count {
				t.Fatalf("second cancellation added raids: %d, want %d", len(all()), count)
			}
			// Saving the series is stable too.
			call(admin, http.MethodPatch, seriesPath, map[string]any{"name": "Donnerstag"}, http.StatusOK)
			if len(all()) != count {
				t.Fatalf("saving added raids: %d, want %d", len(all()), count)
			}

			// Only an Admin ends the series; then nothing new appears.
			call(assistant, http.MethodPatch, seriesPath, map[string]any{"ended": true}, http.StatusForbidden)
			call(admin, http.MethodPatch, seriesPath, map[string]any{"ended": true}, http.StatusOK)
			for _, row := range upcoming() {
				cancel(row.ID)
			}
			if len(all()) != count || len(upcoming()) != 0 {
				t.Fatalf("ended series got new raids: %+v", upcoming())
			}
			status, out := do(t, client, http.MethodPost, srv.URL+seriesPath+"/plan", assistant, map[string]any{"until": time.Now().UTC().AddDate(0, 0, 60).Format("2006-01-02")})
			if status != http.StatusConflict || errorCode(t, out) != "series_ended" {
				t.Fatalf("planning an ended series: %d %s", status, out)
			}

			// Resuming a series with a window fills it again.
			call(admin, http.MethodPatch, seriesPath, map[string]any{"ended": false}, http.StatusOK)
			if got := len(upcoming()); (window == 0 && got != 0) || (window > 0 && got == 0) {
				t.Fatalf("resumed series has %d upcoming raids", got)
			}
		})
	}
}
