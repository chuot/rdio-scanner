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

// the MCP Server section's controls: the enable switch bound to the stored
// setting, and the administrator key field showing the stored key in the open
// with a copy control that takes it to the clipboard and a regenerate control
// that draws a new one into the field. Every control edits the section's slice
// the way the other sections' controls edit theirs.

import './dom-shim.js';

import assert from 'node:assert/strict';
import test from 'node:test';

import { getAdminContext } from '../application/admin-context.js';

import '../presentation/admin/section-shell.js';
import '../presentation/admin/rdio-admin-mcp.js';

import { findAll, keystroke } from './dom-shim.js';

// The stored key the sections below start from, and the two draws the
// regeneration readings script: sixteen bytes each, already carrying the
// version and variant nibbles a version-4 UUID fixes, so the key is those bytes
// read as hexadecimal and cut into the UUID's five groups.
const STORED_KEY = 'a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d';
const STORED_BYTES = [0xa1, 0xb2, 0xc3, 0xd4, 0xe5, 0xf6, 0x4a, 0x7b, 0x8c, 0x9d, 0x0e, 0x1f, 0x2a, 0x3b, 0x4c, 0x5d];
const ANOTHER_KEY_BYTES = [0x10, 0x21, 0x32, 0x43, 0x54, 0x65, 0x47, 0x87, 0x88, 0xa9, 0xba, 0xcb, 0xdc, 0xed, 0xfe, 0xef];

const UUID_V4 = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

function uuidForm(bytes) {
  const hex = bytes.map((byte) => byte.toString(16).padStart(2, '0')).join('');

  return [hex.slice(0, 8), hex.slice(8, 12), hex.slice(12, 16), hex.slice(16, 20), hex.slice(20)].join('-');
}

const ANOTHER_KEY = uuidForm(ANOTHER_KEY_BYTES);

// the browser's crypto object, swapped for the test's source for the length of
// one reading: the section draws through the browser's crypto object, exactly
// as the API keys section's draw does.
const realCrypto = Object.getOwnPropertyDescriptor(globalThis, 'crypto');

async function drawn(source, reading) {
  Object.defineProperty(globalThis, 'crypto', { value: source, configurable: true, writable: true });

  try {
    return await reading();
  } finally {
    Object.defineProperty(globalThis, 'crypto', realCrypto);
  }
}

// a source answering the byte batches in order, one batch per draw: the source
// the regeneration readings hold the draws with.
function scriptedSource(...batches) {
  let batch = 0;

  return {
    getRandomValues(bytes) {
      const scripted = batches[batch++];

      if (!scripted) return new Uint8Array(0);

      for (let index = 0; index < bytes.length; index++) bytes[index] = scripted[index];

      return bytes;
    },
  };
}

// a source that cannot draw at all: it answers nothing usable.
function refusingSource() {
  return {
    getRandomValues() {
      throw new Error('the browser refused to draw');
    },
  };
}

function seed(settings = { enabled: true, adminKey: STORED_KEY }) {
  const { store } = getAdminContext();

  store.setState({
    auth: { authenticated: true, docker: false, passwordNeedChange: false },
    'section:mcp': {
      baseline: { ...settings },
      working: { ...settings },
      dirty: false,
      invalid: false,
      conflict: false,
    },
  });

  return store;
}

function attach() {
  const el = new (customElements.get('rdio-admin-mcp'))();

  el.connectedCallback();

  return el;
}

function toggleOf(el) {
  return findAll(el, (node) => node.tag === 'rdio-toggle')[0];
}

function keyField(el) {
  return findAll(el, (node) => node.tag === 'rdio-form-field')[0];
}

function keyInput(el) {
  return keyField(el)?.querySelector('input');
}

function inlineControls(el) {
  return findAll(
    findAll(keyField(el), (node) => node.tag === 'div' && (node.className ?? '').split(/\s+/).includes('field-inline'))[0],
    (node) => node.tag === 'button',
  );
}

function named(control) {
  return control?.getAttribute('aria-label') ?? '';
}

function slice(store) {
  return store.getState()['section:mcp'];
}

// --- the enable switch -----------------------------------------------------

test('the section carries the enable switch, checked as the stored setting is', () => {
  const store = seed();
  const el = attach();

  const toggle = toggleOf(el);

  assert.ok(toggle, 'the section carries no enable switch');
  assert.equal(toggle.checked, true, 'the switch does not show the stored setting as on');
  assert.ok(named(toggle), 'the switch carries no accessible name');

  // and off in the store is off on the page.
  seed({ enabled: false, adminKey: STORED_KEY });

  const off = attach();

  assert.equal(toggleOf(off).checked, false, 'the switch shows an off setting as on');
});

