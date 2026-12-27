import { characterClassName } from './characterTheme'
import type { Attendance } from './types'

export const rosterGroups = [
  { role: 'TANK', label: 'Tanks', symbol: '◇' },
  { role: 'HEAL', label: 'Heiler', symbol: '+' },
  { role: 'MELEE', label: 'MDD · Nahkampf', symbol: '⚔' },
  { role: 'RANGED', label: 'RDD · Fernkampf', symbol: '◎' },
  { role: 'UNKNOWN', label: 'Schaden · unklar', symbol: '?' },
] as const

type RosterGroup = typeof rosterGroups[number]['role']

export function rosterGroup(row: Pick<Attendance, 'role' | 'class' | 'spec'>): RosterGroup {
  if (row.role === 'TANK' || row.role === 'HEAL') return row.role
  const characterClass = characterClassName(row.class?.trim() ?? '')
  const spec = row.spec?.trim()
  switch (characterClass) {
    case 'class-deathknight':
      return ['Blut (DD)', 'Frost', 'Unheilig'].includes(spec ?? '') ? 'MELEE' : 'UNKNOWN'
    case 'class-warrior':
      return ['Waffen', 'Furor'].includes(spec ?? '') ? 'MELEE' : 'UNKNOWN'
    case 'class-paladin':
      return spec === 'Vergeltung' ? 'MELEE' : 'UNKNOWN'
    case 'class-rogue':
      return ['Meucheln', 'Kampf', 'Täuschung'].includes(spec ?? '') ? 'MELEE' : 'UNKNOWN'
    case 'class-hunter':
      return ['Tierherrschaft', 'Treffsicherheit', 'Überleben'].includes(spec ?? '') ? 'RANGED' : 'UNKNOWN'
    case 'class-mage':
      return ['Arkan', 'Feuer', 'Frost'].includes(spec ?? '') ? 'RANGED' : 'UNKNOWN'
    case 'class-priest':
      return spec === 'Schatten' ? 'RANGED' : 'UNKNOWN'
    case 'class-warlock':
      return ['Gebrechen', 'Dämonologie', 'Zerstörung'].includes(spec ?? '') ? 'RANGED' : 'UNKNOWN'
    case 'class-druid':
      if (spec?.startsWith('Wilder Kampf')) return 'MELEE'
      if (spec?.startsWith('Gleichgewicht')) return 'RANGED'
      return 'UNKNOWN'
    case 'class-shaman':
      if (spec === 'Verstärkung') return 'MELEE'
      if (spec === 'Elementar') return 'RANGED'
      return 'UNKNOWN'
    default:
      return 'UNKNOWN'
  }
}
