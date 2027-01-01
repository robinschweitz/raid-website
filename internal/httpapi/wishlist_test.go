package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"testing"
	"time"

	"raid-website/internal/character"
	"raid-website/internal/enhancepoints"
	"raid-website/internal/validation"
)

// An owner must be able to read the wishlist of their own character even when it is
// empty; other non-staff players must not, and staff may read any wishlist.
func TestWishlistReadIsDecidedByCharacterOwnership(t *testing.T) {
	srv, db := setupServer(t)
	ownerID := seedAccount(t, db, "wish-owner", "password", validation.RoleMember)
	seedAccount(t, db, "wish-other", "password", validation.RoleMember)
	seedAccount(t, db, "wish-assistant", "password", validation.RoleRaidassistent)
	now := time.Now().UTC()
	c := character.Character{PlayerID: ownerID, Name: "Wunschling", Class: "Magier", MainSpec: "Feuer", Active: true, CreatedAt: now, UpdatedAt: now}
	if err := character.NewRepo(db).Create(context.Background(), &c); err != nil {
		t.Fatal(err)
	}
	url := fmt.Sprintf("%s/api/v1/characters/%d/wishlist", srv.URL, c.ID)
	missing := fmt.Sprintf("%s/api/v1/characters/%d/wishlist", srv.URL, c.ID+1000)
	for _, tc := range []struct {
		user   string
		url    string
		status int
	}{
		{"wish-owner", url, http.StatusOK},
		{"wish-other", url, http.StatusForbidden},
		{"wish-assistant", url, http.StatusOK},
		{"wish-owner", missing, http.StatusNotFound},
	} {
		token := login(t, srv.Client(), srv, tc.user, "password")
		if status, body := do(t, srv.Client(), http.MethodGet, tc.url, token, nil); status != tc.status {
			t.Fatalf("%s %s: status %d, want %d: %s", tc.user, tc.url, status, tc.status, body)
		}
	}
}

