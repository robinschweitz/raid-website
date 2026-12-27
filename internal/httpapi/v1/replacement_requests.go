package v1

import (
	"errors"
	"net/http"

	"raid-website/internal/raidcorrection"
	"raid-website/internal/raidpermission"
	"raid-website/internal/replacement"
	"raid-website/internal/validation"
)

type createReplacementRequestBody struct {
	TargetAttendanceID   int64  `json:"target_attendance_id"`
	CandidatePlayerID    int64  `json:"candidate_player_id"`
	CandidateCharacterID int64  `json:"candidate_character_id"`
	Spec                 string `json:"spec"`
}

type replacementDecisionBody struct {
	Action               string `json:"action"`
	CandidatePlayerID    int64  `json:"candidate_player_id"`
	CandidateCharacterID int64  `json:"candidate_character_id"`
	Spec                 string `json:"spec"`
}

type replacementResponseBody struct {
	Action string `json:"action"`
}

// requireReplacementRaidAccess enforces occurrence-scoped AddAttendance permission and
// the admin second-factor requirement for every staff replacement action.
func requireReplacementRaidAccess(w http.ResponseWriter, r *http.Request, raidID int64) bool {
	if !requireOccurrence(w, r, raidID, raidpermission.AddAttendance) {
		return false
	}
	p, ok := CurrentPlayer(r)
	if ok && p.Role == validation.RoleAdmin && !adminHasSecondFactor(r) {
		WriteError(w, http.StatusForbidden, "mfa_setup_required", "admin requires a second factor")
		return false
	}
	return true
}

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
	if !requireReplacementRaidAccess(w, r, raidID) {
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
}

// assignManualReplacement is the no-login fallback. The service still checks
// that the caller has AddAttendance permission for this exact raid.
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
	if !requireReplacementRaidAccess(w, r, raidID) {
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
	if !requireReplacementRaidAccess(w, r, raidID) {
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

// decideReplacementRequest accepts only a staff member with effective AddAttendance
// permission on the raid after the candidate response window has expired.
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
	if !requireReplacementRaidAccess(w, r, raidID) {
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
	case errors.Is(err, replacement.ErrRequestHasLoot), errors.Is(err, raidcorrection.ErrHasLoot):
		WriteError(w, http.StatusConflict, "attendance_has_loot", "Ein beteiligter Charakter in diesem Raid hat noch nicht zurückgenommenen Loot. Ziehe den Loot zuerst zurück.")
	case errors.Is(err, raidcorrection.ErrNotFound):
		WriteError(w, http.StatusNotFound, "not_found", "Der ausgewählte Raidplatz oder eine benötigte Referenz wurde nicht gefunden.")
	case errors.Is(err, raidcorrection.ErrRaidState):
		WriteError(w, http.StatusConflict, "raid_state", "Der Raid ist nicht mehr bearbeitbar.")
	case errors.Is(err, raidcorrection.ErrConflict):
		WriteError(w, http.StatusConflict, "attendance_conflict", "Der Ersatzspieler steht bereits in dieser Aufstellung.")
	case errors.Is(err, raidcorrection.ErrInvalid), errors.Is(err, raidcorrection.ErrOwnership), errors.Is(err, raidcorrection.ErrReason):
		WriteError(w, http.StatusBadRequest, "replacement_invalid", "Die Angaben zur Ersatzübernahme sind ungültig.")
	case errors.Is(err, raidcorrection.ErrEPShortfall):
		WriteError(w, http.StatusConflict, "ep_shortfall", "Die Änderung würde mehr EP abziehen, als verfügbar sind.")
	case errors.Is(err, replacement.ErrRequestRaidState):
		WriteError(w, http.StatusConflict, "raid_state", "Der Raid ist nicht mehr aktiv.")
	case errors.Is(err, replacement.ErrRequestInvalid):
		WriteError(w, http.StatusBadRequest, "replacement_invalid", "Die Ersatzanfrage ist ungültig.")
	default:
		WriteError(w, http.StatusInternalServerError, "internal", "Ersatzanfrage konnte nicht verarbeitet werden.")
	}
}
