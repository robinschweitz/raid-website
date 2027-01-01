import { expect, test } from '@playwright/test'

// ADR 083: the guide is reachable before an account exists, from the login card,
// and every screenshot it shows actually loads.
test('Anleitung ist ohne Login erreichbar und zeigt alle Bilder', async ({ page }, testInfo) => {
  await page.goto('/#/raids')
  await page.getByRole('link', { name: 'Anleitung mit Bildern lesen' }).click()
  await expect(page.getByRole('heading', { name: 'Anleitung', level: 1 })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Konto bekommen und einloggen' })).toBeVisible()

  await page.getByRole('button', { name: /Raidleitung/ }).click()
  await expect(page.getByRole('heading', { name: 'Raids anlegen und vorausplanen' })).toBeInViewport()

  const images = page.locator('.guide-shot img')
  const count = await images.count()
  expect(count).toBeGreaterThan(20)
  for (let index = 0; index < count; index += 1) {
    const image = images.nth(index)
    await image.scrollIntoViewIfNeeded()
    await expect.poll(() => image.evaluate((element: HTMLImageElement) => element.complete && element.naturalWidth)).toBe(1280)
  }
  for (const image of await page.locator('.push-guide-screen > img').all()) {
    await image.scrollIntoViewIfNeeded()
    await expect.poll(() => image.evaluate((element: HTMLImageElement) => element.complete && element.naturalWidth)).toBe(780)
  }
  await page.getByRole('heading', { name: 'Anleitung', level: 1 }).scrollIntoViewIfNeeded()
  await testInfo.attach('anleitung', { body: await page.screenshot(), contentType: 'image/png' })
})

// FR-28.6: the chapter has its own address, also without a session and on a phone.
test('Das Nachrichten-Kapitel öffnet direkt und passt aufs Handy', async ({ page }, testInfo) => {
  await page.setViewportSize({ width: 375, height: 812 })
  await page.goto('/#/anleitung/nachrichten')
  await expect(page.getByRole('heading', { name: 'Nachrichten aufs Handy und am PC' })).toBeInViewport()
  await page.getByRole('button', { name: 'Ich sitze am PC' }).click()
  await expect(page.getByRole('heading', { name: 'Am PC', exact: true })).toBeInViewport()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375)
  await testInfo.attach('nachrichten', { body: await page.screenshot(), contentType: 'image/png' })
})