// Wishes carry the roll the owner wants (main or second spec, enhanced only for
// main spec). Only the owner changes them; the addon export is readable like
// the list and carries the owner's EP balance.
func TestWishlistRollChoiceAndAddonExport(t *testing.T) {
	srv, db := setupServer(t)
	ownerID := seedAccount(t, db, "roll-owner", "password", validation.RoleMember)
	seedAccount(t, db, "roll-other", "password", validation.RoleMember)
	adminID := seedAccount(t, db, "roll-assistant", "password", validation.RoleRaidassistent)
	ctx := context.Background()
	now := time.Now().UTC()
	c := character.Character{PlayerID: ownerID, Name: "Wurfling", Class: "Magier", MainSpec: "Feuer", Active: true, CreatedAt: now, UpdatedAt: now}
	if err := character.NewRepo(db).Create(ctx, &c); err != nil {
		t.Fatal(err)
	}
	if err := enhancepoints.NewRepo(db).InsertTransaction(ctx, &enhancepoints.Transaction{PlayerID: ownerID, Amount: 70, Type: "adjustment", Reason: "test balance", ActorID: adminID, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	owner := login(t, srv.Client(), srv, "roll-owner", "password")
	other := login(t, srv.Client(), srv, "roll-other", "password")
	assistant := login(t, srv.Client(), srv, "roll-assistant", "password")
	base := fmt.Sprintf("%s/api/v1/characters/%d/wishlist", srv.URL, c.ID)

	status, body := do(t, srv.Client(), http.MethodPost, base+"/items", owner, map[string]any{"item_id": "50415", "item_name": "Bryntroll", "priority": 5, "notes": "BiS; zuerst", "is_enhanced": true})
	var added struct{ Data map[string]any }
	if err := json.Unmarshal([]byte(body), &added); status != http.StatusCreated || err != nil || added.Data["spec"] != "MAIN" || added.Data["is_enhanced"] != true || added.Data["item_id"] != "50415" {
		t.Fatalf("add with default spec: %d %s", status, body)
	}
	if status, body := do(t, srv.Client(), http.MethodPost, base+"/items", owner, map[string]any{"item_id": "50274", "item_name": "Splitter", "spec": "SECOND", "is_enhanced": true}); status != http.StatusBadRequest {
		t.Fatalf("enhanced second spec must be rejected: %d %s", status, body)
	}
	if status, body := do(t, srv.Client(), http.MethodPost, base+"/items", owner, map[string]any{"item_id": "50274", "item_name": "Splitter", "priority": 1, "spec": "SECOND"}); status != http.StatusCreated {
		t.Fatalf("add second spec: %d %s", status, body)
	}

	update := map[string]any{"priority": 1, "notes": "", "spec": "SECOND", "is_enhanced": false}
	for _, tc := range []struct {
		token  string
		item   string
		body   map[string]any
		status int
	}{
		{other, "50415", update, http.StatusForbidden},
		{assistant, "50415", update, http.StatusForbidden},
		{owner, "1", update, http.StatusNotFound},
		{owner, "50415", map[string]any{"priority": 1, "notes": "", "spec": "OFF", "is_enhanced": false}, http.StatusBadRequest},
		{owner, "50415", map[string]any{"priority": 1, "spec": "MAIN", "is_enhanced": false, "points": 10}, http.StatusBadRequest},
		{owner, "50274", map[string]any{"priority": 1, "notes": "nur | wenn frei", "spec": "SECOND", "is_enhanced": false}, http.StatusOK},
	} {
		if status, body := do(t, srv.Client(), http.MethodPut, base+"/items/"+tc.item, tc.token, tc.body); status != tc.status {
			t.Fatalf("update %s %v: %d, want %d: %s", tc.item, tc.body, status, tc.status, body)
		}
	}

	pattern := regexp.MustCompile(`^WL2;Wurfling;\d+;70\n50415;ms;1;1;BiS, zuerst\n50274;os;0;2;nur / wenn frei$`)
	for _, tc := range []struct {
		token  string
		status int
	}{{owner, http.StatusOK}, {assistant, http.StatusOK}, {other, http.StatusForbidden}} {
		status, body := do(t, srv.Client(), http.MethodGet, base+"/addon-export", tc.token, nil)
		if status != tc.status {
			t.Fatalf("export: %d, want %d: %s", status, tc.status, body)
		}
		if status != http.StatusOK {
			continue
		}
		var out struct{ Data struct{ Text string } }
		if err := json.Unmarshal([]byte(body), &out); err != nil || !pattern.MatchString(out.Data.Text) {
			t.Fatalf("export text:\n%s", out.Data.Text)
		}
	}
}

// FR-19.4: staff read the wishlist interests of the raid's roster characters,
// for all items and for one item. Characters outside the roster do not appear.
func TestRaidWishlistInterestsListRosterCharacters(t *testing.T) {
	srv, db := setupServer(t)
	ctx := context.Background()
	inRosterID := seedAccount(t, db, "interest-roster", "password", validation.RoleMember)
	outsideID := seedAccount(t, db, "interest-outside", "password", validation.RoleMember)
	seedAccount(t, db, "interest-assistant", "password", validation.RoleRaidassistent)
	now := time.Now().UTC()
	chars := character.NewRepo(db)
	rostered := character.Character{PlayerID: inRosterID, Name: "Kaderling", Class: "Magier", MainSpec: "Feuer", Active: true, CreatedAt: now, UpdatedAt: now}
	outside := character.Character{PlayerID: outsideID, Name: "Zaungast", Class: "Priester", MainSpec: "Heilig", Active: true, CreatedAt: now, UpdatedAt: now}
	for _, c := range []*character.Character{&rostered, &outside} {
		if err := chars.Create(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	res, err := db.ExecContext(ctx, "INSERT INTO raids (name, raid_leader_id, status, created_at, updated_at) VALUES ('ICC', ?, 'PLANNED', ?, ?)", inRosterID, now, now)
	if err != nil {
		t.Fatal(err)
	}
	raidID, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []struct {
		sql  string
		args []any
	}{
		{"INSERT INTO raid_attendance (raid_id, player_id, character_id, role, character_name, created_at, updated_at) VALUES (?, ?, ?, 'DD', 'Kaderling', ?, ?)", []any{raidID, inRosterID, rostered.ID, now, now}},
		{"INSERT INTO character_wishlist (player_id, character_id, item_id, item_name, created_at, updated_at) VALUES (?, ?, '50274', 'Splitter', ?, ?), (?, ?, '50415', 'Bryntroll', ?, ?)", []any{inRosterID, rostered.ID, now, now, inRosterID, rostered.ID, now, now}},
		{"INSERT INTO character_wishlist (player_id, character_id, item_id, item_name, created_at, updated_at) VALUES (?, ?, '50274', 'Splitter', ?, ?)", []any{outsideID, outside.ID, now, now}},
	} {
		if _, err := db.ExecContext(ctx, query.sql, query.args...); err != nil {
			t.Fatalf("%s: %v", query.sql, err)
		}
	}
	member := login(t, srv.Client(), srv, "interest-outside", "password")
	assistant := login(t, srv.Client(), srv, "interest-assistant", "password")
	base := fmt.Sprintf("%s/api/v1/raids/%d/wishlist", srv.URL, raidID)
	if status, body := do(t, srv.Client(), http.MethodGet, base, member, nil); status != http.StatusForbidden {
		t.Fatalf("member: status %d: %s", status, body)
	}

	type interest struct {
		ItemID     string `json:"item_id"`
		Count      int    `json:"count"`
		Characters []struct {
			CharacterID   int64  `json:"character_id"`
			CharacterName string `json:"character_name"`
			PlayerID      int64  `json:"player_id"`
		} `json:"characters"`
	}
	status, body := do(t, srv.Client(), http.MethodGet, base, assistant, nil)
	if status != http.StatusOK {
		t.Fatalf("all items: status %d: %s", status, body)
	}
	var all struct{ Data []interest }
	if err := json.Unmarshal(body, &all); err != nil {
		t.Fatal(err)
	}
	if len(all.Data) != 2 || all.Data[0].ItemID != "50274" || all.Data[1].ItemID != "50415" {
		t.Fatalf("all items: %s", body)
	}
	for _, item := range all.Data {
		if item.Count != 1 || len(item.Characters) != 1 || item.Characters[0].CharacterID != rostered.ID || item.Characters[0].CharacterName != "Kaderling" || item.Characters[0].PlayerID != inRosterID {
			t.Fatalf("item %s lists other characters: %s", item.ItemID, body)
		}
	}

	status, body = do(t, srv.Client(), http.MethodGet, base+"?item_id=50274", assistant, nil)
	if status != http.StatusOK {
		t.Fatalf("one item: status %d: %s", status, body)
	}
	var one struct{ Data interest }
	if err := json.Unmarshal(body, &one); err != nil {
		t.Fatal(err)
	}
	if one.Data.Count != 1 || len(one.Data.Characters) != 1 || one.Data.Characters[0].CharacterID != rostered.ID {
		t.Fatalf("one item: %s", body)
	}
}
