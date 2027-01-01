package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"raid-website/internal/audit"
	"raid-website/internal/enhancepoints"
	"raid-website/internal/loot"
	"raid-website/internal/raid"
	"raid-website/internal/validation"

	"github.com/uptrace/bun"
)

// archivedImport is an archived, completed raid whose two roster players got
// the archive's EP award (+10) before any loot was recorded (REQ-RAID-022).
type archivedImport struct {
	*correctionFixture
	payload    string
	selections []map[string]any
	archivedAt time.Time
}

func newArchivedImport(t *testing.T, firstMethod string) *archivedImport {
	t.Helper()
	f := newCorrectionFixture(t)
	f.attend(f.first, f.firstChar)
	f.attend(f.second, f.secondChar)
	f.legacyCompleted(f.first, f.second)
	f.archiveHistory()
	rd, err := raid.NewRepo(f.db).Get(context.Background(), f.raidID)
	if err != nil {
		t.Fatal(err)
	}
	payload := fmt.Sprintf("RS1|LOOT|%d|Recorder|1760000000\n1|1760000100|-|%s|%s|given\n2|1760000200|-|%s|%s|given",
		f.raidID, f.ordinaryItem, f.characterName(f.firstChar), f.tokenItem, f.characterName(f.secondChar))
	preview := f.addonPreview(payload)
	if !preview.IsCompleted || !preview.IsArchived {
		t.Fatalf("preview must flag the archived raid: %+v", preview)
	}
	selections := []map[string]any{
		{"difficulty": "NORMAL", "line_key": preview.Rows[0].LineKey, "catalog_boss_id": f.ordinaryBoss, "character_id": f.firstChar, "award_method": firstMethod},
		{"difficulty": "NORMAL", "line_key": preview.Rows[1].LineKey, "catalog_boss_id": f.tokenBoss, "character_id": f.secondChar, "award_method": "SECOND"},
	}
	return &archivedImport{correctionFixture: f, payload: payload, selections: selections, archivedAt: *rd.ArchivedAt}
}

func (a *archivedImport) apply(token string, body map[string]any, want int) []byte {
	a.t.Helper()
	request := map[string]any{"payload": a.payload, "selections": a.selections}
	for key, value := range body {
		request[key] = value
	}
	status, data := do(a.t, a.srv.Client(), http.MethodPost, fmt.Sprintf("%s/api/v1/raids/%d/addon-loot-import", a.srv.URL, a.raidID), token, request)
	if status != want {
		a.t.Fatalf("import: got %d want %d: %s", status, want, data)
	}
	return data
}

func (a *archivedImport) awards() []loot.Award {
	a.t.Helper()
	awards, err := loot.NewRepo(a.db).ListByRaid(context.Background(), a.raidID)
	if err != nil {
		a.t.Fatal(err)
	}
	return awards
}

func (a *archivedImport) corrections(playerID int64) []enhancepoints.Transaction {
	a.t.Helper()
	var rows []enhancepoints.Transaction
	if err := a.db.NewSelect().Model(&rows).Where("player_id = ? AND type = ?", playerID, "correction_no_mainspec_loot").Scan(context.Background()); err != nil {
		a.t.Fatal(err)
	}
	return rows
}

func TestReqRaid022_AC01_ArchivedImportCorrectsEP(t *testing.T) {
	a := newArchivedImport(t, "MAIN")
	a.apply(a.token, map[string]any{"reason": "Loot nachgetragen"}, http.StatusOK)
	a.points(a.first, 0)
	a.points(a.second, 10)
	rows := a.corrections(a.first)
	if len(rows) != 1 || rows[0].Amount != -10 || rows[0].Reason != "Loot nachgetragen" {
		t.Fatalf("first player correction: %+v", rows)
	}
	if extra := a.corrections(a.second); len(extra) != 0 {
		t.Fatalf("SECOND loot must keep the award: %+v", extra)
	}
	if awards := a.awards(); len(awards) != 2 {
		t.Fatalf("awards: %+v", awards)
	}
	var entries []audit.Log
	if err := a.db.NewSelect().Model(&entries).Where("entity_type IN (?)", bun.List([]string{"loot_award", "raid_boss_kill"})).Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(entries) < 3 {
		t.Fatalf("expected award and kill audit entries: %+v", entries)
	}
	for _, entry := range entries {
		if entry.Reason != "Loot nachgetragen" {
			t.Fatalf("audit entry without the reason: %+v", entry)
		}
	}
	rd, err := raid.NewRepo(a.db).Get(context.Background(), a.raidID)
	if err != nil || rd.ArchivedAt == nil || !rd.ArchivedAt.Equal(a.archivedAt) || rd.Status != validation.RaidStatusCompleted {
		t.Fatalf("archive must stay untouched: %+v %v", rd, err)
	}
}

func TestReqRaid022_AC02_EnhancedMatchesTheUnarchivedResult(t *testing.T) {
	a := newArchivedImport(t, "ENHANCED")
	a.seedPoints(a.first, 60)
	a.apply(a.token, map[string]any{"reason": "Loot nachgetragen"}, http.StatusOK)
	// Before archiving: 60 EP, Enhanced costs 50, no award: 10 left.
	a.points(a.first, 10)
	award := a.awards()[0]
	if award.AwardMethod != loot.Enhanced || award.EnhancedCost != 50 {
		t.Fatalf("enhanced award: %+v", award)
	}
}

