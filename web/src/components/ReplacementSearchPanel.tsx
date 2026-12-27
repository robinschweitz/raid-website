import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react'
import { api, ApiError } from '../api'
import { isReplacementDemoPath } from '../replacementDemoApi'
import { rosterGroup } from '../raidRoster'
import { ClassEmblem } from './ClassEmblem'
import { ErrorMessage } from './ErrorMessage'
import type { Attendance, AttendanceRole, ReplacementCandidate } from '../types'

interface Props {
  raidID: number
  attendance: Attendance[]
  classSpecs: Record<string, string[]>
  playerName: (id: number) => string
  canDecide: boolean
}

interface ReplacementRequest {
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
}

const stageLabels: Record<number, string> = {
  1: 'Perfekter Treffer',
  2: 'Gleichwertige Alternative',
  3: 'Rollenpassende Alternative',
}
const statusLabels: Record<ReplacementRequest['status'], string> = {
  PENDING: 'Antwort ausstehend',
  ASSIGNED: 'Platz übernommen',
  DECLINED: 'Abgelehnt',
  LEAD_DECISION: 'Raidlead entscheidet',
  CANCELLED: 'Beendet',
  SUPERSEDED: 'Nächster Kandidat',
}
const roleLabel = (role: AttendanceRole) => role === 'TANK' ? 'Tank' : role === 'HEAL' ? 'Heiler' : 'DD'
const damageGroupLabel = (row: Pick<Attendance, 'role' | 'class' | 'spec'>) => rosterGroup(row) === 'MELEE' ? 'MDD' : rosterGroup(row) === 'RANGED' ? 'RDD' : 'DD-Spezialisierung unklar'
const countdown = (value: string, now: number) => {
  const ms = Math.max(0, Date.parse(value) - now)
  return String(Math.floor(ms / 60000)) + ':' + String(Math.floor((ms % 60000) / 1000)).padStart(2, '0')
}

