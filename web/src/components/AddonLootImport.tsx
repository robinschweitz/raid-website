import { useState } from 'react'
import { api, ApiError } from '../api'
import { useSubmission } from '../useSubmission'
import type { AddonLootImportResult, AddonLootPreview, AddonLootPreviewRow, AwardMethod } from '../types'
import { EpShortfallWarning, type EpShortfall } from './EpShortfallWarning'
import { ErrorMessage } from './ErrorMessage'

interface Props {
  raidID: number
  // An archived raid needs a reason for the import (FR-26.5); a completed raid
  // corrects the EP of its archive for each award (FR-16.5).
  isArchived?: boolean
  isCompleted?: boolean
  onImported: () => Promise<void>
}

interface Choice {
  isSelected: boolean
  bossID: string
  characterID: string
  method: AwardMethod
}

const methodLabels: Record<AwardMethod, string> = { MAIN: 'Main-Spec', SECOND: 'Second-Spec', ENHANCED: 'Enhanced', BOE: 'BoE' }
const specLabels = { ms: 'Main-Spec', os: 'Second-Spec', fr: 'Fokus', boe: 'freier BoE-Wurf' }
const resultLabels: Record<AddonLootImportResult['status'], string> = { created: 'Übernommen', already_imported: 'Bereits importiert', failed: 'Fehler' }

const stateLabels: Partial<Record<AddonLootPreviewRow['state'], string>> = { held: 'beim Plündermeister', parked: 'verwahrt, noch nicht verlost', deleted: 'im Addon gelöscht', disenchanted: 'entzaubert', bank: 'für die Gildenbank' }

function rollText(row: AddonLootPreviewRow) {
  if (row.roll == null) return ''
  const spec = row.spec ? specLabels[row.spec] : ''
  const parts = [row.roll_range, spec, row.enhanced_points > 0 ? `Enhanced ${row.enhanced_points} EP` : ''].filter(Boolean)
  return `Wurf ${row.roll}${parts.length > 0 ? ` (${parts.join(', ')})` : ''}`
}

function initialChoices(preview: AddonLootPreview): Record<string, Choice> {
  // Held drops are still with the loot master, so they wait for an explicit
  // choice unless the addon already knows the roll winner (RS2).
  // Disenchanted and banked drops go to nobody: nothing to choose, so selected.
  return Object.fromEntries(preview.rows.map((row) => [row.line_key, { isSelected: row.is_importable && (row.is_unclaimed || (row.character_id != null && (row.state !== 'held' || Boolean(row.winner_name)))), bossID: row.catalog_boss_id ?? '', characterID: row.character_id != null ? String(row.character_id) : '', method: row.award_method }]))
}

