package discordbot

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/uptrace/bun"

	"raid-website/internal/replacement"
)

const apiBase = "https://discord.com/api/v10"

// Service is an optional Discord transport. Website request records remain the
// source of truth; Discord buttons call the same RequestService as the web inbox.
type Service struct {
	db bun.IDB
	token string
	applicationID string
	guildID string
	publicKey ed25519.PublicKey
	client *http.Client
	now func() time.Time
}

// NewService disables Discord when configuration is absent or partial so a bot
// setup problem cannot prevent the raid website from starting.
func NewService(db bun.IDB, token, applicationID, guildID, publicKeyHex string) (*Service, error) {
	token = strings.TrimSpace(token)
	applicationID = strings.TrimSpace(applicationID)
	guildID = strings.TrimSpace(guildID)
	publicKeyHex = strings.TrimSpace(publicKeyHex)
	if token == "" && applicationID == "" && guildID == "" && publicKeyHex == "" {
		return nil, nil
	}
	if token == "" || applicationID == "" || guildID == "" || publicKeyHex == "" {
		// Discord is optional. Partial configuration must not block website startup.
		return nil, nil
	}
	key, err := hex.DecodeString(publicKeyHex)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return nil, errors.New("DISCORD_PUBLIC_KEY must be a 32-byte hexadecimal Ed25519 public key")
	}
	return &Service{
		db: db, token: token, applicationID: applicationID, guildID: guildID,
		publicKey: ed25519.PublicKey(key),
		client: &http.Client{Timeout: 10 * time.Second},
		now: func() time.Time { return time.Now().UTC() },
	}, nil
}

func (s *Service) Enabled() bool {
	return s != nil && s.token != "" && len(s.publicKey) == ed25519.PublicKeySize
}

func (s *Service) RegisterGuildCommand(ctx context.Context) error {
	if !s.Enabled() {
		return nil
	}
	body := []map[string]any{{
		"name": "link",
		"description": "Bratwurst-Raidmanager-Konto mit Discord verknüpfen",
		"type": 1,
		"options": []map[string]any{{
			"name": "code",
			"description": "Einmaliger Code aus der Kontosicherheit",
			"type": 3,
			"required": true,
		}},
	}}
	_, err := s.request(ctx, http.MethodPut,
		"/applications/"+s.applicationID+"/guilds/"+s.guildID+"/commands", body)
	return err
}

func (s *Service) request(ctx context.Context, method, path string, body any) ([]byte, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil { return nil, err }
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, apiBase+path, reader)
	if err != nil { return nil, err }
	req.Header.Set("Authorization", "Bot "+s.token)
	req.Header.Set("User-Agent", "BratwurstRaidmanager (https://bratwurst-des-schicksals.de, 1.0)")
	if body != nil { req.Header.Set("Content-Type", "application/json") }
	resp, err := s.client.Do(req)
	if err != nil { return nil, err }
	defer resp.Body.Close()
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if readErr != nil { return nil, readErr }
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Discord API returned HTTP %d", resp.StatusCode)
	}
	return data, nil
}

// CreateLinkCode stores only a SHA-256 digest. The raw one-time code is returned
// to the signed-in player and expires after fifteen minutes.
func (s *Service) CreateLinkCode(ctx context.Context, playerID int64) (string, time.Time, error) {
	var active bool
	if err := s.db.NewSelect().TableExpr("players").Column("active").
		Where("id = ?", playerID).Scan(ctx, &active); err != nil {
		return "", time.Time{}, err
	}
	if !active { return "", time.Time{}, errors.New("player account is inactive") }
	random := make([]byte, 24)
	if _, err := rand.Read(random); err != nil { return "", time.Time{}, err }
	code := strings.ToUpper(base64.RawURLEncoding.EncodeToString(random))
	hash := sha256.Sum256([]byte(code))
	digest := hex.EncodeToString(hash[:])
	now := s.now()
	expires := now.Add(15 * time.Minute)
	_, err := s.db.NewUpdate().Table("players").
		Set("discord_link_code_hash = ?", digest).
		Set("discord_link_expires_at = ?", expires).
		Where("id = ?", playerID).Exec(ctx)
	if err != nil { return "", time.Time{}, err }
	_ = s.recordLinkAudit(ctx, playerID, "discord_link_code_created", map[string]any{"expires_at": expires})
	return code, expires, nil
}

