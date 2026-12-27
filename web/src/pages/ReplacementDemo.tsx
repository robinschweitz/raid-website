import { useCallback, useEffect, useState } from 'react'
import { api } from '../api'
import { Link } from '../router'
import { RaidBanner } from '../components/RaidBanner'
import { RaidRosterBoard } from '../components/RaidRosterBoard'
import { ReplacementSearchPanel } from '../components/ReplacementSearchPanel'
import { ErrorMessage } from '../components/ErrorMessage'
import type { Attendance, AttendanceRole } from '../types'
import {
  getReplacementDemoRoster,
  resetReplacementDemo,
  setReplacementDemoActor,
  setReplacementDemoLootBlock,
  type DemoReplacementRequest,
} from '../replacementDemoApi'

const classSpecs: Record<string, string[]> = {
  'Todesritter': ['Blut', 'Frost', 'Unheilig'],
  'Druide': ['Gleichgewicht', 'Wilder Kampf', 'Wiederherstellung'],
  'Jäger': ['Tierherrschaft', 'Treffsicherheit', 'Überleben'],
  'Magier': ['Arkan', 'Feuer', 'Frost'],
  'Paladin': ['Heilig', 'Schutz', 'Vergeltung'],
  'Priester': ['Disziplin', 'Heilig', 'Schatten'],
  'Schamane': ['Elementar', 'Verstärkung', 'Wiederherstellung'],
  'Schurke': ['Meucheln', 'Kampf', 'Täuschung'],
  'Hexer': ['Gebrechen', 'Dämonologie', 'Zerstörung'],
  'Krieger': ['Waffen', 'Furor', 'Schutz'],
}

const players: Record<number, string> = {
  10: 'Mira', 14: 'Saphira', 20: 'Arathi', 21: 'Kallista', 22: 'Bromm',
  23: 'Mordred', 18: 'Thalia', 19: 'Nerissa',
}

