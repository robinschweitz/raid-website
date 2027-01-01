import { characterClassName } from '../characterTheme'
import { rosterGroup, rosterGroups } from '../raidRoster'
import { ClassEmblem } from './ClassEmblem'
import type { Attendance } from '../types'
import type { ReactNode } from 'react'
import { Link } from '../router'
import { ErrorMessage } from './ErrorMessage'

interface Props {
  attendance: Attendance[]
  playerName: (id: number) => string
  canWrite: boolean
  pending: boolean
  onEdit: (row: Attendance) => void
  editingID?: number
  isAddOpen?: boolean
  filtered?: boolean
  absences?: Map<number, string>
  /** Players who are unsure whether they can come (ADR 082). */
  tentative?: Map<number, string>
  onBench?: (row: Attendance) => void
  /** Current EP per player in the raid's pool (FR-13.23); players without a known balance show none. */
  epBalances?: Map<number, number>
  /** Offered instead of onBench for declined players when the viewer may search a replacement. */
  onFindReplacement?: (row: Attendance) => void
  children?: ReactNode
}

export function RaidRosterBoard({ attendance, playerName, canWrite, pending, onEdit, editingID, isAddOpen, filtered, absences, tentative, onBench, epBalances, onFindReplacement, children }: Props) {
  const member = (row: Attendance) => (
    <li key={row.id} className={`setup-member ${characterClassName(row.class?.trim() ?? '')}${editingID === row.id ? ' is-editing' : ''}`}>
      {editingID === row.id ? <div className="in-place-editor"><h3>{row.character_name || 'Teilnahme'} bearbeiten</h3>{children}</div> : <>
      <span className="setup-sigil"><ClassEmblem characterClass={row.class ?? ''} /></span>
      <div className="setup-member-info">
        <strong className="character-name setup-character-link">{row.character_id ? <Link to={`/characters/${row.character_id}`}>{row.character_name?.trim() || 'Name nicht gespeichert'}</Link> : row.character_name?.trim() || 'Name nicht gespeichert'}</strong>
        <span>{row.spec?.trim() || 'Spec unbekannt'} · {row.class?.trim() || 'Klasse unbekannt'}</span>
        <small>{playerName(row.player_id)}{epBalances?.has(row.player_id) && <> · <strong className="setup-ep">{epBalances.get(row.player_id)} EP</strong></>}</small>
        <div className="setup-flags">
          {row.is_bench && <span className="badge">{rosterGroups.find((group) => group.role === rosterGroup(row))?.label}</span>}
          {absences?.has(row.player_id) && <span className="badge bad" title={absences.get(row.player_id) || undefined}>Hat abgesagt</span>}
          {tentative?.has(row.player_id) && <span className="badge warn" title={tentative.get(row.player_id) || undefined}>Unsicher</span>}
          {row.late_join && <span className="badge">Später dabei</span>}
          {row.early_leave && <span className="badge">Früher gegangen</span>}
        </div>
        {absences?.get(row.player_id) && <p className="setup-note">Grund: {absences.get(row.player_id)}</p>}
        {tentative?.get(row.player_id) && <p className="setup-note">Unsicher: {tentative.get(row.player_id)}</p>}
        {absences?.has(row.player_id) && !row.is_bench && (onFindReplacement
          ? <button type="button" className="setup-bench-action" disabled={pending} onClick={() => onFindReplacement(row)}>Ersatz finden</button>
          : onBench && <button type="button" className="setup-bench-action" disabled={pending} onClick={() => onBench(row)}>Auf die Bank setzen</button>)}
        {row.notes && <p className="setup-note">{row.notes}</p>}
        {canWrite && (!row.character_name?.trim() || !row.class?.trim() || !row.spec?.trim()) && <ErrorMessage>Teilnahme #{row.id}: {[
          !row.character_name?.trim() && 'Charaktername', !row.class?.trim() && 'Klasse', !row.spec?.trim() && 'tatsächlicher Spec',
        ].filter(Boolean).join(', ')} fehlt.</ErrorMessage>}
        {canWrite && <button type="button" className="setup-edit" title="Teilnahme korrigieren" disabled={pending} onClick={() => onEdit(row)}>
          <span className="visually-hidden">Teilnahme korrigieren</span>
        </button>}
      </div>
      </>}
    </li>
  )
  const bench = attendance.filter((row) => row.is_bench)
  return <>
    {canWrite && editingID == null && <details className="editor-disclosure" open={isAddOpen || undefined}><summary>Teilnahme hinzufügen</summary>{children}</details>}
    <div className="setup-board">
      {rosterGroups.map(({ role, label, symbol }) => {
        const rows = attendance.filter((row) => rosterGroup(row) === role && !row.is_bench)
        if (role === 'UNKNOWN' && rows.length === 0) return null
        return <section className={`setup-column setup-${role.toLowerCase()}`} key={role} aria-label={label}>
          <header><h3><span aria-hidden="true">{symbol}</span> {label}</h3><span className="badge">{rows.length}</span></header>
          {role === 'UNKNOWN' && <p className="setup-group-hint">Klasse oder Spec nicht eindeutig zuordenbar.</p>}
          <ul>{rows.map(member)}</ul>
          {rows.length === 0 && <p className="setup-empty">{filtered ? 'Keine Treffer' : 'Noch nicht besetzt'}</p>}
        </section>
      })}
    </div>
    <section className="setup-bench" aria-label="Ersatzbank">
      <header><h3>Ersatzbank</h3><span className="badge">{bench.length}</span></header>
      {bench.length ? <ul>{bench.map(member)}</ul> : <p className="muted">{filtered ? 'Keine Treffer auf der Ersatzbank.' : 'Keine Teilnehmer auf der Ersatzbank.'}</p>}
    </section>
  </>
}
