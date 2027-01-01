// Package addonsync converts raid data to and from the line-based text format
// that the raid lead's WoW addon (RaidLedger; formerly RaidSync) exchanges
// by copy and paste. WoW addons have no network access, so this text is the
// only channel between game and website.
package addonsync

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"raid-website/internal/validation"
)

// formatVersion prefixes every export so a future format can be told apart.
const formatVersion = "RS1"

// formatV2 is RaidLedger's format: ";"-separated (a WoW EditBox treats
// "|" as an escape character); its loot export adds roll details.
const formatV2 = "RS2"

// maxEnhancedPoints is the most EP an enhanced roll can add (ADR 023).
const maxEnhancedPoints = 50

// A focus roll is always /rnd 101-200 (ADR 136).
const (
	focusRollLow  = 101
	focusRollHigh = 200
)

// ErrInvalidPayload marks pasted text that is not the expected addon export.
var ErrInvalidPayload = errors.New("invalid addon export")

// Website answers of players without a roster slot, written as the fifth
// field of an invite line (ADR 134). They are meant for the calendar event only,
// never for the raid group.
const (
	InviteSignup    = "SIGNUP"
	InviteTentative = "TENTATIVE"
	InviteDeclined  = "DECLINED"
)

// InviteMember is one character the addon should invite: a roster entry
// (Status empty), or a player who answered on the website without a roster
// slot (Status InviteSignup, InviteTentative or InviteDeclined).
type InviteMember struct {
	Name    string
	Role    validation.AttendanceRole
	Class   string
	IsBench bool
	Status  string
}

// BuildInviteExport renders the invite list for RaidLedger:
//
//	RS2;INV;<raidID>;<raidName>;<raidSize>[;<YYYY-MM-DD>;<HH:MM>]
//	<name>;<role>;<class>;<bench 0/1>[;<SIGNUP|TENTATIVE|DECLINED>]
//
// Roster lines keep four fields, so every RaidLedger version reads them.
// Versions without the calendar sync skip answer lines (five fields). realmStart is the scheduled start already converted to realm time; RaidLedger
// uses date and time for its calendar event. Without it the header ends after
// the size, which RaidLedger reads as well.
func BuildInviteExport(raidID int64, raidName string, raidSize *int, realmStart *time.Time, members []InviteMember) string {
	size := ""
	if raidSize != nil {
		size = strconv.Itoa(*raidSize)
	}
	header := []string{formatV2, "INV", strconv.FormatInt(raidID, 10), field(raidName), size}
	if realmStart != nil {
		header = append(header, realmStart.Format("2006-01-02"), realmStart.Format("15:04"))
	}
	lines := []string{strings.Join(header, ";")}
	for _, member := range members {
		bench := "0"
		if member.IsBench {
			bench = "1"
		}
		parts := []string{field(member.Name), string(member.Role), field(member.Class), bench}
		if member.Status != "" {
			parts = append(parts, member.Status)
		}
		lines = append(lines, strings.Join(parts, ";"))
	}
	return strings.Join(lines, "\n")
}

