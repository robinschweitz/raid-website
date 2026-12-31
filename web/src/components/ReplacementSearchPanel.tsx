import { useCallback, useImperativeHandle, useRef, useState, type FormEvent, type Ref } from 'react'
import { api, ApiError } from '../api'
import { characterClassName } from '../characterTheme'
import { rosterGroup, rosterGroups } from '../raidRoster'
import type { Attendance, ReplacementCandidate, ReplacementRequest } from '../types'
import { useVisiblePolling } from '../visiblePolling'
import { ClassEmblem } from './ClassEmblem'
import { ErrorMessage } from './ErrorMessage'
import { ResponseCountdown } from './ResponseCountdown'

export interface ReplacementSearchControls {
  /** Opens the panel and searches a replacement for this roster row. */
  findFor: (row: Attendance) => void
}

interface Props {
  controls?: Ref<ReplacementSearchControls>
  raidID: number
  attendance: Attendance[]
  /** Players who declined this raid. */
  declined: ReadonlyMap<number, string>
  classSpecs: Record<string, string[]>
  playerName: (id: number) => string
  onRosterChanged: () => Promise<void>
}

const stageLabels: Record<number, string> = { 1: 'Klasse und Spec passen', 2: 'Gleiche Klasse', 3: 'Gleiche Rolle' }
const sourceLabels: Record<ReplacementCandidate['source'], string> = { BENCH: 'Ersatzbank', SIGNUP: 'Angemeldet', DIRECTORY: 'Spielerverzeichnis' }
const statusLabels: Record<ReplacementRequest['status'], string> = {
  PENDING: 'Wartet auf Antwort', LEAD_DECISION: 'Keine Antwort – bitte entscheiden', ASSIGNED: 'Angenommen',
  DECLINED: 'Abgelehnt', CANCELLED: 'Beendet', SUPERSEDED: 'Nächster Kandidat angefragt',
}
const answersShown = 5
const groupLabel = (row: Pick<Attendance, 'role' | 'class' | 'spec'>) => rosterGroups.find((group) => group.role === rosterGroup(row))?.label ?? ''
const isOpen = (request: ReplacementRequest) => request.status === 'PENDING' || request.status === 'LEAD_DECISION'
const effects = (list: string[]) => list.join(' · ') || 'keine'

