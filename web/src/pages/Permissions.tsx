import { useEffect, useState } from 'react'
import { api } from '../api'
import { ErrorMessage } from '../components/ErrorMessage'
import { PolicyFields, type PermissionPolicy } from '../components/PermissionFields'
import { groups, summary } from '../raidPermissionTasks'
import { Manager } from '../components/RaidPermissionPanel'
import { SeriesPermissions } from '../components/SeriesPermissions'
import { useSubmission } from '../useSubmission'
import type { Raid } from '../types'

type StaffRow = PermissionPolicy & { id: number; name: string; role: string }
const reason = (err: unknown) => err instanceof Error ? err.message : 'Laden fehlgeschlagen.'

function PolicyEditor({ row, done, cancel }: { row: StaffRow; done: (p: PermissionPolicy) => void; cancel: () => void }) {
  const [policy, change] = useState<PermissionPolicy>({ allowed: row.allowed, assigned_only: row.assigned_only })
  const [error, setError] = useState('')
  const { submit, pending, isActive } = useSubmission()
  return <fieldset disabled={pending} className="subcard"><legend>Kontorechte für {row.name}</legend>
    <PolicyFields policy={policy} change={change} />
    {error && <ErrorMessage>{error}</ErrorMessage>}
    <div className="actions"><button className="primary-action" onClick={() => void submit(async () => {
      try { const saved = await api.put<PermissionPolicy>(`/api/v1/players/${row.id}/raid-permissions`, policy); if (isActive()) done(saved) }
      catch (err) { if (isActive()) setError(reason(err)) }
    })}>Kontorechte speichern</button><button onClick={cancel}>Abbrechen</button></div>
  </fieldset>
}

function Team() {
  const [rows, setRows] = useState<StaffRow[] | null>(null), [error, setError] = useState('')
  const [retry, setRetry] = useState(0), [filter, setFilter] = useState(''), [editing, edit] = useState(0), [message, announce] = useState('')
  useEffect(() => { let live = true; api.get<StaffRow[]>('/api/v1/raid-permissions').then(data => { if (live) setRows(data) }).catch(err => { if (live) setError(reason(err)) }); return () => { live = false } }, [retry])
  const visible = rows?.filter(p => p.name.toLocaleLowerCase('de').includes(filter.trim().toLocaleLowerCase('de')))
  const selected = rows?.find(p => p.id === editing)
  return <section className="card"><h2>Kontorechte</h2>
    <p>Diese Aufgaben darf das Team im angegebenen Bereich übernehmen. Admins haben alle Rechte.</p>
    {error ? <><ErrorMessage>{error}</ErrorMessage><button onClick={() => { setError(''); setRetry(v => v + 1) }}>Erneut laden</button></> : !rows ? <p role="status">Team wird geladen…</p> : <>
      <label>Teammitglied suchen<input type="search" value={filter} onChange={e => setFilter(e.target.value)} /></label>
      {visible?.length ? <div className="table-scroll"><table className="table"><caption>Aufgaben nach Teammitglied</caption><thead><tr><th>Teammitglied</th><th>Geltungsbereich</th>{groups.map(g => <th key={g.label}>{g.label}</th>)}<th>Aktion</th></tr></thead><tbody>
        {visible.map(p => <tr key={p.id}><th scope="row">{p.name}<br/><small>{p.role === 'RAIDLEADER' ? 'Raidleitung' : 'Raidassistenz'}</small></th><td>{p.assigned_only ? 'Eigene Termine und Vertretungen' : 'Alle Raids'}</td>
          {groups.map(g => { const text = summary(p.allowed, g); return <td key={g.label}>{text === 'Keine' ? <span className="muted">Keine</span> : <span className={text === 'Alle' ? 'badge ok' : 'badge'}>{text}</span>}</td> })}<td><button aria-label={`Kontorechte für ${p.name} bearbeiten`} onClick={() => { edit(p.id); announce('') }}>Bearbeiten</button></td></tr>)}
      </tbody></table></div> : <p>{rows.length ? 'Kein passendes Teammitglied gefunden.' : 'Keine aktiven Raidassistenten oder Raidleiter vorhanden.'}</p>}
      {selected && <PolicyEditor key={selected.id} row={selected} cancel={() => edit(0)} done={p => { setRows(all => all?.map(r => r.id === selected.id ? { ...r, ...p } : r) ?? null); edit(0); announce(`Kontorechte für ${selected.name} gespeichert.`) }} />}
      {message && <p role="status">{message}</p>}
    </>}
  </section>
}

function ByRaid() {
  const [raids, setRaids] = useState<Raid[] | null>(null), [id, select] = useState(0), [error, setError] = useState(''), [retry, reload] = useState(0)
  useEffect(() => { let live = true; api.get<Raid[]>('/api/v1/raids?include_archived=true').then(v => { if (live) setRaids(v) }).catch(err => { if (live) setError(reason(err)) }); return () => { live = false } }, [retry])
  return <section className="card"><h2>Rechte pro Raid</h2><p>Wähle einen Termin, um zu sehen, welche Rechte dort gelten und wer vertreten darf.</p>
    {error ? <><ErrorMessage>{error}</ErrorMessage><button onClick={() => { setError(''); reload(v => v + 1) }}>Erneut laden</button></> : !raids ? <p role="status">Raids werden geladen…</p> : raids.length ? <label>Raid auswählen<select value={id} onChange={e => select(Number(e.target.value))}><option value={0}>Bitte wählen</option>{raids.map(r => <option key={r.id} value={r.id}>{r.name}{r.scheduled_start ? ` · ${new Date(r.scheduled_start).toLocaleDateString('de-DE')}` : ''}{r.archived_at ? ' · Archiviert' : ''}</option>)}</select></label> : <p>Noch keine Raids vorhanden.</p>}
    {!!id && <Manager key={id} raidID={id} admin={false} onRefresh={async () => {}} />}
  </section>
}

export function PermissionsPage() {
  const [view, setView] = useState<'team' | 'raid' | 'series'>('team')
  return <><div className="page-heading"><div><p className="eyebrow">Administration</p><h1>Berechtigungen</h1></div></div>
    <nav className="workspace-tabs" aria-label="Berechtigungsansichten"><button aria-pressed={view === 'team'} onClick={() => setView('team')}>Teamübersicht</button><button aria-pressed={view === 'series'} onClick={() => setView('series')}>Nach Serie</button><button aria-pressed={view === 'raid'} onClick={() => setView('raid')}>Nach Raid</button></nav>
    {view === 'series' ? <SeriesPermissions /> : view === 'raid' ? <ByRaid /> : <Team />}</>
}
