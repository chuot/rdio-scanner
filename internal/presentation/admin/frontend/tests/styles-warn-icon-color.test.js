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

// the warn level's icon colour: the log's three level icons read as three colours — info green,
// warn orange, error red — and the todos banner's warn icon reads the same level colour as the
// log's. The palette names the level colour once, and the icons that paint a warn level take it
// from there. The sheet is read as written: the declarations it carries, not what a browser resolves

import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const presentationDir = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..');

const themeCss = () => readFileSync(join(presentationDir, 'common', 'frontend', 'styles', 'theme.css'), 'utf8');

const adminCss = () => readFileSync(join(presentationDir, 'admin', 'frontend', 'styles', 'admin.css'), 'utf8');

// The rules of one sheet, keyed by their selector written on one line, comments gone: the shape
// the sheet declares, so a pin names the rule it holds and not a line number that moves.
function rulesOf(css) {
  const stripped = css.replace(/\/\*[\s\S]*?\*\//g, (comment) => comment.replace(/[^\n]/g, ' '));

  const found = new Map();

  const at = /([^{}]+)\{([^{}]*)\}/g;

  let match;

  while ((match = at.exec(stripped)) !== null) {
    const selector = match[1].replace(/\s+/g, ' ').trim();

    if (!selector.startsWith('@')) found.set(selector, match[2].replace(/\s+/g, ' ').trim());
  }

  return found;
}

// the palette's own Material-500 set: green accent, red warn, and the orange the warn level's
// icon paints — the nearest Material step to the orange the 6.6.3 sheet gave the same icon
const CAUTION = '--rdio-caution: rgb(255, 152, 0);';

// every icon that paints a log level, the level it paints, and the declaration the sheet must
// carry for it: the two that already read their level colour hold it byte-for-byte, and the two
// warn icons take the level colour from the palette
const ICON_RULES = [
  {
    sheet: 'theme',
    selector: ':root',
    declaration: CAUTION,
    why: 'the palette names the warn level\'s colour once',
  },
  {
    sheet: 'admin',
    selector: 'rdio-admin .rdio-admin-card.logs .material-icons.warn',
    declaration: 'color: var(--rdio-caution);',
    why: "the log's warn icon paints the level colour",
  },
  {
    sheet: 'admin',
    selector: 'rdio-admin .rdio-admin-todos-banner .todo.warn .material-icons',
    declaration: 'color: var(--rdio-caution);',
    why: "the banner's warn icon paints the same level colour",
  },
  {
    sheet: 'admin',
    selector: 'rdio-admin .rdio-admin-card.logs .material-icons.info',
    declaration: 'color: var(--rdio-accent);',
    why: "the log's info icon keeps the green it reads today",
  },
  {
    sheet: 'admin',
    selector: 'rdio-admin .rdio-admin-card.logs .material-icons.error',
    declaration: 'color: var(--rdio-warn);',
    why: "the log's error icon keeps the red it reads today",
  },
  {
    sheet: 'admin',
    selector: 'rdio-admin .rdio-admin-todos-banner .todo.info .material-icons',
    declaration: 'color: var(--rdio-accent);',
    why: "the banner's info icon keeps the green it reads today",
  },
];

test('the palette names the warn level\'s colour once, and the warn icons paint it', () => {
  const sheets = { theme: rulesOf(themeCss()), admin: rulesOf(adminCss()) };

  const missing = [];

  for (const { sheet, selector, declaration, why } of ICON_RULES) {
    const body = sheets[sheet].get(selector);

    if (body === undefined) {
      missing.push(`${sheet}: no rule for "${selector}" — ${why}`);
    } else if (!body.includes(declaration)) {
      missing.push(`${sheet} "${selector}" does not carry "${declaration}" — ${why}`);
    }
  }

  assert.deepEqual(missing, [], `the warn level does not read as its own colour: ${missing.join(' | ')}`);
});

// the owner's boundary: icons only. The banner's row keeps the tint and the border it was painted
// with, so the change cannot reach past the glyph into the row around it.
test("the banner's warn row keeps the tint and border it was painted with", () => {
  const rule = rulesOf(adminCss()).get('rdio-admin .rdio-admin-todos-banner .todo.warn');

  assert.ok(rule, 'there is no rule for the banner\'s warn row');

  assert.match(rule, /background: rgba\(244, 67, 54, 0\.15\);/, 'the warn row no longer carries the tint it was painted with');
  assert.match(rule, /border: 1px solid var\(--rdio-warn\);/, 'the warn row no longer carries the border it was painted with');
});