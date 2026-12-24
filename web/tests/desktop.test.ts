import { test } from 'node:test'
import assert from 'node:assert/strict'
import { availablePreferences, bindDesktopEvents } from '../src/desktop.ts'

test('no tray disables both hiding modes without losing other settings', () => {
  const prefs = {
    autostart: true,
    hidden: true,
    hideOnClose: true,
    notifications: true,
    tray: false,
  }
  assert.deepEqual(availablePreferences(prefs), {
    ...prefs,
    hidden: false,
    hideOnClose: false,
  })
  assert.equal(availablePreferences({ ...prefs, tray: true }).hidden, true)
})

test('desktop events accept only valid page indexes and messages, and detach', () => {
  const target = new EventTarget()
  const pages: number[] = []
  const errors: string[] = []
  let refreshes = 0
  const dispose = bindDesktopEvents(
    target,
    (p) => pages.push(p),
    (e) => errors.push(e),
    () => refreshes++,
  )
  const send = (name: string, detail: unknown) =>
    target.dispatchEvent(new CustomEvent(name, { detail }))
  for (const page of [0, 1, 2, 3, 4, -1, 0.1, '0', null])
    send('cover-page', page)
  for (const message of [null, 0, ' ', '启动失败']) send('cover-error', message)
  send('cover-refresh', null)
  assert.equal(refreshes, 5)
  dispose()
  send('cover-page', 1)
  send('cover-error', 'ignored')
  send('cover-refresh', null)
  assert.deepEqual(pages, [0, 1, 2, 3])
  assert.deepEqual(errors, ['启动失败'])
  assert.equal(refreshes, 5)
})
