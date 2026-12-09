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

// the top bar carries the PWA icon plus wordmark; the login card, wordmark only

import './dom-shim.js';

import assert from 'node:assert/strict';
import test from 'node:test';

import { getAdminContext } from '../application/admin-context.js';
import '../presentation/admin/rdio-admin.js';
import '../presentation/admin/rdio-admin-login.js';

import { findAll } from './dom-shim.js';

const LOGO_SRC = 'assets/icons/icon-192x192.png';

function authenticatedShell() {
  const { store } = getAdminContext();

  store.setState({ auth: { authenticated: true, docker: false, passwordNeedChange: false } });

  const el = new (customElements.get('rdio-admin'))();

  el.connectedCallback();

  return el;
}

function loginCard() {
  const { store } = getAdminContext();

  store.setState({ auth: { authenticated: false, docker: false, passwordNeedChange: false } });

  const el = new (customElements.get('rdio-admin-login'))();

  el.connectedCallback();

  return el;
}

function assertLogo(root, where) {
  const imgs = findAll(root, (node) => node.tag === 'img');

  assert.equal(imgs.length, 1, `the ${where} does not show the logo`);
  assert.equal(imgs[0].getAttribute('src'), LOGO_SRC, `the ${where} logo is not the bundled icon`);
  assert.equal(imgs[0].getAttribute('alt'), 'Rdio Scanner', `the ${where} logo has no wordmark alt`);

  const titles = findAll(root, (node) => node.tag === 'h1');

  assert.ok(titles.length > 0, `the ${where} has no title`);
  assert.ok(titles[0].textContent.includes('Rdio Scanner'), `the ${where} title is not the wordmark`);
}

test('the top bar shows the logo and the wordmark', () => {
  const el = authenticatedShell();

  assertLogo(el.children[0], 'top bar');
});

test('the login card shows the wordmark and no logo', () => {
  const el = loginCard();

  const imgs = findAll(el, (node) => node.tag === 'img');

  assert.equal(imgs.length, 0, 'the login card shows a logo');

  const titles = findAll(el, (node) => node.tag === 'h1');

  assert.ok(titles.length > 0, 'the login card has no title');
  assert.ok(titles[0].textContent.includes('Rdio Scanner'), 'the login card title is not the wordmark');
});
