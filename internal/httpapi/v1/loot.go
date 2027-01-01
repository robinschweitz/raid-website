package v1

import (
	"encoding/json"
	"net/http"
	"slices"
	"sort"
	"time"

	"raid-website/internal/bosskill"
	"raid-website/internal/loot"
)

type lootAwardResponse struct {
	loot.Award
	TokenAward bool `json:"token_award"`
}

func lootAwardResponses(awards []loot.Award) []lootAwardResponse {
	rows := make([]lootAwardResponse, 0, len(awards))
	for _, award := range awards {
		rows = append(rows, lootAwardResponse{Award: award, TokenAward: loot.IsTokenAward(award.ItemName)})
	}
	return rows
}

type createLootRequest struct {
	Difficulty           bosskill.Difficulty `json:"difficulty"`
	CatalogBossID        *string             `json:"catalog_boss_id"`
	Boss                 string              `json:"boss"`
	ItemID               string              `json:"item_id"`
	ItemName             string              `json:"item_name"`
	AwardedToPlayerID    int64               `json:"awarded_to_player_id"`
	AwardedToCharacterID *int64              `json:"awarded_to_character_id"`
	AwardMethod          loot.Method         `json:"award_method"`
	RequestID            *string             `json:"request_id"`
	ItemLockID           *int64              `json:"item_lock_id"`
	Notes                string              `json:"notes"`
	Reason               string              `json:"reason"`
	ConfirmEPShortfall   bool                `json:"confirm_ep_shortfall"`
}

type correctLootRequest struct {
	CatalogBossID        json.RawMessage `json:"catalog_boss_id"`
	Boss                 *string         `json:"boss"`
	ItemID               *string         `json:"item_id"`
	ItemName             *string         `json:"item_name"`
	AwardedToPlayerID    *int64          `json:"awarded_to_player_id"`
	AwardedToCharacterID json.RawMessage `json:"awarded_to_character_id"`
	AwardMethod          *loot.Method    `json:"award_method"`
	Notes                *string         `json:"notes"`
	Reason               string          `json:"reason"`
	ConfirmEPShortfall   bool            `json:"confirm_ep_shortfall"`
}

func (a *API) correctLoot(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorID(r)
	raidID, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid raid id")
		return
	}
	id, ok := pathID(r, "recordID")
	if !ok {
		BadRequest(w, "invalid loot id")
		return
	}
	var req correctLootRequest
	if err := DecodeJSON(r, &req); err != nil {
		BadRequest(w, "malformed json body")
		return
	}
	var characterID *int64
	var catalogBossID *string
	if req.CatalogBossID != nil {
		if err := json.Unmarshal(req.CatalogBossID, &catalogBossID); err != nil {
			BadRequest(w, "invalid catalog_boss_id")
			return
		}
	}
	if req.AwardedToCharacterID != nil {
		if err := json.Unmarshal(req.AwardedToCharacterID, &characterID); err != nil {
			BadRequest(w, "invalid awarded_to_character_id")
			return
		}
	}
	row, err := a.Corrections.CorrectLoot(epConfirm(r, req.ConfirmEPShortfall), raidID, id, actor, req.Reason, func(row *loot.Award) {
		if req.CatalogBossID != nil {
			row.CatalogBossID = catalogBossID
		}
		if req.Boss != nil {
			row.Boss = *req.Boss
		}
		if req.ItemID != nil {
			row.ItemID = *req.ItemID
		}
		if req.ItemName != nil {
			row.ItemName = *req.ItemName
		}
		if req.AwardedToPlayerID != nil {
			row.AwardedToPlayerID = *req.AwardedToPlayerID
		}
		if req.AwardedToCharacterID != nil {
			row.AwardedToCharacterID = characterID
		}
		if req.AwardMethod != nil {
			row.AwardMethod = *req.AwardMethod
		}
		if req.Notes != nil {
			row.Notes = *req.Notes
		}
	})
	if err != nil {
		writeCorrectionError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": row})
}

func (a *API) listLoot(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid raid id")
		return
	}
	awards, err := a.LootRepo.ListByRaid(r.Context(), id)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", "could not list loot")
		return
	}
	// In the Admin-set boss order (ADR 088): the raid page groups loot by boss
	// in the order the rows arrive. Loot without a catalog boss stays last.
	awards = slices.DeleteFunc(awards, func(award loot.Award) bool { return award.WithdrawnAt != nil })
	ranks, err := a.LootRepo.Catalog().BossRanks(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", "could not list loot")
		return
	}
	rank := func(award loot.Award) int {
		if award.CatalogBossID != nil {
			if value, ok := ranks[*award.CatalogBossID]; ok {
				return value
			}
		}
		return len(ranks)
	}
	sort.SliceStable(awards, func(i, j int) bool { return rank(awards[i]) < rank(awards[j]) })
	if err := a.LootRepo.FillCharacterNames(r.Context(), awards); err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", "could not list loot")
		return
	}
	writeListJSON(w, lootAwardResponses(awards))
}

