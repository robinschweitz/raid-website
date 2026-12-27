import type { Attendance, AttendanceRole, ReplacementCandidate } from './types'

export interface DemoReplacementRequest {
  id: number
  raid_id: number
  target_attendance_id: number
  target_player_id: number
  target_character_id: number
  candidate_player_id: number
  candidate_character_id: number
  candidate_spec: string
  candidate_role: AttendanceRole
  status: 'PENDING' | 'ASSIGNED' | 'DECLINED' | 'LEAD_DECISION' | 'CANCELLED' | 'SUPERSEDED'
  requested_at: string
  expires_at: string
  responded_at: string | null
  decision_by_player_id: number | null
  decision_note: string
  target_player_name: string
  target_character_name: string
  candidate_player_name: string
  candidate_character_name: string
}

const raidID = 9001
const nowISO = () => new Date().toISOString()
const expiry = () => new Date(Date.now() + 15 * 60_000).toISOString()

export type DemoComposition = 'standard' | 'fourHealMelee' | 'fourHealRanged'
export const demoCompositions: { value: DemoComposition; label: string; summary: string }[] = [
  { value: 'standard', label: 'Standard · 2 Tanks / 5 Heiler / 8 MDD / 10 RDD', summary: '2 Tanks · 5 Heiler · 8 MDD · 10 RDD' },
  { value: 'fourHealMelee', label: '4 Heiler / 9 MDD / 10 RDD', summary: '2 Tanks · 4 Heiler · 9 MDD · 10 RDD' },
  { value: 'fourHealRanged', label: '4 Heiler / 8 MDD / 11 RDD', summary: '2 Tanks · 4 Heiler · 8 MDD · 11 RDD' },
]

const makeAttendance = (
  id: number, player_id: number, character_id: number, character_name: string,
  characterClass: string, spec: string, role: AttendanceRole, is_bench = false,
): Attendance => {
  const stamp = nowISO()
  return {
    id, raid_id: raidID, player_id, character_id, character_name,
    class: characterClass, spec, role, is_substitute: false, is_bench,
    late_join: false, early_leave: false, notes: is_bench ? 'Kann bei Bedarf einspringen' : '',
    created_at: stamp, updated_at: stamp,
  }
}

