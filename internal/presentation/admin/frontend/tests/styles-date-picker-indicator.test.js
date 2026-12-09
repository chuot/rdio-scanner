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

// the date and datetime fields' picker indicator: the browser draws it in its own dark ink,
// which disappears on the fields' dark fill, so the sheet lifts it to the light the rest of
// the field's ink already is. The declaration sits on the inputs themselves, in the sheet
// both apps carry, so every date field — the message section's window, the logs filter, the
// access expiration, the listener's search — is answered by the same rule.
// the sheet is read as written: the shape it declares, not what a browser resolves

import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const themePath = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..', 'common', 'frontend', 'styles', 'theme.css');

// comments blanked, so a rule quoted in prose does not answer for the sheet
const themeCss = () => readFileSync(themePath, 'utf8')
  .replace(/\/\*[\s\S]*?\*\//g, (comment) => comment.replace(/[^\n]/g, ' '));

// each selector carrying the picker pseudo-element, with the declaration block that follows it
const INDICATOR = /([^{}]+::-webkit-calendar-picker-indicator)\s*\{([^}]*)\}/g;

function indicatorRules(css) {
  return [...css.matchAll(INDICATOR)].map(([, selector, block]) => ({ selector: selector.trim(), block }));
}

// the value one property carries in a declaration block, or null when it declares none
function declared(block, property) {
  const match = block.match(new RegExp(`(^|[;\\s])${property}\\s*:\\s*([^;]+)`, 'i'));

  return match ? match.at(-1).trim().replace(/\s+/g, ' ') : null;
}

test('the date and datetime fields carry their picker indicator light on the dark fill', () => {
  const rules = indicatorRules(themeCss());

  assert.ok(rules.length > 0,
    'the sheet never touches the picker indicator, so the browser draws it in its dark ink and it disappears on the fields');

  for (const type of ['date', 'datetime-local']) {
    const rule = rules.find(({ selector }) => selector.includes(`input[type="${type}"]`));

    assert.ok(rule, `no rule lifts the ${type} field's picker indicator out of the dark fill`);

    assert.equal(declared(rule.block, 'filter'), 'invert(1)',
      `the ${type} field's picker indicator is not lifted to the light the field's ink is: "${rule.selector} { ${rule.block} }"`);
  }
});

test('the declaration sits on the inputs themselves, so one rule answers every date field in both apps', () => {
  const rules = indicatorRules(themeCss());

  assert.ok(rules.length > 0, 'the sheet carries no picker-indicator rule to check the scope of');

  for (const { selector } of rules) {
    for (const part of selector.split(',').map((candidate) => candidate.trim())) {
      assert.match(part, /^input\[type="(date|datetime-local)"\]::-webkit-calendar-picker-indicator$/,
        `the picker rule reaches through a page or a card ("${part}"), so a field outside that scope keeps the dark indicator`);
    }
  }

  const lifted = rules.filter(({ selector }) => selector.includes('input[type="datetime-local"]')).length;

  assert.equal(lifted, 1,
    `the datetime-local field's indicator is lifted by ${lifted} rules, not by the one declaration every field shares`);
});