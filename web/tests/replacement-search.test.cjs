const assert = require('node:assert/strict')
const { test } = require('node:test')
const fs = require('node:fs')
const path = require('node:path')

const read = (relative) => fs.readFileSync(path.resolve(__dirname, '../src', relative), 'utf8')

test('the candidate search only reads; requests and roster changes are separate writes (FR-13.18)', () => {
  const panel = read('components/ReplacementSearchPanel.tsx')
  const search = panel.slice(panel.indexOf('const loadCandidates ='), panel.indexOf('const candidateBody ='))
  assert.ok(search.includes('replacement-candidates'))
  assert.doesNotMatch(search, /api\.(post|put|patch|del)\b/)
})

test('the panel needs the single action "Aufstellung ergänzen" on an active raid (FR-13.15)', () => {
  const page = read('pages/RaidDetail.tsx')
  assert.ok(page.includes('const canReplace = hasPermission(mask, actionBits.addAttendance) && isActiveRaid'))
  assert.ok(page.includes('{canReplace && <ReplacementSearchPanel'))
})

test('the inbox is not shown in the support view, which may not answer requests', () => {
  assert.ok(read('App.tsx').includes('{player && !supportSession() && <ReplacementRequestInbox />}'))
})
