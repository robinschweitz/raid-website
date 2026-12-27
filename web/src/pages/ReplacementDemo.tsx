import { useCallback, useEffect, useState } from 'react'
import { api } from '../api'
import { Link } from '../router'
import { RaidBanner } from '../components/RaidBanner'
import { RaidRosterBoard } from '../components/RaidRosterBoard'
import { ReplacementSearchPanel } from '../components/ReplacementSearchPanel'
import { ErrorMessage } from '../components/ErrorMessage'
import type { Attendance } from '../types'
import {
  demoCompositions,
  getReplacementDemoComposition,
  getReplacementDemoRoster,
  resetReplacementDemo,
  getReplacementDemoFocusedPlayerID,
  setReplacementDemoActor,
  setReplacementDemoComposition,
  setReplacementDemoLootBlock,
  type DemoComposition,
  type DemoReplacementRequest,
} from '../replacementDemoApi'

const classSpecs: Record<string, string[]> = {
  'Todesritter': ['Blut (Tank)', 'Blut (DD)', 'Frost', 'Unheilig'],
  'Druide': ['Gleichgewicht (Eule)', 'Wilder Kampf (Cat)', 'Wiederherstellung (Baum)', 'Wächter (Tank / Bär)'],
  'Jäger': ['Tierherrschaft', 'Treffsicherheit', 'Überleben'],
  'Magier': ['Arkan', 'Feuer', 'Frost'],
  'Paladin': ['Heilig', 'Schutz (Tank)', 'Vergeltung'],
  'Priester': ['Disziplin', 'Heilig', 'Schatten'],
  'Schamane': ['Elementar', 'Verstärkung', 'Wiederherstellung'],
  'Schurke': ['Meucheln', 'Kampf', 'Täuschung'],
  'Hexer': ['Gebrechen', 'Dämonologie', 'Zerstörung'],
  'Krieger': ['Waffen', 'Furor', 'Schutz (Tank)'],
}

const players: Record<number, string> = {
  10: 'Mira', 11: 'Thorgar', 12: 'Kharon', 13: 'Aurelia', 14: 'Saphira',
  15: 'Veyra', 16: 'Rokhan', 17: 'Elowen', 18: 'Thalia', 19: 'Nerissa',
  20: 'Arathi', 21: 'Kallista', 22: 'Bromm', 23: 'Mordred',
  31: 'Selene', 32: 'Liora', 33: 'Brannor', 34: 'Drax', 35: 'Grimjaw',
  36: 'Kael', 37: 'Nym', 38: 'Torven', 39: 'Fenrir', 40: 'Ilyra',
  41: 'Zarek', 42: 'Brynja', 43: 'Malrik', 44: 'Elandra', 45: 'Gromm',
  46: 'Seris', 47: 'Valen', 48: 'Orin',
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
        <strong>Du wirst am Grill gebraucht!</strong>
        <span className="muted">{loading ? 'Aktualisiere…' : requests.length + ' offene Anfrage(n)'}</span>
      </div>
      {error && <ErrorMessage>{error}</ErrorMessage>}
      {message && <p className="success-message" role="status">{message}</p>}
      {requests.map((request) => (
        <article className="replacement-inbox-request" key={request.id}>
          <div>
            <strong>Du wirst am Grill gebraucht!</strong>
            <p>Du wurdest für den Platz von {request.target_player_name} ausgewählt.</p>
            <span className="muted">Icecrown Citadel · 25 Spieler</span>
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
  const initialQuery = new URLSearchParams(window.location.search)
  const [persona, setPersona] = useState<'staff' | 'candidate'>(initialQuery.get('view') === 'player' ? 'candidate' : 'staff')
  const [candidateID, setCandidateID] = useState(Number(initialQuery.get('player_id')) || 21)
  const [composition, setComposition] = useState<DemoComposition>('standard')
  const [lootBlock, setLootBlock] = useState(false)

  const refreshRoster = useCallback(() => setAttendance(getReplacementDemoRoster()), [])

  useEffect(() => {
    resetReplacementDemo()
    setComposition(getReplacementDemoComposition())
    refreshRoster()
    const poll = window.setInterval(refreshRoster, 1500)
    return () => window.clearInterval(poll)
  }, [refreshRoster])

  const simulateExpiry = async () => {
    await api.post('/api/v1/demo/expire', {})
  }

  const changeComposition = (value: DemoComposition) => {
    setComposition(value)
    setReplacementDemoComposition(value)
    setLootBlock(false)
    setReplacementDemoLootBlock(false)
    refreshRoster()
  }

  const toggleLootBlock = async () => {
    const next = !lootBlock
    setLootBlock(next)
    setReplacementDemoLootBlock(next)
    await api.post('/api/v1/demo/loot-block', { blocked: next })
  }

  useEffect(() => {
    if (persona !== 'candidate') return
    const pollFocusedCandidate = window.setInterval(() => {
      const focused = getReplacementDemoFocusedPlayerID()
      if (focused && focused !== candidateID) setCandidateID(focused)
    }, 1000)
    return () => window.clearInterval(pollFocusedCandidate)
  }, [persona, candidateID])

  const openPlayerWindow = () => {
    const url = window.location.origin + window.location.pathname + '?demoView=player&player_id=' + candidateID + '#/ersatzgrill-demo'
    window.open(url, 'ersatzgrill-spielerfenster', 'popup,width=1100,height=900')
  }

  const resetDemo = () => {
    resetReplacementDemo(true)
    setComposition('standard')
    setLootBlock(false)
    setCandidateID(21)
    refreshRoster()
  }

  const playerName = (id: number) => players[id] ?? 'Spieler #' + id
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
          <span className="badge">25 Spieler · {demoCompositions.find((item) => item.value === composition)?.summary}</span>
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
            <label>ICC25-Aufstellung
              <select value={composition} onChange={(event) => changeComposition(event.target.value as DemoComposition)}>
                {demoCompositions.map((item) => <option key={item.value} value={item.value}>{item.label}</option>)}
              </select>
            </label>
            <p className="muted">Die Aufstellung bleibt immer bei 25 aktiven Spielern und fünf Ersatzbankplätzen. MDD- und RDD-Vorschläge bleiben getrennt. Beide Browserfenster teilen sich denselben lokalen Demo-Zustand, damit die Nachricht ohne Neuladen im Spielerfenster ankommt.</p>
            <div className="actions">
              <button type="button" onClick={openPlayerWindow}>Spielerfenster öffnen</button>
              <button type="button" onClick={resetDemo}>Demo zurücksetzen</button>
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
              {[{ id: 14, name: 'Saphira' }, { id: 20, name: 'Arathi' }, { id: 21, name: 'Kallista (Gast)' }, { id: 22, name: 'Bromm' }, { id: 23, name: 'Mordred' }].map((player) => (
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
