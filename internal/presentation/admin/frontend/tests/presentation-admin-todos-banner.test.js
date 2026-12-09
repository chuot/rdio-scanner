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

// the todos banner: a persistent top banner, not a section
// it renders nothing with nothing to say, and navigation has no todos item

import './dom-shim.js';

import assert from 'node:assert/strict';
import test from 'node:test';

import { getAdminContext } from '../application/admin-context.js';
import '../presentation/admin/rdio-admin.js';

import { findAll, texts } from './dom-shim.js';

function shell() {
  const { store } = getAdminContext();

  store.setState({ auth: { authenticated: true, docker: false, passwordNeedChange: false } });

  const el = new (customElements.get('rdio-admin'))();

  el.connectedCallback();

  return { store, el };
}

test('the banner shows the open todos in the content column, above the section card', () => {
  const { store, el } = shell();

  store.setState({
    todos: [
      { level: 'warn', message: 'the admin password must be changed' },
      { level: 'info', message: 'a talkgroup has no group' },
    ],
  });

  const banners = findAll(el, (node) => node.className.includes('todos-banner'));

  assert.equal(banners.length, 1, 'the shell does not show a todos banner');

  const items = findAll(banners[0], (node) => node.className.startsWith('todo '));

  assert.equal(items.length, 2, 'every open todo must be a row of the banner');

  const labels = findAll(banners[0], (node) => node.tag === 'span');

  assert.deepEqual(texts(labels), [
    'the admin password must be changed',
    'a talkgroup has no group',
  ]);

  const contents = findAll(el, (node) => node.className.includes('rdio-admin-content'));

  assert.equal(contents.length, 1, 'the shell has one content column');

  // the banner sits under the column heading and above the section card
  const siblings = contents[0].children;

  assert.ok(siblings.includes(banners[0]), 'the banner must sit in the content column');

  const section = siblings.filter((node) => node.tag.startsWith('rdio-admin-'))[0];

  assert.ok(section, 'the section page is not in the content column');
  assert.ok(siblings.indexOf(banners[0]) < siblings.indexOf(section), 'the banner must sit above the section card');
});

test('the topbar carries the brand and the logout control, and no role text', () => {
  const { el } = shell();

  const roles = findAll(el, (node) => node.className.includes('rdio-admin-role'));

  assert.equal(roles.length, 0, 'the topbar must not show the Admin role text');

  const headers = findAll(el, (node) => node.className.includes('rdio-admin-header'));

  assert.equal(headers.length, 1, 'the shell has one header');
  assert.ok(texts(findAll(headers[0], (node) => node.tag === 'h1')).includes('Rdio Scanner'), 'the header must carry the brand');
});

// the shell paints exactly one navigation column, with this product's sections
// it carries the OpenAPI section and not the legacy Ingestion one
test('the shell has one navigation column, carrying the sections this product has', () => {
  const { el } = shell();

  const navs = findAll(el, (node) => node.className.includes('rdio-admin-nav'));

  assert.equal(navs.length, 1, 'the shell has one navigation column');

  const labels = texts(findAll(navs[0], (node) => node.tag === 'span'));

  assert.ok(!labels.includes('Ingestion'), 'the navigation still carries the Ingestion section');
  assert.ok(labels.includes('OpenAPI'), 'the navigation does not carry the OpenAPI section');
});

test('the banner renders nothing when there is nothing to say', () => {
  const { store, el } = shell();

  store.setState({ todos: [] });

  const banners = findAll(el, (node) => node.className.includes('todos-banner'));

  assert.equal(banners.length, 0,
    'an empty todo list must leave no banner in the content column');
});

test('todos is not a section in the navigation', () => {
  const { el } = shell();

  const navs = findAll(el, (node) => node.getAttribute('aria-label') === 'Admin sections');

  assert.equal(navs.length, 1);

  const sections = findAll(navs[0], (node) => node.tag === 'button').map((button) => button.dataset.section);

  assert.ok(!sections.includes('todos'), 'the navigation still carries a todos item');
});

test('a todo that names the control clearing it is a control the operator can follow', () => {
  const { store, el } = shell();

  store.setState({
    todos: [{
      level: 'info',
      message: 'No systems defined. Define one from the Systems menu, or turn on Options ▸ Auto Populate to have them created for you.',
      step: { section: 'options', control: 'autoPopulate' },
    }],
  });

  const steps = findAll(el, (node) => node.className === 'todo-step');

  assert.equal(steps.length, 1, 'the todo that names a control must be followable');
  assert.ok(texts(findAll(steps[0], (node) => node.tag === 'span'))
    .includes('No systems defined. Define one from the Systems menu, or turn on Options ▸ Auto Populate to have them created for you.'),
  'the followable todo must state the path it follows');

  const plain = findAll(el, (node) => node.className.startsWith('todo ') && !findAll(node, (n) => n.className === 'todo-step').length);

  assert.equal(plain.length, 0, 'the stepped todo must not also render as a plain row');
});

test('following the todo opens the section that owns the control and asks for its attention', () => {
  const { store, el } = shell();

  store.setState({
    todos: [{ level: 'info', message: 'no systems', step: { section: 'options', control: 'autoPopulate' } }],
  });

  findAll(el, (node) => node.className === 'todo-step')[0].click();

  assert.deepEqual(store.getState().focus, { section: 'options', control: 'autoPopulate' },
    'following the todo must raise the request the section consumes');

  const opened = findAll(el, (node) => node.tag === 'rdio-admin-options');

  assert.equal(opened.length, 1, 'following the todo must open the Options section');
});