// Finds a replacement for one roster seat and tracks the requests (FR-13.15 to FR-13.21).
export function ReplacementSearchPanel({ controls, raidID, attendance, declined, classSpecs, playerName, onRosterChanged }: Props) {
  const [isExpanded, setIsExpanded] = useState(false)
  const [targetID, setTargetID] = useState('')
  const [className, setClassName] = useState('')
  const [spec, setSpec] = useState('')
  const [minimumGearScore, setMinimumGearScore] = useState('')
  const [directoryQuery, setDirectoryQuery] = useState('')
  const [candidates, setCandidates] = useState<ReplacementCandidate[] | null>(null)
  const [requests, setRequests] = useState<ReplacementRequest[]>([])
  const [pending, setPending] = useState(false)
  const [error, setError] = useState('')
  const [message, setMessage] = useState('')
  const panel = useRef<HTMLDetailsElement>(null)
  const openRequestIDs = useRef(new Set<number>())

  const base = '/api/v1/raids/' + raidID + '/attendance/'
  const seats = attendance.filter((row) => !row.is_bench)
  const seat = seats.find((row) => String(row.id) === targetID)
  const seatRequest = requests.find((request) => isOpen(request) && request.target_attendance_id === seat?.id)

  const refreshRequests = useCallback(async () => {
    try {
      const rows = await api.get<ReplacementRequest[]>('/api/v1/raids/' + raidID + '/attendance/replacement-requests')
      const isSeatTaken = rows.some((request) => request.status === 'ASSIGNED' && openRequestIDs.current.has(request.id))
      openRequestIDs.current = new Set(rows.filter(isOpen).map((request) => request.id))
      setRequests(rows)
      if (isSeatTaken) await onRosterChanged()
    } catch {
      // A failed background check stays quiet; the next one follows shortly.
    }
  }, [raidID, onRosterChanged])
  useVisiblePolling(refreshRequests, 10000, isExpanded)

  const selectSeat = (id: string) => {
    const next = seats.find((row) => String(row.id) === id)
    setTargetID(id)
    setClassName(next?.class ?? '')
    setSpec(next?.spec ?? '')
    setCandidates(null)
    setError('')
    setMessage('')
  }

  const run = async (action: () => Promise<string>, fallback: string) => {
    if (pending) return
    setPending(true)
    setError('')
    setMessage('')
    try {
      setMessage(await action())
    } catch (err) {
      setError(err instanceof ApiError ? err.message : fallback)
    } finally {
      setPending(false)
    }
  }

  const loadCandidates = (target: Attendance, filter: { className: string; spec: string; minimumGearScore: string; directoryQuery: string }) =>
    run(async () => {
      const query = new URLSearchParams({ role: target.role, target_attendance_id: String(target.id) })
      if (filter.className) query.set('class', filter.className)
      if (filter.spec) query.set('spec', filter.spec)
      if (filter.minimumGearScore) query.set('min_gear_score', filter.minimumGearScore)
      if (filter.directoryQuery.trim()) query.set('q', filter.directoryQuery.trim())
      setCandidates(null)
      setCandidates(await api.get<ReplacementCandidate[]>(base + 'replacement-candidates?' + query.toString()))
      return ''
    }, 'Die Ersatzsuche ist fehlgeschlagen.')

  const search = (event: FormEvent) => {
    event.preventDefault()
    if (seat) void loadCandidates(seat, { className, spec, minimumGearScore, directoryQuery })
  }

  // One click from the roster or an unanswered request: old filters would hide candidates.
  const findFor = (row: Attendance) => {
    if (pending) return
    selectSeat(String(row.id))
    setMinimumGearScore('')
    setDirectoryQuery('')
    const show = () => panel.current?.scrollIntoView({ block: 'start' })
    if (panel.current) panel.current.open = true
    panel.current?.querySelector('summary')?.focus({ preventScroll: true })
    show()
    void loadCandidates(row, { className: row.class ?? '', spec: row.spec ?? '', minimumGearScore: '', directoryQuery: '' })
      // The results make the page longer, so only now the panel can reach the top.
      .then(() => requestAnimationFrame(show))
  }
  useImperativeHandle(controls, () => ({ findFor }))

  const candidateBody = (candidate: ReplacementCandidate) => ({
    candidate_player_id: candidate.player_id, candidate_character_id: candidate.character_id, spec: candidate.spec,
  })

  const invite = (candidate: ReplacementCandidate) => {
    if (!seat) return
    void run(async () => {
      if (seatRequest) await api.post(base + 'replacement-requests/' + seatRequest.id + '/decision', { action: 'NEXT', ...candidateBody(candidate) })
      else await api.post(base + 'replacement-requests', { target_attendance_id: seat.id, ...candidateBody(candidate) })
      setCandidates(null)
      await refreshRequests()
      return candidate.character_name + ' wurde angefragt und hat 15 Minuten Zeit für die Antwort.'
    }, 'Die Ersatzanfrage konnte nicht gesendet werden.')
  }

  const assign = (candidate: ReplacementCandidate) => {
    if (!seat || !window.confirm(`${candidate.character_name} direkt für ${seat.character_name ?? 'diesen Platz'} in die Aufstellung setzen?`)) return
    void run(async () => {
      await api.post(base + 'replacement-manual', { target_attendance_id: seat.id, ...candidateBody(candidate) })
      selectSeat('')
      await Promise.all([refreshRequests(), onRosterChanged()])
      return candidate.character_name + ' steht jetzt in der Aufstellung.'
    }, 'Die Übernahme ist fehlgeschlagen.')
  }

  const cancel = (request: ReplacementRequest) => void run(async () => {
    await api.post(base + 'replacement-requests/' + request.id + '/decision', { action: 'CANCEL' })
    await refreshRequests()
    return 'Die Ersatzanfrage ist beendet.'
  }, 'Die Ersatzanfrage konnte nicht beendet werden.')

  const shownRequests = [
    ...requests.filter(isOpen),
    ...requests.filter((request) => request.status === 'ASSIGNED' || request.status === 'DECLINED').slice(0, answersShown),
  ]

  return (
    <details ref={panel} className="subcard replacement-search" onToggle={(event) => setIsExpanded(event.currentTarget.open)}>
      <summary>Ersatz suchen</summary>
      <p className="muted">Wähle den Platz, der frei wird. Die Suche schlägt Spieler von der Ersatzbank und aus den Anmeldungen vor. Die Aufstellung ändert sich erst, wenn jemand annimmt.</p>
      <form className="replacement-filters" onSubmit={search}>
        <label className="replacement-seat">Frei werdender Platz
          <select value={targetID} disabled={pending} onChange={(event) => selectSeat(event.target.value)} required>
            <option value="">Platz wählen</option>
            {seats.map((row) => <option key={row.id} value={row.id}>{row.character_name || '#' + row.character_id} · {groupLabel(row)} · {playerName(row.player_id)}{declined.has(row.player_id) ? ' · hat abgesagt' : ''}</option>)}
          </select>
        </label>
        <label>Wunschklasse
          <select value={className} disabled={pending || !seat} onChange={(event) => { setClassName(event.target.value); setSpec('') }}>
            <option value="">Alle Klassen</option>
            {Object.keys(classSpecs).sort((a, b) => a.localeCompare(b, 'de')).map((value) => <option key={value} value={value}>{value}</option>)}
          </select>
        </label>
        <label>Wunsch-Spec
          <select value={spec} disabled={pending || !seat || !className} onChange={(event) => setSpec(event.target.value)}>
            <option value="">Alle Specs</option>
            {(classSpecs[className] ?? []).map((value) => <option key={value} value={value}>{value}</option>)}
          </select>
        </label>
        <label>Gearscore mindestens
          <input type="number" min="0" max="10000" disabled={pending} value={minimumGearScore} onChange={(event) => setMinimumGearScore(event.target.value)} placeholder="Keine Vorgabe" />
        </label>
        <label>Auch im Spielerverzeichnis suchen
          <input value={directoryQuery} disabled={pending} minLength={2} onChange={(event) => setDirectoryQuery(event.target.value)} placeholder="Spieler oder Charakter" />
        </label>
        <button className="primary-action" type="submit" disabled={pending || !seat}>{pending ? 'Bitte warten…' : 'Ersatz suchen'}</button>
      </form>
      {seat && !declined.has(seat.player_id) && <p className="field-hint">{playerName(seat.player_id)} hat nicht abgesagt. Die Anmeldung bleibt auch nach einem Wechsel offen.</p>}
      {error && <ErrorMessage>{error}</ErrorMessage>}
      {message && <p className="success-message" role="status"><span>{message}</span><button type="button" onClick={() => setMessage('')}>Schließen</button></p>}
      {seatRequest?.status === 'PENDING' && <p className="field-hint">Für diesen Platz wartet schon eine Anfrage auf Antwort. Weitere Anfragen sind danach möglich.</p>}
      {candidates?.length === 0 && <p className="muted" role="status">Niemand gefunden. Lockere die Vorgaben oder suche im Spielerverzeichnis.</p>}
      {!!candidates?.length && <ul className="replacement-list" aria-label="Ersatzkandidaten">
        {candidates.map((candidate) => (
          <li className="replacement-row" key={candidate.character_id + ':' + candidate.spec}>
            <ClassEmblem characterClass={candidate.class} />
            <div>
              <span className="replacement-name">
                <strong className={'character-name ' + characterClassName(candidate.class)}>{candidate.character_name}</strong>
                <span className={candidate.stage === 1 ? 'badge ok' : 'badge'}>{stageLabels[candidate.stage]}</span>
                <span className="badge">{sourceLabels[candidate.source]}</span>
                {candidate.is_guest && <span className="badge">Gast</span>}
              </span>
              <p>{candidate.spec} · {groupLabel(candidate)} · {playerName(candidate.player_id)} · {candidate.gear_score == null ? 'GS unbekannt' : 'GS ' + candidate.gear_score}</p>
              {candidate.warnings.map((warning) => <p className="replacement-warning" key={warning}>{warning}</p>)}
              <p className="muted">Einsätze in den letzten 10 vergleichbaren Raids: {candidate.recent_attendance_count}{candidate.last_played_at ? ', zuletzt am ' + new Date(candidate.last_played_at).toLocaleDateString('de-DE') : ''}</p>
              <p className="muted">Neu für den Raid: {effects([...candidate.new_buffs, ...candidate.new_debuffs])}</p>
              <details className="replacement-effects"><summary>Mögliche Raid-Effekte</summary><p className="muted">Buffs: {effects(candidate.buffs)}</p><p className="muted">Debuffs: {effects(candidate.debuffs)}</p></details>
            </div>
            <div className="replacement-actions">
              {candidate.can_request
                ? <button type="button" disabled={pending || seatRequest?.status === 'PENDING'} onClick={() => invite(candidate)}>Anfragen</button>
                : <button type="button" disabled={pending || seatRequest?.status === 'PENDING'} onClick={() => assign(candidate)}>Direkt übernehmen</button>}
            </div>
          </li>
        ))}
      </ul>}
      {shownRequests.length > 0 && <section aria-label="Ersatzanfragen">
        <h3>Ersatzanfragen</h3>
        <ul className="replacement-list">
          {shownRequests.map((request) => (
            <li className="replacement-row" key={request.id}>
              <div>
                <strong>{request.candidate_character_name} für {request.target_character_name}</strong>
                <p className="muted">{playerName(request.candidate_player_id)} · {request.candidate_spec}</p>
                <span className={request.status === 'ASSIGNED' ? 'badge ok' : request.status === 'DECLINED' ? 'badge bad' : request.status === 'LEAD_DECISION' ? 'badge warn' : 'badge info'}>{statusLabels[request.status]}</span>
                {request.status === 'PENDING' && <ResponseCountdown expiresAt={request.expires_at} />}
              </div>
              {request.status === 'LEAD_DECISION' && <div className="replacement-actions">
                <button type="button" disabled={pending} onClick={() => { const row = seats.find((entry) => entry.id === request.target_attendance_id); if (row) findFor(row) }}>Anderen Ersatz suchen</button>
                <button type="button" disabled={pending} onClick={() => cancel(request)}>Anfrage beenden</button>
              </div>}
            </li>
          ))}
        </ul>
      </section>}
    </details>
  )
}