const initialRoster: Attendance[] = [
  // Tanks (2)
  makeAttendance(1, 10, 100, 'Mira', 'Priester', 'Disziplin', 'HEAL'),
  makeAttendance(2, 11, 101, 'Thorgar', 'Krieger', 'Schutz (Tank)', 'TANK'),
  makeAttendance(3, 12, 102, 'Kharon', 'Todesritter', 'Blut (Tank)', 'TANK'),
  // Heiler (5)
  makeAttendance(4, 13, 103, 'Aurelia', 'Paladin', 'Heilig', 'HEAL'),
  makeAttendance(5, 31, 114, 'Selene', 'Priester', 'Heilig', 'HEAL'),
  makeAttendance(6, 32, 115, 'Liora', 'Druide', 'Wiederherstellung (Baum)', 'HEAL'),
  makeAttendance(7, 33, 116, 'Brannor', 'Schamane', 'Wiederherstellung', 'HEAL'),
  // MDD (8)
  makeAttendance(8, 15, 105, 'Veyra', 'Magier', 'Feuer', 'DD'), // switched to RDD below; kept early ID for fixtures
  makeAttendance(9, 16, 106, 'Rokhan', 'Schamane', 'Verstärkung', 'DD'),
  makeAttendance(10, 17, 107, 'Elowen', 'Druide', 'Gleichgewicht (Eule)', 'DD'),
  makeAttendance(11, 34, 117, 'Drax', 'Schurke', 'Kampf', 'DD'),
  makeAttendance(12, 35, 118, 'Grimjaw', 'Krieger', 'Furor', 'DD'),
  makeAttendance(13, 38, 121, 'Torven', 'Todesritter', 'Unheilig', 'DD'),
  makeAttendance(14, 39, 122, 'Fenrir', 'Krieger', 'Waffen', 'DD'),
  makeAttendance(15, 41, 124, 'Zarek', 'Schurke', 'Meucheln', 'DD'),
  // RDD (10)
  makeAttendance(16, 36, 119, 'Kael', 'Hexer', 'Zerstörung', 'DD'),
  makeAttendance(17, 37, 120, 'Nym', 'Jäger', 'Treffsicherheit', 'DD'),
  makeAttendance(18, 40, 123, 'Ilyra', 'Magier', 'Frost', 'DD'),
  makeAttendance(19, 42, 125, 'Brynja', 'Schamane', 'Elementar', 'DD'),
  makeAttendance(20, 43, 126, 'Malrik', 'Hexer', 'Gebrechen', 'DD'),
  makeAttendance(21, 44, 127, 'Elandra', 'Jäger', 'Überleben', 'DD'),
  makeAttendance(22, 45, 128, 'Gromm', 'Krieger', 'Furor', 'DD'), // MDD; see reassignment below
  makeAttendance(23, 46, 129, 'Seris', 'Priester', 'Schatten', 'DD'),
  makeAttendance(24, 47, 130, 'Valen', 'Paladin', 'Vergeltung', 'DD'), // MDD
  makeAttendance(25, 48, 131, 'Orin', 'Schamane', 'Elementar', 'DD'),
  // Ersatzbank (5)
  makeAttendance(26, 14, 104, 'Saphira', 'Schamane', 'Wiederherstellung', 'HEAL', true),
  makeAttendance(27, 22, 112, 'Bromm', 'Todesritter', 'Blut (Tank)', 'TANK', true),
  makeAttendance(28, 23, 113, 'Mordred', 'Krieger', 'Furor', 'DD', true),
  makeAttendance(29, 20, 110, 'Arathi', 'Druide', 'Wiederherstellung (Baum)', 'HEAL', true),
  makeAttendance(30, 21, 111, 'Kallista', 'Magier', 'Feuer', 'DD', true),
]

function damageGroup(characterClass: string, spec: string): 'MDD' | 'RDD' | null {
  const cls = characterClass.trim().toLocaleLowerCase('de')
  const value = spec.trim().toLocaleLowerCase('de')
  if (['todesritter', 'krieger', 'paladin', 'schurke'].includes(cls)) return 'MDD'
  if (['jäger', 'magier', 'hexer', 'priester'].includes(cls)) return 'RDD'
  if (cls === 'druide') return value.startsWith('wilder kampf') ? 'MDD' : value.startsWith('gleichgewicht') ? 'RDD' : null
  if (cls === 'schamane') return value === 'verstärkung' ? 'MDD' : value === 'elementar' ? 'RDD' : null
  return null
}

function rosterForComposition(composition: DemoComposition): Attendance[] {
  const rows = initialRoster.map((row) => ({ ...row }))
  if (composition === 'fourHealMelee') {
    const healer = rows.find((row) => row.player_id === 33)
    const melee = rows.find((row) => row.player_id === 23)
    if (healer) healer.is_bench = true
    if (melee) melee.is_bench = false
  } else if (composition === 'fourHealRanged') {
    const healer = rows.find((row) => row.player_id === 33)
    const ranged = rows.find((row) => row.player_id === 21)
    if (healer) healer.is_bench = true
    if (ranged) ranged.is_bench = false
  }
  return rows
}

