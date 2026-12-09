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

// one open row at a time in the systems tree; readings come from the rendered rows
// rows are driven by the toggle event: the shim carries no keyboard

import './dom-shim.js';

import assert from 'node:assert/strict';
import test from 'node:test';

import { getAdminContext } from '../application/admin-context.js';

import '../../../common/frontend/presentation/ui/primitives.js';

import '../presentation/admin/rdio-admin-systems.js';
import '../presentation/admin/rdio-admin-sites.js';
import '../presentation/admin/rdio-admin-talkgroups.js';
import '../presentation/admin/rdio-admin-units.js';
import '../presentation/admin/rdio-admin-tools.js';
import '../presentation/admin/openapi-box.js';

import { connectFields, fieldMessage, findAll, reachField, texts } from './dom-shim.js';

const METRO = { id: 1, label: 'Metro', order: 2, systemRef: 1, blacklists: '', sites: [], talkgroups: [], units: [] };
const COUNTY = { id: 2, label: 'County', order: 1, systemRef: 2, blacklists: '', sites: [], talkgroups: [], units: [] };
const DEPOT = { id: 3, label: 'Depot', order: 3, systemRef: 3, blacklists: '', sites: [], talkgroups: [], units: [] };

const SITES = {
  1: [],
  2: [
    { id: 4, label: 'East', siteRef: 40, order: 1 },
    { id: 5, label: 'West', siteRef: 50, order: 2 },
    { id: 6, label: 'North', siteRef: 60, order: 3 },
  ],
};

const TALKGROUPS = {
  1: [],
  2: [
    { id: 7, label: 'Fire', name: 'Fire dispatch', talkgroupRef: 70, order: 1, groupIds: [1], tagId: 3, alert: '', delay: null, frequency: null, led: '', type: '' },
    { id: 8, label: 'Tac', name: 'Tac dispatch', talkgroupRef: 80, order: 2, groupIds: [1], tagId: 3, alert: '', delay: null, frequency: null, led: '', type: '' },
    { id: 10, label: 'Car', name: 'Car dispatch', talkgroupRef: 100, order: 3, groupIds: [1], tagId: 3, alert: '', delay: null, frequency: null, led: '', type: '' },
  ],
};

const UNITS = {
  1: [],
  2: [
    { id: 9, label: 'Car', unitRef: 100, unitFrom: 100, unitTo: 199, order: 1 },
    { id: 11, label: 'Truck', unitRef: 110, unitFrom: 110, unitTo: 119, order: 2 },
    { id: 12, label: 'Boat', unitRef: 120, unitFrom: 120, unitTo: 129, order: 3 },
  ],
};

const GROUPS = [{ id: 1, label: 'Dispatch' }];
const TAGS = [{ id: 3, label: 'Fire' }];

function slice(baseline) {
  return { baseline, working: structuredClone(baseline), dirty: false, invalid: false, conflict: false };
}

function seed(store = getAdminContext().store) {
  const state = { auth: { authenticated: true, docker: false, passwordNeedChange: false }, alerts: {} };

  for (const [level, bySystem] of [['sites', SITES], ['talkgroups', TALKGROUPS], ['units', UNITS]]) {
    for (const system of [COUNTY, METRO, DEPOT]) {
      state[`subsection:${level}:${system.id}`] = slice(bySystem[system.id] ?? []);
    }
  }

  store.setState({
    ...state,
    'section:systems': slice([METRO, COUNTY, DEPOT]),
    'section:groups': slice(GROUPS),
    'section:tags': slice(TAGS),
  });

  return store;
}

function attach(tag) {
  const el = new (customElements.get(tag))();

  el.connectedCallback();
  connectFields(el);

  return el;
}

// The rows on the page, in the order the section presents them.
function rows(el) {
  return findAll(el, (node) => node.tag === 'details' && node.dataset.key !== undefined);
}

// open rows are read from the rendered page, not the section's map
function openRows(el) {
  return rows(el).filter((row) => row.open);
}

function openTitles(el) {
  return openRows(el).map(rowTitle);
}

function rowTitle(row) {
  return texts(findAll(row, (node) => node.className?.split(/\s+/).includes('row-title')))[0] ?? '';
}

