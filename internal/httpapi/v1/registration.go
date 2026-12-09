package v1

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"raid-website/internal/auth"
	"raid-website/internal/registration"
)

type profileRequest struct {
	ProfileID string `json:"profile_id"`
}

type redeemRequest struct {
	Code     string `json:"code"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// createCodeRequest is the optional body of code creation: the Admin's decision
// about a player that matches the requested character name (SC-049).
type createCodeRequest struct {
	MatchChoice   string `json:"match_choice"`
	MatchPlayerID int64  `json:"match_player_id"`
}

type claimCodeRequest struct {
	Code string `json:"code"`
}

// writeProfileOutdated explains a Rising-Gods profile page that still shows an
// older snapshot below level 80, and whether a resync is already queued (FR-7.7).
func writeProfileOutdated(w http.ResponseWriter, err error) {
	message := "Das Rising-Gods-Profil dieses Charakters ist veraltet: Die Profilseite zeigt noch nicht Stufe 80. Bitte das Profil bei Rising-Gods aktualisieren lassen und es danach erneut versuchen."
	if errors.Is(err, registration.ErrResyncRequested) {
		message = "Das Rising-Gods-Profil dieses Charakters ist veraltet: Die Profilseite zeigt noch nicht Stufe 80. Die Aktualisierung bei Rising-Gods ist angestoßen. Bitte in ein bis zwei Minuten erneut versuchen."
	}
	WriteError(w, http.StatusUnprocessableEntity, "profile_outdated", message)
}

func registrationError(w http.ResponseWriter, err error) {
	if writePasswordBusy(w, err) {
		return
	}
	switch {
	case errors.Is(err, registration.ErrResetCodeInvalid):
		WriteError(w, http.StatusBadRequest, "reset_code_invalid", "Reset-Code ungültig oder abgelaufen.")
	case errors.Is(err, auth.ErrLoginRateLimited):
		w.Header().Set("Retry-After", "900")
		WriteError(w, http.StatusTooManyRequests, "login_rate_limited", "Zu viele fehlgeschlagene Versuche. Bitte später erneut versuchen.")
	case errors.Is(err, registration.ErrSearchLimit):
		w.Header().Set("Retry-After", "600")
		WriteError(w, http.StatusTooManyRequests, "search_limit", "Zu viele Anfragen. Bitte in zehn Minuten erneut versuchen.")
	case errors.Is(err, registration.ErrInvalidCode):
		WriteError(w, http.StatusBadRequest, "registration_code_invalid", "Code ungültig oder abgelaufen.")
	case errors.Is(err, registration.ErrUsernameTaken):
		WriteError(w, http.StatusConflict, "username_taken", "Benutzername ist bereits vergeben.")
	case errors.Is(err, registration.ErrForbidden):
		WriteError(w, http.StatusForbidden, "registration_forbidden", "Dieser Code passt nicht zu dieser Aktion.")
	case errors.Is(err, registration.ErrProfileLinked):
		WriteError(w, http.StatusConflict, "profile_already_linked", "Dieser Rising-Gods-Charakter ist bereits verknüpft.")
	case errors.Is(err, registration.ErrRequestExists):
		WriteError(w, http.StatusConflict, "registration_request_exists", "Für diesen Rising-Gods-Charakter besteht bereits eine offene Anfrage oder ein Konto.")
	case errors.Is(err, registration.ErrMatchChoiceRequired):
		WriteError(w, http.StatusUnprocessableEntity, "match_choice_required", "Ein Spieler ohne Login besitzt einen Charakter mit diesem Namen. Bitte „diesem Spieler zuordnen“ oder „neuer Spieler“ wählen.")
	case errors.Is(err, registration.ErrMatchChoiceInvalid):
		WriteError(w, http.StatusUnprocessableEntity, "match_choice_invalid", "Die Auswahl passt nicht zu dieser Anfrage.")
	case errors.Is(err, registration.ErrRequestNotFound), errors.Is(err, registration.ErrCodeNotFound):
		WriteError(w, http.StatusNotFound, "not_found", "Eintrag nicht gefunden.")
	case errors.Is(err, registration.ErrExternalUnavailable):
		WriteError(w, http.StatusBadGateway, "rising_gods_unavailable", "Die Rising-Gods-Charaktersuche ist vorübergehend nicht erreichbar. Bitte versuche es später erneut.")
	case errors.Is(err, registration.ErrExternalOutdated):
		writeProfileOutdated(w, err)
	case errors.Is(err, registration.ErrInvalid), errors.Is(err, registration.ErrProfileRequired), errors.Is(err, registration.ErrProfileUnusable):
		WriteError(w, http.StatusBadRequest, "registration_invalid", "Bitte einen aktiven Rising-Gods-Charakter auswählen.")
	case errors.Is(err, auth.ErrWeakPassword):
		WriteError(w, http.StatusUnprocessableEntity, "password_too_short", "Das Passwort muss mindestens 12 Zeichen lang sein.")
	case errors.Is(err, auth.ErrPasswordTooLong):
		WriteError(w, http.StatusUnprocessableEntity, "password_too_long", passwordTooLongMessage)
	default:
		WriteError(w, http.StatusInternalServerError, "internal", "Registrierung konnte nicht verarbeitet werden.")
	}
}

func (a *API) searchRisingGodsCharacters(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(query)) < 3 {
		BadRequest(w, "query must contain at least 3 characters")
		return
	}
	_, authenticated := CurrentPlayer(r)
	rows, err := a.Registration.SearchForVisitor(r.Context(), query, clientAddress(r, a.TrustProxyHeaders), authenticated)
	if err != nil {
		a.rateLimitEvent(w, r, err)
		registrationError(w, err)
		return
	}
	writeListJSON(w, rows)
}

func (a *API) createRegistrationRequest(w http.ResponseWriter, r *http.Request) {
	var req profileRequest
	if err := DecodeJSON(r, &req); err != nil {
		BadRequest(w, "malformed json body")
		return
	}
	_, authenticated := CurrentPlayer(r)
	created, err := a.Registration.CreateVisitorRequest(r.Context(), req.ProfileID, clientAddress(r, a.TrustProxyHeaders), authenticated)
	if err != nil {
		a.rateLimitEvent(w, r, err)
		registrationError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"data": created})
}

func (a *API) createCharacterClaimRequest(w http.ResponseWriter, r *http.Request) {
	actor, ok := CurrentPlayer(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "unauthenticated", "login required")
		return
	}
	var req profileRequest
	if err := DecodeJSON(r, &req); err != nil {
		BadRequest(w, "malformed json body")
		return
	}
	actorID := actor.ID
	created, err := a.Registration.CreateRequest(r.Context(), &actorID, req.ProfileID)
	if err != nil {
		registrationError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"data": created})
}

// claimCharacter gives a free character to a MEMBER or higher at once and
// otherwise creates a claim request for an Admin (FR-4.6, ADR 116).
func (a *API) claimCharacter(w http.ResponseWriter, r *http.Request) {
	actorID, ok := ActorID(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "unauthenticated", "login required")
		return
	}
	var req profileRequest
	if err := DecodeJSON(r, &req); err != nil {
		BadRequest(w, "malformed json body")
		return
	}
	result, err := a.Registration.ClaimCharacter(r.Context(), actorID, req.ProfileID)
	if err != nil {
		registrationError(w, err)
		return
	}
	status := http.StatusCreated
	if result.IsClaimed {
		status = http.StatusOK
	}
	WriteJSON(w, status, map[string]any{"data": result})
}

func (a *API) listRegistrationRequests(w http.ResponseWriter, r *http.Request) {
	statuses := make([]string, 0, 2)
	for _, status := range strings.Split(r.URL.Query().Get("status"), ",") {
		switch status {
		case registration.StatusPending, registration.StatusApproved, registration.StatusRejected, registration.StatusConsumed:
			statuses = append(statuses, status)
		case "":
		default:
			BadRequest(w, "invalid registration request status")
			return
		}
	}
	rows, err := a.Registration.ListRequests(r.Context(), statuses)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", "could not list registration requests")
		return
	}
	writeListJSON(w, rows)
}

// listPlayerAccounts is Admin-only: which player has a login and how it came about (ADR 084).
func (a *API) listPlayerAccounts(w http.ResponseWriter, r *http.Request) {
	rows, err := a.Registration.ListAccounts(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", "could not list player accounts")
		return
	}
	writeListJSON(w, rows)
}

func (a *API) createRegistrationCode(w http.ResponseWriter, r *http.Request) {
	actor, ok := ActorID(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "unauthenticated", "login required")
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid request id")
		return
	}
	var body createCodeRequest
	if err := DecodeJSON(r, &body); err != nil && !errors.Is(err, io.EOF) {
		BadRequest(w, "malformed json body")
		return
	}
	code, err := a.Registration.CreateCode(r.Context(), actor, id, registration.MatchChoiceInput{Choice: body.MatchChoice, PlayerID: body.MatchPlayerID})
	if err != nil {
		registrationError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"data": code})
}

func (a *API) listRegistrationCodes(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid request id")
		return
	}
	codes, err := a.Registration.ListCodesByRequest(r.Context(), id)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", "could not list registration codes")
		return
	}
	writeListJSON(w, codes)
}

func (a *API) rejectRegistrationRequest(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorID(r)
	id, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid request id")
		return
	}
	req, err := a.Registration.RejectRequest(r.Context(), actor, id)
	if err != nil {
		registrationError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": req})
}

func (a *API) revokeRegistrationCode(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorID(r)
	id, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid code id")
		return
	}
	code, err := a.Registration.RevokeCode(r.Context(), actor, id)
	if err != nil {
		registrationError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": code})
}

func (a *API) markRegistrationCodeSent(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorID(r)
	id, ok := pathID(r, "id")
	if !ok {
		BadRequest(w, "invalid code id")
		return
	}
	code, err := a.Registration.MarkCodeSent(r.Context(), actor, id)
	if err != nil {
		registrationError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": code})
}

func (a *API) registerWithCode(w http.ResponseWriter, r *http.Request) {
	var req redeemRequest
	if err := DecodeJSON(r, &req); err != nil {
		BadRequest(w, "malformed json body")
		return
	}
	token, p, err := a.Registration.RedeemNewAccountFromAddress(r.Context(), req.Code, req.Username, req.Password, clientAddress(r, a.TrustProxyHeaders))
	if err != nil {
		a.rateLimitEvent(w, r, err, slog.String("username", normalisedUsername(req.Username)))
		registrationError(w, err)
		return
	}
	if !a.startSession(w, r, token, p.ID) {
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": visiblePlayerPtr(p, p)})
}

func (a *API) claimCharacterWithCode(w http.ResponseWriter, r *http.Request) {
	actor, ok := ActorID(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "unauthenticated", "login required")
		return
	}
	var req claimCodeRequest
	if err := DecodeJSON(r, &req); err != nil {
		BadRequest(w, "malformed json body")
		return
	}
	claimed, err := a.Registration.RedeemClaim(r.Context(), actor, req.Code)
	if err != nil {
		registrationError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": claimed})
}
