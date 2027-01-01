package v1

import (
	"errors"
	"net/http"

	"raid-website/internal/addonsync"
	"raid-website/internal/loot"
	"raid-website/internal/raidcorrection"
	"raid-website/internal/validation"
)

// AddonSyncHandlers serve the copy-and-paste exchange with the raid lead's WoW
// addon (RaidLedger; formerly RaidSync).
type AddonSyncHandlers struct {
	AddonSync *addonsync.Service
	// Roster sends the roster notifications of FR-32.2 after an import; nil
	// sends none.
	Roster *API
}

// Register adds the addon exchange routes.
func (h AddonSyncHandlers) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/raids/{id}/addon-invite-export", RequireAuth(h.inviteExport))
	mux.HandleFunc("POST /api/v1/raids/{id}/addon-loot-import/preview", RequireRole(validation.RoleRaidassistent, h.previewLootImport))
	mux.HandleFunc("POST /api/v1/raids/{id}/addon-loot-import", RequireRole(validation.RoleRaidassistent, h.applyLootImport))
	mux.HandleFunc("POST /api/v1/raids/{id}/addon-roster-import/preview", RequireRole(validation.RoleRaidassistent, h.previewRosterImport))
	mux.HandleFunc("POST /api/v1/raids/{id}/addon-roster-import", RequireRole(validation.RoleRaidassistent, h.applyRosterImport))
	mux.HandleFunc("POST /api/v1/raids/{id}/addon-calendar-import/preview", RequireRole(validation.RoleRaidassistent, h.previewCalendarImport))
	mux.HandleFunc("POST /api/v1/raids/{id}/addon-calendar-import", RequireRole(validation.RoleRaidassistent, h.applyCalendarImport))
}

type addonInviteExportResponse struct {
	Text string `json:"text"`
}

type addonPreviewRequest struct {
	Payload string `json:"payload"`
}

type addonLootImportRequest struct {
	Payload    string                    `json:"payload"`
	Selections []addonsync.LootSelection `json:"selections"`
	// Reason is required for an archived raid (FR-26.5).
	Reason             string `json:"reason"`
	ConfirmEPShortfall bool   `json:"confirm_ep_shortfall"`
}

type addonRosterImportRequest struct {
	Payload    string                      `json:"payload"`
	Selections []addonsync.RosterSelection `json:"selections"`
}

type addonCalendarImportRequest struct {
	Payload    string                        `json:"payload"`
	Selections []addonsync.CalendarSelection `json:"selections"`
}

func (h AddonSyncHandlers) inviteExport(w http.ResponseWriter, r *http.Request) {
	raidID, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid raid id")
		return
	}
	query := r.URL.Query()
	text, err := h.AddonSync.InviteExport(r.Context(), raidID, query.Get("bench") == "1", query.Get("answers") == "1")
	if err != nil {
		writeAddonSyncError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": addonInviteExportResponse{Text: text}})
}

func (h AddonSyncHandlers) previewLootImport(w http.ResponseWriter, r *http.Request) {
	raidID, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid raid id")
		return
	}
	var req addonPreviewRequest
	if err := DecodeJSON(r, &req); err != nil {
		BadRequest(w, "malformed json body")
		return
	}
	preview, err := h.AddonSync.PreviewLootImport(r.Context(), raidID, req.Payload)
	if err != nil {
		writeAddonSyncError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": preview})
}

func (h AddonSyncHandlers) applyLootImport(w http.ResponseWriter, r *http.Request) {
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
	var req addonLootImportRequest
	if err := DecodeJSON(r, &req); err != nil {
		BadRequest(w, "malformed json body")
		return
	}
	results, err := h.AddonSync.ApplyLootImport(r.Context(), raidID, actor, req.Payload, req.Selections, addonsync.LootImportOptions{Reason: req.Reason, ConfirmEPShortfall: req.ConfirmEPShortfall})
	if err != nil {
		writeAddonSyncError(w, err)
		return
	}
	writeListJSON(w, results)
}

