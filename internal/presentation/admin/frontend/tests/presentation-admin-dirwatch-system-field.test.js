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

// the Recording directories section over the two types a trunk recorder and a default
// recorder watch: a trunk-recorder row builds the System field and no Site or
// Talkgroup field, a default row still builds all three, and a trunk-recorder row
// with no system saves without a "System is required" error — the sidecar's short
// name is the fallback, so a watch names no system to be saved.

import './dom-shim.js';

import assert from 'node:assert/strict';
import test from 'node:test';

import { getAdminContext } from '../application/admin-context.js';

import '../../../common/frontend/presentation/ui/primitives.js';

import '../presentation/admin/rdio-admin-dirwatch.js';

import { connectFields, fieldMessage, findAll, texts } from './dom-shim.js';

// the one configured system the two watches resolve against
const SYSTEMS = [
  { id: 1, label: 'Test System', sites: [{ id: 10, label: 'Site One' }], talkgroups: [{ id: 100, label: 'Talkgroup One' }] },
];

// a default watch and a trunk-recorder watch: the trunk-recorder row names no
// system, the fallback the sidecar's short name stands in for
const STORED = [
  { id: 1, order: 0, directory: '/tmp/recorders/default', delay: 2000, deleteAfter: true, disabled: false, extension: 'mp3', frequency: 1, mask: '#SYS_#TG', systemId: 1, type: 'default' },
  { id: 2, order: 1, directory: '/tmp/recorders/trunk-recorder', delay: 2000, deleteAfter: true, disabled: false, extension: 'wav', type: 'trunk-recorder' },
];

const requests = [];

globalThis.fetch = async (url, options = {}) => {
  requests.push({ url, options });

  const body = options.body ? JSON.parse(options.body) : null;

  return { ok: true, status: 200, json: async () => body };
};

function seed() {
  const { store } = getAdminContext();

  store.setState({
    auth: { authenticated: true, docker: false, passwordNeedChange: false },
    alerts: {},
    'section:dirwatch': { baseline: structuredClone(STORED), working: structuredClone(STORED), dirty: false, invalid: false, conflict: false },
    'section:systems': { baseline: SYSTEMS, working: SYSTEMS, dirty: false, invalid: false, conflict: false },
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

function controlTitles(row) {
  return findAll(row, (node) => node.tag === 'rdio-form-field')
    .map((node) => texts(findAll(node, (child) => child.tag === 'label'))[0])
    .filter(Boolean);
}

function field(row, title) {
  return findAll(row, (node) => node.tag === 'rdio-form-field')
    .find((node) => texts(findAll(node, (child) => child.tag === 'label'))[0] === title);
}

function controlOf(row, title) {
  return findAll(field(row, title), (node) => ['input', 'textarea', 'rdio-select'].includes(node.tag))[0];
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

// Every message the section carries, whatever field carries it.
function messages(el) {
  return findAll(el, (node) => node.tag === 'rdio-form-field')
    .map((node) => fieldMessage(node))
    .filter(Boolean);
}

function settled() {
  return new Promise((resolve) => setImmediate(resolve));
}

test('a trunk-recorder row builds the System field and no Site or Talkgroup field', () => {
  seed();

  const el = attach();

  const trunkRecorderRow = rows(el)[1];

  assert.deepEqual(controlTitles(trunkRecorderRow), ['Type', 'Directory', 'Extension', 'System'],
    'the trunk-recorder row builds a System field the sidecar overrides and no Site or Talkgroup field the sidecar never reads');

  const options = JSON.parse(controlOf(trunkRecorderRow, 'System').getAttribute('options'));

  assert.ok(options.some(([value, label]) => value === '1' && label === 'Test System'),
    `the System field offers the configured systems, got ${JSON.stringify(options)}`);
});

test('a default row still builds System, Site and Talkgroup', () => {
  seed();

  const el = attach();

  const defaultRow = rows(el)[0];

  assert.deepEqual(controlTitles(defaultRow), ['Type', 'Directory', 'Extension', 'System', 'Site', 'Talkgroup', 'Mask', 'Frequency', 'Delay'],
    'the default row keeps the three fields its type files calls with');

  const siteOptions = JSON.parse(controlOf(defaultRow, 'Site').getAttribute('options'));

  assert.ok(siteOptions.some(([value, label]) => value === '10' && label === 'Site One'),
    `the Site field offers the selected system's sites, got ${JSON.stringify(siteOptions)}`);
});

test('a trunk-recorder row with no system saves without a System is required error', async () => {
  requests.length = 0;

  const store = seed();

  const el = attach();

  switchOff(rows(el)[1]);

  await settled();

  assert.equal(saveButton(el).disabled, false, 'the trunk-recorder row with no system holds the section back from saving');

  saveButton(el).click();

  await settled();

  const saved = requests.filter((entry) => entry.url === '/api/admin/config/dirwatch');

  assert.equal(saved.length, 1, 'the Save press sent no request');
  assert.deepEqual(messages(el), [], 'the section carries a field error on a trunk-recorder row that names no system');
  assert.equal(store.getState()['section:dirwatch'].invalid, false, 'the section reads as invalid after a trunk-recorder row saved with no system');
});
