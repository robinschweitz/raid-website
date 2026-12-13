import { useEffect, useState } from 'react'
import { api } from '../api'
import type { PlayerSummary, RaidSeries } from '../types'
import { useSubmission } from '../useSubmission'
import { ErrorMessage } from './ErrorMessage'
import { SeriesTaskRules } from './SeriesTaskRules'

const leaders = (s: RaidSeries) => s.leader_ids?.length ? s.leader_ids : [s.raid_leader_id]

export function SeriesPermissions() {
  const [data, setData] = useState<{ series: RaidSeries[]; players: PlayerSummary[] } | null>(null)
  const [error, setError] = useState(''), [retry, refresh] = useState(0), [selected, select] = useState(0)
  const [saved, announce] = useState('')
  const [ruleID, selectRule] = useState(0)
  useEffect(() => {
    let live = true
    Promise.all([api.get<RaidSeries[]>('/api/v1/raid-series'), api.get<PlayerSummary[]>('/api/v1/players')]).then(([series, players]) => {
      if (live) setData({ series, players })
    }).catch(err => { if (live) setError(err instanceof Error ? err.message : 'Raidserien konnten nicht geladen werden.') })
    return () => { live = false }
  }, [retry])
  const current = data?.series.find(s => s.id === selected)
  return <section className="card"><h2>Rechte nach Raidserie</h2><p>Wähle eine Serie für die Aufgabenverteilung. Die Leiterliste darunter bestimmt die Besetzung neuer Termine.</p>
    {error ? <><ErrorMessage>{error}</ErrorMessage><button onClick={() => {setError(''); refresh(n => n + 1)}}>Erneut laden</button></> : !data ? <p role="status">Serien werden geladen…</p> : !data.series.length ? <p>Noch keine Raidserien vorhanden.</p> : <>
      <label>Serie für Aufgabenrechte<select value={ruleID} onChange={e=>selectRule(Number(e.target.value))}><option value={0}>Serie wählen</option>{data.series.map(s=><option key={s.id} value={s.id}>{s.name}</option>)}</select></label>
      {!!ruleID && <SeriesTaskRules key={`${ruleID}:${saved}`} series={ruleID} name={data.series.find(s=>s.id===ruleID)?.name ?? ''} />}
      <div className="table-scroll"><table className="table"><caption>Raidserien und eingetragene Leitung</caption><thead><tr><th>Serie</th><th>Raidleitung</th><th>Aktion</th></tr></thead><tbody>{data.series.map(s => <tr key={s.id}><th scope="row">{s.name}</th><td>{leaders(s).map(id => data.players.find(p => p.id === id)?.name ?? `Spieler #${id}`).join(', ')}</td><td><button aria-label={`Leitung für ${s.name} bearbeiten`} onClick={() => {select(s.id); announce('')}}>Leitung bearbeiten</button></td></tr>)}</tbody></table></div>
      {current && <LeaderEditor key={current.id} series={current} players={data.players} cancel={() => select(0)} done={updated => { setData({ ...data, series: data.series.map(s => s.id === updated.id ? updated : s) }); select(0); announce(`Leitung für ${updated.name} gespeichert.`) }} />}
    </>}{saved && <p role="status">{saved}</p>}</section>
}

function LeaderEditor({ series, players, cancel, done }: { series: RaidSeries; players: PlayerSummary[]; cancel: () => void; done: (s: RaidSeries) => void }) {
  const [ids, setIDs] = useState(leaders(series)), [error, setError] = useState('')
  const { pending, submit, isActive } = useSubmission()
  return <fieldset className="subcard" disabled={pending}><legend>Serienleitung für {series.name}</legend>
    <ol>{ids.map((id,i) => <li key={id}>{players.find(p => p.id === id)?.name ?? `Spieler #${id}`} {i === 0 && <span className="badge">Erste Leitung</span>} <button disabled={ids.length === 1} onClick={() => setIDs(ids.filter(v => v !== id))}>Entfernen</button>{i > 0 && <button onClick={() => setIDs([id,...ids.filter(v => v !== id)])}>Als erste Leitung</button>}</li>)}</ol>
    <label>Leitung hinzufügen<select value="" onChange={e => {if(e.target.value) setIDs([...ids,Number(e.target.value)])}}><option value="">Spieler wählen</option>{players.filter(p => p.active && !ids.includes(p.id)).map(p => <option key={p.id} value={p.id}>{p.name}</option>)}</select></label>
    {error && <ErrorMessage>{error}</ErrorMessage>}<div className="actions"><button className="primary-action" disabled={ids.join(',') === leaders(series).join(',')} onClick={() => void submit(async () => {
      try {const updated = await api.patch<RaidSeries>(`/api/v1/raid-series/${series.id}`,{ leader_ids: ids }); if (isActive()) done(updated)} catch(err) {if (isActive()) setError(err instanceof Error ? err.message : 'Speichern fehlgeschlagen.')}
    })}>Serienleitung speichern</button><button onClick={cancel}>Abbrechen</button></div>
  </fieldset>
}