func (h AddonSyncHandlers) previewRosterImport(w http.ResponseWriter, r *http.Request) {
	raidID, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid raid id")
		return
	}
	var req addonPreviewRequest
	if err := DecodeJSON(r, &req); err != nil {
		BadRequest(w, "malformed json body")
		return
	}
	preview, err := h.AddonSync.PreviewRosterImport(r.Context(), raidID, req.Payload)
	if err != nil {
		writeAddonSyncError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": preview})
}

func (h AddonSyncHandlers) applyRosterImport(w http.ResponseWriter, r *http.Request) {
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
	var req addonRosterImportRequest
	if err := DecodeJSON(r, &req); err != nil {
		BadRequest(w, "malformed json body")
		return
	}
	var before map[int64]bool
	if h.Roster != nil {
		before = h.Roster.rosterSnapshot(r.Context(), raidID)
	}
	results, err := h.AddonSync.ApplyRosterImport(r.Context(), raidID, actor, req.Payload, req.Selections)
	if err != nil {
		writeAddonSyncError(w, err)
		return
	}
	writeListJSON(w, results)
	if h.Roster != nil {
		h.Roster.notifyNewRosterPlayers(w, r, raidID, actor, before)
	}
}

func (h AddonSyncHandlers) previewCalendarImport(w http.ResponseWriter, r *http.Request) {
	raidID, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid raid id")
		return
	}
	var req addonPreviewRequest
	if err := DecodeJSON(r, &req); err != nil {
		BadRequest(w, "malformed json body")
		return
	}
	preview, err := h.AddonSync.PreviewCalendarImport(r.Context(), raidID, req.Payload)
	if err != nil {
		writeAddonSyncError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": preview})
}

func (h AddonSyncHandlers) applyCalendarImport(w http.ResponseWriter, r *http.Request) {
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
	var req addonCalendarImportRequest
	if err := DecodeJSON(r, &req); err != nil {
		BadRequest(w, "malformed json body")
		return
	}
	results, err := h.AddonSync.ApplyCalendarImport(r.Context(), raidID, actor, req.Payload, req.Selections)
	if err != nil {
		writeAddonSyncError(w, err)
		return
	}
	writeListJSON(w, results)
}

func writeAddonSyncError(w http.ResponseWriter, err error) {
	var shortfall *raidcorrection.ShortfallError
	if errors.As(err, &shortfall) {
		WriteJSON(w, http.StatusConflict, map[string]any{
			"error": ErrorBody{Code: "ep_shortfall", Message: "Der Import würde mehr EP abziehen, als Spieler haben"},
			"data":  map[string]any{"shortfalls": nonNil(shortfall.Shortfalls)},
		})
		return
	}
	var failure *addonsync.ImportFailure
	if errors.As(err, &failure) {
		status := http.StatusUnprocessableEntity
		if failure.Code == "kill_difficulty_conflict" {
			status = http.StatusConflict
		}
		if failure.Code == "save_failed" {
			status = http.StatusInternalServerError
		}
		WriteJSON(w, status, map[string]any{"error": ErrorBody{Code: failure.Code, Message: failure.Message}, "data": failure.Results})
		return
	}
	switch {
	case errors.Is(err, addonsync.ErrRaidNotFound):
		WriteError(w, http.StatusNotFound, "not_found", "Raid nicht gefunden")
	case errors.Is(err, addonsync.ErrInvalidPayload):
		WriteError(w, http.StatusBadRequest, "invalid_addon_export", "Der Text ist kein passender Export von RaidLedger")
	case errors.Is(err, raidcorrection.ErrReason):
		WriteError(w, http.StatusBadRequest, "reason_required", "Bei archivierten Raids ist eine Begründung nötig.")
	case errors.Is(err, addonsync.ErrRaidState):
		WriteError(w, http.StatusConflict, "raid_state", "Diese Addon-Daten passen nicht zum Raidstatus: Aufstellungen nur in geplante oder offene Raids, Loot auch in abgeschlossene Raids")
	case errors.Is(err, loot.ErrCatalogContextRequired):
		WriteError(w, http.StatusConflict, "catalog_context_required", "Raidinstanz und Raidgroesse muessen vor dem Lootimport konfiguriert werden")
	default:
		WriteError(w, http.StatusInternalServerError, "internal", "Addon-Daten konnten nicht verarbeitet werden")
	}
}
