import { test } from 'node:test'
import assert from 'node:assert/strict'
import { address, parseRules, mergeRules, newProvider } from '../src/domain.ts'

test('client bases', () => {
  for (const protocol of ['responses', 'chat'] as const)
    assert.equal(address(9222, protocol), 'http://127.0.0.1:9222/v1')
  assert.equal(address(9222, 'messages'), 'http://127.0.0.1:9222')
})
test('TXT trims blank lines, preserves literals and strips BOM', () => {
  assert.deepEqual(parseRules('\ufeff[abc]\r\n  \n', false), [
    { value: '[abc]', regex: false, ignoreCase: false },
  ])
})
test('JSON roundtrip; only exact duplicate rules merge', () => {
  const list = parseRules(
    '["abc",{"value":"abc","regex":true},{"value":"abc","ignoreCase":true}]',
    true,
  )
  assert.equal(list.length, 3)
  assert.deepEqual(
    mergeRules(list, parseRules(JSON.stringify(list), true)),
    list,
  )
})
test('reject malformed imports atomically', () => {
  for (const value of [
    '{}',
    '["a",null]',
    '[" "]',
    '[{"value":"x","regex":1}]',
  ])
    assert.throws(() => parseRules(value, true))
})

test('new provider defaults to saving its key', () => {
  const p = newProvider('draft-id')
  assert.equal(p.id, 'draft-id')
  assert.equal(p.persist, true)
  assert.equal(p.native, false)
})
