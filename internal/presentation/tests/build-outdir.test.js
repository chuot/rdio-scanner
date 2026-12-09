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

// tests for the build outdir: each bundle lands beside the package that embeds it
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

import { adminConfig, resolveOutDir, scannerConfig } from '../build.mjs';

// The presentation directory the paths below are read from. What is being asserted is which directory
// each build writes to, relative to the npm root, so the presentation directory is the one above the
// tests this file lives in.
const presentationDir = join(dirname(fileURLToPath(import.meta.url)), '..');

describe('build.mjs — the directory each application writes to', () => {
    it('writes the scanner bundle beside the Go package that embeds it', () => {
        assert.equal(scannerConfig.outDir, resolve(presentationDir, 'scanner', 'frontend', 'bundle'));
    });

    it('writes the admin bundle beside the Go package that embeds it', () => {
        assert.equal(adminConfig.outDir, resolve(presentationDir, 'admin', 'frontend', 'bundle'));
    });

    it('gives the two applications two directories, both inside the presentation layer', () => {
        assert.notEqual(scannerConfig.outDir, adminConfig.outDir);

        for (const config of [scannerConfig, adminConfig]) {
            assert.ok(
                config.outDir.startsWith(presentationDir + '/'),
                `the ${config.name} bundle is not inside the presentation layer`,
            );
        }
    });

    it('has no flag that points either build somewhere else, because there is one server', () => {
        assert.throws(() => resolveOutDir('../somewhere/else', ['--out', '../somewhere/else']), /--out is gone/);
        assert.throws(() => resolveOutDir('../somewhere/else', ['--out=../somewhere/else']), /--out is gone/);
    });
});