const directoryCandidates: ReplacementCandidate[] = [
  { player_id: 18, character_id: 108, character_name: 'Thalia', class: 'Druide', spec: 'Wiederherstellung (Baum)', role: 'HEAL', source: 'DIRECTORY', stage: 2, score: 88, gear_score: 6050, tentative: false, is_guest: false, can_request: false, recent_attendance_count: 7, last_played_at: '2026-11-28T19:00:00Z', buffs: ['Mal der Wildnis', 'Rüstung des Rudels'], debuffs: ['Feenfeuer'], new_buffs: ['Mal der Wildnis'], new_debuffs: [], coverage_score: 72, reasons: ['Klasse und Rolle passen', 'Manuelle Übernahme ohne Website-Login'], warnings: [], target_player_declined: false },
  { player_id: 19, character_id: 109, character_name: 'Nerissa', class: 'Priester', spec: 'Heilig', role: 'HEAL', source: 'DIRECTORY', stage: 1, score: 96, gear_score: null, tentative: false, is_guest: true, can_request: false, recent_attendance_count: 4, last_played_at: '2026-10-12T19:00:00Z', buffs: ['Göttlicher Wille'], debuffs: ['Elend'], new_buffs: [], new_debuffs: ['Elend'], coverage_score: 62, reasons: ['Spezialisierung passt exakt', 'Kein Gearscore hinterlegt'], warnings: ['Kein aktiver Website-Login'], target_player_declined: false },
  { player_id: 49, character_id: 132, character_name: 'Riona', class: 'Jäger', spec: 'Treffsicherheit', role: 'DD', source: 'DIRECTORY', stage: 3, score: 60, gear_score: 6020, tentative: false, is_guest: false, can_request: false, recent_attendance_count: 2, last_played_at: '2026-11-07T19:00:00Z', buffs: ['Aura des Volltreffers'], debuffs: ['Jägermal'], new_buffs: ['Aura des Volltreffers'], new_debuffs: ['Jägermal'], coverage_score: 45, reasons: ['Rollenpassende Alternative'], warnings: ['Kein aktiver Website-Login'], target_player_declined: false },
  { player_id: 50, character_id: 133, character_name: 'Kargan', class: 'Krieger', spec: 'Furor', role: 'DD', source: 'DIRECTORY', stage: 3, score: 60, gear_score: 5990, tentative: false, is_guest: false, can_request: false, recent_attendance_count: 1, last_played_at: '2026-10-31T19:00:00Z', buffs: ['Schlachtruf'], debuffs: ['Rüstung zerreißen'], new_buffs: [], new_debuffs: [], coverage_score: 30, reasons: ['Rollenpassende Alternative'], warnings: ['Kein aktiver Website-Login'], target_player_declined: false },
]

const candidates: ReplacementCandidate[] = [
  { player_id: 14, character_id: 104, character_name: 'Saphira', class: 'Schamane', spec: 'Wiederherstellung', role: 'HEAL', source: 'BENCH', stage: 2, score: 92, gear_score: 6250, tentative: false, is_guest: false, can_request: true, recent_attendance_count: 8, last_played_at: '2026-12-13T19:00:00Z', buffs: ['Totem des Ingrimms', 'Kampfrausch', 'Manaquelle'], debuffs: ['Fluch der Erschöpfung'], new_buffs: ['Kampfrausch'], new_debuffs: [], coverage_score: 94, reasons: ['Rolle passt', 'Bereits auf der Ersatzbank', '8 Einsätze in vergleichbaren Raids'], warnings: [], target_player_declined: false },
  { player_id: 20, character_id: 110, character_name: 'Arathi', class: 'Druide', spec: 'Wiederherstellung (Baum)', role: 'HEAL', source: 'BENCH', stage: 2, score: 91, gear_score: 6120, tentative: false, is_guest: false, can_request: true, recent_attendance_count: 6, last_played_at: '2026-12-06T19:00:00Z', buffs: ['Mal der Wildnis', 'Rüstung des Rudels'], debuffs: ['Feenfeuer'], new_buffs: ['Mal der Wildnis'], new_debuffs: ['Feenfeuer'], coverage_score: 80, reasons: ['Rolle passt', '6 Einsätze in vergleichbaren Raids'], warnings: [], target_player_declined: false },
  { player_id: 21, character_id: 111, character_name: 'Kallista', class: 'Magier', spec: 'Feuer', role: 'DD', source: 'BENCH', stage: 1, score: 100, gear_score: 5980, tentative: false, is_guest: true, can_request: true, recent_attendance_count: 5, last_played_at: '2026-12-06T19:00:00Z', buffs: ['Arkane Brillanz'], debuffs: [], new_buffs: ['Arkane Brillanz'], new_debuffs: [], coverage_score: 67, reasons: ['Spezialisierung passt exakt', 'Gast mit aktivem Website-Login kann online antworten'], warnings: [], target_player_declined: false },
  { player_id: 22, character_id: 112, character_name: 'Bromm', class: 'Todesritter', spec: 'Blut (Tank)', role: 'TANK', source: 'BENCH', stage: 1, score: 100, gear_score: 6400, tentative: false, is_guest: false, can_request: true, recent_attendance_count: 9, last_played_at: '2026-12-13T19:00:00Z', buffs: ['Horn des Winters'], debuffs: ['Frostfieber'], new_buffs: [], new_debuffs: [], coverage_score: 76, reasons: ['Todesritter-Tank passt zur Position'], warnings: [], target_player_declined: false },
  { player_id: 23, character_id: 113, character_name: 'Mordred', class: 'Krieger', spec: 'Furor', role: 'DD', source: 'BENCH', stage: 3, score: 75, gear_score: 5850, tentative: true, is_guest: false, can_request: true, recent_attendance_count: 3, last_played_at: '2026-11-30T19:00:00Z', buffs: ['Schlachtruf'], debuffs: ['Rüstung zerreißen'], new_buffs: [], new_debuffs: [], coverage_score: 48, reasons: ['Rollenpassende Alternative', 'Noch unsicher gemeldet'], warnings: ['Spieler ist als unsicher gemeldet'], target_player_declined: false },
  ...directoryCandidates,
]

