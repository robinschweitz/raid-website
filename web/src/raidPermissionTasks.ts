// Individually assignable raid staff actions (FR-1.15, ADR 130), grouped under
// the former task groups. The bits match internal/raidpermission/policy.go.
export type PermissionAction = readonly [bit: number, label: string]
export type PermissionGroup = { label: string; mask: number; actions: readonly PermissionAction[] }

const bit = (n: number) => 2 ** n

export const actionBits = {
  addAttendance: bit(7),
  previewRoster: bit(12),
  // Applying calendar answers also sets and removes absences (FR-20.18).
  importCalendar: bit(0) + bit(4) + bit(13),
} as const

function group(label: string, actions: readonly PermissionAction[]): PermissionGroup {
  return { label, actions, mask: actions.reduce((mask, [value]) => mask + value, 0) }
}

export const groups: readonly PermissionGroup[] = [
  group('Anmeldungen und Aufstellung', [
    [bit(0), 'Absagen für andere eintragen'], [bit(4), 'Absagen für andere zurücknehmen'],
    [bit(5), 'Anmeldung öffnen oder schließen'], [bit(6), 'Anmeldungen annehmen'],
    [bit(7), 'Aufstellung ergänzen'], [bit(8), 'Aufstellung bearbeiten'], [bit(9), 'Aus der Aufstellung entfernen'],
    [bit(10), 'Charakter schnell anlegen'], [bit(11), 'Shadowmourne-Aufgabe vergeben'],
    [bit(12), 'Addon-Aufstellung prüfen'], [bit(13), 'Addon-Aufstellung übernehmen'],
  ]),
  group('Private Absagenotizen', [[bit(1), 'Absagenotizen lesen']]),
  group('Loot und EP', [
    [bit(2), 'Loot vergeben'], [bit(14), 'Loot bearbeiten'], [bit(15), 'Loot zurückziehen'],
    [bit(16), 'Boss-Kill eintragen'], [bit(17), 'Boss-Kill ändern'], [bit(18), 'Boss-Kill entfernen'],
    [bit(19), 'Unverteilten Loot eintragen'], [bit(20), 'Unverteilten Loot entfernen'],
    [bit(21), 'Addon-Loot prüfen'], [bit(22), 'Addon-Loot übernehmen'], [bit(23), 'Wunschlisten im Raid lesen'],
  ]),
  group('Planung und Abschluss', [
    [bit(3), 'Raid bearbeiten und Serie planen'], [bit(24), 'Raid absagen'], [bit(25), 'Raidabsage zurücknehmen'],
    [bit(26), 'Archiv-Vorschau ansehen'], [bit(27), 'Raid archivieren'],
    [bit(28), 'Gesuchtext lesen'], [bit(29), 'Gesuchtext speichern'], [bit(30), 'Raidleitung festlegen'],
  ]),
]

export const allActions = groups.reduce((mask, g) => mask + g.mask, 0)

export const has = (bits: number, value: number) => Math.floor(bits / value) % 2 === 1
export const withBit = (bits: number, value: number, on: boolean) => has(bits, value) === on ? bits : on ? bits + value : bits - value
export const count = (bits: number, g: PermissionGroup) => g.actions.filter(([value]) => has(bits, value)).length

// A short summary per group, so tables stay readable with many actions.
export function summary(bits: number, g: PermissionGroup) {
  const n = count(bits, g)
  return n === g.actions.length ? 'Alle' : n === 0 ? 'Keine' : `${n} von ${g.actions.length}`
}

export function describe(bits: number) {
  const parts = groups.filter(g => count(bits, g) > 0).map(g => `${g.label} (${summary(bits, g)})`)
  return parts.join(', ') || 'Keine'
}
