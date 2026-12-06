const assert = require('node:assert/strict')
const { test } = require('node:test')
const fs = require('node:fs')
const path = require('node:path')

const read = (relative) => fs.readFileSync(path.resolve(__dirname, '../src', relative), 'utf8')

test('replacement search is a read-only request with staged candidate explanations', () => {
  const panel = read('components/ReplacementSearchPanel.tsx')
  assert.match(panel, /api\.get<ReplacementCandidate\[]>/)
  assert.match(panel, /replacement-candidates/)
  assert.match(panel, /Perfekter Treffer/)
  assert.match(panel, /Gleichwertige Alternative/)
  assert.match(panel, /Rollenpassende Alternative/)
  assert.match(panel, /candidate\.reasons/)
  assert.match(panel, /candidate\.warnings/)
  assert.doesNotMatch(panel, /api\.(post|put|patch|del)</)
})

test('replacement search is visible only to staff with roster rights in an active raid', () => {
  const page = read('pages/RaidDetail.tsx')
  assert.match(page, /canRoster && isActiveRaid && <ReplacementSearchPanel/)
  assert.match(page, /classSpecs=\{classSpecs\}/)
})

test('replacement search uses the responsive icy roster design and release note', () => {
  const css = read('secondary-pages.css')
  const release = read('release.ts')
  assert.match(css, /\.replacement-search/)
  assert.match(css, /@media \(max-width: 650px\)/)
  assert.match(release, /appVersion = '1\.0\.102'/)
  assert.match(release, /Intelligente Ersatzsuche im Raid/)
})