let roster: Attendance[] = []
let requests: DemoReplacementRequest[] = []
let nextRequestID = 1
let actorPlayerID = 21
let simulateBenchLoot = false
let currentComposition: DemoComposition = 'standard'
let focusedCandidatePlayerID = 21
const DEMO_STORAGE_KEY = 'ersatzgrill-demo-shared-v1'

interface StoredDemoState {
  version: 1
  roster: Attendance[]
  requests: DemoReplacementRequest[]
  nextRequestID: number
  simulateBenchLoot: boolean
  currentComposition: DemoComposition
  focusedCandidatePlayerID: number
}
function loadSharedState(): boolean {
  if (typeof window === 'undefined') return false
  try {
    const raw = window.localStorage.getItem(DEMO_STORAGE_KEY)
    if (!raw) return false
    const saved = JSON.parse(raw) as StoredDemoState
    if (saved.version !== 1 || !Array.isArray(saved.roster) || !Array.isArray(saved.requests)) return false
    roster = saved.roster
    requests = saved.requests
    nextRequestID = Math.max(1, Number(saved.nextRequestID) || 1)
    simulateBenchLoot = saved.simulateBenchLoot === true
    currentComposition = demoCompositions.some((item) => item.value === saved.currentComposition) ? saved.currentComposition : 'standard'
    focusedCandidatePlayerID = Number(saved.focusedCandidatePlayerID) || 21
    return true
  } catch { return false }
}
function persistSharedState(): void {
  if (typeof window === 'undefined') return
  const saved: StoredDemoState = { version: 1, roster, requests, nextRequestID, simulateBenchLoot, currentComposition, focusedCandidatePlayerID }
  try { window.localStorage.setItem(DEMO_STORAGE_KEY, JSON.stringify(saved)) } catch { /* Keep this tab usable when storage is disabled. */ }
}
function syncSharedState(): void { loadSharedState() }

export function isReplacementDemoPath(): boolean {
  return typeof window !== 'undefined' && window.location.hash.startsWith('#/ersatzgrill-demo')
}

export function resetReplacementDemo(force = false): void {
  if (!force && loadSharedState()) return
  currentComposition = 'standard'
  roster = rosterForComposition(currentComposition)
  requests = []
  nextRequestID = 1
  actorPlayerID = 21
  focusedCandidatePlayerID = 21
  simulateBenchLoot = false
  persistSharedState()
}

export function setReplacementDemoActor(playerID: number): void {
  actorPlayerID = playerID
}

