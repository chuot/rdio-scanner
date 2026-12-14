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

// the Tools CSV import applies in one click: the click stores the groups, the
// tags and the merged list through the endpoints that already exist, and the
// Systems working copy is left alone. Staging the rows there was the defect —
// the Systems save strips them before its request, and the re-seed after the
// save erases them without a word.

import './dom-shim.js';

import assert from 'node:assert/strict';
import test from 'node:test';

import { getAdminContext } from '../application/admin-context.js';

import '../presentation/admin/rdio-admin-tools.js';

import { findAll } from './dom-shim.js';

// the test records every request the page makes; no server. One URL can be
// made to fail, so a rejected stage can be witnessed.
const requests = [];

let failUrl = null;

// the groups and tags every test seeds: the server's id counters start one
// past these, the way the tables name rows after the ids they hold.
const seededGroups = [{ id: 1, label: 'Dispatch' }];
const seededTags = [{ id: 2, label: 'Law' }];

// the server names the rows it stores: a row submitted without an id is
// inserted, and the table's counter — one past the ids the section holds —
// names it; the answer is the section as stored. Every other request answers
// with what it was sent.
function storedAnswer(url, submitted) {
  const seeded = url === '/api/admin/config/groups' ? seededGroups : url === '/api/admin/config/tags' ? seededTags : null;

  if (!seeded || !Array.isArray(submitted)) return submitted;

  let counter = seeded.reduce((prev, row) => (row.id >= prev ? row.id + 1 : prev), 1);

  return submitted.map((row) => (row.id ? row : { ...row, id: counter++ }));
}

globalThis.fetch = async (url, options = {}) => {
  requests.push({ url, options });

  if (url === failUrl) return { ok: false, status: 400 };

  const answer = storedAnswer(url, options.body ? JSON.parse(options.body) : undefined);

  return { ok: true, status: 200, json: async () => answer };
};

function systems() {
  return [
    {
      id: 1,
      label: 'Grand Metro',
      order: 1,
      systemRef: 10001,
      blacklists: '',
      sites: [{ id: 4, label: 'Metro East', order: 1, siteRef: 101 }],
      talkgroups: [{ id: 1, label: 'Dispatch 1', name: 'Dispatch 1', order: 1, groupIds: [1], tagId: 2 }],
      units: [{ id: 7, label: 'Car 1', order: 1, unitRef: 1001 }],
    },
  ];
}

function seed({ dirtyTalkgroups = false } = {}) {
  const { store } = getAdminContext();

  const groups = structuredClone(seededGroups);
  const tags = structuredClone(seededTags);
  const config = {
    access: [],
    apikeys: [],
    dirwatch: [],
    downstreams: [],
    groups: structuredClone(groups),
    options: {},
    systems: structuredClone(systems()),
    tags: structuredClone(tags),
  };

  const state = {
    auth: { authenticated: true, docker: false, passwordNeedChange: false },
    config,
    alerts: {},
  };

  for (const level of ['sites', 'talkgroups', 'units']) {
    for (const system of systems()) {
      state[`subsection:${level}:${system.id}`] = {
        baseline: structuredClone(system[level]),
        working: structuredClone(system[level]),
        dirty: level === 'talkgroups' && dirtyTalkgroups,
        invalid: false,
        conflict: false,
      };
    }
  }

  state['blacklists:1'] = { systemId: 1, baseline: '', working: '', dirty: false, invalid: false, conflict: false };

  state['section:systems'] = { baseline: structuredClone(systems()), working: structuredClone(systems()), dirty: false, invalid: false, conflict: false };
  state['section:groups'] = { baseline: structuredClone(groups), working: structuredClone(groups), dirty: false, invalid: false, conflict: false };
  state['section:tags'] = { baseline: structuredClone(tags), working: structuredClone(tags), dirty: false, invalid: false, conflict: false };

  store.setState(state);

  return store;
}

// the columns the import reads: 0 id, 1 frequency, 2 label, 4 name, 5 tag, 6 group
const TALKGROUPS_CSV = [
  '3001,460.0625,Fire Ground,300,Fire Ground,Law,Fire Ops',
  '3002,460.0938,EMS Ground,300,EMS Ground,Law,EMS Ops',
].join('\n');

// the trunk recorder columns: 0 Decimal, 1 Hex, 2 Mode, 3 Alpha Tag,
// 4 Description, 5 Tag, 6 Category, 7 Priority
const TRUNK_RECORDER_CSV = [
  '3001,0BBB,FDMA,Fire Ground,Fire Ground Comms,Law,Fire Ops,1',
  '3002,0BBE,FDMA,EMS Ground,EMS Ground Comms,Emergency,EMS Ops,2',
].join('\n');

function toolsPanel() {
  const el = new (customElements.get('rdio-admin-tools'))();

  el.connectedCallback();

  return el;
}

