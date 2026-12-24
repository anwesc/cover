import { test } from 'node:test'
import assert from 'node:assert/strict'
import { exportCSV, parseCSV } from '../src/csv.ts'

test('CSV preserves quotes, commas and flags', () => {
  const list = [{ value: 'x,"abc"', regex: true, ignoreCase: false }]
  assert.deepEqual(parseCSV(exportCSV(list)), list)
  assert.throws(() => parseCSV('x,abc,yes'))
  assert.match(exportCSV([{ ...list[0], value: '=1+1' }]), /'=/)
})