// field keeps free text from breaking the line and column separators.
func field(value string) string {
	value = strings.ReplaceAll(value, "|", "/")
	value = strings.ReplaceAll(value, ";", ",")
	value = strings.ReplaceAll(value, "\r", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	return strings.TrimSpace(value)
}

// LootExport is a parsed loot export from the addon.
type LootExport struct {
	Version   string
	Recorder  string
	StartedAt time.Time
	Lines     []LootLine
}

// LootState says how the addon learned a drop's recipient.
type LootState string

// Loot states written by the addon.
const (
	// LootGiven is a master-loot assignment, a loot message or a completed trade.
	LootGiven LootState = "given"
	// LootHeld is an item the recorder looted to himself and has not traded on yet.
	LootHeld LootState = "held"
	// LootManual is a recipient the recorder set by hand in the addon.
	LootManual LootState = "manual"
	// LootParked (RS2) is an item another raider keeps until it is rolled,
	// e.g. a unique item the recorder cannot carry twice.
	LootParked LootState = "parked"
	// LootDeleted (RS2) is an award the recorder removed in the addon.
	LootDeleted LootState = "deleted"
	// LootDisenchanted (RS2) is an item nobody wanted, given to the recipient
	// to disenchant; it is nobody's award.
	LootDisenchanted LootState = "disenchanted"
	// LootBank (RS2) is an item nobody wanted, kept by the recipient for the
	// guild bank; it is nobody's award.
	LootBank LootState = "bank"
)

// Roll specs written by RS2 exports.
const (
	SpecMain = "ms"
	SpecOff  = "os"
	// SpecFocus is a focus roll of RaidLedger's focus mode.
	SpecFocus = "fr"
	// SpecFreeBoE is a free roll on a bind-on-equip item nobody wanted.
	SpecFreeBoE = "boe"
)

// LootLine is one recorded drop. Error is set when the line could not be read;
// such lines are reported, never silently dropped.
type LootLine struct {
	LineNumber    int
	Raw           string
	EntryID       string
	LootedAt      time.Time
	NPCID         string
	ItemID        string
	RecipientName string
	State         LootState
	// RS2 only: the winning roll, its spec and range and the roll winner. For
	// a held line the winner is who the recorder still has to trade it to.
	Roll       int
	Spec       string
	RollLow    int
	RollHigh   int
	WinnerName string
	Error      string
}

// EnhancedPoints is X of an enhanced main-spec roll 1+X..100+X (X 1-50,
// ADR 023), or 0 for an ordinary roll.
func (l LootLine) EnhancedPoints() int {
	x := l.RollLow - 1
	if l.RollHigh != l.RollLow+99 || x < 1 || x > maxEnhancedPoints {
		return 0
	}
	return x
}

// ParseLootExport reads the RaidSync format
//
//	RS1|LOOT|<raidID>|<recorder>|<startUnix>
//	<entryID>|<unixTime>|<npcID or ->|<itemID>|<recipient or ->|<state or ->
//
// and the RaidLedger format
//
//	RS2;LOOT;<raidID>;<recorder>;<startUnix>;<exportUnix>
//	<entryID>;<unixTime>;<npcID or ->;<itemID>;<recipient>;<state>;<roll or ->;<ms|os|fr|boe|->;<low-high or ->;<winner or ->
//
// A broken header rejects the whole text; a broken drop line is kept with Error set.
// The raid ID is not used: staff choose the raid by opening it (ADR 135). An
// addon that knows no ID writes 0.
func ParseLootExport(text string) (*LootExport, error) {
	header, body, err := parseHeader(text, "LOOT")
	if err != nil {
		return nil, err
	}
	export := &LootExport{Version: header.version, Recorder: header.recorder, StartedAt: header.at}
	parse := parseLootLine
	if header.version == formatV2 {
		parse = parseLootLineV2
	}
	entryIDs := map[string]bool{}
	for _, row := range body {
		line := parse(row.number, row.text)
		if line.Error == "" {
			if entryIDs[line.EntryID] {
				line.Error = "Eintrags-ID kommt doppelt vor"
			}
			entryIDs[line.EntryID] = true
		}
		export.Lines = append(export.Lines, line)
	}
	return export, nil
}

func parseLootLine(lineNumber int, raw string) LootLine {
	line := LootLine{LineNumber: lineNumber, Raw: raw}
	parts := strings.Split(raw, "|")
	if len(parts) != 6 {
		line.Error = "Zeile hat nicht sechs Felder (Addon aktualisieren?)"
		return line
	}
	if id, err := strconv.ParseInt(parts[0], 10, 64); err != nil || id <= 0 {
		line.Error = "Eintrags-ID ist keine positive Zahl"
		return line
	}
	line.EntryID = parts[0]
	lootedUnix, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		line.Error = "Zeitpunkt ist keine Zahl"
		return line
	}
	line.LootedAt = time.Unix(lootedUnix, 0).UTC()
	if parts[2] != "-" {
		if _, err := strconv.Atoi(parts[2]); err != nil {
			line.Error = "NPC-ID ist keine Zahl"
			return line
		}
		line.NPCID = parts[2]
	}
	if _, err := strconv.Atoi(parts[3]); err != nil || parts[3] == "" {
		line.Error = "Item-ID ist keine Zahl"
		return line
	}
	line.ItemID = parts[3]
	if parts[4] != "-" {
		line.RecipientName = strings.TrimSpace(parts[4])
	}
	switch state := LootState(parts[5]); {
	case parts[5] == "-" && line.RecipientName == "":
	case line.RecipientName != "" && (state == LootGiven || state == LootHeld || state == LootManual):
		line.State = state
	default:
		line.Error = "Status passt nicht zum Empfänger"
	}
	return line
}