// the panel's own button: the only button whose text is the panel title
function importButton(el, title) {
  return findAll(el, (node) => node.tag === 'button' && node.textContent === title)[0];
}

// the details panel that owns a button: the panel's file input rides it
function panelOwning(el, title) {
  return importButton(el, title).closest('details');
}

// the operator picks a CSV file: the input carries it and the change event runs
function pickCsv(panel, text) {
  const input = findAll(panel, (node) => node.tag === 'input')[0];

  assert.ok(input, 'the CSV panel renders no file input');

  input.files = { item: (index) => (index === 0 ? { name: 'import.csv', text: async () => text } : null) };
  input.dispatchEvent({ type: 'change' });
}

function settled() {
  return new Promise((resolve) => setImmediate(resolve));
}

function snackbarText() {
  return document.querySelector('rdio-snackbar')?.textContent ?? '';
}

function sent() {
  return requests.map((entry) => ({
    route: `${entry.options.method} ${entry.url}`,
    body: entry.options.body ? JSON.parse(entry.options.body) : undefined,
  }));
}

// the style selector on a panel: the rdio-select whose options name the styles
function styleSelect(panel) {
  return findAll(panel, (node) => node.tag === 'rdio-select' && (node.getAttribute('options') ?? '').includes('trunk-recorder'))[0];
}

// the preview's five field cells, row by row
function previewRows(panel) {
  return findAll(panel, (node) => node.tag === 'tr')
    .slice(1)
    .map((tr) => findAll(tr, (node) => node.tag === 'td').slice(0, 5).map((td) => td.textContent));
}

function caption(panel) {
  return findAll(panel, (node) => node.tag === 'p' && node.className?.split(/\s+/).includes('caption'))[0]?.textContent ?? '';
}

// the happy path: the click stores, the snackbar says the rows are stored and
// asks for no save, the Systems section is untouched, the button is spent
test('the talkgroups import stores the groups, the tags and the merged list in one click, and leaves the Systems section alone', async () => {
  requests.length = 0;
  failUrl = null;

  const store = seed();
  const el = toolsPanel();

  pickCsv(panelOwning(el, 'Import talkgroups'), TALKGROUPS_CSV);

  await settled();

  const button = importButton(el, 'Import talkgroups');

  assert.equal(button.disabled, false, 'the import button stayed disabled after the CSV was picked');

  button.click();

  assert.equal(button.disabled, true, 'the import button stays disabled while the apply runs');

  await settled();

  assert.deepEqual(sent().map((entry) => entry.route), [
    'PUT /api/admin/config/groups',
    'PUT /api/admin/config/tags',
    'PUT /api/admin/config/systems/1/talkgroups',
  ], 'the talkgroups import did not store through the section and level endpoints, in that order');

  const [groupsSave, tagsSave, talkgroupsSave] = sent();

  // the introduced groups go out without an id; the server names them.
  assert.deepEqual(groupsSave.body, [
    { id: 1, label: 'Dispatch' },
    { id: 0, label: 'Fire Ops' },
    { id: 0, label: 'EMS Ops' },
  ], 'the groups request did not carry the stored groups plus the ones the CSV introduces');

  assert.deepEqual(tagsSave.body, [{ id: 2, label: 'Law' }], 'the tags request did not carry the tags the system holds');

  assert.deepEqual(talkgroupsSave.body, [
    { talkgroupRef: 3002, label: 'EMS Ground', name: 'EMS Ground', groupIds: [3], tagId: 2 },
    { talkgroupRef: 3001, label: 'Fire Ground', name: 'Fire Ground', groupIds: [2], tagId: 2 },
    { id: 1, label: 'Dispatch 1', name: 'Dispatch 1', order: 1, groupIds: [1], tagId: 2 },
  ], 'the talkgroups request did not carry the stored row plus the imported rows, last CSV row first');

  const message = snackbarText();

  assert.match(message, /talkgroups/i, `the import did not name what was applied, it said "${message}"`);
  assert.ok(!/save/i.test(message), `the import still asks the operator to save a section, it said "${message}"`);

  const section = store.getState()['section:systems'];

  assert.equal(section.dirty, false, 'the Systems section is asking to be saved after the import');
  assert.deepEqual(section.working, structuredClone(systems()), 'the import staged the imported rows into the Systems working copy');

  assert.equal(button.disabled, true, 'the import button is offering another click after the rows were stored');
});

