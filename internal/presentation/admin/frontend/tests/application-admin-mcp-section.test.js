/*
 * *****************************************************************************
 * Copyright (C) 2019-2026 Chrystian Huot <chrystian.huot@saubeo.solutions>
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program.  If not, see <http://www.gnu.org/licenses/>
 * ****************************************************************************
 */

// the MCP Server section's slice: loaded from the section's own endpoint at
// boot, saved and reloaded through it, and never mixed into the configuration
// sections the config socket pushes.

import test from 'node:test';
import assert from 'node:assert/strict';

import { createAdminUseCases } from '../application/admin-use-cases.js';
import { createStore } from '../../../common/frontend/application/store.js';

const STORED = { enabled: true, adminKey: '11111111-2222-4333-8444-555555555555' };

function fakeStorage(token = 'jwt-0') {
  return {
    getAdminToken: () => token,
    setAdminToken() {},
    clearAdminToken() {
      token = null;
    },
  };
}

// the fake api: the MCP reads and save answer from the settings the fake holds,
// the way the server answers from the store it saved into.
function fakeApi({ mcp = STORED, mcpError = false, saveError = false } = {}) {
  const calls = [];
  const held = { ...mcp };

  return {
    calls,
    async getConfig() {
      calls.push(['getConfig']);

      return { config: {}, passwordNeedChange: false };
    },
    async getAlerts() {
      return {};
    },
    async login() {
      calls.push(['login']);

      return { token: 'jwt-1', passwordNeedChange: false };
    },
    async getMcp() {
      calls.push(['getMcp']);

      if (mcpError) throw new Error('Admin API GET /mcp: 500');

      return structuredClone(held);
    },
    async saveMcp(value) {
      calls.push(['saveMcp', structuredClone(value)]);

      if (saveError) throw new Error('Admin API PUT /mcp: 422');

      Object.assign(held, structuredClone(value));

      return structuredClone(held);
    },
    async getStatus() {
      return null;
    },
  };
}

function setup(options = {}) {
  const storage = fakeStorage();
  const api = fakeApi(options.apiOptions);
  const store = createStore({
    auth: { authenticated: false, docker: false, passwordNeedChange: false },
    todos: [],
  });

  const useCases = createAdminUseCases({ api, storage, createSocket: () => ({ connect() {}, close() {}, subscribe: () => () => {} }), store });

  return { api, store, useCases };
}

// boot reads the section's settings, and the slice the section edits starts
// from them: the switch and the key, both, with the working copy a clone the
// edits land in.
test('boot loads the MCP settings into the section slice', async () => {
  const { api, store, useCases } = setup();

  await useCases.boot();

  assert.ok(api.calls.some((call) => call[0] === 'getMcp'), 'boot never read the MCP settings');

  const slice = store.getState()['section:mcp'];

  assert.ok(slice, 'boot left the MCP section without a slice');
  assert.deepEqual(slice.baseline, STORED, 'the slice baseline is not the settings the server holds');
  assert.deepEqual(slice.working, STORED, 'the slice working copy is not the settings the server holds');
  assert.equal(slice.dirty, false, 'a freshly loaded slice is not dirty');
  assert.equal(slice.invalid, false, 'a freshly loaded slice with a stored key is not invalid');
  assert.equal(slice.conflict, false, 'a freshly loaded slice carries no conflict');
});

// a read that fails leaves the section without a slice: the card renders what
// it can and the bar stays quiet, the way a failed config read leaves the
// sections empty.
test('a failed MCP read leaves the section without a slice', async () => {
  const { store, useCases } = setup({ apiOptions: { mcpError: true } });

  await useCases.boot();

  assert.equal(store.getState()['section:mcp'], undefined, 'a failed MCP read left a slice behind');
});

// login reads the settings the way boot does: the page mounts the sections the
// moment the login lands, so the settings have to be there before the operator
// can edit them.
test('login reads the MCP settings into the section slice', async () => {
  const { api, store, useCases } = setup();

  await useCases.login('password');

  assert.ok(api.calls.some((call) => call[0] === 'getMcp'), 'login never read the MCP settings');
  assert.ok(store.getState()['section:mcp'], 'login left the MCP section without a slice');
});

// the save goes to the section's own endpoint — not the configuration section
// endpoint — and the slice takes the server's answer: what the store holds after
// the save is what the section shows.
test('saving the section sends the working copy to the MCP endpoint and takes the server answer', async () => {
  const { api, store, useCases } = setup();

  await useCases.boot();

  useCases.setSectionWorking('mcp', { enabled: false, adminKey: '9b2f6c1a-4d8e-4f3b-a7c5-0e1d2b3f4a56' });

  assert.equal(await useCases.saveSection('mcp'), true, 'the save was refused');

  const saved = api.calls.filter((call) => call[0] === 'saveMcp');

  assert.equal(saved.length, 1, `the save reached the MCP endpoint ${saved.length} times`);
  assert.deepEqual(saved[0][1], { enabled: false, adminKey: '9b2f6c1a-4d8e-4f3b-a7c5-0e1d2b3f4a56' }, 'the save did not send what the working copy held');

  assert.ok(!api.calls.some((call) => call[0] === 'saveSection'), 'the save went through the configuration section endpoint instead of the MCP one');

  const slice = store.getState()['section:mcp'];

  assert.deepEqual(slice.baseline, { enabled: false, adminKey: '9b2f6c1a-4d8e-4f3b-a7c5-0e1d2b3f4a56' }, 'the slice did not take the server answer as its baseline');
  assert.equal(slice.dirty, false, 'the slice is still dirty after the server answered the save');
});

// the section cannot be saved keyless — the server refuses the save — so the
// slice carries the invalid flag and the save is refused before it is sent.
test('a keyless working copy is held before the save is sent', async () => {
  const { api, useCases } = setup();

  await useCases.boot();

  useCases.setSectionWorking('mcp', { enabled: true, adminKey: '' });
  useCases.setSectionInvalid('mcp', true);

  assert.equal(await useCases.saveSection('mcp'), false, 'the keyless save was sent');
  assert.ok(!api.calls.some((call) => call[0] === 'saveMcp'), 'the keyless save reached the server');
});

// the reload reads the section's endpoint again, the way the conflict banner's
// reload does for the other sections.
test('reloading the section reads the MCP endpoint and takes its answer', async () => {
  const { api, store, useCases } = setup();

  await useCases.boot();

  store.setState({
    'section:mcp': {
      baseline: STORED,
      working: { ...STORED },
      dirty: false,
      invalid: false,
      conflict: true,
    },
  });

  assert.equal(await useCases.reloadSection('mcp'), true, 'the reload was refused');

  assert.ok(api.calls.some((call) => call[0] === 'getMcp'), 'the reload did not read the MCP endpoint');

  const slice = store.getState()['section:mcp'];

  assert.equal(slice.conflict, false, 'the reload left the conflict standing');
  assert.deepEqual(slice.working, STORED, 'the reload did not take the server answer');
});

// discard returns the working copy to what the server holds, clearing the
// invalid flag with it.
test('discarding the section restores the stored settings', async () => {
  const { store, useCases } = setup();

  await useCases.boot();

  useCases.setSectionWorking('mcp', { enabled: false, adminKey: '' });
  useCases.setSectionInvalid('mcp', true);

  useCases.discardSection('mcp');

  const slice = store.getState()['section:mcp'];

  assert.deepEqual(slice.working, STORED, 'the discard did not restore the stored settings');
  assert.equal(slice.dirty, false, 'the discard left the section dirty');
  assert.equal(slice.invalid, false, 'the discard left the invalid flag standing');
});