func parseLootLineV2(lineNumber int, raw string) LootLine {
	line := LootLine{LineNumber: lineNumber, Raw: raw}
	parts := strings.Split(raw, ";")
	if len(parts) != 10 {
		line.Error = "Zeile hat nicht zehn Felder (Addon aktualisieren?)"
		return line
	}
	common := parseLootLine(lineNumber, strings.Join([]string{parts[0], parts[1], parts[2], parts[3], "-", "-"}, "|"))
	if common.Error != "" {
		line.Error = common.Error
		return line
	}
	line.EntryID, line.LootedAt, line.NPCID, line.ItemID = common.EntryID, common.LootedAt, common.NPCID, common.ItemID
	if parts[4] != "-" {
		line.RecipientName = strings.TrimSpace(parts[4])
	}
	switch state := LootState(parts[5]); state {
	case LootGiven, LootHeld, LootManual, LootParked, LootDeleted, LootDisenchanted, LootBank:
		line.State = state
	default:
		line.Error = "Unbekannter Status"
		return line
	}
	if line.RecipientName == "" && line.State != LootDeleted {
		line.Error = "Empfänger fehlt"
		return line
	}
	switch parts[7] {
	case "-":
	case SpecMain, SpecOff, SpecFocus, SpecFreeBoE:
		line.Spec = parts[7]
	default:
		line.Error = "Spezialisierung muss ms, os, fr, boe oder - sein"
		return line
	}
	highest := 100 + maxEnhancedPoints
	if line.Spec == SpecFocus {
		highest = focusRollHigh
	}
	if parts[6] != "-" {
		roll, err := strconv.Atoi(parts[6])
		if err != nil || roll < 1 || roll > highest {
			line.Error = fmt.Sprintf("Wurf ist keine Zahl von 1 bis %d", highest)
			return line
		}
		line.Roll = roll
	}
	if parts[8] != "-" {
		low, high, ok := parseRange(parts[8], highest)
		if !ok {
			line.Error = "Wurfbereich muss <von>-<bis> sein"
			return line
		}
		if line.Spec == SpecFocus && (low != focusRollLow || high != focusRollHigh) {
			line.Error = "Fokus-Wurf muss den Bereich 101-200 haben"
			return line
		}
		line.RollLow, line.RollHigh = low, high
	}
	if parts[9] != "-" {
		line.WinnerName = strings.TrimSpace(parts[9])
	}
	return line
}

func parseRange(value string, highest int) (int, int, bool) {
	lowText, highText, found := strings.Cut(value, "-")
	low, lowErr := strconv.Atoi(lowText)
	high, highErr := strconv.Atoi(highText)
	if !found || lowErr != nil || highErr != nil || low < 1 || high <= low || high > highest {
		return 0, 0, false
	}
	return low, high, true
}