export function AddonLootImport({ raidID, isArchived = false, isCompleted = false, onImported }: Props) {
  const { pending, submit, isActive } = useSubmission()
  const [payload, setPayload] = useState('')
  const [preview, setPreview] = useState<AddonLootPreview | null>(null)
  const [previewedPayload, setPreviewedPayload] = useState('')
  const [choices, setChoices] = useState<Record<string, Choice>>({})
  const [difficulties, setDifficulties] = useState<Record<string, string>>({})
  const [results, setResults] = useState<AddonLootImportResult[]>([])
  const [error, setError] = useState('')
  const [reason, setReason] = useState('')
  const [shortfalls, setShortfalls] = useState<EpShortfall[] | null>(null)

  const loadPreview = async (text: string) => {
    const result = await api.post<AddonLootPreview>(`/api/v1/raids/${raidID}/addon-loot-import/preview`, { payload: text })
    if (!isActive()) return
    setPreview(result)
    setPreviewedPayload(text)
    setChoices(initialChoices(result))
    setDifficulties({})
  }

  const runPreview = () => submit(async () => {
    setError('')
    setResults([])
    try {
      await loadPreview(payload)
    } catch (err) {
      if (isActive()) { setPreview(null); setError(err instanceof ApiError ? err.message : 'Vorschau fehlgeschlagen.') }
    }
  })

  const selectedRows = preview?.rows.filter((row) => row.is_importable && choices[row.line_key]?.isSelected) ?? []
  const missingBosses = (preview?.missing_kills ?? []).filter((boss) => selectedRows.some((row) => choices[row.line_key]?.bossID === boss.boss_id))
  const isReady = (!isArchived || reason.trim() !== '') && selectedRows.length > 0 && selectedRows.every((row) => choices[row.line_key].bossID && (row.is_unclaimed || choices[row.line_key].characterID)) && missingBosses.every((boss) => boss.difficulties.includes(difficulties[boss.boss_id]))

  const apply = (confirmShortfall = false) => submit(async () => {
    if (!preview || !isReady) return
    setError('')
    setResults([])
    setShortfalls(null)
    try {
      const selections = selectedRows.map((row) => {
        const choice = choices[row.line_key]
        const difficulty = difficulties[choice.bossID]
        const mode = difficulty ? { difficulty } : {}
        return row.is_unclaimed
          ? { line_key: row.line_key, catalog_boss_id: choice.bossID, ...mode }
          : { line_key: row.line_key, catalog_boss_id: choice.bossID, character_id: Number(choice.characterID), award_method: choice.method, ...mode }
      })
      const imported = await api.post<AddonLootImportResult[]>(`/api/v1/raids/${raidID}/addon-loot-import`, {
        payload: previewedPayload,
        selections,
        ...(isArchived ? { reason: reason.trim() } : {}),
        ...(confirmShortfall ? { confirm_ep_shortfall: true } : {}),
      })
      if (!isActive()) return
      setResults(imported)
      await onImported()
      await loadPreview(previewedPayload)
    } catch (err) {
      if (!isActive()) return
      const data = err instanceof ApiError && err.code === 'ep_shortfall' ? err.data as { shortfalls?: EpShortfall[] } | undefined : undefined
      if (data?.shortfalls?.length) setShortfalls(data.shortfalls)
      else setError(err instanceof ApiError ? err.message : 'Import fehlgeschlagen.')
    }
  })

  const choose = (row: AddonLootPreviewRow, change: Partial<Choice>) => setChoices((current) => ({ ...current, [row.line_key]: { ...current[row.line_key], ...change } }))

  return <section className="subcard addon-loot-import" aria-label="Loot aus Addon importieren">
    <h3>Loot aus Addon importieren</h3>
    <p className="muted">Den Export aus RaidLedger („EXPORT“) einfügen, prüfen und Empfänger und Vergabeart je Gegenstand wählen. Hat jemand anderes ein Item per Handel weitergegeben, hier den tatsächlichen Gewinner wählen. Locks, Enhanced-Kosten und Raidkader werden wie bei manueller Erfassung geprüft. Bereits importierte Zeilen werden übersprungen. Für jeden Boss ohne Kill wählst du die Schwierigkeit einmal. Bei einem Fehler wird der gesamte Import zurückgerollt.</p>
    {isCompleted && <p className="muted">Dieser Raid ist abgeschlossen. Wer mit dem Import Main-Spec-Loot bekommt, verliert die EP des Raidabschlusses wieder; die Korrektur wird automatisch gebucht.</p>}
    <textarea className="addon-code-export" aria-label="Loot-Export" rows={4} value={payload} disabled={pending} placeholder="RS1|LOOT|…" onChange={(e) => setPayload(e.target.value)} />
    <div className="actions">
      <button type="button" disabled={pending || !payload.trim()} onClick={() => void runPreview()}>Vorschau</button>
    </div>
    {error && <ErrorMessage>{error}</ErrorMessage>}
    {preview && <>
      {preview.warnings.map((warning) => <ErrorMessage key={warning}>{warning}</ErrorMessage>)}
      <p className="muted">Aufgezeichnet von {preview.recorder || 'unbekannt'} · {preview.rows.length} Zeilen</p>
      {missingBosses.length > 0 && <div className="inline-form" aria-label="Schwierigkeiten für neue Boss-Kills">
        {missingBosses.map((boss) => <label key={boss.boss_id}>{boss.boss_name}<select aria-label={`Schwierigkeit für ${boss.boss_name}`} disabled={pending} value={difficulties[boss.boss_id] ?? ''} onChange={(event) => setDifficulties((current) => ({ ...current, [boss.boss_id]: event.target.value }))}>
          <option value="">Schwierigkeit wählen</option>
          {boss.difficulties.map((mode) => <option key={mode} value={mode}>{({ NORMAL: 'Normal', HEROIC: 'Heroisch', HARDMODE: 'Hardmode' } as Record<string, string>)[mode] ?? mode}</option>)}
        </select></label>)}
      </div>}
      <div className="table-scroll">
        <table className="table small">
          <thead><tr><th>Übernehmen</th><th>Gegenstand</th><th>Boss</th><th>Empfänger</th><th>Vergabeart</th><th>Hinweise</th></tr></thead>
          <tbody>
            {preview.rows.map((row) => {
              const choice = choices[row.line_key]
              return <tr key={row.line_key}>
                <td><input type="checkbox" aria-label={`Zeile ${row.line_number} übernehmen`} disabled={pending || !row.is_importable} checked={choice?.isSelected ?? false} onChange={(e) => choose(row, { isSelected: e.target.checked })} /></td>
                <td>{row.item_name || 'Unbekannter Gegenstand'}{row.item_id && <span className="muted"> · {row.item_id}</span>}
                  {rollText(row) && <div className="muted">{rollText(row)}</div>}</td>
                <td className="addon-boss">{row.is_importable && row.boss_options.length > 1
                  ? <select aria-label={`Boss für Zeile ${row.line_number}`} disabled={pending} value={choice?.bossID ?? ''} onChange={(e) => choose(row, { bossID: e.target.value })}>
                    <option value="">Boss wählen</option>
                    {row.boss_options.map((boss) => <option key={boss.id} value={boss.id}>{boss.name}</option>)}
                  </select>
                  : row.boss_options.find((boss) => boss.id === row.catalog_boss_id)?.name ?? '—'}</td>
                <td>{row.is_importable && !row.is_unclaimed
                  ? <select aria-label={`Empfänger für Zeile ${row.line_number}`} disabled={pending} value={choice?.characterID ?? ''} onChange={(e) => choose(row, { characterID: e.target.value })}>
                    <option value="">Empfänger wählen</option>
                    {preview.recipient_options.map((option) => <option key={option.character_id} value={option.character_id}>{option.character_name}</option>)}
                  </select>
                  : row.character_name || row.recipient_name || '—'}
                  {row.is_importable && !row.is_unclaimed && row.recipient_name && row.recipient_name.toLocaleLowerCase('de') !== (row.character_name || '').toLocaleLowerCase('de') && <div className="muted">Addon: {row.recipient_name}</div>}
                  {stateLabels[row.state] && <div className="muted">{stateLabels[row.state]}</div>}</td>
                <td>{row.is_unclaimed ? 'Ohne Empfänger' : row.is_importable
                  ? <select aria-label={`Vergabeart für Zeile ${row.line_number}`} disabled={pending} value={choice?.method ?? row.award_method} onChange={(e) => choose(row, { method: e.target.value as AwardMethod })}>
                    {Object.entries(methodLabels).map(([method, label]) => <option key={method} value={method}>{label}</option>)}
                  </select>
                  : '—'}</td>
                <td className="addon-hints">{row.errors.length > 0
                  ? row.errors.map((text) => <ErrorMessage key={text}>{text}</ErrorMessage>)
                  : row.warnings.map((text) => <div key={text} className="muted">{text}</div>)}</td>
              </tr>
            })}
          </tbody>
        </table>
      </div>
      {isArchived && <label>Begründung (Archiv)<input aria-label="Begründung für den Lootimport" required disabled={pending} value={reason} onChange={(e) => setReason(e.target.value)} placeholder="Loot nach dem Archivieren nachgetragen" /></label>}
      {shortfalls && <EpShortfallWarning shortfalls={shortfalls} pending={pending} onConfirm={() => void apply(true)} onCancel={() => setShortfalls(null)} />}
      <div className="actions">
        <button type="button" disabled={pending || !isReady} onClick={() => void apply()}>{selectedRows.length === 1 ? '1 Gegenstand übernehmen' : `${selectedRows.length} Gegenstände übernehmen`}</button>
        {selectedRows.length > 0 && !isReady && <span className="muted">Bitte für alle ausgewählten Zeilen Boss und Empfänger wählen. Für neue Boss-Kills außerdem die Schwierigkeit wählen.{isArchived ? ' Bei archivierten Raids ist eine Begründung nötig.' : ''}</span>}
      </div>
    </>}
    {results.length > 0 && <ul className="plain-list" role="status" aria-label="Importergebnis">
      {results.map((result) => <li key={result.line_key}>Zeile {result.line_number}: {resultLabels[result.status]}{result.character_name ? ` · ${result.character_name}` : ''}{result.message ? ` · ${result.message}` : ''}</li>)}
    </ul>}
  </section>
}
