import { expect, test } from '@playwright/test'
import { createMember, signIn, snapshot } from './fixtures'

// FR-16.9: the EP standing finds a player by player name, and for signed-in
// viewers also by character name.
const searched = { username: 'e2e-ep-suche', password: 'ep-suche-password', name: 'Kontoname', character: 'Twinkname', characterClass: 'Magier', mainSpec: 'Feuer', secondSpec: 'Frost' }

test('EP-Stand: Suche nach Spieler- und Charaktername', async ({ page, request }, testInfo) => {
  await createMember(request, searched)
  const row = page.getByRole('row', { name: /Kontoname/ })
  const search = page.getByLabel('Spieler suchen')

  await page.goto('/#/punkte')
  await search.fill('kontoname')
  await expect(row).toBeVisible()
  await search.fill('twinkname')
  await expect(page.getByText(/^0 von \d+ Spielern gefunden\.$/)).toBeVisible()

  await signIn(page, searched)
  await page.goto('/#/punkte')
  await search.fill('TWINKNAME')
  await expect(row).toContainText('Twinkname')
  await expect(page.getByText(/^1 von \d+ Spielern gefunden\.$/)).toBeVisible()
  await snapshot(page, testInfo, 'ep-stand-suche')
})
