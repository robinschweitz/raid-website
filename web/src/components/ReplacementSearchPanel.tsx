import { useState, type FormEvent } from 'react'
import { api, ApiError } from '../api'
import { ClassEmblem } from './ClassEmblem'
import { ErrorMessage } from './ErrorMessage'
import type { AttendanceRole, ReplacementCandidate } from '../types'

interface Props {
  raidID: number
  classSpecs: Record<string, string[]>
  playerName: (id: number) => string
}

const stageLabels: Record<number, string> = {
  1: 'Perfekter Treffer',
  2: 'Gleichwertige Alternative',
  3: 'Rollenpassende Alternative',
}

export function ReplacementSearchPanel({ raidID, classSpecs, playerName }: Props) {
  const [role, setRole] = useState<AttendanceRole>('HEAL')
  const [className, setClassName] = useState('')
  const [spec, setSpec] = useState('')
  const [minimumGearScore, setMinimumGearScore] = useState('')
  const [candidates, setCandidates] = useState<ReplacementCandidate[]>([])
  const [searched, setSearched] = useState(false)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  const search = async (event: FormEvent) => {
    event.preventDefault()
    if (loading) return
    setLoading(true)
    setError('')
    const query = new URLSearchParams({ role })
    if (className) query.set('class', className)
    if (spec) query.set('spec', spec)
    if (minimumGearScore !== '') query.set('min_gear_score', minimumGearScore)
    try {
      const result = await api.get<ReplacementCandidate[]>('/api/v1/raids/' + raidID + '/attendance/replacement-candidates?' + query.toString())
      setCandidates(result)
      setSearched(true)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Ersatzsuche fehlgeschlagen')
      setCandidates([])
      setSearched(true)
    } finally {
      setLoading(false)
    }
  }

  return (
    <details className="replacement-search">
      <summary>
        <span><strong>Intelligente Ersatzsuche</strong><small>Passende Spieler und Alternativen finden</small></span>
        <span className="badge">Mehrstufig</span>
      </summary>
      <div className="replacement-search-body">
        <p className="muted">Die Suche prüft zuerst die gewünschte Klasse und Spezialisierung. Danach zeigt sie weitere Spieler mit derselben Rolle aus der Ersatzbank und den offenen Anmeldungen.</p>
        <form className="replacement-search-filters" onSubmit={search}>
          <label>Gesuchte Rolle
            <select value={role} onChange={(event) => setRole(event.target.value as AttendanceRole)}>
              <option value="TANK">Tank</option>
              <option value="HEAL">Heiler</option>
              <option value="DD">DD</option>
            </select>
          </label>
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
          <button className="primary-action" type="submit" disabled={loading}>
            {loading ? 'Suche läuft…' : 'Ersatzkandidaten suchen'}
          </button>
        </form>
        {error && <ErrorMessage>{error}</ErrorMessage>}
        {searched && !error && candidates.length === 0 && <p className="replacement-search-empty" role="status">Keine passenden Kandidaten in der Ersatzbank oder den offenen Anmeldungen gefunden. Ändere Rolle, Klasse oder Spezialisierung und suche erneut.</p>}
        {candidates.length > 0 && (
          <div className="replacement-candidate-list" aria-live="polite">
            <div className="section-heading">
              <h3>{candidates.length} Kandidaten gefunden</h3>
              <span className="muted">Nach Eignung sortiert</span>
            </div>
            {candidates.map((candidate) => (
              <article className="replacement-candidate" key={candidate.character_id + ':' + candidate.spec}>
                <span className="setup-sigil"><ClassEmblem characterClass={candidate.class} /></span>
                <div className="replacement-candidate-main">
                  <div className="replacement-candidate-heading">
                    <strong>{candidate.character_name}</strong>
                    <span className="badge info">{stageLabels[candidate.stage] ?? 'Alternative'}</span>
                    <span className="badge">{candidate.source === 'BENCH' ? 'Ersatzbank' : 'Angemeldet'}</span>
                  </div>
                  <span className="replacement-candidate-meta">{candidate.spec} · {candidate.class} · {playerName(candidate.player_id)}</span>
                  <span className="replacement-candidate-meta">{candidate.role === 'TANK' ? 'Tank' : candidate.role === 'HEAL' ? 'Heiler' : 'DD'} · {candidate.gear_score == null ? 'GS unbekannt' : 'GS ' + candidate.gear_score}</span>
                  <p className="replacement-candidate-reasons">{candidate.reasons.join(' · ')}</p>
                  {candidate.warnings.length > 0 && <ul className="replacement-candidate-warnings">{candidate.warnings.map((warning) => <li key={warning}>{warning}</li>)}</ul>}
                </div>
              </article>
            ))}
          </div>
        )}
        <p className="replacement-search-footnote">Die Vorschläge sind unverbindlich und verändern die Aufstellung nicht. Buff-/Debuff-Abdeckung, Ersatzhistorie und Discord-Anfragen folgen in separaten Ausbauschritten.</p>
      </div>
    </details>
  )
}
