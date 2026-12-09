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

// tests for the build tool's stylesheet banners: the declarations they must carry
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

import esbuild from 'esbuild';

// The banner rule of the administration stylesheet is a declaration the browser has to receive:
// `margin: 0 auto var(--rdio-space-5)` is what centres the todos banner and keeps the 24 px step
// above the section card. A `//` line comment in front of it makes the browser throw the declaration
// away, and the bundle looks built while the page is unstyled.
//
// So the stylesheet goes through the build's own minifier — the same esbuild, the same production
// settings — and the text that reaches the bundle is what gets asserted.

const presentationDir = join(dirname(fileURLToPath(import.meta.url)), '..');

const adminStylesheet = join(presentationDir, 'admin', 'frontend', 'styles', 'admin.css');

async function builtStylesheet() {
    const result = await esbuild.build({
        bundle: true,
        entryPoints: [adminStylesheet],
        external: ['/assets/*', 'assets/*'],
        minify: true,
        outfile: join('/tmp/opencode', 'admin-built.css'),
        write: false,
    });

    // esbuild hands the bytes back as a Uint8Array; spreading it into String() turns the whole
    // stylesheet into a list of numbers.
    return new TextDecoder('utf8').decode(result.outputFiles[0].contents);
}

function bannerRule(css) {
    const at = css.indexOf('.rdio-admin-todos-banner{');

    assert.ok(at >= 0, `the built stylesheet carries no todos banner rule; it carries ${JSON.stringify(css.slice(0, 200))}`);

    return css.slice(at, css.indexOf('}', at));
}

// One media block of the built sheet, from its opening condition to the brace that closes it. A rule the
// browser reads only from one width up has to survive the build inside that block: read loose it would apply
// at every width the page is used at.
function mediaBlock(css, condition) {
    const opening = `@media(${condition}){`;
    const at = css.indexOf(opening);

    if (at === -1) return null;

    let depth = 1;
    let close = at + opening.length;

    while (close < css.length && depth > 0) {
        if (css[close] === '{') depth += 1;
        else if (css[close] === '}') depth -= 1;

        close += 1;
    }

    return css.slice(at, close);
}

describe('build — the administration stylesheet as the build emits it', () => {
    it('carries the banner centring and spacing declaration the browser needs', async () => {
        const rule = bannerRule(await builtStylesheet());

        assert.ok(
            rule.includes('margin:0 auto var(--rdio-space-5)'),
            `the built banner rule is ${JSON.stringify(rule)}; the declaration that centres the banner and keeps the room above the section card did not survive the build`,
        );
    });

    it('carries the width cap that lines the banner up with the section card', async () => {
        const rule = bannerRule(await builtStylesheet());

        assert.ok(
            rule.includes('max-width:calc(var(--rdio-content-width) + (2 * var(--rdio-card-padding)))'),
            `the built banner rule is ${JSON.stringify(rule)}; the banner is not capped to the section card's box`,
        );

        assert.ok(rule.includes('box-sizing:border-box'), `the built banner rule is ${JSON.stringify(rule)}; the cap is not measured from border to border`);
    });

    it('carries no line comment the browser would throw away', async () => {
        const css = await builtStylesheet();

        const outside = css.replace(/"[^"]*"/g, '""').replace(/'[^']*'/g, "''");

        assert.ok(!outside.includes('//'), 'the built stylesheet carries a // outside a quoted URL; the browser discards the text that follows it');
    });

    it('carries the logs body row height that levels the filler rows with the filled rows', async () => {
        const css = await builtStylesheet();

        const at = css.indexOf('.rdio-admin-card.logs tbody tr{');

        assert.ok(at >= 0, 'the built stylesheet carries no logs body row rule; the filler rows of a short logs page have nothing to hold them at the filled rows\' height');

        const rule = css.slice(at, css.indexOf('}', at));

        assert.ok(
            rule.includes('height:44px'),
            `the built logs body row rule is ${JSON.stringify(rule)}; the declaration that holds the filler rows at the filled rows' 44 px height did not survive the build`,
        );
    });

    // The dashboard's two sizes the browser has to receive: the grid's track decides how many cards fit across
    // the content column and when they drop to one line each, and the bar's floor is what keeps an hour with
    // nothing in it a stub on the page instead of a gap an operator has to interpret.
    it('carries the dashboard card grid and the floor under an empty chart bar', async () => {
        const css = await builtStylesheet();

        const gridAt = css.indexOf('.rdio-dashboard-cards{');

        assert.ok(gridAt >= 0, 'the built stylesheet carries no dashboard card grid rule; the cards have no width to lay themselves out in');

        const grid = css.slice(gridAt, css.indexOf('}', gridAt));

        assert.ok(
            grid.includes('repeat(auto-fit,minmax(280px,1fr))'),
            `the built dashboard grid rule is ${JSON.stringify(grid)}; the track that decides how many cards fit did not survive the build`,
        );

        const block = mediaBlock(css, 'min-width:720px');

        assert.ok(block, 'the built stylesheet carries no @media block that starts at 720 px; the room the column gives past the width the card was capped at has nothing to answer it');

        const wideAt = block.indexOf('.rdio-dashboard-cards{');

        assert.ok(wideAt >= 0, `the built 720 px block carries no dashboard card grid rule: ${JSON.stringify(block.slice(0, 220))}`);

        const scaled = block.slice(wideAt, block.indexOf('}', wideAt));

        assert.ok(
            scaled.includes('repeat(auto-fit,minmax(max(280px,calc((100% - 2 * var(--rdio-space-3)) / 3)),1fr))'),
            `the built dashboard grid rule from 720 px up is ${JSON.stringify(scaled)}; the scaled track floor that seats three cards and never a fourth did not survive the build`,
        );

        const barAt = css.indexOf('.rdio-dashboard-bar{');

        assert.ok(barAt >= 0, 'the built stylesheet carries no dashboard chart bar rule; the 24 hours have no bar to draw');

        const bar = css.slice(barAt, css.indexOf('}', barAt));

        assert.ok(
            bar.includes('min-width:var(--rdio-space-1)'),
            `the built dashboard bar rule is ${JSON.stringify(bar)}; the floor that keeps an empty hour visible did not survive the build`,
        );

        assert.ok(
            bar.includes('background:var(--rdio-accent)'),
            `the built dashboard bar rule is ${JSON.stringify(bar)}; the bar has no face of its own`,
        );
    });

    // The one declaration the bundle must not carry: the paragraph measure the sheet held until the
    // owner found the capped paragraph wrapping short with the card's room beside it. The built sheet
    // is read for it wherever the build could have put it — loose or inside a media block — because a
    // measure read loose at every width would hold a narrow screen's paragraphs back too.
    it('carries no paragraph measure anywhere in the bundle', async () => {
        const css = await builtStylesheet();

        assert.ok(
            !css.includes('70ch'),
            `the built stylesheet carries a 70ch measure (${JSON.stringify(css.slice(Math.max(0, css.indexOf('70ch') - 120), css.indexOf('70ch') + 40))}); the paragraph measure the owner had removed is back in the bundle`,
        );

        assert.ok(
            !mediaBlock(css, 'min-width:1200px'),
            'the built stylesheet carries an @media block that starts at 1200 px: the measure opened there and is gone, so a block at that width carries a paragraph cap under a name the reading above does not search for',
        );
    });
});