export function getReplacementDemoComposition(): DemoComposition {
  syncSharedState()
  return currentComposition
}
export function getReplacementDemoFocusedPlayerID(): number {
  syncSharedState()
  return focusedCandidatePlayerID
}

export function setReplacementDemoComposition(value: DemoComposition): void {
  syncSharedState()
  if (!demoCompositions.some((item) => item.value === value)) throw new Error('Unbekannte ICC25-Aufstellung.')
  currentComposition = value
  roster = rosterForComposition(value)
  requests = []
  nextRequestID = 1
  persistSharedState()
}

export function getReplacementDemoRoster(): Attendance[] {
  syncSharedState()
  return roster.map((row) => ({ ...row }))
}

export function setReplacementDemoLootBlock(blocked: boolean): void {
  syncSharedState()
  simulateBenchLoot = blocked
  persistSharedState()
}

function visibleRequests(): DemoReplacementRequest[] {
  const now = Date.now()
  return requests.map((request) => request.status === 'PENDING' && Date.parse(request.expires_at) <= now
    ? { ...request, status: 'LEAD_DECISION' }
    : { ...request })
}

function candidateFor(playerID: number, characterID?: number): ReplacementCandidate | undefined {
  return candidates.find((candidate) => candidate.player_id === playerID && (characterID == null || candidate.character_id === characterID))
}

function requestByID(id: number): DemoReplacementRequest | undefined {
  return requests.find((request) => request.id === id)
}

function assignCandidate(request: DemoReplacementRequest, candidate: ReplacementCandidate): void {
  const target = roster.find((row) => row.id === request.target_attendance_id)
  if (!target) throw new Error('Der ausgewählte Raidplatz existiert nicht mehr.')
  if (candidate.role !== target.role || (target.role === 'DD' && damageGroup(candidate.class, candidate.spec) !== damageGroup(target.class ?? '', target.spec ?? ''))) {
    throw new Error('Der Ersatz muss dieselbe Rolle und bei DDs dieselbe MDD-/RDD-Gruppe haben.')
  }
  if (roster.some((row) => !row.is_bench && row.player_id === candidate.player_id)) {
    throw new Error('Der ausgewählte Kandidat belegt bereits einen anderen Raidplatz.')
  }
  if (simulateBenchLoot && candidate.source === 'BENCH') {
    throw new Error('Ersatzbank kann nicht entfernt werden: Der Charakter hat noch nicht zurückgenommenen Loot.')
  }
  roster = roster.filter((row) => !(row.player_id === candidate.player_id && row.is_bench))
  roster = roster.map((row) => row.id !== target.id ? row : {
    ...row,
    player_id: candidate.player_id,
    character_id: candidate.character_id,
    character_name: candidate.character_name,
    class: candidate.class,
    spec: candidate.spec,
    role: candidate.role,
    is_bench: false,
    notes: '',
    updated_at: nowISO(),
  })
}

function makeRequest(target: Attendance, candidate: ReplacementCandidate): DemoReplacementRequest {
  const playerNames: Record<number, string> = { 10: 'Mira', 14: 'Saphira', 20: 'Arathi', 21: 'Kallista', 22: 'Bromm', 23: 'Mordred', 18: 'Thalia', 19: 'Nerissa' }
  return {
    id: nextRequestID++, raid_id: raidID, target_attendance_id: target.id,
    target_player_id: target.player_id, target_character_id: target.character_id,
    candidate_player_id: candidate.player_id, candidate_character_id: candidate.character_id,
    candidate_spec: candidate.spec, candidate_role: candidate.role,
    status: 'PENDING', requested_at: nowISO(), expires_at: expiry(), responded_at: null,
    decision_by_player_id: null, decision_note: '',
    target_player_name: target.character_name ?? playerNames[target.player_id] ?? 'Spieler',
    target_character_name: target.character_name ?? 'Raidplatz',
    candidate_player_name: playerNames[candidate.player_id] ?? candidate.character_name,
    candidate_character_name: candidate.character_name,
  }
}

