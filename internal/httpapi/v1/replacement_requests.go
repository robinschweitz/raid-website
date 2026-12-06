package v1

import (
	"encoding/json"
	"errors"
	"net/http"

	"raid-website/internal/push"
	"raid-website/internal/replacement"
)

type createReplacementRequestBody struct {
	TargetAttendanceID int64 `json:"target_attendance_id"`
	CandidatePlayerID int64 `json:"candidate_player_id"`
	CandidateCharacterID int64 `json:"candidate_character_id"`
	Spec string `json:"spec"`
}

type replacementDecisionBody struct {
	Action string `json:"action"`
	CandidatePlayerID int64 `json:"candidate_player_id"`
	CandidateCharacterID int64 `json:"candidate_character_id"`
	Spec string `json:"spec"`
}

type replacementResponseBody struct {
	Action string `json:"action"`
}

// createReplacementRequest opens a five-minute invitation and returns the
// persisted request before attempting best-effort push/Discord delivery.
func (a *API) createReplacementRequest(w http.ResponseWriter, r *http.Request) {
	actorID, ok := ActorID(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "missing_actor", "session required")
		return
	}
	raidID, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid raid id")
		return
	}
	var body createReplacementRequestBody
	if err := DecodeJSON(r, &body); err != nil {
		BadRequest(w, "malformed json body")
		return
	}
	if a.ReplacementRequests == nil {
		WriteError(w, http.StatusServiceUnavailable, "replacement_disabled", "replacement requests are unavailable")
		return
	}
	req, err := a.ReplacementRequests.Create(r.Context(), actorID, raidID, body.TargetAttendanceID, body.CandidatePlayerID, body.CandidateCharacterID, body.Spec)
	if err != nil {
		writeReplacementError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"data": req})
	_ = http.NewResponseController(w).Flush()
	a.notifyReplacementCandidate(r, req)
}

// assignManualReplacement is the no-login fallback. The service still checks
// that the caller is the raidlead/admin for this exact raid.
func (a *API) assignManualReplacement(w http.ResponseWriter, r *http.Request) {
	actorID, ok := ActorID(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "missing_actor", "session required")
		return
	}
	raidID, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid raid id")
		return
	}
	var body createReplacementRequestBody
	if err := DecodeJSON(r, &body); err != nil {
		BadRequest(w, "malformed json body")
		return
	}
	if a.ReplacementRequests == nil {
		WriteError(w, http.StatusServiceUnavailable, "replacement_disabled", "replacement search is unavailable")
		return
	}
	row, err := a.ReplacementRequests.AssignManual(
		r.Context(), actorID, raidID, body.TargetAttendanceID,
		body.CandidatePlayerID, body.CandidateCharacterID, body.Spec,
	)
	if err != nil {
		writeReplacementError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": row})
}

func (a *API) listReplacementRequests(w http.ResponseWriter, r *http.Request) {
	raidID, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid raid id")
		return
	}
	if a.ReplacementRequests == nil {
		WriteError(w, http.StatusServiceUnavailable, "replacement_disabled", "replacement requests are unavailable")
		return
	}
	rows, err := a.ReplacementRequests.ListForRaid(r.Context(), raidID)
	if err != nil {
		writeReplacementError(w, err)
		return
	}
	writeListJSON(w, rows)
}

// decideReplacementRequest accepts only the raidlead's post-timeout CANCEL/NEXT
// decision. NEXT creates a new request and sends a fresh candidate notification.
func (a *API) decideReplacementRequest(w http.ResponseWriter, r *http.Request) {
	actorID, ok := ActorID(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "missing_actor", "session required")
		return
	}
	raidID, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid raid id")
		return
	}
	requestID, ok := pathID(r, "requestID")
	if !ok {
		BadRequest(w, "invalid replacement request id")
		return
	}
	var body replacementDecisionBody
	if err := DecodeJSON(r, &body); err != nil {
		BadRequest(w, "malformed json body")
		return
	}
	if a.ReplacementRequests == nil {
		WriteError(w, http.StatusServiceUnavailable, "replacement_disabled", "replacement requests are unavailable")
		return
	}
	req, err := a.ReplacementRequests.Decide(r.Context(), actorID, raidID, requestID, body.Action, body.CandidatePlayerID, body.CandidateCharacterID, body.Spec)
	if err != nil {
		writeReplacementError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": req})
	_ = http.NewResponseController(w).Flush()
	if body.Action == "NEXT" {
		a.notifyReplacementCandidate(r, req)
	}
}

func (a *API) listMyReplacementRequests(w http.ResponseWriter, r *http.Request) {
	playerID, ok := ActorID(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "missing_actor", "session required")
		return
	}
	if a.ReplacementRequests == nil {
		WriteError(w, http.StatusServiceUnavailable, "replacement_disabled", "replacement requests are unavailable")
		return
	}
	rows, err := a.ReplacementRequests.ListMine(r.Context(), playerID)
	if err != nil {
		writeReplacementError(w, err)
		return
	}
	writeListJSON(w, rows)
}

