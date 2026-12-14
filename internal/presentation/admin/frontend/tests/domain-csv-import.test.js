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

// tests for domain/csv-import: talkgroup import from csv
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import { importTalkgroups, importUnits, parseCsv } from '../domain/csv-import.js';

describe('domain/csv-import — talkgroup import', () => {
    const csv = [
        '"100","freq","Fire Dispatch 1","freq2","Fire Dispatch one","Dispatch","Fire"',
        '"101","freq","Fire Dispatch 2","freq2","Fire Dispatch two","Dispatch","Fire"',
        '"101","dup","dupe row","x","y","z","w"',
        'not-a-number,x,x,x,x,x,x',
        '',
    ].join('\n');

    it('parses rows, strips quotes, filters non-numeric ids and dedupes by id', () => {
        const rows = parseCsv(csv);

        assert.deepEqual(rows.map((r) => r[0]), ['100', '101']);
    });

    it('creates missing groups and tags with next ids and prepends talkgroups', () => {
        const config = {
            groups: [{ id: 4, label: 'Existing' }],
            tags: [],
            systems: [{ id: 7, label: 'SYS', talkgroups: [{ id: 50, label: 'Old' }] }],
        };
        const system = config.systems[0];

        const rows = parseCsv(csv);
        const next = importTalkgroups(config, system, rows);

        assert.deepEqual(next.groups.map((g) => g.label), ['Existing', 'Fire']);
        assert.equal(next.groups[1].id, 5);

        assert.deepEqual(next.tags, [{ id: 1, label: 'Dispatch' }]);

        // legacy unshifts each row: last parsed row ends up first
        assert.deepEqual(next.systems[0].talkgroups.map((tg) => tg.label), ['Fire Dispatch 2', 'Fire Dispatch 1', 'Old']);
        assert.deepEqual(next.systems[0].talkgroups[0], {
            talkgroupRef: 101,
            label: 'Fire Dispatch 2',
            name: 'Fire Dispatch two',
            groupIds: [5],
            tagId: 1,
        });
    });

    it('reuses existing groups and tags instead of creating duplicates', () => {
        const config = {
            groups: [{ id: 2, label: 'Fire' }],
            tags: [{ id: 3, label: 'Dispatch' }],
            systems: [{ id: 7, talkgroups: [] }],
        };

        const next = importTalkgroups(config, config.systems[0], parseCsv(csv));

        assert.equal(next.groups.length, 1);
        assert.deepEqual(next.systems[0].talkgroups[0].groupIds, [2]);
        assert.equal(next.systems[0].talkgroups[0].tagId, 3);
    });

    it('maps a trunk recorder row through the trunk-recorder style', () => {
        const config = {
            groups: [],
            tags: [],
            systems: [{ id: 7, talkgroups: [] }],
        };

        // Decimal, Hex, Mode, Alpha Tag, Description, Tag, Category, Priority
        const csv = ['"2345","0925","FDMA","County Fire","County Fire Dispatch","Fire","Fire Dept","7"', ''].join('\n');

        const next = importTalkgroups(config, config.systems[0], parseCsv(csv), 'trunk-recorder');

        assert.deepEqual(next.groups, [{ id: 1, label: 'Fire Dept' }]);
        assert.deepEqual(next.tags, [{ id: 1, label: 'Fire' }]);

        assert.deepEqual(next.systems[0].talkgroups[0], {
            talkgroupRef: 2345,
            label: 'County Fire',
            name: 'County Fire Dispatch',
            groupIds: [1],
            tagId: 1,
        });
    });

    it('maps the same row as today when no style is named', () => {
        const config = {
            groups: [],
            tags: [],
            systems: [{ id: 7, talkgroups: [] }],
        };

        // the same eight-column row: under the default radio reference mapping
        // column 2 is the label, column 4 the name, column 5 the tag, column 6 the group
        const csv = ['"2345","0925","FDMA","County Fire","County Fire Dispatch","Fire","Fire Dept","7"', ''].join('\n');

        const next = importTalkgroups(config, config.systems[0], parseCsv(csv));

        assert.deepEqual(next.systems[0].talkgroups[0], {
            talkgroupRef: 2345,
            label: 'FDMA',
            name: 'County Fire Dispatch',
            groupIds: [1],
            tagId: 1,
        });
    });
});

describe('domain/csv-import — unit import', () => {
    it('parses unit rows and appends units with unitRef and order', () => {
        const config = { systems: [{ id: 7, units: [{ id: 1, label: 'Old Unit' }] }] };

        const rows = parseCsv('"5001","Unit One"\n5002,Unit Two\n');
        const next = importUnits(config, config.systems[0], rows);

        assert.deepEqual(next.systems[0].units.map((u) => u.label), ['Old Unit', 'Unit One', 'Unit Two']);
        assert.deepEqual(next.systems[0].units[1], { unitRef: 5001, label: 'Unit One', order: 1 });
        assert.equal(next.systems[0].units[2].order, 2);
    });
});
