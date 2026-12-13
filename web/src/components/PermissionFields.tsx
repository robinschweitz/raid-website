import { allActions, groups, has, summary, withBit } from '../raidPermissionTasks'
export type PermissionPolicy = { allowed: number; assigned_only: boolean }

export function Checks({ value, ceiling, onChange }: { value: number; ceiling: number; onChange: (v: number) => void }) {
  return <>{groups.map(g => <fieldset key={g.label}><legend>{g.label} · {summary(value, g)}</legend>
    {g.actions.map(([bit, label]) => <label key={bit} className="check"><input type="checkbox" checked={has(value, bit)} disabled={!has(ceiling, bit)} onChange={e => onChange(withBit(value, bit, e.target.checked))} /> {label}</label>)}
  </fieldset>)}</>
}

export function PolicyFields({ policy, change }: { policy: PermissionPolicy; change: (p: PermissionPolicy) => void }) {
  return <><label>Geltungsbereich <select value={policy.assigned_only ? 'assigned' : 'all'} onChange={e => change({ ...policy, assigned_only: e.target.value === 'assigned' })}><option value="all">Alle Raids</option><option value="assigned">Nur eigene Termine und Vertretungen</option></select></label>
    <Checks value={policy.allowed} ceiling={allActions} onChange={allowed => change({ ...policy, allowed })} /></>
}