// lineKeys gives every line a stable identity, used as the loot request ID so
// importing the same export again never creates a second award. The identity
// is the addon's entry ID within one recording, not the line text, so a drop
// whose recipient changed after a trade is still recognised. Unreadable lines
// fall back to their text, numbered by occurrence.
func lineKeys(raidID int64, export *LootExport) []string {
	seen := map[string]int{}
	keys := make([]string, len(export.Lines))
	for i, line := range export.Lines {
		identity := fmt.Sprintf("%d|%s|%d|entry:%s", raidID, export.Recorder, export.StartedAt.Unix(), line.EntryID)
		if line.Error != "" {
			identity = fmt.Sprintf("%d|%s|raw:%s", raidID, export.Recorder, line.Raw)
			seen[identity]++
			identity = fmt.Sprintf("%s|%d", identity, seen[identity])
		}
		sum := sha256.Sum256([]byte(identity))
		keys[i] = fmt.Sprintf("raidsync-%x", sum[:12])
	}
	return keys
}

// RosterExport is a parsed "who was in the raid" export from the addon.
type RosterExport struct {
	Recorder   string
	ExportedAt time.Time
	Members    []RosterMember
}

// RosterMember is one character the addon saw in the raid.
type RosterMember struct {
	LineNumber int
	Raw        string
	Name       string
	ClassToken string
	FirstSeen  time.Time
	Error      string
}

// ParseRosterExport reads RaidLedger's attendance export
//
//	RS2;ROSTER;<raidID>;<recorder>;<exportUnix>
//	<name>;<classToken or ->;<firstSeenUnix>
//
// and RaidSync's RS1 version, which uses "|" instead of ";". A broken header
// rejects the whole text; a broken member line is kept with Error set.
func ParseRosterExport(text string) (*RosterExport, error) {
	header, body, err := parseHeader(text, "ROSTER")
	if err != nil {
		return nil, err
	}
	export := &RosterExport{Recorder: header.recorder, ExportedAt: header.at}
	for _, row := range body {
		member := RosterMember{LineNumber: row.number, Raw: row.text}
		parts := strings.Split(row.text, header.separator())
		switch {
		case len(parts) != 3:
			member.Error = "Zeile hat nicht drei Felder"
		case strings.TrimSpace(parts[0]) == "":
			member.Error = "Name fehlt"
		default:
			seen, err := strconv.ParseInt(parts[2], 10, 64)
			if err != nil {
				member.Error = "Zeitpunkt ist keine Zahl"
				break
			}
			member.Name = strings.TrimSpace(parts[0])
			if parts[1] != "-" {
				member.ClassToken = parts[1]
			}
			member.FirstSeen = time.Unix(seen, 0).UTC()
		}
		export.Members = append(export.Members, member)
	}
	return export, nil
}

type exportHeader struct {
	version  string // RS1 ("|") or RS2 (";")
	raidID   int64
	recorder string
	at       time.Time
}

type bodyLine struct {
	number int
	text   string
}

func (h exportHeader) separator() string {
	if h.version == formatV2 {
		return ";"
	}
	return "|"
}

// parseHeader checks "RS1|<kind>|<raidID>|<recorder>|<unix>" or
// "RS2;<kind>;<raidID>;<recorder>;<unix>" (RS2 loot adds ";<exportUnix>") on
// the first non-empty line and returns the remaining non-empty lines with
// their numbers.
func parseHeader(text, kind string) (exportHeader, []bodyLine, error) {
	var lines []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		lines = append(lines, strings.TrimSpace(line))
	}
	headerIndex := -1
	for i, line := range lines {
		if line != "" {
			headerIndex = i
			break
		}
	}
	if headerIndex < 0 {
		return exportHeader{}, nil, fmt.Errorf("empty text: %w", ErrInvalidPayload)
	}
	header := strings.Split(lines[headerIndex], "|")
	version := formatVersion
	if strings.HasPrefix(lines[headerIndex], formatV2+";") {
		header = strings.Split(lines[headerIndex], ";")
		version = formatV2
	}
	if version == formatV2 && kind == "LOOT" {
		if len(header) == 6 {
			if _, err := strconv.ParseInt(header[5], 10, 64); err != nil {
				return exportHeader{}, nil, fmt.Errorf("export time %q: %w", header[5], ErrInvalidPayload)
			}
			header = header[:5]
		} else {
			header = nil
		}
	}
	if len(header) != 5 || header[0] != version || header[1] != kind {
		return exportHeader{}, nil, fmt.Errorf("header %q: %w", lines[headerIndex], ErrInvalidPayload)
	}
	raidID, err := strconv.ParseInt(header[2], 10, 64)
	if err != nil {
		return exportHeader{}, nil, fmt.Errorf("raid id %q: %w", header[2], ErrInvalidPayload)
	}
	unix, err := strconv.ParseInt(header[4], 10, 64)
	if err != nil {
		return exportHeader{}, nil, fmt.Errorf("time %q: %w", header[4], ErrInvalidPayload)
	}
	var body []bodyLine
	for i := headerIndex + 1; i < len(lines); i++ {
		if lines[i] != "" {
			body = append(body, bodyLine{number: i + 1, text: lines[i]})
		}
	}
	return exportHeader{version: version, raidID: raidID, recorder: header[3], at: time.Unix(unix, 0).UTC()}, body, nil
}