func TestReqRaid022_AC03_ReasonRequired(t *testing.T) {
	a := newArchivedImport(t, "MAIN")
	data := a.apply(a.token, map[string]any{"reason": "  "}, http.StatusBadRequest)
	if !strings.Contains(string(data), `"code":"reason_required"`) {
		t.Fatalf("wrong code: %s", data)
	}
	if awards := a.awards(); len(awards) != 0 {
		t.Fatalf("nothing may be stored: %+v", awards)
	}
	kills, err := a.db.NewSelect().Table("raid_boss_kills").Where("raid_id = ?", a.raidID).Count(context.Background())
	if err != nil || kills != 0 {
		t.Fatalf("kills: %d %v", kills, err)
	}
	a.points(a.first, 10)
}

func TestReqRaid022_AC04_ShortfallNeedsConfirmation(t *testing.T) {
	a := newArchivedImport(t, "MAIN")
	a.seedPoints(a.first, -10)
	data := a.apply(a.token, map[string]any{"reason": "Loot nachgetragen"}, http.StatusConflict)
	var out struct {
		Error struct{ Code string }
		Data  struct {
			Shortfalls []struct {
				PlayerID int64 `json:"player_id"`
				NotTaken int   `json:"points_not_taken"`
			}
		}
	}
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if out.Error.Code != "ep_shortfall" || len(out.Data.Shortfalls) != 1 || out.Data.Shortfalls[0].PlayerID != a.first || out.Data.Shortfalls[0].NotTaken != 10 {
		t.Fatalf("shortfall answer: %s", data)
	}
	if awards := a.awards(); len(awards) != 0 {
		t.Fatalf("an unconfirmed shortfall must store nothing: %+v", awards)
	}
	a.apply(a.token, map[string]any{"reason": "Loot nachgetragen", "confirm_ep_shortfall": true}, http.StatusOK)
	a.points(a.first, 0)
	var entries []audit.Log
	if err := a.db.NewSelect().Model(&entries).Where("entity_type = ?", "ep_correction").Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || !strings.Contains(entries[0].AfterJSON, `"points_not_taken":10`) {
		t.Fatalf("audit must record the points not taken: %+v", entries)
	}
}

func TestReqRaid022_AC05_CancelledAndArchivedOpenRaidsReject(t *testing.T) {
	for _, status := range []validation.RaidStatus{validation.RaidStatusCancelled, validation.RaidStatusOpen} {
		f := newCorrectionFixture(t)
		ctx := context.Background()
		rd, err := raid.NewRepo(f.db).Get(ctx, f.raidID)
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now().UTC()
		rd.Status = status
		if status == validation.RaidStatusOpen {
			rd.ArchivedAt = &now
		}
		if err := raid.NewRepo(f.db).Update(ctx, rd); err != nil {
			t.Fatal(err)
		}
		payload := fmt.Sprintf("RS1|LOOT|%d|Recorder|1760000000", f.raidID)
		for suffix, body := range map[string]map[string]any{
			"/addon-loot-import/preview": {"payload": payload},
			"/addon-loot-import":         {"payload": payload, "reason": "Grund"},
		} {
			body := f.request(http.MethodPost, suffix, body, http.StatusConflict)
			if !strings.Contains(string(body), `"code":"raid_state"`) {
				t.Fatalf("%s %s: %s", status, suffix, body)
			}
		}
	}
}

func TestReqRaid022_AC06_ReapplyIsANoOp(t *testing.T) {
	a := newArchivedImport(t, "MAIN")
	a.apply(a.token, map[string]any{"reason": "Loot nachgetragen"}, http.StatusOK)
	data := a.apply(a.token, map[string]any{"reason": "Loot nachgetragen"}, http.StatusOK)
	var out struct{ Data []addonImportResult }
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Data) != 2 || out.Data[0].Status != "already_imported" || out.Data[1].Status != "already_imported" {
		t.Fatalf("repeat import: %+v", out.Data)
	}
	if rows := a.corrections(a.first); len(rows) != 1 {
		t.Fatalf("a repeat import must add no EP row: %+v", rows)
	}
	if awards := a.awards(); len(awards) != 2 {
		t.Fatalf("awards: %+v", awards)
	}
}

func TestReqRaid022_AC07_Unauthorised(t *testing.T) {
	a := newArchivedImport(t, "MAIN")
	assistant := seedAccount(t, a.db, "import-assistant", "password", validation.RoleRaidassistent)
	status, data := do(t, a.srv.Client(), http.MethodPut, fmt.Sprintf("%s/api/v1/players/%d/raid-permissions", a.srv.URL, assistant), a.token, map[string]any{"assigned_only": false, "allowed": 1})
	if status != http.StatusOK {
		t.Fatalf("restrict assistant: %d %s", status, data)
	}
	assistantToken := login(t, a.srv.Client(), a.srv, "import-assistant", "password")
	body := map[string]any{"reason": "Loot nachgetragen"}
	a.apply("", body, http.StatusUnauthorized)
	a.apply(a.memberToken, body, http.StatusForbidden)
	a.apply(assistantToken, body, http.StatusForbidden)
	if awards := a.awards(); len(awards) != 0 {
		t.Fatalf("nothing may be stored: %+v", awards)
	}
	a.points(a.first, 10)
}
