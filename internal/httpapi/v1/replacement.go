package v1

import (
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"raid-website/internal/replacement"
	"raid-website/internal/validation"
)

// getReplacementCandidates returns advisory candidates for a vacant seat (FR-13.15 to
// FR-13.18). It never writes.
func (a *API) getReplacementCandidates(w http.ResponseWriter, r *http.Request) {
	raidID, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid raid id")
		return
	}
	if !requireReplacementRaidAccess(w, r, raidID) {
		return
	}
	query := r.URL.Query()
	vacancy := replacement.Vacancy{
		Role:  validation.AttendanceRole(query.Get("role")),
		Class: validation.NormalizeClassName(query.Get("class")),
		Spec:  query.Get("spec"),
	}
	switch vacancy.Role {
	case validation.RoleTank, validation.RoleHeal, validation.RoleDD:
	default:
		BadRequest(w, "role must be TANK, HEAL or DD")
		return
	}
	specs, knownClass := validation.ClassSpecs[vacancy.Class]
	if vacancy.Class != "" && !knownClass {
		BadRequest(w, "unknown class")
		return
	}
	if vacancy.Spec != "" && !slices.Contains(specs, vacancy.Spec) {
		BadRequest(w, "spec does not belong to class")
		return
	}
	if raw := query.Get("min_gear_score"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 || value > 10000 {
			BadRequest(w, "min_gear_score must be between 0 and 10000")
			return
		}
		vacancy.MinGearScore = &value
	}
	targetID, err := strconv.ParseInt(query.Get("target_attendance_id"), 10, 64)
	if err != nil || targetID <= 0 {
		BadRequest(w, "invalid target attendance id")
		return
	}

	rd, err := a.Raids.Get(r.Context(), raidID)
	if errors.Is(err, sql.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "not_found", "raid not found")
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", "could not load raid")
		return
	}
	if rd.ArchivedAt != nil || (rd.Status != validation.RaidStatusPlanned && rd.Status != validation.RaidStatusOpen) {
		writeReplacementError(w, replacement.ErrRequestRaidState)
		return
	}
	roster, err := a.Attendance.ListByRaid(r.Context(), raidID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", "could not load raid roster")
		return
	}
	found := false
	for _, row := range roster {
		if row.ID == targetID && !row.IsBench && row.Role == vacancy.Role {
			found = true
			vacancy.ExcludedPlayerID = row.PlayerID
			vacancy.DamageGroup, _ = replacement.DamageGroupForSpec(row.Class, row.Spec)
		}
	}
	if !found {
		writeReplacementError(w, replacement.ErrRequestConflict)
		return
	}
	signups, err := a.Signups.Overview(r.Context(), raidID)
	if err != nil {
		writeSignupError(w, err)
		return
	}
	candidates, err := a.ReplacementRequests.SearchCandidates(r.Context(), rd, replacement.Input{
		Attendance: roster, Signups: signups.Entries, Absences: signups.Absences, Vacancy: vacancy,
	}, targetID, query.Get("q"))
	if err != nil {
		writeReplacementError(w, err)
		return
	}
	writeListJSON(w, candidates)
}