// Calendar answers written by RaidLedger, one per invite status of the WoW
// 3.3.5 game calendar (CalendarEventGetInvite). "tentative" only exists in
// later clients and is read for completeness.
const (
	CalendarInvited     = "invited"
	CalendarAccepted    = "accepted"
	CalendarDeclined    = "declined"
	CalendarConfirmed   = "confirmed"
	CalendarOut         = "out"
	CalendarStandby     = "standby"
	CalendarSignedUp    = "signedup"
	CalendarNotSignedUp = "notsignedup"
	CalendarTentative   = "tentative"
)

var calendarAnswers = map[string]bool{
	CalendarInvited: true, CalendarAccepted: true, CalendarDeclined: true, CalendarConfirmed: true, CalendarOut: true,
	CalendarStandby: true, CalendarSignedUp: true, CalendarNotSignedUp: true, CalendarTentative: true,
}

// CalendarExport is a parsed invite list of the raid's game calendar event.
type CalendarExport struct {
	RaidID     int64
	Recorder   string
	ExportedAt time.Time
	Invites    []CalendarInvite
}

// CalendarInvite is one character invited to the calendar event and its answer.
type CalendarInvite struct {
	LineNumber int
	Raw        string
	Name       string
	Answer     string
	Error      string
}

// ParseCalendarExport reads RaidLedger's calendar export
//
//	RS2;CAL;<raidID>;<recorder>;<exportUnix>
//	<name>;<invited|accepted|declined|confirmed|out|standby|signedup|notsignedup|tentative>
//
// A broken header rejects the whole text; a broken line is kept with Error set.
func ParseCalendarExport(text string) (*CalendarExport, error) {
	header, body, err := parseHeader(text, "CAL")
	if err != nil {
		return nil, err
	}
	if header.version != formatV2 {
		return nil, fmt.Errorf("calendar export needs %s: %w", formatV2, ErrInvalidPayload)
	}
	export := &CalendarExport{RaidID: header.raidID, Recorder: header.recorder, ExportedAt: header.at}
	seen := map[string]bool{}
	for _, row := range body {
		invite := CalendarInvite{LineNumber: row.number, Raw: row.text}
		parts := strings.Split(row.text, ";")
		switch {
		case len(parts) != 2:
			invite.Error = "Zeile hat nicht zwei Felder"
		case strings.TrimSpace(parts[0]) == "":
			invite.Error = "Name fehlt"
		case !calendarAnswers[parts[1]]:
			invite.Error = "Unbekannte Kalender-Antwort"
		case seen[toKey(strings.TrimSpace(parts[0]))]:
			invite.Error = "Charakter kommt doppelt vor"
		default:
			invite.Name, invite.Answer = strings.TrimSpace(parts[0]), parts[1]
			seen[toKey(invite.Name)] = true
		}
		export.Invites = append(export.Invites, invite)
	}
	return export, nil
}
