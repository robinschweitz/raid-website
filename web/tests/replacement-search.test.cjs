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

  const search = panel.slice(searchStart, requestStart)
  assert.match(search, /api\\.get<ReplacementCandidate\\[\\]>/)
  assert.match(search, /replacement-candidates/)
  assert.doesNotMatch(search, /api\\.(post|put|patch|del)</)

  const requestActions = panel.slice(requestStart, decisionStart)
  assert.match(requestActions, /api\\.post<ReplacementRequest>/)
  assert.match(requestActions, /replacement-requests/)
  assert.match(requestActions, /api\\.post<Attendance>/)
  assert.match(requestActions, /replacement-manual/)
  assert.match(panel, /Perfekter Treffer/)
  assert.match(panel, /Gleichwertige Alternative/)
  assert.match(panel, /Rollenpassende Alternative/)
  assert.match(panel, /candidate\\.reasons/)
  assert.match(panel, /candidate\\.warnings/)
})

test('replacement controls are scoped to active raids and the effective roster permission', () => {
  const page = read('pages/RaidDetail.tsx')
  assert.match(page, /canRoster && isActiveRaid && <ReplacementSearchPanel/)
  assert.match(page, /const canDecideReplacement = canRoster/)
})

test('website inbox uses the shared error component and no Discord action', () => {
  const inbox = read('components/ReplacementRequestInbox.tsx')
  assert.match(inbox, /ReplacementRequestInbox/)
  assert.match(inbox, /ErrorMessage/)
  assert.match(inbox, /replacement-requests\\/mine/)
  assert.doesNotMatch(inbox, /Discord/)
})

test('replacement search uses the responsive icy roster design and release note', () => {
  const css = read('secondary-pages.css')
  const release = read('release.ts')
  assert.match(css, /\\.replacement-search/)
  assert.match(css, /@media \\(max-width: 650px\\)/)
  assert.match(release, /appVersion = '1\\.0\\.104'/)
  assert.match(release, /Intelligente Ersatzsuche und Ersatzanfragen/)
  assert.doesNotMatch(release, /Discord/)
})
