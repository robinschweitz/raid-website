import { useEffect, useState } from 'react'
import { api } from '../api'
import { count, groups, has, summary, withBit, type PermissionGroup } from '../raidPermissionTasks'
import { useSubmission } from '../useSubmission'
import { ErrorMessage } from './ErrorMessage'

type Row = { id: number; name: string; inherited: number; allow: number; deny: number }
const mode = (row: Row, bit: number) => has(row.allow, bit) ? 'allow' : has(row.deny, bit) ? 'deny' : 'inherit'
function cell(row: Row, g: PermissionGroup) {
  const allowed = count(row.allow, g), denied = count(row.deny, g)
  const rules = [allowed && `${allowed} erlaubt`, denied && `${denied} gesperrt`].filter(Boolean).join(', ')
  return `${rules ? `Serie: ${rules} · ` : ''}Standard: ${summary(row.inherited, g)}`
}

export function SeriesTaskRules({ series, name }: { series: number; name: string }) {
  const [rows, setRows] = useState<Row[] | null>(null), [draft, edit] = useState<Row | null>(null)
  const [error, setError] = useState(''), [message, announce] = useState(''), [retry, refresh] = useState(0)
  const { pending, submit, isActive } = useSubmission()
  const path = `/api/v1/raid-series/${series}/permissions`
  useEffect(() => { let live = true; api.get<Row[]>(path).then(v => { if (live) setRows(v) }).catch(err => { if (live) setError(err.message) }); return () => {live = false} }, [path,retry])
  return <section className="subcard"><h3>Aufgaben für {name}</h3>
    <p>Eine Serienregel gilt sofort für alle vorhandenen und neuen Termine dieser Serie. „Standard“ zeigt die Rechte bei übernommener Serienleitung. Bei abweichender Leitung oder Vertretung siehst du den genauen Standard unter „Nach Raid“.</p>
    {error && <ErrorMessage>{error}</ErrorMessage>}{message && <p role="status">{message}</p>}
    {!rows ? error ? <button onClick={() => {setError('');refresh(n=>n+1)}}>Erneut laden</button> : <p role="status">Lade Aufgaben…</p> : rows.length === 0 ? <p>Keine aktiven Raidassistenten oder Raidleiter.</p> : <div className="table-scroll"><table className="table"><caption>Rechte in {name}</caption><thead><tr><th>Teammitglied</th>{groups.map(g=><th key={g.label}>{g.label}</th>)}<th>Aktion</th></tr></thead><tbody>{rows.map(row=><tr key={row.id}><th scope="row">{row.name}</th>{groups.map(g=><td key={g.label}>{cell(row,g)}</td>)}<td><button disabled={pending} onClick={()=>{edit({...row});setError('');announce('')}} aria-label={`Serienrechte für ${row.name} bearbeiten`}>Bearbeiten</button></td></tr>)}</tbody></table></div>}
    {draft && <fieldset disabled={pending}><legend>{draft.name} · {name}</legend>{groups.map(g=><fieldset key={g.label}><legend>{g.label}</legend>{g.actions.map(([bit,label])=><label key={bit}>{label} <small className="muted">(Standard: {has(draft.inherited,bit)?'erlaubt':'gesperrt'})</small><select value={mode(draft,bit)} onChange={e=>{const value=e.target.value;edit({...draft,allow:withBit(draft.allow,bit,value==='allow'),deny:withBit(draft.deny,bit,value==='deny')})}}><option value="inherit">Standard übernehmen</option><option value="allow">Für diese Serie erlauben</option><option value="deny">Für diese Serie sperren</option></select></label>)}</fieldset>)}
      <button onClick={()=>void submit(async()=>{try{await api.put(`${path}/${draft.id}`,{allow:draft.allow,deny:draft.deny});if(isActive()){setRows(all=>all?.map(r=>r.id===draft.id?draft:r)??null);edit(null);setError('');announce(`Serienrechte für ${draft.name} gespeichert.`)}}catch(err){if(isActive()) setError(err instanceof Error?err.message:'Speichern fehlgeschlagen.')}})}>Serienrechte speichern</button><button onClick={()=>edit(null)}>Abbrechen</button></fieldset>}
  </section>
}