test('flipping the switch edits the section the way the other sections edit theirs', () => {
  const store = seed();
  const el = attach();

  const toggle = toggleOf(el);

  toggle.dispatchEvent({ type: 'change', detail: false, target: toggle });

  const after = slice(store);

  assert.equal(after.working.enabled, false, 'flipping the switch did not land in the working copy');
  assert.equal(after.baseline.enabled, true, 'flipping the switch moved the baseline');
  assert.equal(after.dirty, true, 'flipping the switch left the section clean');
});

// --- the key field ---------------------------------------------------------

test('the key field shows the stored key in the open', () => {
  seed();
  const el = attach();

  const input = keyInput(el);

  assert.ok(input, 'the section carries no key field');
  assert.equal(input.value, STORED_KEY, 'the key field does not hold the stored key');
  assert.notEqual(input.type, 'password', `the key field is a ${input.type} input: the key is the credential the call history answers with, and it shows`);
});

test('the key field carries the copy and regenerate controls', () => {
  seed();
  const el = attach();

  const controls = inlineControls(el);

  assert.deepEqual(
    controls.map(named),
    ['Copy key to clipboard', 'Regenerate key'],
    `the key field's controls are not the copy and regenerate pair: ${JSON.stringify(controls.map(named))}`,
  );
});

test('the stored key and the new slice ride the element across the rebuilds the store causes', () => {
  const store = seed();
  const el = attach();

  // a save's answer lands from outside the element: the section rebuilds from
  // the new slice, and the key the field holds stays in the open.
  store.setState({
    'section:mcp': {
      baseline: { enabled: false, adminKey: STORED_KEY },
      working: { enabled: false, adminKey: STORED_KEY },
      dirty: false,
      invalid: false,
      conflict: false,
    },
  });

  const input = keyInput(el);

  assert.notEqual(input.type, 'password', `the rebuild masked the key: the field is a ${input.type} input`);
  assert.equal(input.value, STORED_KEY, 'the rebuild lost the stored key');
  assert.equal(toggleOf(el).checked, false, 'the rebuild did not take the new slice for the switch');
});

test('the regenerate control draws a new key into the field and the section', async () => {
  const store = seed();
  const el = attach();

  // the first draw would answer the stored key itself: the section holds the key
  // the field carries, so the draw answers a different one instead.
  await drawn(scriptedSource(STORED_BYTES, ANOTHER_KEY_BYTES), async () => {
    inlineControls(el)[1].click();
  });

  const input = keyInput(el);

  assert.ok(UUID_V4.test(input.value), `the regenerate control did not draw a version-4 UUID: "${input.value}"`);
  assert.equal(input.value, ANOTHER_KEY, 'the regenerate control did not draw past the key the field already held');

  const after = slice(store);

  assert.equal(after.working.adminKey, ANOTHER_KEY, 'the drawn key did not land in the working copy');
  assert.equal(after.dirty, true, 'the regeneration left the section clean');
});

test('a regeneration the source cannot answer leaves the stored key standing', async () => {
  const store = seed();
  const el = attach();

  await drawn(refusingSource(), async () => {
    inlineControls(el)[1].click();
  });

  assert.equal(keyInput(el).value, STORED_KEY, 'the failed regeneration did not leave the stored key standing');
  assert.equal(slice(store).dirty, false, 'the failed regeneration marked the section dirty');
});

test('clearing the key marks the section invalid, and filling it again clears the mark', () => {
  const store = seed();
  const el = attach();

  const input = keyInput(el);

  keystroke(input, '');

  assert.equal(slice(store).invalid, true, 'an empty key did not mark the section invalid');
  assert.equal(slice(store).working.adminKey, '', 'the emptied key did not land in the working copy');

  keystroke(input, STORED_KEY);

  assert.equal(slice(store).invalid, false, 'a filled key left the invalid mark standing');
});

// --- the section without a slice -------------------------------------------

test('without a slice the section carries no controls', () => {
  getAdminContext().store.setState({
    auth: { authenticated: true, docker: false, passwordNeedChange: false },
    'section:mcp': undefined,
  });

  const el = attach();

  assert.equal(toggleOf(el), undefined, 'a section without settings carries a switch');
  assert.equal(keyInput(el), undefined, 'a section without settings carries a key field');
});