function CandidateInbox({ actorID, onRosterChanged }: { actorID: number; onRosterChanged: () => void }) {
  const [requests, setRequests] = useState<DemoReplacementRequest[]>([])
  const [loading, setLoading] = useState(false)
  const [working, setWorking] = useState(false)
  const [error, setError] = useState('')
  const [message, setMessage] = useState('')
  const [now, setNow] = useState(Date.now())

  const refresh = useCallback(async () => {
    setLoading(true)
    try {
      const rows = await api.get<DemoReplacementRequest[]>('/api/v1/replacement-requests/mine')
      setRequests(rows)
      setError('')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Anfragen konnten nicht geladen werden.')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    setReplacementDemoActor(actorID)
    void refresh()
    const poll = window.setInterval(() => { void refresh() }, 3000)
    const clock = window.setInterval(() => setNow(Date.now()), 1000)
    return () => { window.clearInterval(poll); window.clearInterval(clock) }
  }, [actorID, refresh])

  const respond = async (request: DemoReplacementRequest, action: 'ACCEPT' | 'DECLINE') => {
    if (working) return
    setWorking(true)
    setError('')
    setMessage('')
    try {
      await api.post('/api/v1/replacement-requests/' + request.id + '/respond', { action })
      setMessage(action === 'ACCEPT' ? 'Du hast den Ersatzplatz übernommen.' : 'Du hast die Ersatzanfrage abgelehnt.')
      await refresh()
      onRosterChanged()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Antwort konnte nicht gespeichert werden.')
    } finally {
      setWorking(false)
    }
  }

  const remaining = (request: DemoReplacementRequest) => {
    const ms = Math.max(0, Date.parse(request.expires_at) - now)
    return Math.floor(ms / 60000) + ':' + String(Math.floor(ms / 1000) % 60).padStart(2, '0')
  }

  return (
    <aside className="replacement-inbox" aria-label="Demo-Ersatzanfragen">
      <div className="replacement-inbox-heading">
        <strong>Du wirst am Grill gebraucht</strong>
        <span className="muted">{loading ? 'Aktualisiere…' : requests.length + ' offene Anfrage(n)'}</span>
      </div>
      {error && <ErrorMessage>{error}</ErrorMessage>}
      {message && <p className="success-message" role="status">{message}</p>}
      {requests.map((request) => (
        <article className="replacement-inbox-request" key={request.id}>
          <div>
            <strong>Icecrown Citadel · 25 Spieler</strong>
            <p>Du wirst für den Platz von {request.target_player_name} angefragt.</p>
            <span className="muted">{request.target_character_name} · {request.candidate_spec} · {request.candidate_role === 'HEAL' ? 'Heiler' : request.candidate_role === 'TANK' ? 'Tank' : 'DD'}</span>
            <span className="replacement-request-countdown">Antwortfrist: {remaining(request)}</span>
          </div>
          <div className="replacement-inbox-actions">
            <button type="button" className="primary-action" disabled={working} onClick={() => void respond(request, 'ACCEPT')}>Annehmen</button>
            <button type="button" className="danger-action" disabled={working} onClick={() => void respond(request, 'DECLINE')}>Ablehnen</button>
          </div>
        </article>
      ))}
      {!loading && requests.length === 0 && !error && <p className="muted">Für dieses Demo-Profil gibt es gerade keine offene Ersatzanfrage.</p>}
    </aside>
  )
}

export function ReplacementDemoPage() {
  const [attendance, setAttendance] = useState<Attendance[]>([])
  const [persona, setPersona] = useState<'staff' | 'candidate'>('staff')
  const [candidateID, setCandidateID] = useState(14)
  const [lootBlock, setLootBlock] = useState(false)

  const refreshRoster = useCallback(() => setAttendance(getReplacementDemoRoster()), [])

  useEffect(() => {
    resetReplacementDemo()
    refreshRoster()
    const poll = window.setInterval(refreshRoster, 1500)
    return () => window.clearInterval(poll)
  }, [refreshRoster])

  const simulateExpiry = async () => {
    await api.post('/api/v1/demo/expire', {})
  }

  const toggleLootBlock = async () => {
    const next = !lootBlock
    setLootBlock(next)
    setReplacementDemoLootBlock(next)
    await api.post('/api/v1/demo/loot-block', { blocked: next })
  }

  const playerName = (id: number) => players[id] ?? 'Spieler #' + id
  const roleLabel = (role: AttendanceRole) => role === 'TANK' ? 'Tank' : role === 'HEAL' ? 'Heiler' : 'DD'

  return (
    <div className="raid-detail replacement-demo-page">
      <div className="page-heading">
        <div>
          <p className="eyebrow">Interaktive Vorschau · Nur Beispieldaten</p>
          <h1>Ersatzgrill</h1>
          <p className="muted">So wird die Ersatzsuche direkt in der echten Raidaufstellung der Website aussehen.</p>
        </div>
        <Link to="/">Zur Gildenübersicht</Link>
      </div>
      <RaidBanner catalogInstanceId="631">
        <p className="eyebrow">Raidaufstellung · Planung & Teilnahme</p>
        <h1>ICC 25 · Der gefrorene Thron</h1>
        <p className="setup-date">Sonntag, 27. Dezember 2026 · 19:30</p>
        <div className="actions setup-meta">
          <span className="badge info">Offen</span>
          <span className="badge">25 Spieler</span>
          <span className="badge">Raidleitung: Mira</span>
          <span className="badge">Demo-Raid · {attendance.filter((row) => !row.is_bench).length} im Raid</span>
        </div>
      </RaidBanner>

      <nav className="workspace-tabs" aria-label="Demo-Rollen">
        <button type="button" aria-pressed={persona === 'staff'} onClick={() => setPersona('staff')}>Raidleitung</button>
        <button type="button" aria-pressed={persona === 'candidate'} onClick={() => setPersona('candidate')}>Spieler-Inbox</button>
      </nav>

      {persona === 'staff' ? (
        <>
          <section className="card raid-roster" aria-label="Raidaufstellung">
            <div className="section-heading">
              <h2>Raidaufstellung</h2>
              <span className="muted">{attendance.filter((row) => !row.is_bench).length} im Raid · {attendance.filter((row) => row.is_bench).length} auf der Ersatzbank</span>
            </div>
            <RaidRosterBoard attendance={attendance} playerName={playerName} canWrite={false} pending={false} onEdit={() => undefined} />
          </section>
          <section className="card" style={{ marginTop: 16 }}>
            <div className="section-heading"><h2>Demo-Steuerung</h2><span className="badge">Keine echten Daten</span></div>
            <p className="muted">Nutze die Steuerung, um Fristablauf und Loot-Schutz zu testen. Diese Schalter existieren nur in der Demo.</p>
            <div className="actions">
              <button type="button" onClick={() => void simulateExpiry()}>Antwortfrist ablaufen lassen</button>
              <button type="button" className={lootBlock ? 'danger-action' : ''} onClick={() => void toggleLootBlock()}>{lootBlock ? 'Loot-Sperre ausschalten' : 'Loot-Sperre simulieren'}</button>
              <span className="muted">{lootBlock ? 'Ein Bank-Charakter hält jetzt offenen Loot.' : 'Keine simulierte Loot-Sperre aktiv.'}</span>
            </div>
          </section>
          <ReplacementSearchPanel raidID={9001} attendance={attendance} classSpecs={classSpecs} playerName={playerName} canDecide />
        </>
      ) : (
        <>
          <section className="card">
            <div className="section-heading"><h2>Demo-Spieler auswählen</h2><span className="muted">Wechsle die Perspektive des angefragten Kandidaten.</span></div>
            <div className="actions">
              {[{ id: 14, name: 'Saphira' }, { id: 20, name: 'Arathi' }, { id: 21, name: 'Kallista (Gast)' }].map((player) => (
                <button key={player.id} type="button" className={candidateID === player.id ? 'primary-action' : ''} aria-pressed={candidateID === player.id} onClick={() => setCandidateID(player.id)}>{player.name}</button>
              ))}
            </div>
          </section>
          <CandidateInbox actorID={candidateID} onRosterChanged={refreshRoster} />
          <section className="card">
            <h2>Was passiert nach der Antwort?</h2>
            <p className="muted">Bei Annahme wird der gewählte Platz in der Aufstellung übernommen. Bei Ablehnung bleibt der Platz frei und die Raidleitung kann nach Ablauf der Frist den nächsten Kandidaten anfragen. Gäste mit aktivem Login können hier antworten, bekommen aber keine Push-Nachricht.</p>
            <p className="muted">Eine echte Push-Nachricht enthält ausschließlich: „Du wirst als Ersatz angefragt.“</p>
          </section>
        </>
      )}
      <p className="page-footer"><span>Ersatzgrill · Website-Demo</span><span>Alle Änderungen bleiben in diesem Browser-Speicherzustand.</span></p>
    </div>
  )
}