// activation flips open state and the row answers with a toggle event;
// the event lands on the row, it does not bubble, so handlers sit on the row
function activate(row) {
  row.open = !row.open;
  row.dispatchEvent({ type: 'toggle', target: row, bubbles: false });
}

function control(el, className) {
  return findAll(el, (node) => node.tag === 'button' && node.className?.split(/\s+/).includes(className))[0];
}

function addRow(el) {
  control(el, 'add').click();
  connectFields(el);

  return rows(el)[0];
}

// The name a field answers to, and the control inside it.
function field(row, title) {
  return findAll(row, (node) => node.tag === 'rdio-form-field').find(
    (node) => texts(findAll(node, (child) => child.tag === 'label'))[0] === title,
  );
}

function controlOf(row, title) {
  return findAll(field(row, title), (node) => ['input', 'textarea', 'rdio-select'].includes(node.tag))[0];
}

// clearing a field then leaving it shows the message and warning icon
function revealEmptyField(row, title) {
  const input = controlOf(row, title);

  input.value = '';
  input.dispatchEvent({ type: 'change' });
  connectFields(row);

  return input;
}

function markerOn(row) {
  return findAll(row, (node) => node.className?.split(/\s+/).includes('row-invalid')).length;
}

function summaries(row) {
  return findAll(row, (node) => node.tag === 'summary');
}

// the server replaces rows; the section rebuilds from the state the operator left
function pushRows(store, key, rows) {
  const current = store.getState()[key];

  store.setState({
    [key]: {
      ...current,
      baseline: rows.map((row) => ({ ...row })),
      working: rows.map((row) => ({ ...row })),
      dirty: false,
      invalid: false,
      conflict: false,
    },
  });
}

// the four systems-tree sections: three rows of the opened system, own save slice
const SECTIONS = [
  ['talkgroups', 'rdio-admin-talkgroups', 'subsection:talkgroups:2'],
  ['sites', 'rdio-admin-sites', 'subsection:sites:2'],
  ['units', 'rdio-admin-units', 'subsection:units:2'],
  ['systems', 'rdio-admin-systems', 'section:systems'],
];

// a browser hands over a NodeList: index, forEach, iteration, no array methods;
// the shim returns an array, so this restates the browser shape
function asBrowserRowList(found) {
  return {
    length: found.length,
    item: (i) => found[i] ?? null,
    forEach: (fn, thisArg) => found.forEach(fn, thisArg),
    [Symbol.iterator]: () => found[Symbol.iterator](),
  };
}

function listTheBrowserHands(el) {
  const list = findAll(el, (node) => node.className?.split(/\s+/).includes('rdio-admin-rows'))[0];

  assert.ok(list, 'the section carries the list its rows sit on');

  const read = list.querySelectorAll.bind(list);

  list.querySelectorAll = (selector) => {
    const found = read(selector);

    return selector.includes('details[data-key]') ? asBrowserRowList(found) : found;
  };

  return list;
}

// opening a row closes the rows that were open; exactly one row stays open
for (const [name, tag, key] of SECTIONS) {
  test(`opening a second ${name} row closes the first and leaves one row open`, () => {
    seed();

    const el = attach(tag);

    assert.equal(rows(el).length, 3, `the ${name} section shows three rows`);
    assert.equal(openRows(el).length, 0, 'the section opens with every row collapsed');

    const [first, second] = rows(el);

    activate(first);

    assert.deepEqual(openTitles(el), [rowTitle(first)], 'the row the operator opened is open');

    activate(second);

    assert.equal(first.open, false, 'opening a row closes the row the operator left open');
    assert.equal(second.open, true, 'the row the operator opened is open');
    assert.equal(openRows(el).length, 1, `the ${name} list holds exactly one open row`);
    assert.equal(openRows(el)[0], second);
  });

  test(`opening a ${name} row from the keyboard closes the rest and states the row is expanded`, () => {
    seed();

    const el = attach(tag);

    const [first, second, third] = rows(el);

    activate(first);
    // Enter and Space produce the click activation event on real keys
    activate(second);
    activate(third);

    for (const row of [first, second]) {
      assert.equal(row.open, false, 'the rows the operator opened earlier are collapsed');
    }

    assert.equal(third.open, true, 'the row the operator last opened is open');

    for (const row of rows(el)) {
      assert.equal(summaries(row).length, 1, 'every row presents the summary the operator activates');
      assert.equal(row.open, row === third, `the ${rowTitle(row)} row states whether it is expanded`);
    }

    assert.equal(openRows(el).length, 1);
  });

  test(`a ${name} rebuild with one row open shows exactly one open row`, () => {
    const store = seed();

    const el = attach(tag);

    const [first, second] = rows(el);

    activate(first);
    activate(second);

    // rebuild from the state the operator left: never two open, never an unopened row
    pushRows(store, key, store.getState()[key].working.map((row) => ({ ...row, order: row.order })));

    assert.equal(openRows(el).length, 1, 'the rebuild reproduces exactly one open row');
    assert.equal(openRows(el)[0], rows(el)[1], 'the rebuild keeps the row the operator opened open');
    assert.equal(rowTitle(rows(el)[1]), rowTitle(second));
  });
}

