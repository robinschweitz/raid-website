/** Folds case, outer spaces and accents, so "bela" finds "Béla". */
export function searchKey(value: string): string {
  return value.trim().toLocaleLowerCase('de-DE').normalize('NFD').replace(/[\u0300-\u036f]/g, '')
}
