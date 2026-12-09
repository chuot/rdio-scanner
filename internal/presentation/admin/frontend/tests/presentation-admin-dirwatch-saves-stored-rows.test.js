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

// the Recording directories section over the rows a carried-over deployment stores:
// a watch with no frequency and a watch with no mask must load accepted, take a
// change, and save without the section inventing a frequency for them.

import './dom-shim.js';

import assert from 'node:assert/strict';
import test from 'node:test';

import { getAdminContext } from '../application/admin-context.js';
import { normalizeDirwatchRow } from '../domain/dirwatch.js';

import '../../../common/frontend/presentation/ui/primitives.js';

import '../presentation/admin/rdio-admin-dirwatch.js';

import { connectFields, findAll } from './dom-shim.js';

// the two stored watches in the shape the configuration answer hands them: frequency
// at the zero value the reader leaves it at, one mask empty, and the delay such a
// deployment stores rather than the one this section writes.
const STORED = [
  { id: 2, order: 1, directory: '/tmp/recorders/Laurentides', delay: 2000, deleteAfter: true, disabled: false, extension: 'mp3', frequency: 0, mask: 'laurentides_#DATE_#TIME_#TGHZ', systemId: 6, type: 'default' },
  { id: 3, order: 2, directory: '/tmp/recorders/sdrtrunk', delay: 2000, deleteAfter: true, disabled: false, extension: 'mp3', frequency: 0, mask: '', type: 'sdr-trunk' },
];

const requests = [];

globalThis.fetch = async (url, options = {}) => {
  requests.push({ url, options });

  const body = options.body ? JSON.parse(options.body) : null;

  return { ok: true, status: 200, json: async () => body };
};

// the section holds what the loader hands it: the stored rows through the load rule.
function seed() {
  const { store } = getAdminContext();

  const baseline = STORED.map((row) => normalizeDirwatchRow(row));

  store.setState({
    auth: { authenticated: true, docker: false, passwordNeedChange: false },
    alerts: {},
    'section:dirwatch': { baseline, working: structuredClone(baseline), dirty: false, invalid: false, conflict: false },
    'section:systems': { baseline: [], working: [], dirty: false, invalid: false, conflict: false },
  });

  return store;
}

function attach() {
  const el = new (customElements.get('rdio-admin-dirwatch'))();

  el.connectedCallback();
  connectFields(el);

  return el;
}

function rows(el) {
  return findAll(el, (node) => node.className?.split(/\s+/).includes('rdio-admin-row'));
}

// the warning icon a row panel is showing
function marker(row) {
  return findAll(row, (node) => node.className?.split(/\s+/).includes('row-invalid') && node.hidden !== true)[0] ?? null;
}

function bar(el) {
  const node = findAll(el, (entry) => entry.tag === 'rdio-admin-section-bar')[0];

  node.connectedCallback();

  return node;
}

function saveButton(el) {
  return findAll(bar(el), (node) => node.tag === 'button' && node.className.split(/\s+/).includes('save'))[0];
}

// the row's Disabled switch, thrown the way the operator throws it
function switchOff(row) {
  const host = findAll(row, (node) => node.tag === 'rdio-toggle')[0];

  host.connectedCallback();

  findAll(host, (node) => node.tag === 'button' && node.getAttribute('role') === 'switch')[0].click();
}

function controlTitles(row) {
  return findAll(row, (node) => node.tag === 'rdio-form-field')
    .map((node) => findAll(node, (child) => child.tag === 'label')[0]?.textContent)
    .filter(Boolean);
}

function settled() {
  return new Promise((resolve) => setImmediate(resolve));
}

test('both stored rows load accepted: neither carries the warning icon', () => {
  seed();

  const panels = rows(attach());

  assert.equal(panels.length, 2, 'the section builds one panel per stored watch');
  assert.equal(marker(panels[0]), null, 'the watch the server answers with frequency 0 is marked as a row to correct');
  assert.equal(marker(panels[1]), null, 'the watch the server answers with an empty mask is marked as a row to correct');
});

test('the stored rows build the fields their types have, and the section is quiet', () => {
  seed();

  const el = attach();

  assert.deepEqual(controlTitles(rows(el)[0]), ['Type', 'Directory', 'Extension', 'System', 'Site', 'Talkgroup', 'Mask', 'Frequency', 'Delay']);
  assert.deepEqual(controlTitles(rows(el)[1]), ['Type', 'Directory'], 'the tag-parsing row builds a field its type has no value for');
  assert.equal(saveButton(el).disabled, true, 'a section that holds no change asks for nothing');
});

test('switching both stored watches off enables Save', async () => {
  const store = seed();

  const el = attach();

  for (const panel of rows(el)) switchOff(panel);

  await settled();

  const slice = store.getState()['section:dirwatch'];

  assert.equal(slice.dirty, true, 'the two switches are a change the section does not see');
  assert.equal(slice.invalid, false, 'the stored rows are held as rows to correct');
  assert.equal(saveButton(el).disabled, false, 'the stored rows leave Save out of reach, so the section cannot be saved');
});

test('saving the two stored rows sends the switches, the masks as they were, and no frequency', async () => {
  requests.length = 0;

  const store = seed();

  const el = attach();

  for (const panel of rows(el)) switchOff(panel);

  await settled();

  saveButton(el).click();

  await settled();

  const saved = requests.filter((entry) => entry.url === '/api/admin/config/dirwatch');

  assert.equal(saved.length, 1, 'the Save press sent no request');
  assert.equal(saved[0].options.method, 'PUT');

  const body = JSON.parse(saved[0].options.body);

  assert.deepEqual(body.map((row) => row.disabled), [true, true], 'the switches the operator threw do not reach the server');
  assert.deepEqual(body.map((row) => row.mask), ['laurentides_#DATE_#TIME_#TGHZ', ''], 'a watch with no mask saves as a watch with no mask');
  assert.deepEqual(body.map((row) => row.directory), ['/tmp/recorders/Laurentides', '/tmp/recorders/sdrtrunk']);

  for (const row of body) {
    assert.equal(Object.hasOwn(row, 'frequency'), false, `the save stores ${JSON.stringify(row.directory)} with a frequency it never had`);
  }

  const slice = store.getState()['section:dirwatch'];

  assert.equal(slice.dirty, false, 'the section still asks to be saved after its save landed');
  assert.equal(slice.invalid, false);

  for (const panel of rows(el)) {
    assert.equal(marker(panel), null, 'the saved rows read back as rows to correct');
  }
});
