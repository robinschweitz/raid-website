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

const initialRoster: Attendance[] = [
  { id: 1, raid_id: raidID, player_id: 10, character_id: 100, character_name: 'Mira', class: 'Priester', spec: 'Disziplin', role: 'HEAL', is_substitute: false, is_bench: false, late_join: false, early_leave: false, notes: '', created_at: nowISO(), updated_at: nowISO() },
  { id: 2, raid_id: raidID, player_id: 11, character_id: 101, character_name: 'Thorgar', class: 'Krieger', spec: 'Schutz', role: 'TANK', is_substitute: false, is_bench: false, late_join: false, early_leave: false, notes: '', created_at: nowISO(), updated_at: nowISO() },
  { id: 3, raid_id: raidID, player_id: 12, character_id: 102, character_name: 'Kharon', class: 'Todesritter', spec: 'Blut', role: 'TANK', is_substitute: false, is_bench: false, late_join: false, early_leave: false, notes: '', created_at: nowISO(), updated_at: nowISO() },
  { id: 4, raid_id: raidID, player_id: 13, character_id: 103, character_name: 'Aurelia', class: 'Paladin', spec: 'Heilig', role: 'HEAL', is_substitute: false, is_bench: false, late_join: false, early_leave: false, notes: '', created_at: nowISO(), updated_at: nowISO() },
  { id: 5, raid_id: raidID, player_id: 14, character_id: 104, character_name: 'Saphira', class: 'Schamane', spec: 'Wiederherstellung', role: 'HEAL', is_substitute: false, is_bench: true, late_join: false, early_leave: false, notes: 'Kann bei Bedarf einspringen', created_at: nowISO(), updated_at: nowISO() },
  { id: 6, raid_id: raidID, player_id: 15, character_id: 105, character_name: 'Veyra', class: 'Magier', spec: 'Feuer', role: 'DD', is_substitute: false, is_bench: false, late_join: false, early_leave: false, notes: '', created_at: nowISO(), updated_at: nowISO() },
  { id: 7, raid_id: raidID, player_id: 16, character_id: 106, character_name: 'Rokhan', class: 'Schamane', spec: 'Verstärkung', role: 'DD', is_substitute: false, is_bench: false, late_join: false, early_leave: false, notes: '', created_at: nowISO(), updated_at: nowISO() },
  { id: 8, raid_id: raidID, player_id: 17, character_id: 107, character_name: 'Elowen', class: 'Druide', spec: 'Gleichgewicht', role: 'DD', is_substitute: false, is_bench: false, late_join: false, early_leave: false, notes: '', created_at: nowISO(), updated_at: nowISO() },
]

const directoryCandidates: ReplacementCandidate[] = [
  { player_id: 18, character_id: 108, character_name: 'Thalia', class: 'Druide', spec: 'Wiederherstellung', role: 'HEAL', source: 'DIRECTORY', stage: 2, score: 88, gear_score: 6050, tentative: false, is_guest: false, can_request: false, recent_attendance_count: 7, last_played_at: '2026-11-28T19:00:00Z', buffs: ['Mal der Wildnis', 'Rüstung des Rudels'], debuffs: ['Feenfeuer'], new_buffs: ['Mal der Wildnis'], new_debuffs: [], coverage_score: 72, reasons: ['Klasse und Rolle passen', 'Manuelle Übernahme ohne Website-Login'], warnings: [], target_player_declined: false },
  { player_id: 19, character_id: 109, character_name: 'Nerissa', class: 'Priester', spec: 'Heilig', role: 'HEAL', source: 'DIRECTORY', stage: 1, score: 96, gear_score: null, tentative: false, is_guest: true, can_request: false, recent_attendance_count: 4, last_played_at: '2026-10-12T19:00:00Z', buffs: ['Göttlicher Willen'], debuffs: ['Elend'], new_buffs: [], new_debuffs: ['Elend'], coverage_score: 62, reasons: ['Spezialisierung passt exakt', 'Kein Gearscore hinterlegt'], warnings: ['Kein aktiver Website-Login'], target_player_declined: false },
]