// units ride the same click: one level request, the merged list, no save asked
test('the units import stores the merged list in one click, and leaves the Systems section alone', async () => {
  requests.length = 0;
  failUrl = null;

  const store = seed();
  const el = toolsPanel();

  pickCsv(panelOwning(el, 'Import units'), '2001,Car 2\n2002,Car 3\n');

  await settled();

  const button = importButton(el, 'Import units');

  assert.equal(button.disabled, false, 'the import button stayed disabled after the CSV was picked');

  button.click();

  assert.equal(button.disabled, true, 'the import button stays disabled while the apply runs');

  await settled();

  assert.deepEqual(sent().map((entry) => entry.route), ['PUT /api/admin/config/systems/1/units'], 'the units import did not store through the level endpoint');

  assert.deepEqual(sent()[0].body, [
    { id: 7, label: 'Car 1', order: 1, unitRef: 1001 },
    { unitRef: 2001, label: 'Car 2', order: 1 },
    { unitRef: 2002, label: 'Car 3', order: 2 },
  ], 'the units request did not carry the stored rows plus the imported rows appended in CSV order');

  const message = snackbarText();

  assert.match(message, /units/i, `the import did not name what was applied, it said "${message}"`);
  assert.ok(!/save/i.test(message), `the import still asks the operator to save a section, it said "${message}"`);

  assert.equal(store.getState()['section:systems'].dirty, false, 'the Systems section is asking to be saved after the import');
});

// the refusal: unsaved edits at the target level stop the click before any
// request, and the snackbar names what is pending; the rows stay for the retry
test('the import refuses while the target level holds unsaved edits, stores nothing, and says what is pending', async () => {
  requests.length = 0;
  failUrl = null;

  const store = seed({ dirtyTalkgroups: true });
  const el = toolsPanel();

  pickCsv(panelOwning(el, 'Import talkgroups'), TALKGROUPS_CSV);

  await settled();

  const button = importButton(el, 'Import talkgroups');

  button.click();

  await settled();

  assert.equal(requests.length, 0, 'the import issued requests while the target level held unsaved edits');

  const message = snackbarText();

  assert.match(message, /refus/i, `the import did not refuse the pending edits, it said "${message}"`);
  assert.ok(message.includes('talkgroups'), `the refusal did not name the pending edits, it said "${message}"`);

  assert.equal(store.getState()['section:systems'].dirty, false, 'the refusal staged the imported rows into the Systems working copy');

  assert.equal(button.disabled, false, 'the import button gave up the click although nothing was stored');
});

// a rejected stage stops the sequence: the snackbar names the stage that
// failed and what, if anything, was already stored
test('a rejected stage stops the import, and the snackbar names the stage and what was stored', async () => {
  requests.length = 0;
  failUrl = '/api/admin/config/tags';

  seed();

  const el = toolsPanel();

  pickCsv(panelOwning(el, 'Import talkgroups'), TALKGROUPS_CSV);

  await settled();

  importButton(el, 'Import talkgroups').click();

  await settled();

  assert.deepEqual(sent().map((entry) => entry.route), [
    'PUT /api/admin/config/groups',
    'PUT /api/admin/config/tags',
  ], 'a rejected stage did not stop the import');

  const message = snackbarText();

  assert.match(message, /unable|failed/i, `the import did not say it failed, it said "${message}"`);
  assert.ok(message.includes('tags'), `the failure did not name the stage that failed, it said "${message}"`);
  assert.ok(message.includes('groups'), `the failure did not say what was already stored, it said "${message}"`);
});

// the selector: both styles offered, radio reference pre-selected, both selects
// on the row named, and the units panel offering no style
test('the talkgroups panel offers the csv style with radio reference pre-selected, names both selects, and the units panel offers none', () => {
  seed();

  const el = toolsPanel();

  const talkgroups = panelOwning(el, 'Import talkgroups');

  const selects = findAll(talkgroups, (node) => node.tag === 'rdio-select');

  assert.equal(selects.length, 2, 'the talkgroups panel does not offer a style selector beside the system picker');

  const style = styleSelect(talkgroups);

  assert.ok(style, 'the talkgroups panel offers no csv style selector');

  assert.deepEqual(
    JSON.parse(style.getAttribute('options')),
    [
      ['radio-reference', 'Radio Reference'],
      ['trunk-recorder', 'Trunk Recorder'],
    ],
    'the style selector does not offer both styles, radio reference first',
  );

  assert.equal(style.getAttribute('value'), 'radio-reference', 'the style selector does not pre-select radio reference');

  for (const node of selects) {
    assert.ok((node.getAttribute('aria-label') ?? '').length > 0, 'a select on the talkgroups row carries no accessible name');
  }

  const units = panelOwning(el, 'Import units');

  assert.equal(findAll(units, (node) => node.tag === 'rdio-select').length, 1, 'the units panel offers a style selector');
});