// the add control opens the new row; the rows the operator left open close
for (const [name, tag] of [['talkgroup', 'rdio-admin-talkgroups'], ['site', 'rdio-admin-sites'], ['unit', 'rdio-admin-units'], ['system', 'rdio-admin-systems']]) {
  test(`pressing the new ${name} control opens the row it creates and closes the row that was open`, () => {
    seed();

    const el = attach(tag);

    const [first] = rows(el);

    activate(first);

    assert.equal(openRows(el).length, 1, 'the operator has one row open before they press the add control');

    const fresh = addRow(el);

    assert.equal(fresh.open, true, 'the row the add control creates is open on its fields');
    assert.equal(openRows(el).length, 1, `the ${name} list holds exactly one open row after the add`);
    assert.equal(openRows(el)[0], fresh, 'the open row is the row the add control created');
    assert.equal(first.open, false, 'the row the operator left open closes');
    assert.equal(rowTitle(first), rowTitle(rows(el)[1]), 'the row the operator left open keeps its place in the list');
  });
}

// reading rows changes nothing: the working copy and the save bar are untouched
for (const [name, tag, key] of [['talkgroups', 'rdio-admin-talkgroups', 'subsection:talkgroups:2'], ['sites', 'rdio-admin-sites', 'subsection:sites:2'], ['units', 'rdio-admin-units', 'subsection:units:2']]) {
  test(`opening and closing ${name} rows writes nothing to the section's working copy`, () => {
    const store = seed();

    const el = attach(tag);

    const before = store.getState()[key];
    const working = before.working;
    const snapshot = JSON.stringify(working);

    for (const row of rows(el)) activate(row);
    for (const row of rows(el)) activate(row);

    const after = store.getState()[key];

    assert.equal(after.working, working, 'the working copy is the same object: opening a row commits nothing');
    assert.equal(JSON.stringify(after.working), snapshot, 'no row field changes when rows open and close');
    assert.equal(after.dirty, before.dirty, 'the dirty flag answers the same as it did before the clicks');
    assert.equal(after.dirty, false, 'reading rows does not enable the save bar');

    assert.equal(rows(el).length, 3, 'the rows the operator is working on stay on the page');
  });
}

// a revealed message and the invalid marker survive collapse, back on reopen
for (const [name, tag] of [['talkgroup', 'rdio-admin-talkgroups'], ['site', 'rdio-admin-sites'], ['unit', 'rdio-admin-units'], ['system', 'rdio-admin-systems']]) {
  test(`a collapsed ${name} row keeps the message the operator revealed and its invalid marker`, () => {
    seed();

    const el = attach(tag);

    const [first, second] = rows(el);

    activate(first);
    revealEmptyField(first, 'Label');

    assert.equal(fieldMessage(field(first, 'Label')), 'Label is required', 'the row the operator reached carries its message');
    assert.equal(markerOn(first), 1, 'the row the operator reached shows it is invalid');

    activate(second);

    assert.equal(first.open, false, 'opening another row collapses the row carrying the message');
    assert.equal(markerOn(first), 1, 'the warning icon rides the summary line of the collapsed row');
    assert.equal(openRows(el).length, 1, 'the collapsed row does not stay open to keep its message');

    activate(first);

    assert.equal(first.open, true, 'the operator opens the row again');
    assert.equal(fieldMessage(field(first, 'Label')), 'Label is required', 'the message is on the row when it is opened again');
    assert.equal(markerOn(first), 1, 'the invalid marker is on the row when it is opened again');
  });
}