const candidates: ReplacementCandidate[] = [
  { player_id: 14, character_id: 104, character_name: 'Saphira', class: 'Schamane', spec: 'Wiederherstellung', role: 'HEAL', source: 'BENCH', stage: 2, score: 92, gear_score: 6250, tentative: false, is_guest: false, can_request: true, recent_attendance_count: 8, last_played_at: '2026-12-13T19:00:00Z', buffs: ['Totem des Ingrimms', 'Kampfrausch', 'Manaquelle'], debuffs: ['Fluch der Erschöpfung'], new_buffs: ['Kampfrausch'], new_debuffs: [], coverage_score: 94, reasons: ['Rolle passt', 'Bereits auf der Ersatzbank', '8 Einsätze in vergleichbaren Raids'], warnings: [], target_player_declined: false },
  { player_id: 20, character_id: 110, character_name: 'Arathi', class: 'Druide', spec: 'Wiederherstellung', role: 'HEAL', source: 'SIGNUP', stage: 2, score: 91, gear_score: 6120, tentative: false, is_guest: false, can_request: true, recent_attendance_count: 6, last_played_at: '2026-12-06T19:00:00Z', buffs: ['Mal der Wildnis', 'Rüstung des Rudels'], debuffs: ['Feenfeuer'], new_buffs: ['Mal der Wildnis'], new_debuffs: ['Feenfeuer'], coverage_score: 80, reasons: ['Rolle passt', '6 Einsätze in vergleichbaren Raids'], warnings: [], target_player_declined: false },
  { player_id: 21, character_id: 111, character_name: 'Kallista', class: 'Priester', spec: 'Disziplin', role: 'HEAL', source: 'SIGNUP', stage: 1, score: 100, gear_score: 5980, tentative: false, is_guest: true, can_request: true, recent_attendance_count: 5, last_played_at: '2026-12-06T19:00:00Z', buffs: ['Göttlicher Willen'], debuffs: ['Elend'], new_buffs: [], new_debuffs: ['Elend'], coverage_score: 67, reasons: ['Spezialisierung passt exakt', 'Gast mit aktivem Website-Login kann online antworten'], warnings: [], target_player_declined: false },
  { player_id: 22, character_id: 112, character_name: 'Bromm', class: 'Todesritter', spec: 'Blut', role: 'TANK', source: 'BENCH', stage: 1, score: 100, gear_score: 6400, tentative: false, is_guest: false, can_request: true, recent_attendance_count: 9, last_played_at: '2026-12-13T19:00:00Z', buffs: ['Horn des Winters'], debuffs: ['Frostfieber'], new_buffs: [], new_debuffs: [], coverage_score: 76, reasons: ['Todesritter-Tank passt zur Position'], warnings: [], target_player_declined: false },
  { player_id: 23, character_id: 113, character_name: 'Mordred', class: 'Krieger', spec: 'Furor', role: 'DD', source: 'SIGNUP', stage: 3, score: 75, gear_score: 5850, tentative: true, is_guest: false, can_request: true, recent_attendance_count: 3, last_played_at: '2026-11-30T19:00:00Z', buffs: ['Schlachtruf'], debuffs: ['Rüstung zerreißen'], new_buffs: [], new_debuffs: [], coverage_score: 48, reasons: ['Rollenpassende Alternative', 'Noch unsicher gemeldet'], warnings: ['Spieler ist als unsicher gemeldet'], target_player_declined: false },
  ...directoryCandidates,
]

let roster: Attendance[] = []
let requests: DemoReplacementRequest[] = []
let nextRequestID = 1
let actorPlayerID = 14
let simulateBenchLoot = false

export function isReplacementDemoPath(): boolean {
  return typeof window !== 'undefined' && window.location.hash.startsWith('#/ersatzgrill-demo')
}

export function resetReplacementDemo(): void {
  roster = initialRoster.map((row) => ({ ...row }))
  requests = []
  nextRequestID = 1
  actorPlayerID = 14
  simulateBenchLoot = false
}

export function setReplacementDemoActor(playerID: number): void {
  actorPlayerID = playerID
}

export function getReplacementDemoRoster(): Attendance[] {
  return roster.map((row) => ({ ...row }))
}

export function setReplacementDemoLootBlock(blocked: boolean): void {
  simulateBenchLoot = blocked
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
    if (visibleRequests().some((row) => row.target_attendance_id === target.id && ['PENDING', 'LEAD_DECISION'].includes(row.status))) {
      throw new Error('Für diesen Platz gibt es bereits eine offene Anfrage.')
    }
    const created = makeRequest(target, candidate)
    requests.push(created)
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
      return { ...existing } as T
    }
    if (action === 'NEXT') {
      const candidate = candidateFor(Number(input.candidate_player_id), Number(input.candidate_character_id))
      const target = roster.find((row) => row.id === existing.target_attendance_id)
      if (!candidate || !target || !candidate.can_request) throw new Error('Dieser Demo-Kandidat kann nicht angefragt werden.')
      existing.status = 'SUPERSEDED'
      const created = makeRequest(target, candidate)
      requests.push(created)
      return { ...created } as T
    }
  }

  if (method === 'POST' && /^\/api\/v1\/raids\/\d+\/attendance\/replacement-manual$/.test(path)) {
    const target = roster.find((row) => row.id === Number(input.target_attendance_id))
    const candidate = candidateFor(Number(input.candidate_player_id), Number(input.candidate_character_id))
    const liveRequest = visibleRequests().find((request) => request.target_attendance_id === target?.id && request.status === 'PENDING')
    if (!target || !candidate || candidate.can_request) throw new Error('Für diese manuelle Demo-Übernahme ist ein Kandidat ohne Login erforderlich.')
    if (liveRequest) throw new Error('Eine laufende 15-Minuten-Anfrage darf nicht durch eine manuelle Übernahme umgangen werden.')
    const expiredRequest = requests.find((request) => request.target_attendance_id === target.id && request.status === 'PENDING' && Date.parse(request.expires_at) <= Date.now())
    if (expiredRequest) expiredRequest.status = 'CANCELLED'
    assignCandidate({ ...makeRequest(target, candidate) }, candidate)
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
    return { ...existing } as T
  }

  if (method === 'POST' && path === '/api/v1/demo/expire') {
    const pending = requests.find((row) => row.status === 'PENDING')
    if (pending) pending.expires_at = new Date(Date.now() - 1000).toISOString()
    return { ok: true } as T
  }
  if (method === 'POST' && path === '/api/v1/demo/loot-block') {
    simulateBenchLoot = input.blocked === true
    return { ok: true } as T
  }
  throw new Error('Dieser Aufruf ist in der Ersatzgrill-Demo nicht verfügbar.')
}
