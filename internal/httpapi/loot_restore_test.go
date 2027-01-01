package httpapi_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"testing"

	"raid-website/internal/audit"
	"raid-website/internal/raid"
)

// ADR 126: a wrongly recorded main-spec award in an archived raid is withdrawn by
// mistake, restored, and then moved to the right player. Every step books only the
// change in EP eligibility (FR-16.5).
func TestRestoreWithdrawnLootAndCorrectRecipientInArchive(t *testing.T) {
	f := newCorrectionFixture(t)
	f.attend(f.first, f.firstChar)
	f.attend(f.second, f.secondChar)
	body := f.selection(map[string]any{"award_method": "MAIN", "awarded_to_player_id": f.first, "awarded_to_character_id": f.firstChar, "request_id": "wrong-recipient"}, false)
	awardID := correctionID(t, f.request(http.MethodPost, "/loot", body, http.StatusCreated))
	// The archive gave the award only to the player without main-spec loot.
	f.legacyCompleted(f.second)
	f.archiveHistory()
	f.points(f.first, 0)
	f.points(f.second, 10)

	f.request(http.MethodPost, fmt.Sprintf("/loot/%d/withdraw", awardID), map[string]any{"reason": "Fehlklick"}, http.StatusOK)
	f.points(f.first, 10)
	withdrawn := f.request(http.MethodGet, "/loot/withdrawn", nil, http.StatusOK)
	if !bytes.Contains(withdrawn, []byte(fmt.Sprintf(`"id":%d`, awardID))) {
		t.Fatalf("withdrawn award missing: %s", withdrawn)
	}

	restore := fmt.Sprintf("/loot/%d/restore", awardID)
	result := f.request(http.MethodPost, restore, map[string]any{}, http.StatusBadRequest)
	if !bytes.Contains(result, []byte(`"code":"reason_required"`)) {
		t.Fatalf("archived restore without reason: %s", result)
	}
	status, _ := do(t, f.srv.Client(), http.MethodPost, fmt.Sprintf("%s/api/v1/raids/%d%s", f.srv.URL, f.raidID, restore), f.memberToken, map[string]any{"reason": "member"})
	if status != http.StatusForbidden {
		t.Fatalf("member restore: got %d want 403", status)
	}
	f.points(f.first, 10)

	f.request(http.MethodPost, restore, map[string]any{"reason": "Fehlklick rückgängig"}, http.StatusOK)
	stored := f.award(awardID)
	if stored.WithdrawnAt != nil || stored.WithdrawnReason != nil || stored.WithdrawnByPlayerID != nil || stored.AwardedToPlayerID != f.first {
		t.Fatalf("award not restored: %+v", stored)
	}
	f.points(f.first, 0)
	if withdrawn := f.request(http.MethodGet, "/loot/withdrawn", nil, http.StatusOK); bytes.Contains(withdrawn, []byte(`"id"`)) {
		t.Fatalf("restored award still listed as withdrawn: %s", withdrawn)
	}
	again := f.request(http.MethodPost, restore, map[string]any{"reason": "twice"}, http.StatusBadRequest)
	if !bytes.Contains(again, []byte(`"code":"invalid_correction"`)) {
		t.Fatalf("second restore: %s", again)
	}

	// Only the recipient changes; boss and item stay without a new catalog choice.
	f.request(http.MethodPatch, fmt.Sprintf("/loot/%d", awardID), map[string]any{"awarded_to_player_id": f.second, "awarded_to_character_id": f.secondChar, "reason": "richtiger Empfänger"}, http.StatusOK)
	moved := f.award(awardID)
	if moved.AwardedToPlayerID != f.second || moved.ItemID != stored.ItemID || moved.Boss != stored.Boss {
		t.Fatalf("recipient not corrected: %+v", moved)
	}
	f.points(f.first, 10)
	f.points(f.second, 0)

	entries, err := audit.NewRepo(f.db).ListByEntity(context.Background(), "loot_award", fmt.Sprint(awardID))
	if err != nil {
		t.Fatal(err)
	}
	restored := false
	for _, entry := range entries {
		if entry.Action == "restore" && entry.Reason == "Fehlklick rückgängig" {
			restored = true
		}
	}
	if !restored {
		t.Fatal("restore not audited with its reason")
	}
}

// ADR 126: the recipient of a restored award must still stand in the roster.
func TestRestoreRejectsRecipientOutsideRoster(t *testing.T) {
	f := newCorrectionFixture(t)
	rowID := f.attend(f.first, f.firstChar)
	body := f.selection(map[string]any{"award_method": "SECOND", "awarded_to_player_id": f.first, "awarded_to_character_id": f.firstChar, "request_id": "gone"}, false)
	awardID := correctionID(t, f.request(http.MethodPost, "/loot", body, http.StatusCreated))
	f.request(http.MethodPost, fmt.Sprintf("/loot/%d/withdraw", awardID), map[string]any{}, http.StatusOK)
	f.request(http.MethodDelete, fmt.Sprintf("/attendance/%d", rowID), map[string]any{}, http.StatusNoContent)
	result := f.request(http.MethodPost, fmt.Sprintf("/loot/%d/restore", awardID), map[string]any{}, http.StatusBadRequest)
	if !bytes.Contains(result, []byte(`"code":"recipient_not_in_roster"`)) {
		t.Fatalf("restore outside roster: %s", result)
	}
}

// ADR 126: a completed, archived raid without a catalog association can get one
// with a reason, so loot can be recorded there afterwards; nothing else changes.
func TestArchivedRaidGetsCatalogAssociation(t *testing.T) {
	f := newCorrectionFixture(t)
	f.attend(f.first, f.firstChar)
	ctx := context.Background()
	rd, err := raid.NewRepo(f.db).Get(ctx, f.raidID)
	if err != nil {
		t.Fatal(err)
	}
	rd.CatalogInstanceID, rd.RaidSize = nil, nil
	if err := raid.NewRepo(f.db).Update(ctx, rd); err != nil {
		t.Fatal(err)
	}
	f.archiveHistory()
	association := map[string]any{"catalog_instance_id": "631", "raid_size": 25}
	result := f.request(http.MethodPatch, "", association, http.StatusBadRequest)
	if !bytes.Contains(result, []byte(`"code":"reason_required"`)) {
		t.Fatalf("association without reason: %s", result)
	}
	f.request(http.MethodPatch, "", map[string]any{"name": "renamed", "reason": "x"}, http.StatusConflict)
	association["reason"] = "Instanz nachgetragen"
	f.request(http.MethodPatch, "", association, http.StatusOK)
	stored, err := raid.NewRepo(f.db).Get(ctx, f.raidID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.CatalogInstanceID == nil || *stored.CatalogInstanceID != "631" || stored.RaidSize == nil || *stored.RaidSize != 25 || stored.Name != rd.Name {
		t.Fatalf("association not stored: %+v", stored)
	}
	body := f.selection(map[string]any{"award_method": "SECOND", "awarded_to_player_id": f.first, "awarded_to_character_id": f.firstChar, "request_id": "late", "reason": "nachgetragen"}, false)
	f.request(http.MethodPost, "/loot", body, http.StatusCreated)
}