func (s *Service) recordLinkAudit(ctx context.Context, playerID int64, action string, after any) error {
	encoded, err := json.Marshal(after)
	if err != nil { return err }
	_, err = s.db.ExecContext(ctx,
		"INSERT INTO audit_log (actor_id, entity_type, entity_id, action, before_json, after_json, reason, created_at) VALUES (?, 'player', ?, ?, 'null', ?, '', ?)",
		playerID, strconv.FormatInt(playerID, 10), action, string(encoded), s.now())
	return err
}

// consumeLinkCode atomically consumes a live one-time code and links the Discord
// account. A code cannot be replayed after the stored digest is cleared.
func (s *Service) consumeLinkCode(ctx context.Context, code, discordUserID string) error {
	code = strings.ToUpper(strings.TrimSpace(code))
	discordUserID = strings.TrimSpace(discordUserID)
	if len(code) < 20 || discordUserID == "" { return errors.New("invalid link code") }
	hash := sha256.Sum256([]byte(code))
	digest := hex.EncodeToString(hash[:])
	var playerID int64
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE players SET id = id WHERE id = -1"); err != nil { return err }
		if err := tx.NewSelect().TableExpr("players").Column("id").
			Where("discord_link_code_hash = ?", digest).
			Where("discord_link_expires_at > ?", s.now()).
			Where("active = TRUE").Scan(ctx, &playerID); err != nil { return err }
		if _, err := tx.NewUpdate().Table("players").
			Set("discord_user_id = ?", discordUserID).
			Set("discord_link_code_hash = NULL").
			Set("discord_link_expires_at = NULL").
			Set("updated_at = ?", s.now()).
			Where("id = ?", playerID).Exec(ctx); err != nil { return err }
		return nil
	})
	if err != nil { return err }
	return s.recordLinkAudit(ctx, playerID, "discord_account_linked", map[string]any{"discord_linked": true})
}

// VerifyInteraction checks Discord's Ed25519 signature and rejects timestamps
// outside the replay window before JSON payloads or button IDs are trusted.
func (s *Service) VerifyInteraction(r *http.Request) ([]byte, bool) {
	if !s.Enabled() { return nil, false }
	signature, err := hex.DecodeString(r.Header.Get("X-Signature-Ed25519"))
	if err != nil || len(signature) != ed25519.SignatureSize { return nil, false }
	timestamp := strings.TrimSpace(r.Header.Get("X-Signature-Timestamp"))
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil { return nil, false }
	signedAt := time.Unix(seconds, 0)
	delta := s.now().Sub(signedAt)
	if delta > 5*time.Minute || delta < -5*time.Minute { return nil, false }
	payload, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil { return nil, false }
	message := append([]byte(timestamp), payload...)
	if !ed25519.Verify(s.publicKey, message, signature) { return nil, false }
	return payload, true
}

type interactionUser struct { ID string `json:"id"` }
type interactionOption struct { Name string `json:"name"`; Value any `json:"value"` }
type interactionData struct {
	Name string `json:"name"`
	Options []interactionOption `json:"options"`
	CustomID string `json:"custom_id"`
}
type interactionPayload struct {
	Type int `json:"type"`
	Data interactionData `json:"data"`
	User interactionUser `json:"user"`
	Member struct { User interactionUser `json:"user"` } `json:"member"`
}