// the systems-tree rule reaches nothing else: Tools panels open side by side,
// and OpenAPI endpoint rows stay a table of contents
const TOOLS_SEED = {
  auth: { authenticated: true, docker: false, passwordNeedChange: false },
  alerts: {},
};

function seedTools() {
  const { store } = getAdminContext();

  const state = { ...TOOLS_SEED };

  for (const name of ['systems', 'groups', 'tags', 'access', 'apikeys', 'dirwatch', 'downstreams']) {
    state[`section:${name}`] = slice([]);
  }

  state['section:options'] = { baseline: null, working: null, dirty: false, invalid: false, conflict: false };

  store.setState(state);

  return attach('rdio-admin-tools');
}

function panelByTitle(el, title) {
  return findAll(el, (node) => node.tag === 'details').find((panel) => rowTitle(panel) === title);
}

const ENDPOINTS = {
  title: 'Systems',
  icon: 'settings',
  endpoints: [
    { method: 'GET', path: '/api/systems', summary: 'List the systems' },
    { method: 'GET', path: '/api/config', summary: 'Read the configuration' },
    { method: 'GET', path: '/api/systems/{id}', summary: 'Read one system' },
  ],
};

function endpointRow(box, path) {
  return findAll(box, (node) => node.tag === 'details').find(
    (row) => texts(findAll(row, (node) => node.className === 'endpoint-path')).map((text) => text.replace(/\u200B/g, '')).includes(path),
  );
}

test('the Tools panels keep opening side by side', () => {
  const el = seedTools();

  const exportPanel = panelByTitle(el, 'Export config');
  const importPanel = panelByTitle(el, 'Import config');

  activate(exportPanel);
  activate(importPanel);

  assert.equal(exportPanel.open, true, 'Export config stays open while the operator opens the panel beside it');
  assert.equal(importPanel.open, true, 'Import config opens beside it, not in place of it');

  const panels = findAll(el, (node) => node.tag === 'details');

  assert.equal(panels.filter((panel) => panel.open).length, 2, 'the Tools card holds every panel the operator opened');

  for (const panel of panels) {
    assert.equal(panel.dataset.key, undefined, 'a Tools panel is not a systems-tree row: the rule has no key to read');
  }
});

test('the OpenAPI endpoint rows keep opening side by side', () => {
  const box = new (customElements.get('rdio-admin-openapi-box'))();

  box.group = ENDPOINTS;
  box.connectedCallback();

  const [first, second, third] = ['/api/systems', '/api/config', '/api/systems/{id}'].map((path) => endpointRow(box, path));

  activate(first);
  activate(third);

  assert.equal(first.open, true, 'the endpoint the operator opened first stays open');
  assert.equal(third.open, true, 'the endpoint the operator opened last is open beside it');
  assert.equal(findAll(box, (node) => node.tag === 'details').filter((row) => row.open).length, 2, 'the endpoint list keeps every row the operator opened');

  for (const row of [first, second, third]) {
    assert.equal(row.dataset.key, undefined, 'an endpoint row is not a systems-tree row: the rule has no key to read');
  }
});

// the open-row harvest runs against the browser-shaped NodeList:
// asking it for filter yields nothing and leaves every opened row open
for (const [name, tag] of SECTIONS) {
  test(`a ${name} row opened on the list a browser hands the section closes the rows that were open`, () => {
    seed();

    const el = attach(tag);

    listTheBrowserHands(el);

    const [first, second] = rows(el);

    activate(first);
    activate(second);

    assert.equal(first.open, false, 'the row the operator left open closes: the rule read the open rows off a browser list');
    assert.equal(second.open, true, 'the row the operator opened is open');
    assert.equal(openRows(el).length, 1, `the ${name} list holds exactly one open row`);
    assert.equal(openRows(el)[0], second);
  });
}