func (a *API) listPlayerLoot(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid player id")
		return
	}
	awards, err := a.LootRepo.ListByPlayer(r.Context(), id)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", "could not list loot")
		return
	}
	if err := a.LootRepo.FillCharacterNames(r.Context(), awards); err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", "could not list loot")
		return
	}
	writeListJSON(w, lootAwardResponses(awards))
}

func (a *API) createLoot(w http.ResponseWriter, r *http.Request) {
	actor, ok := ActorID(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "missing_actor", "session required")
		return
	}
	raidID, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid raid id")
		return
	}
	var req createLootRequest
	if err := DecodeJSON(r, &req); err != nil {
		BadRequest(w, "malformed json body")
		return
	}
	if req.AwardedToPlayerID <= 0 {
		BadRequest(w, "awarded_to_player_id is required")
		return
	}
	now := time.Now().UTC()
	award := &loot.Award{
		Difficulty:           req.Difficulty,
		CatalogBossID:        req.CatalogBossID,
		RaidID:               raidID,
		Boss:                 req.Boss,
		ItemID:               req.ItemID,
		ItemName:             req.ItemName,
		AwardedToPlayerID:    req.AwardedToPlayerID,
		AwardedToCharacterID: req.AwardedToCharacterID,
		AwardedByPlayerID:    actor,
		Source:               "manual",
		AwardMethod:          req.AwardMethod,
		RequestID:            req.RequestID,
		ItemLockID:           req.ItemLockID,
		Notes:                req.Notes,
		AwardedAt:            now,
		CreatedAt:            now,
		UpdatedAt:            now,
	}
	if err := a.Corrections.SaveLoot(epConfirm(r, req.ConfirmEPShortfall), award, actor, req.Reason); err != nil {
		writeCorrectionError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{
		"data":        award,
		"token_award": loot.IsTokenAward(award.ItemName),
	})
}

type withdrawLootRequest struct {
	Reason             string `json:"reason"`
	ConfirmEPShortfall bool   `json:"confirm_ep_shortfall"`
}

func (a *API) withdrawLoot(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorID(r)
	raidID, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid raid id")
		return
	}
	id, ok := pathID(r, "recordID")
	if !ok {
		BadRequest(w, "invalid loot id")
		return
	}
	var req withdrawLootRequest
	if err := DecodeJSON(r, &req); err != nil {
		BadRequest(w, "malformed json body")
		return
	}
	row, err := a.Corrections.WithdrawLoot(epConfirm(r, req.ConfirmEPShortfall), raidID, id, actor, req.Reason)
	if err != nil {
		writeCorrectionError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": row})
}

// restoreLoot takes back a withdrawal of a manual award (ADR 126).
func (a *API) restoreLoot(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorID(r)
	raidID, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid raid id")
		return
	}
	id, ok := pathID(r, "recordID")
	if !ok {
		BadRequest(w, "invalid loot id")
		return
	}
	var req withdrawLootRequest
	if err := DecodeJSON(r, &req); err != nil {
		BadRequest(w, "malformed json body")
		return
	}
	row, err := a.Corrections.RestoreLoot(epConfirm(r, req.ConfirmEPShortfall), raidID, id, actor, req.Reason)
	if err != nil {
		writeCorrectionError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": row})
}

// listWithdrawnLoot shows staff the withdrawn awards of a raid, newest first,
// so a withdrawal can be taken back (ADR 126).
func (a *API) listWithdrawnLoot(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid raid id")
		return
	}
	awards, err := a.LootRepo.ListByRaid(r.Context(), id)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", "could not list loot")
		return
	}
	awards = slices.DeleteFunc(awards, func(award loot.Award) bool { return award.WithdrawnAt == nil })
	sort.SliceStable(awards, func(i, j int) bool { return awards[i].WithdrawnAt.After(*awards[j].WithdrawnAt) })
	if err := a.LootRepo.FillCharacterNames(r.Context(), awards); err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", "could not list loot")
		return
	}
	writeListJSON(w, lootAwardResponses(awards))
}
