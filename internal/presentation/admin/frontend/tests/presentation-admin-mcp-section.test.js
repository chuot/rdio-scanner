// the MCP Server section renders on the section shell: a card carrying the
// section's introduction and the save bar every other section's bar carries

import './dom-shim.js';

import assert from 'node:assert/strict';
import test from 'node:test';

import { getAdminContext } from '../application/admin-context.js';
import '../presentation/admin/section-shell.js';
import '../presentation/admin/rdio-admin-mcp.js';

import { findAll } from './dom-shim.js';

function theSection() {
  getAdminContext().store.setState({ auth: { authenticated: true, docker: false, passwordNeedChange: false } });

  const el = new (customElements.get('rdio-admin-mcp'))();

  el.connectedCallback();

  return el;
}

test('the MCP Server section is a registered element', () => {
  assert.ok(customElements.get('rdio-admin-mcp'), 'the rdio-admin-mcp element is not registered');
});

test('the section renders a card with the introduction the section speaks', () => {
  const el = theSection();

  const cards = findAll(el, (node) => (node.className ?? '').split(/\s+/).includes('rdio-admin-card'));

  assert.equal(cards.length, 1, `the section renders ${cards.length} cards, want the one the other sections carry`);

  const intro = findAll(el, (node) => node.tag === 'p' && (node.className ?? '').includes('caption'))[0];

  assert.ok(intro, 'the section carries no introduction');
  assert.match(intro.textContent, /assistant/i, `the introduction does not name what the surface serves: "${intro.textContent}"`);
});

test('the section carries the save bar of the section shell', () => {
  const el = theSection();

  const bars = findAll(el, (node) => node.tag === 'rdio-admin-section-bar');

  assert.equal(bars.length, 1, `the section carries ${bars.length} save bars, want the shell's one`);
  assert.equal(bars[0].dataset.section, 'mcp', 'the save bar is not bound to the mcp section');
});