// HandleInteraction maps /link and replacement buttons onto the shared account
// and request services. It does not update raid attendance itself.
func (s *Service) HandleInteraction(ctx context.Context, payload []byte, requests *replacement.RequestService) (map[string]any, error) {
	var interaction interactionPayload
	if err := json.Unmarshal(payload, &interaction); err != nil { return nil, err }
	if interaction.Type == 1 { return map[string]any{"type": 1}, nil }
	userID := interaction.User.ID
	if userID == "" { userID = interaction.Member.User.ID }
	if interaction.Type == 2 && interaction.Data.Name == "link" {
		code := ""
		for _, option := range interaction.Data.Options {
			if option.Name == "code" { code, _ = option.Value.(string); break }
		}
		if err := s.consumeLinkCode(ctx, code, userID); err != nil {
			return messageResponse("Der Code ist ungültig, abgelaufen oder wurde bereits benutzt. Erstelle auf der Website einen neuen Code."), nil
		}
		return messageResponse("Dein Discord-Konto ist jetzt mit dem Bratwurst-Raidmanager verknüpft."), nil
	}
	if interaction.Type == 3 && strings.HasPrefix(interaction.Data.CustomID, "replacement:") {
		if requests == nil { return messageResponse("Ersatzanfragen sind derzeit nicht verfügbar."), nil }
		parts := strings.Split(interaction.Data.CustomID, ":")
		if len(parts) != 3 { return messageResponse("Ungültige Ersatzanfrage."), nil }
		requestID, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil || requestID <= 0 { return messageResponse("Ungültige Ersatzanfrage."), nil }
		playerID, err := requests.PlayerIDForDiscord(ctx, userID)
		if err != nil { return messageResponse("Dein Discord-Konto ist nicht mit einem aktiven Website-Konto verknüpft."), nil }
		switch parts[1] {
		case "accept":
			_, err = requests.Respond(ctx, playerID, requestID, true)
			if errors.Is(err, replacement.ErrRequestExpired) {
				return messageResponse("Die Antwortfrist ist abgelaufen. Die Raidleitung muss den nächsten Schritt wählen."), nil
			}
			if err != nil { return messageResponse("Die Anfrage konnte nicht angenommen werden. Sie wurde möglicherweise bereits geändert."), nil }
			return messageResponse("Du hast den Raidplatz übernommen. Die Aufstellung wurde aktualisiert."), nil
		case "decline":
			_, err = requests.Respond(ctx, playerID, requestID, false)
			if err != nil { return messageResponse("Die Anfrage konnte nicht abgelehnt werden. Sie wurde möglicherweise bereits geändert."), nil }
			return messageResponse("Du hast die Ersatzanfrage abgelehnt. Die Raidleitung wird informiert."), nil
		default:
			return messageResponse("Unbekannte Aktion."), nil
		}
	}
	return messageResponse("Diese Discord-Interaktion wird nicht unterstützt."), nil
}

func messageResponse(content string) map[string]any {
	return map[string]any{"type": 4, "data": map[string]any{"content": content, "flags": 64}}
}

// SendReplacementRequest sends a best-effort DM to a linked candidate. Delivery
// failure does not invalidate the persisted request or the website inbox option.
func (s *Service) SendReplacementRequest(ctx context.Context, req *replacement.Request) error {
	if !s.Enabled() || req == nil { return nil }
	var discordUserID string
	if err := s.db.NewSelect().TableExpr("players").Column("discord_user_id").
		Where("id = ?", req.CandidatePlayerID).Where("active = TRUE").Scan(ctx, &discordUserID); err != nil {
		return err
	}
	if discordUserID == "" { return nil }
	var details struct {
		RaidName string `bun:"raid_name"`
		TargetName string `bun:"target_name"`
		CandidateName string `bun:"candidate_name"`
	}
	if err := s.db.QueryRowContext(ctx,
		"SELECT r.name, target.name, candidate.name FROM raids AS r JOIN characters AS target ON target.id = ? JOIN characters AS candidate ON candidate.id = ? WHERE r.id = ?",
		req.TargetCharacterID, req.CandidateCharacterID, req.RaidID,
	).Scan(&details.RaidName, &details.TargetName, &details.CandidateName); err != nil {
		// Detail names are optional; the request ID remains sufficient for the buttons.
		details.RaidName = "Raid #" + strconv.FormatInt(req.RaidID, 10)
		details.TargetName = "dein Raidplatz"
		details.CandidateName = "Ersatz"
	}
	channel, err := s.request(ctx, http.MethodPost, "/users/@me/channels", map[string]string{"recipient_id": discordUserID})
	if err != nil { return err }
	var channelInfo struct { ID string `json:"id"` }
	if err := json.Unmarshal(channel, &channelInfo); err != nil { return err }
	if channelInfo.ID == "" { return errors.New("Discord did not return a DM channel") }
	content := "Du wirst am Grill gebraucht! Für **" + details.RaidName + "** gibt es eine Ersatzanfrage. Antworte innerhalb von fünf Minuten."
	message := map[string]any{
		"content": content,
		"components": []map[string]any{{
			"type": 1,
			"components": []map[string]any{
				{"type": 2, "style": 3, "label": "Annehmen", "custom_id": "replacement:accept:"+strconv.FormatInt(req.ID,10)},
				{"type": 2, "style": 4, "label": "Ablehnen", "custom_id": "replacement:decline:"+strconv.FormatInt(req.ID,10)},
			},
		}},
	}
	_, err = s.request(ctx, http.MethodPost, "/channels/"+channelInfo.ID+"/messages", message)
	return err
}