// the preview follows the selected style: the same file reads its label from a
// different column under each, and the caption names the style in force
test('the preview and the caption follow the selected style', async () => {
  seed();

  const el = toolsPanel();

  const panel = panelOwning(el, 'Import talkgroups');

  pickCsv(panel, TRUNK_RECORDER_CSV);

  await settled();

  assert.deepEqual(
    previewRows(panel)[0],
    ['3001', 'FDMA', 'Fire Ground Comms', 'Law', 'Fire Ops'],
    'the preview did not read the picked file through the radio reference columns',
  );

  assert.match(caption(panel), /radio reference/i, `the caption did not name the style in force, it said "${caption(panel)}"`);

  assert.ok(
    caption(panel).includes('Decimal, Hex, Alpha Tag, Mode, Description, Tag, Category'),
    `the caption did not state the radio reference columns, it said "${caption(panel)}"`,
  );

  const style = styleSelect(panel);

  assert.ok(style, 'the talkgroups panel offers no csv style selector');

  style.dispatchEvent(new CustomEvent('change', { detail: 'trunk-recorder' }));

  assert.deepEqual(
    previewRows(panel)[0],
    ['3001', 'Fire Ground', 'Fire Ground Comms', 'Law', 'Fire Ops'],
    'the preview did not re-read the file through the trunk recorder columns',
  );

  assert.match(caption(panel), /trunk recorder/i, `the caption did not follow the style, it said "${caption(panel)}"`);

  assert.ok(
    caption(panel).includes('Decimal, Hex, Mode, Alpha Tag, Description, Tag, Category, Priority'),
    `the caption did not state the trunk recorder columns, it said "${caption(panel)}"`,
  );
});

// the rows stay raw across a style change: a removed row stays removed
test('a removed row stays removed when the style changes', async () => {
  seed();

  const el = toolsPanel();

  const panel = panelOwning(el, 'Import talkgroups');

  pickCsv(panel, TRUNK_RECORDER_CSV);

  await settled();

  const remove = findAll(panel, (node) => node.tag === 'button' && node.getAttribute('aria-label') === 'Remove row');

  assert.equal(remove.length, 2, 'the preview did not render a remove control per row');

  remove[1].click();

  assert.equal(previewRows(panel).length, 1, 'the removed row stayed in the preview');

  const style = styleSelect(panel);

  assert.ok(style, 'the talkgroups panel offers no csv style selector');

  style.dispatchEvent(new CustomEvent('change', { detail: 'trunk-recorder' }));

  assert.equal(previewRows(panel).length, 1, 'the style change brought the removed row back');

  assert.deepEqual(
    previewRows(panel)[0],
    ['3001', 'Fire Ground', 'Fire Ground Comms', 'Law', 'Fire Ops'],
    'the kept row did not re-read through the trunk recorder columns',
  );
});

// the click under the trunk recorder style stores the mapped rows: the groups
// and tags the file introduces, then the merged list, through the endpoints
test('the import click under the trunk recorder style stores the mapped rows in one click', async () => {
  requests.length = 0;
  failUrl = null;

  seed();

  const el = toolsPanel();

  const panel = panelOwning(el, 'Import talkgroups');

  pickCsv(panel, TRUNK_RECORDER_CSV);

  await settled();

  const style = styleSelect(panel);

  assert.ok(style, 'the talkgroups panel offers no csv style selector');

  style.dispatchEvent(new CustomEvent('change', { detail: 'trunk-recorder' }));

  importButton(el, 'Import talkgroups').click();

  await settled();

  assert.deepEqual(sent().map((entry) => entry.route), [
    'PUT /api/admin/config/groups',
    'PUT /api/admin/config/tags',
    'PUT /api/admin/config/systems/1/talkgroups',
  ], 'the trunk recorder import did not store through the section and level endpoints, in that order');

  const [groupsSave, tagsSave, talkgroupsSave] = sent();

  // the introduced rows go out without an id; the server names them.
  assert.deepEqual(groupsSave.body, [
    { id: 1, label: 'Dispatch' },
    { id: 0, label: 'Fire Ops' },
    { id: 0, label: 'EMS Ops' },
  ], 'the groups request did not carry the stored groups plus the ones the trunk recorder file introduces');

  assert.deepEqual(tagsSave.body, [
    { id: 2, label: 'Law' },
    { id: 0, label: 'Emergency' },
  ], 'the tags request did not carry the stored tags plus the one the file introduces');

  assert.deepEqual(talkgroupsSave.body, [
    { talkgroupRef: 3002, label: 'EMS Ground', name: 'EMS Ground Comms', groupIds: [3], tagId: 3 },
    { talkgroupRef: 3001, label: 'Fire Ground', name: 'Fire Ground Comms', groupIds: [2], tagId: 2 },
    { id: 1, label: 'Dispatch 1', name: 'Dispatch 1', order: 1, groupIds: [1], tagId: 2 },
  ], 'the talkgroups request did not carry the mapped rows: the alpha tag as label, the description as name');
});
