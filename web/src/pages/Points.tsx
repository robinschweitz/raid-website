import { useEffect, useState } from 'react'
import { api, ApiError } from '../api'
import { useAuth } from '../auth'
import { Link } from '../router'
import { ErrorMessage } from '../components/ErrorMessage'
import { PoolSelect } from '../components/PoolSelect'
import { useEpPools } from '../epPools'
import { searchKey } from '../searchKey'
import type { Character, PublicBalance } from '../types'

/** The public EP standing of one pool: balances only, never single transactions (FR-16.9, ADR 110, 113). */
export function PointsPage() {
  const { player } = useAuth()
  const [rows, setRows] = useState<PublicBalance[] | null>(null)
  const [error, setError] = useState('')
  const pools = useEpPools()
  const [poolID, setPoolID] = useState<number | null>(null)

  const [search, setSearch] = useState('')
  const [characters, setCharacters] = useState<Character[]>([])
  const isSignedIn = !!player

  // Characters need a session (FR-1.5); a visitor searches by player name only.
  useEffect(() => {
    if (!isSignedIn) return
    let active = true
    api.get<Character[]>('/api/v1/characters')
      .then((data) => { if (active) setCharacters(data) })
      .catch(() => { /* Searching by player name still works. */ })
    return () => { active = false }
  }, [isSignedIn])

  useEffect(() => {
    let active = true
    setRows(null)
    setError('')
    api.get<PublicBalance[]>(poolID === null ? '/api/v1/points' : `/api/v1/points?pool_id=${poolID}`)
      .then((data) => { if (active) setRows(data) })
      .catch((err) => { if (active) setError(err instanceof ApiError ? err.message : 'EP-Stand konnte nicht geladen werden.') })
    return () => { active = false }
  }, [poolID])

  // The rank stays the one of the whole list, so a search never changes a player's place.
  const key = searchKey(search)
  const ranked = (rows ?? []).map((row, index) => ({ ...row, rank: index + 1, matches: key ? characters.filter((c) => c.active && c.player_id === row.player_id && searchKey(c.name).includes(key)) : [] }))
  const visible = key ? ranked.filter((row) => row.matches.length > 0 || searchKey(row.player_name).includes(key)) : ranked

  return <div className="points-page">
    <div className="page-heading"><div><p className="eyebrow">Enhance Points</p><h1>EP-Stand</h1></div></div>
    <p className="muted">Aktueller EP-Stand aller aktiven Spieler. {player ? 'Die einzelnen Buchungen stehen im Profil des Spielers.' : 'Die einzelnen Buchungen sieht man nach der Anmeldung im Profil des Spielers.'}</p>
    <PoolSelect pools={pools} value={poolID} onChange={setPoolID} />
    {error && <ErrorMessage>{error}</ErrorMessage>}
    {!rows && !error && <p className="muted" role="status">EP-Stand wird geladen…</p>}
    {rows && <section className="card">
      {rows.length === 0 ? <p className="muted">Noch keine aktiven Spieler.</p> : <>
        <label className="filter-search">Spieler suchen<input type="search" value={search} onChange={(event) => setSearch(event.target.value)} placeholder={player ? 'Spieler oder Charakter' : 'Spielername'} /></label>
        {key && <p className="muted" role="status">{visible.length} von {rows.length} Spielern gefunden.</p>}
        {visible.length > 0 && <div className="table-scroll"><table className="table">
          <thead><tr><th>#</th><th>Spieler</th><th>EP</th></tr></thead>
          <tbody>{visible.map((row) => <tr key={row.player_id}>
            <td>{row.rank}</td>
            <td>{player ? <Link to={`/players/${row.player_id}`}>{row.player_name}</Link> : row.player_name}{row.matches.length > 0 && <small className="muted"> · {row.matches.map((c) => c.name).join(', ')}</small>}</td>
            <td><strong>{row.balance}</strong></td>
          </tr>)}</tbody>
        </table></div>}
      </>}
    </section>}
  </div>
}
