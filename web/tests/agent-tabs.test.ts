import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const app = readFileSync(new URL('../src/App.vue', import.meta.url), 'utf8');

test('refresh registers per-profile DSH agent tabs', () => {
  assert.match(app, /state\.value = data;\s*\n\s*syncAgentClients\(data\.dshProfiles,/);
  assert.match(app, /v-for="\(label, id\) in visibleClients"/);
});

test('closes the agent visibility menu on outside click and Escape', () => {
  assert.match(app, /ref="agentVisibilityRef"/);
  assert.match(app, /window\.addEventListener\('pointerdown', closeAgentVisibilityOnOutside\)/);
  assert.match(app, /window\.addEventListener\('keydown', closeAgentVisibilityOnEscape\)/);
});
