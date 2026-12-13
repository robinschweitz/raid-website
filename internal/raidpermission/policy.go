// Package raidpermission resolves the raid staff rights described in FR-1.11–13.
package raidpermission

import "raid-website/internal/validation"

// Actions is a set of individually assignable raid staff actions (FR-1.15).
// The first four bits are the former task groups; each still names the one
// action it kept, and migration 093 expanded stored groups into Group* sets.
type Actions uint32

const (
	Roster Actions = 1 << iota
	AbsenceNotes
	LootEP
	Planning
	RevokeAbsence
	SignupAvailability
	AcceptSignup
	AddAttendance
	EditAttendance
	RemoveAttendance
	QuickAdd
	AssignTask
	PreviewRoster
	ImportRoster
	EditLoot
	WithdrawLoot
	AddKill
	EditKill
	RemoveKill
	AddUnclaimed
	RemoveUnclaimed
	PreviewLoot
	ImportLoot
	ReadWishlist
	CancelRaid
	ReopenRaid
	PreviewArchive
	ArchiveRaid
	ReadTemplate
	WriteTemplate
	SetLeaders
	All = (SetLeaders << 1) - 1
)

// The former task groups, as the actions whose routes each of them guarded
// before ADR 125. Migration 093 uses the same values.
const (
	GroupRoster = Roster | RevokeAbsence | SignupAvailability | AcceptSignup | AddAttendance |
		EditAttendance | RemoveAttendance | QuickAdd | AssignTask | PreviewRoster | ImportRoster
	GroupAbsenceNotes = AbsenceNotes
	GroupLootEP       = LootEP | EditLoot | WithdrawLoot | AddKill | EditKill | RemoveKill |
		AddUnclaimed | RemoveUnclaimed | PreviewLoot | ImportLoot | ReadWishlist
	GroupPlanning = Planning | CancelRaid | ReopenRaid | PreviewArchive | ArchiveRaid |
		ReadTemplate | WriteTemplate | SetLeaders
)

// Policy is an admin-configured ceiling. AssignedOnly uses the leaders of the
// individual raid, which already includes the inherited leaders on creation.
type Policy struct {
	Allowed      Actions `json:"allowed"`
	AssignedOnly bool    `json:"assigned_only"`
}

type Effective struct {
	Allowed Actions `json:"allowed"`
	Source  string  `json:"source"`
}

// Base returns the rights before any one-occurrence substitution is considered.
// A nil policy denotes an existing account without an admin restriction.
func Base(role validation.Role, policy *Policy, leadsOccurrence bool) Effective {
	switch role {
	case validation.RoleAdmin:
		return Effective{All, "admin"}
	case validation.RoleRaidleader, validation.RoleRaidassistent:
		if policy == nil {
			return Effective{All, "role"}
		}
		if policy.AssignedOnly && !leadsOccurrence {
			return Effective{0, "outside_scope"}
		}
		if policy.Allowed & ^All != 0 {
			return Effective{0, "invalid_policy"}
		}
		return Effective{policy.Allowed, "policy"}
	default:
		return Effective{0, "role"}
	}
}

// CanDelegate checks the grantor's authority for one occurrence, independent of
// recipient eligibility. Being named in the roster alone is not sufficient.
func CanDelegate(role validation.Role, leadsOccurrence bool, base Effective, requested Actions) bool {
	return role == validation.RoleRaidleader && leadsOccurrence && requested != 0 && requested & ^All == 0 && requested & ^base.Allowed == 0
}