export function handleReplacementDemoRequest<T>(method: string, path: string, body?: unknown): T {
  syncSharedState()
  const input = (body ?? {}) as Record<string, unknown>
  const candidatePath = path.match(/^\/api\/v1\/raids\/(\d+)\/attendance\/replacement-candidates(?:\?(.*))?$/)
  if (method === 'GET' && candidatePath) {
    const query = new URLSearchParams(candidatePath[2] ?? '')
    const targetID = Number(query.get('target_attendance_id') || 0)
    const target = roster.find((row) => row.id === targetID)
    const role = (query.get('role') || target?.role || 'HEAL') as AttendanceRole
    const className = query.get('class') || ''
    const spec = query.get('spec') || ''
    const minGearScore = query.has('min_gear_score') ? Number(query.get('min_gear_score')) : null
    const includeDirectory = query.get('include_directory') === 'true'
    const directoryQuery = (query.get('q') || '').toLocaleLowerCase('de')
    const declined = new Set<number>()
    const sourceRows = includeDirectory ? candidates : candidates.filter((row) => row.source !== 'DIRECTORY')
    const result = sourceRows.filter((candidate) => {
      if (candidate.role !== role || candidate.player_id === target?.player_id || declined.has(candidate.player_id)) return false
      if (roster.some((row) => !row.is_bench && row.player_id === candidate.player_id)) return false
      if (target?.role === 'DD' && damageGroup(candidate.class, candidate.spec) !== damageGroup(target.class ?? '', target.spec ?? '')) return false
      if (className && candidate.class !== className) return false
      if (spec && candidate.spec !== spec) return false
      if (minGearScore != null && (candidate.gear_score == null || candidate.gear_score < minGearScore)) return false
      if (includeDirectory && candidate.source === 'DIRECTORY' && directoryQuery && !(candidate.character_name.toLocaleLowerCase('de').includes(directoryQuery))) return false
      if (includeDirectory && candidate.source === 'DIRECTORY' && !directoryQuery) return false
      return true
    })
    return result.map((candidate) => ({ ...candidate })) as T
  }

  if (method === 'GET' && /^\/api\/v1\/raids\/\d+\/attendance\/replacement-requests$/.test(path)) {
    return visibleRequests() as T
  }
  if (method === 'POST' && /^\/api\/v1\/raids\/\d+\/attendance\/replacement-requests$/.test(path)) {
    const target = roster.find((row) => row.id === Number(input.target_attendance_id))
    const candidate = candidateFor(Number(input.candidate_player_id), Number(input.candidate_character_id))
    if (!target || !candidate || !candidate.can_request) throw new Error('Diese Demo-Anfrage ist nicht möglich.')
    if (candidate.role !== target.role || (target.role === 'DD' && damageGroup(candidate.class, candidate.spec) !== damageGroup(target.class ?? '', target.spec ?? ''))) throw new Error('Der Kandidat muss zur Rolle und MDD/RDD-Gruppe des ausgewählten Platzes passen.')
    if (roster.some((row) => !row.is_bench && row.player_id === candidate.player_id)) throw new Error('Dieser Spieler belegt bereits einen anderen Raidplatz.')
    if (visibleRequests().some((row) => row.target_attendance_id === target.id && ['PENDING', 'LEAD_DECISION'].includes(row.status))) {
      throw new Error('Für diesen Platz gibt es bereits eine offene Anfrage.')
    }
    const created = makeRequest(target, candidate)
    requests.push(created)
    focusedCandidatePlayerID = candidate.player_id
    persistSharedState()
    return { ...created } as T
  }

  const decisionPath = path.match(/^\/api\/v1\/raids\/\d+\/attendance\/replacement-requests\/(\d+)\/decision$/)
  if (method === 'POST' && decisionPath) {
    const existing = requestByID(Number(decisionPath[1]))
    if (!existing) throw new Error('Ersatzanfrage nicht gefunden.')
    const action = String(input.action ?? '')
    if (action === 'CANCEL') {
      existing.status = 'CANCELLED'
      existing.decision_by_player_id = 10
      existing.decision_note = 'Durch Demo-Raidleitung beendet'
      persistSharedState()
      return { ...existing } as T
    }
    if (action === 'NEXT') {
      const candidate = candidateFor(Number(input.candidate_player_id), Number(input.candidate_character_id))
      const target = roster.find((row) => row.id === existing.target_attendance_id)
      if (!candidate || !target || !candidate.can_request) throw new Error('Dieser Demo-Kandidat kann nicht angefragt werden.')
      if (candidate.role !== target.role || (target.role === 'DD' && damageGroup(candidate.class, candidate.spec) !== damageGroup(target.class ?? '', target.spec ?? ''))) throw new Error('Der nächste Kandidat muss zur Rolle und MDD/RDD-Gruppe passen.')
      if (roster.some((row) => !row.is_bench && row.player_id === candidate.player_id)) throw new Error('Dieser Spieler belegt bereits einen anderen Raidplatz.')
      existing.status = 'SUPERSEDED'
      const created = makeRequest(target, candidate)
      requests.push(created)
      focusedCandidatePlayerID = candidate.player_id
      persistSharedState()
      return { ...created } as T
    }
  }

  if (method === 'POST' && /^\/api\/v1\/raids\/\d+\/attendance\/replacement-manual$/.test(path)) {
    const target = roster.find((row) => row.id === Number(input.target_attendance_id))
    const candidate = candidateFor(Number(input.candidate_player_id), Number(input.candidate_character_id))
    const liveRequest = visibleRequests().find((request) => request.target_attendance_id === target?.id && request.status === 'PENDING')
    if (!target || !candidate || candidate.can_request) throw new Error('Für diese manuelle Demo-Übernahme ist ein Kandidat ohne Login erforderlich.')
    if (candidate.role !== target.role || (target.role === 'DD' && damageGroup(candidate.class, candidate.spec) !== damageGroup(target.class ?? '', target.spec ?? ''))) throw new Error('Der manuelle Kandidat muss zur Rolle und MDD/RDD-Gruppe passen.')
    if (liveRequest) throw new Error('Eine laufende 15-Minuten-Anfrage darf nicht durch eine manuelle Übernahme umgangen werden.')
    const expiredRequest = requests.find((request) => request.target_attendance_id === target.id && request.status === 'PENDING' && Date.parse(request.expires_at) <= Date.now())
    if (expiredRequest) expiredRequest.status = 'CANCELLED'
    assignCandidate({ ...makeRequest(target, candidate) }, candidate)
    persistSharedState()
    return { ...target } as T
  }

  if (method === 'GET' && path === '/api/v1/replacement-requests/mine') {
    return visibleRequests().filter((request) => request.candidate_player_id === actorPlayerID && request.status === 'PENDING') as T
  }
  const responsePath = path.match(/^\/api\/v1\/replacement-requests\/(\d+)\/respond$/)
  if (method === 'POST' && responsePath) {
    const existing = requestByID(Number(responsePath[1]))
    if (!existing || existing.candidate_player_id !== actorPlayerID || existing.status !== 'PENDING') throw new Error('Diese Anfrage ist nicht mehr offen.')
    if (input.action === 'ACCEPT') {
      const candidate = candidateFor(existing.candidate_player_id, existing.candidate_character_id)
      if (!candidate) throw new Error('Demo-Kandidat nicht gefunden.')
      assignCandidate(existing, candidate)
      existing.status = 'ASSIGNED'
    } else {
      existing.status = 'DECLINED'
    }
    existing.responded_at = nowISO()
    persistSharedState()
    return { ...existing } as T
  }

  if (method === 'POST' && path === '/api/v1/demo/expire') {
    const pending = requests.find((row) => row.status === 'PENDING')
    if (pending) pending.expires_at = new Date(Date.now() - 1000).toISOString()
    persistSharedState()
    return { ok: true } as T
  }
  if (method === 'POST' && path === '/api/v1/demo/loot-block') {
    simulateBenchLoot = input.blocked === true
    persistSharedState()
    return { ok: true } as T
  }
  throw new Error('Dieser Aufruf ist in der Ersatzgrill-Demo nicht verfügbar.')
}
