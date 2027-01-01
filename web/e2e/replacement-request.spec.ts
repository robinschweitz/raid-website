import { expect, test } from '@playwright/test'
import { admin, apiAs, createMember, signIn, snapshot } from './fixtures'

// FR-13.15 to FR-13.21: staff ask a signed-up player, who takes the seat from the inbox.
test('Ersatz suchen, anfragen und annehmen', async ({ page, request, browser }, testInfo) => {
  const setup = (name: string, characterClass: string, mainSpec: string, secondSpec: string) =>
    ({ username: `ersatz-${name.toLowerCase()}`, password: `${name.toLowerCase()}-passwort-123`, name, character: `${name}char`, characterClass, mainSpec, secondSpec })
  const leaving = setup('Abgang', 'Krieger', 'Furor', 'Waffen')
  const melee = setup('Nahersatz', 'Schurke', 'Kampf', 'Meucheln')
  const ranged = setup('Fernersatz', 'Magier', 'Feuer', 'Frost')
  const [leavingIDs, meleeIDs, rangedIDs] = [await createMember(request, leaving), await createMember(request, melee), await createMember(request, ranged)]

  const api = await apiAs(request, admin)
  const me = (await (await request.get('/api/v1/auth/me')).json()).data
  const raid = await api.post('/api/v1/raids', { name: 'Ersatztest', raid_leader_id: me.id, scheduled_start: new Date(Date.now() + 3_600_000).toISOString() })
  for (const [person, bench] of [[leavingIDs, false], [rangedIDs, true], [meleeIDs, true]] as const) {
    await api.post(`/api/v1/raids/${raid.id}/attendance`, { player_id: person.playerID, character_id: person.characterID, role: 'DD', is_bench: bench })
  }

  await signIn(page, admin)
  await page.goto(`/#/raids/${raid.id}`)
  const panel = page.locator('.replacement-search')
  await panel.locator('summary').first().click()
  await panel.getByLabel('Frei werdender Platz').selectOption({ label: 'Abgangchar · Nahkampf · Abgang' })
  await expect(panel.getByText('Abgang hat nicht abgesagt.')).toBeVisible()
  await panel.getByRole('button', { name: 'Ersatz suchen' }).click()
  const candidates = panel.getByRole('list', { name: 'Ersatzkandidaten' }).getByRole('listitem')
  await expect(candidates).toHaveCount(2)
  await expect(candidates.nth(0)).toContainText('Nahersatzchar')
  await expect(candidates.nth(1)).toContainText('Fernersatzchar')
  await expect(candidates.nth(1)).toContainText('Fernkampf für einen Nahkampfplatz')
  await snapshot(page, testInfo, 'ersatz-kandidaten', panel)
  // The other damage group is only listed later; it can still be asked.
  await candidates.nth(1).getByRole('button', { name: 'Anfragen' }).click()
  await expect(panel.getByText('Wartet auf Antwort')).toBeVisible()

  const playerContext = await browser.newContext({ baseURL: testInfo.project.use.baseURL, viewport: { width: 375, height: 812 } })
  const playerPage = await playerContext.newPage()
  await signIn(playerPage, ranged)
  const inbox = playerPage.getByRole('complementary', { name: 'Ersatzanfragen' })
  await expect(inbox).toContainText('Kannst du als Fernersatzchar (Feuer) für Abgangchar einspringen?')
  await snapshot(playerPage, testInfo, 'ersatz-anfrage-mobil', inbox)
  await inbox.getByRole('button', { name: 'Annehmen' }).click()
  await expect(inbox).toContainText('Du stehst jetzt in der Aufstellung.')
  await playerContext.close()

  // The open raid page picks up the answer by itself.
  await expect(panel.getByText('Angenommen')).toBeVisible({ timeout: 15_000 })
  await expect(page.locator('.setup-melee')).not.toContainText('Abgangchar')
  await expect(page.locator('.setup-ranged')).toContainText('Fernersatzchar')
  await snapshot(page, testInfo, 'ersatz-angenommen')

  // One click on a declined player opens the search for that seat with its results.
  await api.put(`/api/v1/raids/${raid.id}/absences/${rangedIDs.playerID}`, { status: 'DECLINED', reason: '' })
  await page.reload()
  const seat = page.locator('.setup-ranged')
  await expect(seat.getByRole('button', { name: 'Auf die Bank setzen' })).toHaveCount(0)
  await snapshot(page, testInfo, 'ersatz-finden-knopf', seat)
  await seat.getByRole('button', { name: 'Ersatz finden' }).click()
  await expect(panel.locator('select').first().locator('option:checked')).toHaveText('Fernersatzchar · Fernkampf · Fernersatz · hat abgesagt')
  await expect(candidates.filter({ hasText: 'Nahersatzchar' })).toHaveCount(1)
  await expect(candidates.first()).toBeInViewport()
  await snapshot(page, testInfo, 'ersatz-finden')
})
