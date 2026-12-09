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

// the dashboard's hour row: every child of an hour item states the cell it occupies — its column
// and the one row they share — so no child is left to the auto-placement algorithm. Left to it,
// the bar-first markup parks the bar in row one and wraps the hour and count to row two, and the
// bar an operator reads across no longer sits beside the hour it measures. The sheet is read as
// written: the declarations it carries, not what a browser resolves

import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const stylesDir = join(dirname(fileURLToPath(import.meta.url)), '..', 'styles');

const adminCss = () => readFileSync(join(stylesDir, 'admin.css'), 'utf8');

// The top-level rules of the sheet, keyed by their selector written on one line, comments gone:
// the shape the sheet declares, so a pin names the rule it holds and not a line number that moves.
// Rules nested in an at-block are not recorded — a media query or a forced-colors block carries a
// second copy of some of these selectors, and the pin is about what the base sheet declares.
function rulesOf(css) {
  const stripped = css.replace(/\/\*[\s\S]*?\*\//g, (comment) => comment.replace(/[^\n]/g, ' '));

  const found = new Map();

  let depth = 0;
  let selector = '';
  let body = '';

  for (const ch of stripped) {
    if (ch === '{') {
      depth++;

      if (depth === 1) {
        selector = selector.replace(/\s+/g, ' ').trim();
        body = '';
      } else if (depth > 1) {
        body += ch;
      }
    } else if (ch === '}') {
      if (depth === 1) {
        if (!selector.startsWith('@')) found.set(selector, body.replace(/\s+/g, ' ').trim());

        selector = '';
      }

      depth--;
    } else if (depth === 0) {
      selector += ch;
    } else if (depth === 1) {
      body += ch;
    }
  }

  return found;
}

// the three children of an hour item and the cell each declares: column as the sheet has always
// said, and the row that keeps all three on one line
const CHILDREN = [
  {
    selector: 'rdio-admin .rdio-dashboard-hour',
    declarations: ['grid-column: 1;', 'grid-row: 1;'],
    why: 'the hour names the row it sits on',
  },
  {
    selector: 'rdio-admin .rdio-dashboard-count',
    declarations: ['grid-column: 2;', 'grid-row: 1;'],
    why: 'the count names the row it sits on',
  },
  {
    selector: 'rdio-admin .rdio-dashboard-bar',
    declarations: ['grid-column: 3;', 'grid-row: 1;'],
    why: 'the bar names the row the hour and count sit on',
  },
];

test('every child of an hour item declares the cell it occupies', () => {
  const rules = rulesOf(adminCss());

  const missing = [];

  for (const { selector, declarations, why } of CHILDREN) {
    const body = rules.get(selector);

    if (body === undefined) {
      missing.push(`no rule for "${selector}" — ${why}`);
    } else {
      for (const declaration of declarations) {
        if (!body.includes(declaration)) {
          missing.push(`"${selector}" does not carry "${declaration}" — ${why}`);
        }
      }
    }
  }

  assert.deepEqual(missing, [], `the hour item's children do not all state their cell: ${missing.join(' | ')}`);
});

// the sheet's own style is to say where each cell sits, not to let placement back-fill by
// reordering: dense flow would also hold the one-row chart, but by a rule a reader has to
// reverse-engineer, and it is not this fix's
test('the hour item does not lean on dense placement', () => {
  const body = rulesOf(adminCss()).get('rdio-admin .rdio-dashboard-hour-item');

  assert.ok(body, 'there is no rule for the hour item');

  assert.ok(!body.includes('grid-auto-flow'), 'the hour item declares dense or another auto-flow');
});
