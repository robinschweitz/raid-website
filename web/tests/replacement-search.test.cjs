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
  assert.ok(search.includes('api.get<ReplacementCandidate[]>'))
  assert.ok(search.includes('replacement-candidates'))
  assert.doesNotMatch(search, /api\.(post|put|patch|del)</)

  const requestActions = panel.slice(requestStart, decisionStart)
  assert.ok(requestActions.includes('api.post<ReplacementRequest>'))
  assert.ok(requestActions.includes('replacement-requests'))
  assert.ok(requestActions.includes('api.post<Attendance>'))
  assert.ok(requestActions.includes('replacement-manual'))
  assert.ok(panel.includes('Perfekter Treffer'))
  assert.ok(panel.includes('Gleichwertige Alternative'))
  assert.ok(panel.includes('Rollenpassende Alternative'))
  assert.ok(panel.includes('candidate.reasons'))
  assert.ok(panel.includes('candidate.warnings'))
})

test('replacement controls are scoped to active raids and the effective roster permission', () => {
  const page = read('pages/RaidDetail.tsx')
  assert.ok(page.includes('canReplace && isActiveRaid && <ReplacementSearchPanel'))
  assert.ok(page.includes('const canDecideReplacement = canReplace'))
  assert.ok(page.includes('mask & (1 << 7)'))
  assert.ok(page.includes('raid?.staff_actions ?? 0x7fffffff'))
})

test('website inbox uses the shared error component and no Discord action', () => {
  const inbox = read('components/ReplacementRequestInbox.tsx')
  assert.ok(inbox.includes('ReplacementRequestInbox'))
  assert.ok(inbox.includes('ErrorMessage'))
  assert.ok(inbox.includes('/api/v1/replacement-requests/mine'))
  assert.ok(!inbox.includes('Discord'))
})

test('replacement search uses the responsive icy roster design and release note', () => {
  const css = read('secondary-pages.css')
  const release = read('release.ts')
  assert.ok(css.includes('.replacement-search'))
  assert.ok(css.includes('@media (max-width: 650px)'))
  assert.ok(release.includes("appVersion = '1.0.105'"))
  assert.ok(release.includes('Intelligente Ersatzsuche und Ersatzanfragen'))
  assert.ok(!release.includes('Discord'))
})