export function ReplacementSearchPanel({ raidID, attendance, classSpecs, playerName, canDecide }: Props) {
  const seats = useMemo(() => attendance.filter((row) => !row.is_bench), [attendance])
  const [role, setRole] = useState<AttendanceRole>('HEAL')
  const [targetID, setTargetID] = useState('')
  const [className, setClassName] = useState('')
  const [spec, setSpec] = useState('')
  const [minimumGearScore, setMinimumGearScore] = useState('')
  const [manualSearch, setManualSearch] = useState(false)
  const [directoryQuery, setDirectoryQuery] = useState('')
  const [candidates, setCandidates] = useState<ReplacementCandidate[]>([])
  const [searched, setSearched] = useState(false)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [message, setMessage] = useState('')
  const [requests, setRequests] = useState<ReplacementRequest[]>([])
  const [requestsLoading, setRequestsLoading] = useState(false)
  const [now, setNow] = useState(Date.now())
  const [resolvingRequestID, setResolvingRequestID] = useState<number | null>(null)

  useEffect(() => {
    if (!targetID && seats.length > 0) {
      setTargetID(String(seats[0].id))
      setRole(seats[0].role)
      setClassName(seats[0].class ?? '')
      setSpec(seats[0].spec ?? '')
    }
  }, [seats, targetID])

  const selectedSeat = seats.find((row) => String(row.id) === targetID)

  const refreshRequests = useCallback(async () => {
    setRequestsLoading(true)
    try {
      const result = await api.get<ReplacementRequest[]>('/api/v1/raids/' + raidID + '/attendance/replacement-requests')
      setRequests(result)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Ersatzanfragen konnten nicht geladen werden.')
    } finally {
      setRequestsLoading(false)
    }
  }, [raidID])

  useEffect(() => {
    void refreshRequests()
    const refresh = window.setInterval(() => {
      void refreshRequests()
      setNow(Date.now())
    }, 10000)
    const clock = window.setInterval(() => setNow(Date.now()), 1000)
    return () => {
      window.clearInterval(refresh)
      window.clearInterval(clock)
    }
  }, [refreshRequests])

  const search = async (event: FormEvent) => {
    event.preventDefault()
    if (loading) return
    if (manualSearch && directoryQuery.trim().length < 2) {
      setError('Für die manuelle Suche bitte mindestens zwei Zeichen eingeben.')
      return
    }
    setLoading(true)
    setError('')
    setMessage('')
    const query = new URLSearchParams({ role })
    if (selectedSeat) query.set('target_attendance_id', String(selectedSeat.id))
    if (className) query.set('class', className)
    if (spec) query.set('spec', spec)
    if (minimumGearScore !== '') query.set('min_gear_score', minimumGearScore)
    if (manualSearch) {
      query.set('include_directory', 'true')
      query.set('q', directoryQuery.trim())
    }
    try {
      const result = await api.get<ReplacementCandidate[]>('/api/v1/raids/' + raidID + '/attendance/replacement-candidates?' + query.toString())
      setCandidates(result)
      setSearched(true)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Ersatzsuche fehlgeschlagen.')
      setCandidates([])
      setSearched(true)
    } finally {
      setLoading(false)
    }
  }

  const createRequest = async (candidate: ReplacementCandidate) => {
    if (!selectedSeat || !candidate.can_request || loading) return
    setLoading(true)
    setError('')
    setMessage('')
    try {
      await api.post<ReplacementRequest>('/api/v1/raids/' + raidID + '/attendance/replacement-requests', {
        target_attendance_id: selectedSeat.id,
        candidate_player_id: candidate.player_id,
        candidate_character_id: candidate.character_id,
        spec: candidate.spec,
      })
      setMessage('Ersatzanfrage an ' + candidate.character_name + ' gesendet. Die Antwortfrist beträgt 15 Minuten.')
      await refreshRequests()
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Ersatzanfrage konnte nicht gesendet werden.')
    } finally {
      setLoading(false)
    }
  }

  const manualAssign = async (candidate: ReplacementCandidate) => {
    if (!selectedSeat || !canDecide || loading) return
    const confirmed = window.confirm('Diesen Kandidaten ohne Website-Login direkt auf den ausgewählten Raidplatz setzen? Die Anmeldung des bisherigen Spielers bleibt offen; der Raidplatz wird protokolliert.')
    if (!confirmed) return
    setLoading(true)
    setError('')
    setMessage('')
    try {
      await api.post<Attendance>('/api/v1/raids/' + raidID + '/attendance/replacement-manual', {
        target_attendance_id: selectedSeat.id,
        candidate_player_id: candidate.player_id,
        candidate_character_id: candidate.character_id,
        spec: candidate.spec,
      })
      setMessage(candidate.character_name + ' wurde manuell in die Aufstellung übernommen.')
      setCandidates([])
      setSearched(false)
      setResolvingRequestID(null)
      await refreshRequests()
      if (!isReplacementDemoPath()) window.location.reload()
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Manuelle Übernahme fehlgeschlagen.')
    } finally {
      setLoading(false)
    }
  }

  const resolveRequest = async (request: ReplacementRequest, action: 'CANCEL' | 'NEXT', candidate?: ReplacementCandidate) => {
    setLoading(true)
    setError('')
    try {
      await api.post<ReplacementRequest>('/api/v1/raids/' + raidID + '/attendance/replacement-requests/' + request.id + '/decision', {
        action,
        candidate_player_id: candidate?.player_id ?? 0,
        candidate_character_id: candidate?.character_id ?? 0,
        spec: candidate?.spec ?? '',
      })
      setResolvingRequestID(null)
      setMessage(action === 'CANCEL' ? 'Ersatzanfrage durch die Raidleitung beendet.' : 'Neue Anfrage an ' + candidate?.character_name + ' gesendet.')
      await refreshRequests()
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Raidlead-Entscheidung fehlgeschlagen.')
    } finally {
      setLoading(false)
    }
  }

  return (
    <details className="replacement-search">
      <summary>
        <span><strong>Intelligente Ersatzsuche</strong><small>Passende Spieler, Aufstellung und Ersatzanfragen</small></span>
        <span className="badge">15-Minuten-Anfrage</span>
      </summary>
      <div className="replacement-search-body">
        <p className="muted">Die Suche bewertet Rolle, Klasse und Spec, Ergänzungen bei Buffs und Debuffs sowie Einsätze in den letzten zehn vergleichbaren Raids. Vorschläge bleiben unverbindlich, bis ein Spieler die Anfrage annimmt.</p>
        <form className="replacement-search-filters" onSubmit={search}>
          <label>Zu ersetzender Raidplatz
            <select value={targetID} onChange={(event) => {
              const next = seats.find((row) => String(row.id) === event.target.value)
              setTargetID(event.target.value)
              setCandidates([])
              setSearched(false)
              // Changing the target seat abandons any pending NEXT-candidate selection.
              setResolvingRequestID(null)
              if (next) {
                setRole(next.role)
                setClassName(next.class ?? '')
                setSpec(next.spec ?? '')
              }
            }}>
              <option value="">Raidplatz wählen</option>
              {seats.map((row) => <option key={row.id} value={row.id}>{row.character_name || '#' + row.character_id} · {roleLabel(row.role)}{row.role === 'DD' ? ' · ' + damageGroupLabel(row) : ''} · {playerName(row.player_id)}</option>)}
            </select>
          </label>
          <label>Gesuchte Rolle
            <select value={role} disabled={!!selectedSeat} onChange={(event) => setRole(event.target.value as AttendanceRole)}>
              <option value="TANK">Tank</option>
              <option value="HEAL">Heiler</option>
              <option value="DD">DD</option>
            </select>
          </label>
          {selectedSeat?.role === 'DD' && <p className="field-hint">Dieser Platz ist {damageGroupLabel(selectedSeat)}. Es werden nur Kandidaten derselben DD-Gruppe vorgeschlagen.</p>}
          <label>Wunschklasse
            <select value={className} onChange={(event) => { setClassName(event.target.value); setSpec('') }}>
              <option value="">Alle passenden Klassen</option>
              {Object.keys(classSpecs).sort((a, b) => a.localeCompare(b, 'de')).map((value) => <option key={value} value={value}>{value}</option>)}
            </select>
          </label>
          <label>Wunsch-Spezialisierung
            <select value={spec} disabled={!className} onChange={(event) => setSpec(event.target.value)}>
              <option value="">Alle Specs der Klasse</option>
              {(classSpecs[className] ?? []).map((value) => <option key={value} value={value}>{value}</option>)}
            </select>
          </label>
          <label>Gearscore mindestens (optional)
            <input type="number" min="0" max="10000" inputMode="numeric" value={minimumGearScore} onChange={(event) => setMinimumGearScore(event.target.value)} placeholder="Keine Vorgabe" />
          </label>
          <label className="replacement-check">
            <input type="checkbox" checked={manualSearch} onChange={(event) => setManualSearch(event.target.checked)} />
            Auch Spielerverzeichnis und Gäste durchsuchen
          </label>
          {manualSearch && <label>Spieler oder Charakter suchen
            <input value={directoryQuery} onChange={(event) => setDirectoryQuery(event.target.value)} minLength={2} placeholder="Mindestens zwei Zeichen" />
          </label>}
          <button className="primary-action" type="submit" disabled={loading || (manualSearch && directoryQuery.trim().length < 2)}>
            {loading ? 'Suche läuft…' : 'Ersatzkandidaten suchen'}
          </button>
        </form>
        {error && <ErrorMessage>{error}</ErrorMessage>}
        {message && <p className="success-message" role="status">{message}</p>}
        {resolvingRequestID != null && <p className="replacement-search-note">Wähle unten den nächsten Kandidaten für Anfrage #{resolvingRequestID}. Mit dessen Auswahl wird die nächste 15-Minuten-Frist gestartet.</p>}
        {searched && !error && candidates.length === 0 && <p className="replacement-search-empty" role="status">Keine passenden Kandidaten gefunden. Prüfe Rolle, Klasse oder die manuelle Suche.</p>}
        {candidates.length > 0 && (
          <div className="replacement-candidate-list" aria-live="polite">
            <div className="section-heading">
              <h3>{candidates.length} Kandidaten gefunden</h3>
              <span className="muted">Eignung · Abdeckung · Fairness</span>
            </div>
            {candidates.map((candidate) => (
              <article className="replacement-candidate" key={candidate.character_id + ':' + candidate.spec}>
                <span className="setup-sigil"><ClassEmblem characterClass={candidate.class} /></span>
                <div className="replacement-candidate-main">
                  <div className="replacement-candidate-heading">
                    <strong>{candidate.character_name}</strong>
                    <span className="badge info">{stageLabels[candidate.stage] ?? 'Alternative'}</span>
                    <span className="badge">{candidate.source === 'BENCH' ? 'Ersatzbank' : candidate.source === 'SIGNUP' ? 'Angemeldet' : 'Manuelle Suche'}</span>
                    {candidate.is_guest && <span className="badge">Gast</span>}
                  </div>
                  <span className="replacement-candidate-meta">{candidate.spec} · {candidate.class} · {playerName(candidate.player_id)}</span>
                  <span className="replacement-candidate-meta">{roleLabel(candidate.role)}{candidate.role === 'DD' ? ' · ' + damageGroupLabel(candidate) : ''} · {candidate.gear_score == null ? 'GS unbekannt' : 'GS ' + candidate.gear_score}</span>
                  <span className="replacement-candidate-meta">Einsätze in den letzten zehn vergleichbaren Raids: {candidate.recent_attendance_count} · {candidate.last_played_at ? 'Zuletzt ' + new Date(candidate.last_played_at).toLocaleDateString('de-DE') : 'Historisch noch nicht eingesetzt'}</span>
                  <p className="replacement-candidate-reasons">{candidate.reasons.join(' · ')}</p>
                  {!candidate.target_player_declined && <p className="field-hint">Der bisherige Spieler hat nicht abgesagt. Seine Anmeldung bleibt offen.</p>}
                  <div className="replacement-effect-groups">
                    <span><strong>Buffs:</strong> {candidate.buffs.length ? candidate.buffs.join(' · ') : 'keine erfasst'}</span>
                    <span><strong>Debuffs:</strong> {candidate.debuffs.length ? candidate.debuffs.join(' · ') : 'keine erfasst'}</span>
                    <span><strong>Neu für den Raid:</strong> {candidate.new_buffs.concat(candidate.new_debuffs).length ? candidate.new_buffs.concat(candidate.new_debuffs).join(' · ') : 'keine zusätzlichen Effekte'}</span>
                  </div>
                  {candidate.warnings.length > 0 && <ul className="replacement-candidate-warnings">{candidate.warnings.map((warning) => <li key={warning}>{warning}</li>)}</ul>}
                  <div className="replacement-candidate-actions">
                    {candidate.can_request && resolvingRequestID != null && canDecide
                      ? <button type="button" className="primary-action" disabled={loading} onClick={() => {
                          const request = requests.find((entry) => entry.id === resolvingRequestID)
                          if (request) void resolveRequest(request, 'NEXT', candidate)
                        }}>Als nächsten Kandidaten anfragen</button>
                      : candidate.can_request
                        ? <button type="button" className="primary-action" disabled={loading || !selectedSeat} onClick={() => void createRequest(candidate)}>Ersatz anfragen</button>
                        : canDecide && selectedSeat
                          ? <button type="button" className="primary-action" disabled={loading} onClick={() => void manualAssign(candidate)}>Manuell übernehmen</button>
                          : <span className="field-hint">Nur durch den Raidlead manuell übernehmbar; keine direkte Spieleranfrage möglich.</span>}
                  </div>
                </div>
              </article>
            ))}
          </div>
        )}
        <section className="replacement-requests" aria-label="Ersatzanfragen">
          <div className="section-heading">
            <h3>Aktive Ersatzanfragen</h3>
            <span className="muted">{requestsLoading ? 'Aktualisiere…' : requests.filter((request) => ['PENDING', 'LEAD_DECISION'].includes(request.status)).length + ' offen'}</span>
          </div>
          {requests.filter((request) => ['PENDING', 'LEAD_DECISION'].includes(request.status)).length === 0 && <p className="muted">Keine offenen Ersatzanfragen.</p>}
          {requests.filter((request) => ['PENDING', 'LEAD_DECISION'].includes(request.status)).map((request) => (
            <article className="replacement-request-row" key={request.id}>
              <div>
                <strong>Platz von {playerName(request.target_player_id)}</strong>
                <p className="replacement-candidate-meta">Angefragt: {playerName(request.candidate_player_id)} · {request.candidate_spec}</p>
                <span className="badge">{statusLabels[request.status]}</span>
                {request.status === 'PENDING' && <span className="replacement-request-countdown">Restzeit: {countdown(request.expires_at, now)}</span>}
              </div>
              {request.status === 'LEAD_DECISION' && canDecide && <div className="replacement-candidate-actions">
                <button type="button" onClick={() => {
                  const seat = seats.find((row) => row.id === request.target_attendance_id)
                  if (!seat) {
                    setError('Der Zielplatz dieser Anfrage ist nicht mehr in der Aufstellung vorhanden.')
                    setResolvingRequestID(null)
                    return
                  }
                  setError('')
                  setTargetID(String(seat.id))
                  setRole(seat.role)
                  setClassName(seat.class ?? '')
                  setSpec(seat.spec ?? '')
                  setCandidates([])
                  setSearched(false)
                  // Keep this request ID through the candidate search so NEXT updates
                  // the expired request instead of creating a second request for the seat.
                  setResolvingRequestID(request.id)
                }}>Nächsten Kandidaten wählen</button>
                <button type="button" className="danger-action" disabled={loading} onClick={() => void resolveRequest(request, 'CANCEL')}>Anfrage beenden</button>
              </div>}
            </article>
          ))}
        </section>
        <p className="replacement-search-footnote">Die Antwort muss innerhalb von 15 Minuten erfolgen. Läuft die Frist ab, entscheidet die Raidleitung über den nächsten Kandidaten oder beendet die Anfrage. Ein angenommener Ersatz übernimmt den gewählten Platz atomar; die Historie bleibt im Änderungsprotokoll nachvollziehbar.</p>
      </div>
    </details>
  )
}
