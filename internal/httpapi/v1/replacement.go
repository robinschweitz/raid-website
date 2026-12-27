package v1

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"raid-website/internal/replacement"
	"raid-website/internal/validation"
)

// getReplacementCandidates builds advisory candidates from the current raid's
// bench and open signups, then enriches them with directory, fairness and
// potential-effect data. It never writes attendance or signup state.
func (a *API) getReplacementCandidates(w http.ResponseWriter, r *http.Request) {
	raidID, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid raid id")
		return
	}
	if !requireReplacementRaidAccess(w, r, raidID) {
		return
	}
	role := validation.AttendanceRole(r.URL.Query().Get("role"))
	switch role {
	case validation.RoleTank, validation.RoleHeal, validation.RoleDD:
	default:
		BadRequest(w, "role must be TANK, HEAL or DD")
		return
	}
	className := validation.NormalizeClassName(r.URL.Query().Get("class"))
	spec := r.URL.Query().Get("spec")
	if spec != "" && className == "" {
		BadRequest(w, "class is required when spec is set")
		return
	}
	if className != "" {
		availableSpecs, exists := validation.ClassSpecs[className]
		if !exists {
			BadRequest(w, "unknown class")
			return
		}
		if spec != "" {
			found := false
			for _, candidate := range availableSpecs {
				if candidate == spec {
					found = true
					break
				}
			}
			if !found {
				BadRequest(w, "spec does not belong to class")
				return
			}
		}
	}
	var minimum *int
	if raw := r.URL.Query().Get("min_gear_score"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 || value > 10000 {
			BadRequest(w, "min_gear_score must be between 0 and 10000")
			return
		}
		minimum = &value
	}
	includeDirectory := r.URL.Query().Get("include_directory") == "true"
	directoryQuery := r.URL.Query().Get("q")
	if includeDirectory && len([]rune(directoryQuery)) < 2 {
		BadRequest(w, "manual directory search requires at least two characters")
		return
	}
	targetAttendanceID := int64(0)
	excludedPlayerID := int64(0)
	damageGroup := ""
	if raw := r.URL.Query().Get("target_attendance_id"); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || value <= 0 {
			BadRequest(w, "invalid target attendance id")
			return
		}
		targetAttendanceID = value
	}

	rd, err := a.Raids.Get(r.Context(), raidID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			WriteError(w, http.StatusNotFound, "not_found", "raid not found")
		} else {
			WriteError(w, http.StatusInternalServerError, "internal", "could not load raid")
		}
		return
	}
	if rd.ArchivedAt != nil || (rd.Status != validation.RaidStatusPlanned && rd.Status != validation.RaidStatusOpen) {
		WriteError(w, http.StatusConflict, "raid_state", "replacement search is available only for active raids")
		return
	}
	attendanceRows, err := a.Attendance.ListByRaid(r.Context(), raidID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", "could not load raid roster")
		return
	}
	if targetAttendanceID > 0 {
		found := false
		for _, row := range attendanceRows {
			if row.ID == targetAttendanceID && !row.IsBench {
				found = true
				excludedPlayerID = row.PlayerID
				if row.Role == validation.RoleDD {
					var known bool
					damageGroup, known = replacement.DamageGroupForSpec(row.Class, row.Spec)
					if !known {
						BadRequest(w, "selected DD seat has an unknown melee/ranged specialization")
						return
					}
				}
				if row.Role != role {
					BadRequest(w, "selected raid seat has a different role")
					return
				}
				break
			}
		}
		if !found {
			WriteError(w, http.StatusNotFound, "not_found", "selected raid seat not found")
			return
		}
	}
	signups, err := a.Signups.Overview(r.Context(), raidID)
	if err != nil {
		writeSignupError(w, err)
		return
	}
	characters, err := a.Characters.List(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", "could not load characters")
		return
	}
	candidates := replacement.Recommend(replacement.Input{
		Attendance: attendanceRows,
		Signups:    signups.Entries,
		Absences:   signups.Absences,
		Characters: characters,
		Vacancy: replacement.Vacancy{
			Role: role, Class: className, Spec: spec, MinGearScore: minimum, ExcludedPlayerID: excludedPlayerID, DamageGroup: damageGroup,
		},
	})
	if a.ReplacementRequests != nil {
		candidates, err = a.ReplacementRequests.EnrichCandidates(
			r.Context(), rd,
			replacement.Vacancy{Role: role, Class: className, Spec: spec, MinGearScore: minimum, ExcludedPlayerID: excludedPlayerID, DamageGroup: damageGroup},
			attendanceRows, signups.Absences, candidates, targetAttendanceID,
			includeDirectory, directoryQuery,
		)
		if err != nil {
			if errors.Is(err, replacement.ErrRequestInvalid) {
				BadRequest(w, "invalid manual directory query")
			} else {
				WriteError(w, http.StatusInternalServerError, "internal", "could not enrich replacement candidates")
			}
			return
		}
	}
	writeListJSON(w, candidates)
}
