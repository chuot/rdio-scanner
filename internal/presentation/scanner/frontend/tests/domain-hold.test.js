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

// tests for domain/hold: the HOLD SYS snapshot semantics
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import { holdSystemMap, holdTalkgroupMap } from '../domain/hold.js';
import { decodeMap } from '../domain/livefeed-map.js';

describe('domain/hold — HOLD SYS snapshot semantics', () => {
    const map = decodeMap({ 10: { 100: true, 101: false }, 20: { 200: true } });
    const call = { system: 10, talkgroup: 100 };

    it('keeps the current system selection and deactivates every other system', () => {
        const held = holdSystemMap(map, call);

        assert.equal(held[10][100].active, true);
        assert.equal(held[10][101].active, false);
        assert.equal(held[20][200].active, false);
    });

    it('a fully inactive current system is switched on as a whole', () => {
        const allOff = decodeMap({ 10: { 100: false, 101: false }, 20: { 200: true } });
        const held = holdSystemMap(allOff, call);

        assert.equal(held[10][100].active, true);
        assert.equal(held[10][101].active, true);
        assert.equal(held[20][200].active, false);
    });

    it('does not mutate the input map (snapshot source stays intact)', () => {
        holdSystemMap(map, call);

        assert.equal(map[20][200].active, true);
    });
});

describe('domain/hold — HOLD TG snapshot semantics', () => {
    const map = decodeMap({ 10: { 100: true, 101: true }, 20: { 200: true } });
    const call = { system: 10, talkgroup: 101 };

    it('keeps only the current talkgroup active', () => {
        const held = holdTalkgroupMap(map, call);

        assert.equal(held[10][100].active, false);
        assert.equal(held[10][101].active, true);
        assert.equal(held[20][200].active, false);
    });
});
