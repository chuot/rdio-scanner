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

// a section held from saving by its rows says what holds it: the shared save bar names
// the marked rows, and the Save control names that line.

import './dom-shim.js';

import assert from 'node:assert/strict';
import test from 'node:test';

import { getAdminContext } from '../application/admin-context.js';

import '../../../common/frontend/presentation/ui/primitives.js';

import '../presentation/admin/rdio-admin-dirwatch.js';

import { connectFields, findAll } from './dom-shim.js';

const ROWS = [
  { id: 1, order: 1, directory: '/var/spool/first', delay: 2000, deleteAfter: true, disabled: false, extension: 'mp3', frequency: 1, mask: '#SYS_#TG', systemId: 2, type: 'default' },
  { id: 2, order: 2, directory: '/var/spool/second', delay: 2000, deleteAfter: true, disabled: false, extension: 'mp3', frequency: 1, mask: '#SYS_#TG', systemId: 2, type: 'default' },
];

const singular = (count) => `${count} row is marked Invalid row and must be corrected before this section can be saved.`;
const plural = (count) => `${count} rows are marked Invalid row and must be corrected before this section can be saved.`;
const noRows = 'This section has an error that must be corrected before it can be saved.';

function seed(overrides = {}) {
  const { store } = getAdminContext();

  const rows = overrides.rows ?? ROWS;

  store.setState({
    auth: { authenticated: true, docker: false, passwordNeedChange: false },
    alerts: {},
    'section:dirwatch': { baseline: structuredClone(rows), working: structuredClone(rows), dirty: false, invalid: false, conflict: false },
    'section:systems': { baseline: [], working: [], dirty: false, invalid: false, conflict: false },
    'section:options': { baseline: {}, working: {}, dirty: true, invalid: overrides.optionsInvalid === true, conflict: false },
  });

  return store;
}

function attach() {
  const el = new (customElements.get('rdio-admin-dirwatch'))();

  el.connectedCallback();
  connectFields(el);

  return el;
}

// a bar on its own, bound to one section slice
function attachBar(section) {
  const el = document.createElement('rdio-admin-section-bar');

  el.dataset.section = section;
  el.connectedCallback();

  return el;
}

function rows(el) {
  return findAll(el, (node) => node.className?.split(/\s+/).includes('rdio-admin-row'));
}

function bar(el) {
  const node = findAll(el, (entry) => entry.tag === 'rdio-admin-section-bar')[0];

  node.connectedCallback();

  return node;
}

function saveButton(el) {
  return findAll(bar(el), (node) => node.tag === 'button' && node.className.split(/\s+/).includes('save'))[0];
}

// the line naming the hold: a polite status region the bar carries beside its controls
function holdLine(el) {
  return findAll(bar(el), (node) => node.getAttribute('role') === 'status')[0] ?? null;
}

function field(row, title) {
  const fields = findAll(row, (node) => node.tag === 'rdio-form-field');

  return fields.find((node) => findAll(node, (child) => child.tag === 'label')[0]?.textContent === title);
}

function typeIn(row, title, value) {
  const control = findAll(field(row, title), (node) => ['input', 'textarea', 'rdio-select'].includes(node.tag))[0];

  control.value = value;
  control.dispatchEvent({ type: 'change' });
  connectFields(row);

  return control;
}

test('the bar of a section holding two marked rows names both, and Save names that line', () => {
  seed({ rows: [{ ...ROWS[0], directory: '' }, { ...ROWS[1], mask: 'cymx_#BOGUS' }] });

  const el = attach();

  const line = holdLine(el);

  assert.ok(line, 'the bar darkens Save and says nothing about why');
  assert.equal(line.textContent, plural(2));

  const describedBy = saveButton(el).getAttribute('aria-describedby');

  assert.equal(describedBy, line.id, 'Save does not name the line that explains why it is dark');
});

test('the bar of a section holding one marked row says one row', () => {
  seed({ rows: [{ ...ROWS[0], mask: 'cymx_#BOGUS' }, ROWS[1]] });

  const line = holdLine(attach());

  assert.ok(line, 'the bar darkens Save and says nothing about why');
  assert.equal(line.textContent, singular(1));
});

test('the line is a polite status, not an alert the page repeats on every change', () => {
  seed({ rows: [{ ...ROWS[0], directory: '' }, ROWS[1]] });

  const line = holdLine(attach());

  assert.ok(line, 'the bar darkens Save and says nothing about why');
  assert.equal(line.getAttribute('role'), 'status', 'a standing state announced as an assertive alert interrupts every edit');
});

test('the line names the row the operator just marked', () => {
  seed();

  const el = attach();

  assert.equal(holdLine(el), null, 'a section whose rows are accepted names no hold');
  assert.equal(saveButton(el).getAttribute('aria-describedby'), null, 'a Save that is dark for having nothing to save explains a hold it does not have');

  typeIn(rows(el)[1], 'Directory', '');

  const line = holdLine(el);

  assert.ok(line, 'the bar marks the row and says nothing about why Save went dark');
  assert.equal(line.textContent, singular(1), 'the line does not name the row the section just marked');
});

test('a section held with no rows to mark says the section itself is held', () => {
  seed({ optionsInvalid: true });

  const line = holdLine(attachBar('options'));

  assert.ok(line, 'the bar darkens Save and says nothing about why');
  assert.equal(line.textContent, noRows);
  assert.equal(line.getAttribute('role'), 'status');
});
