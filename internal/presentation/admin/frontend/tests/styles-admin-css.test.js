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

// tests for the shipped stylesheets: comments the browser never receives
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

// no stylesheet may carry //: the browser throws away the text to the next
// semicolon.
const presentationDir = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..');

const STYLESHEETS = [
    join(presentationDir, 'common', 'frontend', 'styles', 'theme.css'),
    join(presentationDir, 'admin', 'frontend', 'styles', 'admin.css'),
    join(presentationDir, 'scanner', 'frontend', 'styles', 'rdio.css'),
];

function foreignLineComments(css) {
    const found = [];

    // The scan tracks the line the construct started on, the way an operator reads a reported line.
    const lineAt = (offset) => 1 + (offset === 0 ? 0 : css.slice(0, offset).split('\n').length - 1);

    let i = 0;

    while (i < css.length) {
        const open = css.indexOf('/*', i);
        const slash = css.indexOf('//', i);
        const double = css.indexOf('"', i);
        const single = css.indexOf("'", i);

        const next = [open, slash, double, single].filter((at) => at >= 0).sort((a, b) => a - b)[0];

        if (next === undefined) break;

        if (next === open) {
            const close = css.indexOf('*/', open + 2);

            // An unterminated block comment runs to the end of the stylesheet, as the browser reads it.
            i = close < 0 ? css.length : close + 2;

            continue;
        }

        if (next === double || next === single) {
            const quoteAt = Math.min(...[double, single].filter((at) => at >= 0));
            const closer = css.indexOf(css[quoteAt], quoteAt + 1);

            i = closer < 0 ? css.length : closer + 1;

            continue;
        }

        found.push(lineAt(slash));

        i = slash + 2;
    }

    return found;
}

describe('stylesheets — a comment the browser does not have', () => {
    it('reads the three stylesheets the client build consumes', () => {
        for (const path of STYLESHEETS) {
            assert.ok(readFileSync(path, 'utf8').length > 0, `${path} is empty`);
        }
    });

    it('carries no line comment outside a quoted URL and outside a block comment', () => {
        for (const path of STYLESHEETS) {
            const lines = foreignLineComments(readFileSync(path, 'utf8'));

            assert.deepEqual(lines, [], `${path} carries a // line comment on line(s) ${lines.join(', ')}; CSS has no line comment and the browser discards the declaration it sits on`);
        }
    });

    it('names the line comment inside a block comment as harmless', () => {
        assert.deepEqual(foreignLineComments('a { /* a // b */ margin: 0 auto }'), []);
    });

    it('names the line comment inside a quoted URL as harmless', () => {
        assert.deepEqual(foreignLineComments('a { background: url("https://example.test/f.png"); margin: 0 auto }'), []);
    });

    it('names a line comment that swallows the declaration it sits on', () => {
        assert.deepEqual(foreignLineComments('a { // room\n margin: 0 auto }'), [1]);
    });
});
