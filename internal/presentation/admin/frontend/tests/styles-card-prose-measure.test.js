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

// the measure the administration sheet gives its own paragraphs: none — every paragraph runs the
// width the content column gives it, at every width the page is used at. The sheet is read as
// written: the shape it declares, not what a browser resolves

import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const stylesDir = join(dirname(fileURLToPath(import.meta.url)), '..', 'styles');

const adminCss = () => readFileSync(join(stylesDir, 'admin.css'), 'utf8');

// The properties that hold one box's width, and so the only ones a prose measure can be declared on.
const WIDTH_PROPERTIES = ['width', 'max-width', 'min-width', 'inline-size', 'max-inline-size'];

// A measure named in ch: a number and the unit, anywhere inside the value.
const isChMeasure = (value) => /\d+(?:\.\d+)?ch\b/.test(value);

// The two grid tracks the sheet names in ch: the hour column and the count column of the dashboard's
// hour rows, sized to the monospace values they hold. They are the sheet's only ch, and they are a
// track width, not a measure a paragraph is read across.
const MONOSPACE_TRACKS = '5ch 9ch 1fr';

// Blocks at one nesting level, so a media block's own body can be read rule by rule.
function blocksAtOneLevel(css) {
  const stripped = css.replace(/\/\*[\s\S]*?\*\//g, (comment) => comment.replace(/[^\n]/g, ' '));

  const found = [];

  let at = 0;

  while (at < stripped.length) {
    const open = stripped.indexOf('{', at);

    if (open === -1) break;

    let depth = 1;
    let close = open + 1;

    while (close < stripped.length && depth > 0) {
      if (stripped[close] === '{') depth += 1;
      else if (stripped[close] === '}') depth -= 1;

      close += 1;
    }

    found.push({ selector: stripped.slice(at, open).trim(), body: stripped.slice(open + 1, close - 1) });

    at = close;
  }

  return found;
}

const tidy = (text) => text.trim().replace(/\s+/g, ' ');

// The value one property carries in a declaration block, or null when it declares none. The property name is
// matched where a declaration starts, so min-width and max-width never read as a width.
function declared(block, property) {
  const pattern = new RegExp(`(^|[;\\s])${property}\\s*:\\s*([^;]+)`, 'i');
  const match = block.match(pattern);

  return match ? match.at(-1).trim().replace(/\s+/g, ' ') : null;
}

// Every rule in the sheet, each tagged with the media condition it sits under, or null for the rules that sit
// under none. A rule one condition carries is a different rule from the one the page reads at every width.
function everyRule(css, condition = null) {
  const found = [];

  for (const block of blocksAtOneLevel(css)) {
    if (block.selector.startsWith('@media')) {
      found.push(...everyRule(block.body, tidy(block.selector)));

      continue;
    }

    found.push({ selector: tidy(block.selector), block: block.body, condition });
  }

  return found;
}

// The rules that hold one paragraph: the selector ends on a p.
const namesParagraph = (selector) => /(?:^|\s)>?\s*p$/.test(selector) || /(?:^|\s)p$/.test(selector);

test('the sheet holds no paragraph to a measure in ch', () => {
  const held = everyRule(adminCss()).filter((rule) =>
    namesParagraph(rule.selector) &&
    WIDTH_PROPERTIES.some((property) => isChMeasure(declared(rule.block, property) ?? '')),
  );

  assert.deepEqual(held, [],
    `the sheet holds a paragraph to a measure in ch (${held.map((rule) => `${rule.condition ?? 'no media condition'} { ${rule.selector} }`).join('; ')}): the owner tried the Message section at the widths above 1 200 px and found the capped paragraph wrapping short with the card's room still beside it — a paragraph runs the width the content column gives it, and a measure comes back only with a decision that supersedes this one`);
});

test('the only ch the sheet names are the dashboard\'s two monospace tracks', () => {
  const anyCh = everyRule(adminCss()).flatMap((rule) => {
    const declarations = rule.block.split(';').map(tidy).filter(Boolean);

    return declarations.filter((entry) => isChMeasure(entry)).map((entry) => ({ rule, entry }));
  });

  const unexpected = anyCh.filter(({ rule, entry }) => {
    const property = entry.split(':')[0].trim().toLowerCase();
    const value = entry.slice(entry.indexOf(':') + 1);

    return !(property === 'grid-template-columns' && tidy(value) === MONOSPACE_TRACKS);
  });

  assert.deepEqual(unexpected, [],
    `the sheet names a measure in ch somewhere (${unexpected.map(({ rule, entry }) => `${rule.selector} { ${entry} }`).join('; ')}): the dashboard hour rows' two monospace tracks are the whole of the sheet's ch, and a paragraph or a card capped in ch is a width no reading of the page chose`);
});