// respondReplacementRequest lets the invited account answer from the global
// inbox; the RequestService checks candidate identity and expiry again.
func (a *API) respondReplacementRequest(w http.ResponseWriter, r *http.Request) {
	playerID, ok := ActorID(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "missing_actor", "session required")
		return
	}
	requestID, ok := pathID(r, "requestID")
	if !ok {
		BadRequest(w, "invalid replacement request id")
		return
	}
	var body replacementResponseBody
	if err := DecodeJSON(r, &body); err != nil {
		BadRequest(w, "malformed json body")
		return
	}
	accept := false
	switch body.Action {
	case "ACCEPT":
		accept = true
	case "DECLINE":
	default:
		BadRequest(w, "action must be ACCEPT or DECLINE")
		return
	}
	if a.ReplacementRequests == nil {
		WriteError(w, http.StatusServiceUnavailable, "replacement_disabled", "replacement requests are unavailable")
		return
	}
	req, err := a.ReplacementRequests.Respond(r.Context(), playerID, requestID, accept)
	if err != nil {
		writeReplacementError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": req})
	_ = http.NewResponseController(w).Flush()
	if a.Push != nil {
		a.Push.NotifyPlayers(r.Context(), push.KindReplacement, playerID, []int64{req.CreatedByPlayerID})
	}
}

func (a *API) createDiscordLink(w http.ResponseWriter, r *http.Request) {
	playerID, ok := ActorID(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "missing_actor", "session required")
		return
	}
	if a.Discord == nil || !a.Discord.Enabled() {
		WriteError(w, http.StatusServiceUnavailable, "discord_disabled", "Discord ist derzeit nicht eingerichtet.")
		return
	}
	code, expiresAt, err := a.Discord.CreateLinkCode(r.Context(), playerID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "discord_link_failed", "Discord-Verknüpfung konnte nicht erstellt werden.")
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{
		"code": code, "expires_at": expiresAt,
	}})
}

func (a *API) discordInteractions(w http.ResponseWriter, r *http.Request) {
	if a.Discord == nil || !a.Discord.Enabled() {
		WriteError(w, http.StatusServiceUnavailable, "discord_disabled", "Discord ist derzeit nicht eingerichtet.")
		return
	}
	payload, ok := a.Discord.VerifyInteraction(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "discord_signature_invalid", "ungültige Discord-Signatur")
		return
	}
	response, err := a.Discord.HandleInteraction(r.Context(), payload, a.ReplacementRequests)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "discord_interaction_failed", "Discord-Interaktion konnte nicht verarbeitet werden.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}

// notifyReplacementCandidate is best effort. A saved request remains visible in
// the website inbox even when Web Push or Discord is unavailable.
func (a *API) notifyReplacementCandidate(r *http.Request, req *replacement.Request) {
	if req == nil {
		return
	}
	if a.Push != nil {
		a.Push.NotifyPlayers(r.Context(), push.KindReplacement, req.CreatedByPlayerID, []int64{req.CandidatePlayerID})
	}
	if a.Discord != nil {
		_ = a.Discord.SendReplacementRequest(r.Context(), req)
	}
}

func writeReplacementError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, replacement.ErrRequestNotFound):
		WriteError(w, http.StatusNotFound, "replacement_not_found", "Ersatzanfrage wurde nicht gefunden.")
	case errors.Is(err, replacement.ErrRequestForbidden):
		WriteError(w, http.StatusForbidden, "replacement_forbidden", "Du darfst diese Ersatzanfrage nicht bearbeiten.")
	case errors.Is(err, replacement.ErrRequestExpired):
		WriteError(w, http.StatusConflict, "request_expired", "Die Antwortfrist ist abgelaufen. Die Raidleitung muss entscheiden.")
	case errors.Is(err, replacement.ErrRequestConflict):
		WriteError(w, http.StatusConflict, "replacement_conflict", "Der Raidplatz oder die Ersatzanfrage wurde inzwischen geändert.")
	case errors.Is(err, replacement.ErrRequestHasLoot):
		WriteError(w, http.StatusConflict, "attendance_has_loot", "Der bisherige Spieler hat in diesem Raid noch nicht zurückgenommenen Loot. Ziehe den Loot zuerst zurück.")
	case errors.Is(err, replacement.ErrRequestRaidState):
		WriteError(w, http.StatusConflict, "raid_state", "Der Raid ist nicht mehr aktiv.")
	case errors.Is(err, replacement.ErrRequestInvalid):
		WriteError(w, http.StatusBadRequest, "replacement_invalid", "Die Ersatzanfrage ist ungültig.")
	default:
		WriteError(w, http.StatusInternalServerError, "internal", "Ersatzanfrage konnte nicht verarbeitet werden.")
	}
}

