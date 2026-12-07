const assert = require('node:assert/strict')
const { test } = require('node:test')
const fs = require('node:fs')
const path = require('node:path')

const read = (relative) => fs.readFileSync(path.resolve(__dirname, '../src', relative), 'utf8')

test('candidate search is read-only while request and roster actions are explicit writes', () => {
  const panel = read('components/ReplacementSearchPanel.tsx')
  const searchStart = panel.indexOf('const search = async')
  const requestStart = panel.indexOf('const createRequest = async')
  const manualStart = panel.indexOf('const manualAssign = async')
  const decisionStart = panel.indexOf('const resolveRequest = async')
  assert.ok(searchStart >= 0 && requestStart > searchStart && manualStart > requestStart && decisionStart > manualStart)

  // The staged candidate search is an advisory GET and must not mutate a raid.
  const search = panel.slice(searchStart, requestStart)
  assert.match(search, /api\.get<ReplacementCandidate\[\]>/)
  assert.match(search, /replacement-candidates/)
  assert.doesNotMatch(search, /api\.(post|put|patch|del)</)

  // Mutations belong only to the explicit request and manual-assignment actions.
  const requestActions = panel.slice(requestStart, decisionStart)
  assert.match(requestActions, /api\.post<ReplacementRequest>/)
  assert.match(requestActions, /replacement-requests/)
  assert.match(requestActions, /api\.post<Attendance>/)
  assert.match(requestActions, /replacement-manual/)
  assert.match(panel, /Perfekter Treffer/)
  assert.match(panel, /Gleichwertige Alternative/)
  assert.match(panel, /Rollenpassende Alternative/)
  assert.match(panel, /candidate\.reasons/)
  assert.match(panel, /candidate\.warnings/)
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
  assert.match(release, /appVersion = '1\.0\.103'/)
  assert.match(release, /Ersatzanfragen, Fairness und Discord-Raidmelder/)
})
