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

// tests for domain/dirwatch: validateDirwatchRow accepts or rejects each row

import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import {
  maskHasToken,
  normalizeDirwatchRow,
  validDirectory,
  validExtension,
  validateDirwatchRow,
} from '../domain/dirwatch.js';

const validRow = () => ({
    delay: 2000,
    deleteAfter: true,
    directory: '/var/rdio/ingest',
    disabled: false,
    extension: 'mp3',
    frequency: 119100000,
    mask: '#TG_#DATE_#TIME_#HZ',
    order: 1,
    systemId: 11,
    talkgroupId: 1457,
    type: 'default',
});

// the two watches a carried-over deployment stores, in the shape the configuration
// answer hands them: frequency left at the zero value the reader gives it, one mask
// empty, and the delay such a deployment stores rather than the one this section writes.
const storedRows = () => [
    {
        delay: 2000,
        deleteAfter: true,
        directory: '/tmp/recorders/Laurentides',
        disabled: false,
        extension: 'mp3',
        frequency: 0,
        id: 2,
        mask: 'laurentides_#DATE_#TIME_#TGHZ',
        order: 1,
        systemId: 6,
        type: 'default',
    },
    {
        delay: 2000,
        deleteAfter: true,
        directory: '/tmp/recorders/sdrtrunk',
        disabled: false,
        extension: 'mp3',
        frequency: 0,
        id: 3,
        mask: '',
        order: 2,
        type: 'sdr-trunk',
    },
];

describe('domain/dirwatch — validateDirwatchRow', () => {
    it('accepts a complete valid row', () => {
        assert.deepEqual(validateDirwatchRow(validRow(), [validRow()]), {});
    });

    it('requires a directory', () => {
        const row = { ...validRow(), directory: '' };

        assert.deepEqual(validateDirwatchRow(row, [row]), { directory: 'Directory is required' });
    });

    it('rejects a directory duplicated across rows', () => {
        const other = { ...validRow(), order: 2 };

        assert.deepEqual(validateDirwatchRow(other, [validRow(), other]), { directory: 'Directory is already defined' });
    });

    it('rejects a network folder starting with a backslash', () => {
        const row = { ...validRow(), directory: '\\\\server\\share' };

        assert.deepEqual(validateDirwatchRow(row, [row]), { directory: 'Incompatible network folder' });
    });

    it('rejects an extension that is not alphanumeric', () => {
        const row = { ...validRow(), extension: 'mp3 ' };

        assert.deepEqual(validateDirwatchRow(row, [row]), { extension: 'Invalid extension' });
    });

    it('accepts an empty extension', () => {
        const row = { ...validRow(), extension: '' };

        assert.deepEqual(validateDirwatchRow(row, [row]), {});
    });

    it('rejects a mask without any known token', () => {
        const row = { ...validRow(), mask: 'cymx_#BOGUS' };

        assert.deepEqual(validateDirwatchRow(row, [row]), { mask: 'Invalid mask' });
    });

    it('accepts an empty mask string: a watch with no mask reads nothing out of a filename', () => {
        const row = { ...validRow(), mask: '' };

        assert.deepEqual(validateDirwatchRow(row, [row]), {});
    });

    it('accepts an empty mask string for a tag-parsing type', () => {
        const row = { ...validRow(), type: 'sdr-trunk', systemId: null, talkgroupId: null, mask: '' };

        assert.deepEqual(validateDirwatchRow(row, [row]), {});
    });

    it('accepts a mask holding a known token', () => {
        const row = { ...validRow(), mask: 'cymx_#TG_#DATE_#TIME_#HZ' };

        assert.deepEqual(validateDirwatchRow(row, [row]), {});
    });

    it('accepts an absent mask (legacy: only string values are validated)', () => {
        const row = { ...validRow(), type: 'dsdplus', mask: undefined };

        assert.deepEqual(validateDirwatchRow(row, [row]), {});
    });

    it('rejects a delay below 2000 milliseconds', () => {
        const row = { ...validRow(), delay: 1999 };

        assert.deepEqual(validateDirwatchRow(row, [row]), { delay: 'Delay value cannot be less than 2000 milliseconds.' });
    });

    it('accepts a delay of exactly 2000 milliseconds', () => {
        const row = { ...validRow(), delay: 2000 };

        assert.deepEqual(validateDirwatchRow(row, [row]), {});
    });

    it('accepts a frequency of 0: the value a watch with no frequency stores', () => {
        const row = { ...validRow(), frequency: 0 };

        assert.deepEqual(validateDirwatchRow(row, [row]), {});
    });

    it('rejects a negative frequency', () => {
        const row = { ...validRow(), frequency: -1 };

        assert.deepEqual(validateDirwatchRow(row, [row]), { frequency: 'Invalid frequency' });
    });

    it('accepts an absent frequency', () => {
        const row = { ...validRow(), frequency: undefined };

        assert.deepEqual(validateDirwatchRow(row, [row]), {});
    });

    it('requires a system for a default dirwatch without #SYS', () => {
        const row = { ...validRow(), systemId: null };

        assert.deepEqual(validateDirwatchRow(row, [row]), { systemId: 'System is required' });
    });

    it('exempts the system when the mask contains #SYS', () => {
        const row = { ...validRow(), systemId: null, mask: '#SYS_#TG_#DATE' };

        assert.deepEqual(validateDirwatchRow(row, [row]), {});
    });

    it('exempts the system when the mask contains #SYSLBL (legacy substring match)', () => {
        const row = { ...validRow(), systemId: null, mask: '#SYSLBL_#TG' };

        assert.deepEqual(validateDirwatchRow(row, [row]), {});
    });

    it('exempts the system for dsdplus, sdr-trunk and trunk-recorder', () => {
        for (const type of ['dsdplus', 'sdr-trunk', 'trunk-recorder']) {
            const row = { ...validRow(), type, systemId: null, talkgroupId: null };

            assert.deepEqual(validateDirwatchRow(row, [row]), {});
        }
    });

    it('requires a talkgroup for a default dirwatch without #TG', () => {
        const row = { ...validRow(), talkgroupId: null, mask: '#SYS_#DATE' };

        assert.deepEqual(validateDirwatchRow(row, [row]), { talkgroupId: 'Talkgroup is required' });
    });

    it('exempts the talkgroup when the mask contains #TG', () => {
        const row = { ...validRow(), talkgroupId: null, mask: '#TG_#DATE' };

        assert.deepEqual(validateDirwatchRow(row, [row]), {});
    });

    it('exempts the talkgroup when the mask contains #TGHZ (legacy substring match)', () => {
        const row = { ...validRow(), talkgroupId: null, mask: '#TGHZ_#DATE' };

        assert.deepEqual(validateDirwatchRow(row, [row]), {});
    });

    it('reports every failing field at once', () => {
        const row = { ...validRow(), directory: '', delay: 0, frequency: -1 };

        assert.deepEqual(validateDirwatchRow(row, [row]), {
            directory: 'Directory is required',
            delay: 'Delay value cannot be less than 2000 milliseconds.',
            frequency: 'Invalid frequency',
        });
    });
});

describe('domain/dirwatch — the rows a carried-over deployment stores', () => {
    it('accepts the stored default row whose frequency is 0', () => {
        const rows = storedRows();

        assert.deepEqual(validateDirwatchRow(rows[0], rows), {});
    });

    it('accepts the stored sdr-trunk row whose mask is the empty string', () => {
        const rows = storedRows();

        assert.deepEqual(validateDirwatchRow(rows[1], rows), {});
    });
});

describe('domain/dirwatch — helpers', () => {
    it('maskHasToken matches known tokens as substrings', () => {
        assert.equal(maskHasToken('#TGAFS_#DATE', '#TG'), true);
        assert.equal(maskHasToken('#TGAFS_#DATE', '#TGAFS'), true);
        assert.equal(maskHasToken('#DATE', '#TG'), false);
        assert.equal(maskHasToken(undefined, '#TG'), false);
    });

    it('validExtension accepts alphanumeric values and empty values', () => {
        assert.equal(validExtension('mp3'), true);
        assert.equal(validExtension('wav'), true);
        assert.equal(validExtension(''), true);
        assert.equal(validExtension(undefined), true);
        assert.equal(validExtension('mp3.'), false);
        assert.equal(validExtension('m p3'), false);
    });

    it('validDirectory rejects empty, network and duplicate directories', () => {
        const rows = [validRow(), { ...validRow(), order: 2 }];

        assert.equal(validDirectory('/var/rdio/unique', rows), true);
        assert.equal(validDirectory('', rows), false);
        assert.equal(validDirectory('\\\\server\\share', rows), false);
        assert.equal(validDirectory('/var/rdio/ingest', rows), false);
    });
});

// the server clamps stored delays to 1440; the section rule rejects below 2000
// no delay passes both, so loading clamps with Math.max(2000, delay)
describe('normalizeDirwatchRow (the legacy form-creation delay clamp)', () => {
    it('loads the delay the server clamps to one day as the floor the rule accepts', () => {
        const row = normalizeDirwatchRow({ ...validRow(), delay: 1440 });

        assert.equal(row.delay, 2000);
    });

    it('loads a delay above the floor as it is', () => {
        const row = normalizeDirwatchRow({ ...validRow(), delay: 2500 });

        assert.equal(row.delay, 2500);
    });

    it('loads an absent delay as it is', () => {
        const row = normalizeDirwatchRow({ ...validRow(), delay: undefined });

        assert.equal(row.delay, undefined);
    });

    it('leaves the rest of the row exactly as it is', () => {
        const row = normalizeDirwatchRow({ ...validRow(), delay: 1440 });

        assert.deepEqual({ ...row, delay: validRow().delay }, validRow());
    });

    // the reader leaves an unset frequency at its zero value, and the answer carries
    // that zero: loading it as a frequency would both show one and store one again.
    it('loads a frequency the answer gives as 0 as no frequency at all', () => {
        const row = normalizeDirwatchRow({ ...validRow(), frequency: 0 });

        assert.equal(row.frequency, undefined);
        assert.equal(Object.hasOwn(row, 'frequency'), false, 'the loaded row still carries a frequency the operator never set');
    });

    it('loads a stored frequency above zero as it is', () => {
        const row = normalizeDirwatchRow({ ...validRow(), frequency: 119100000 });

        assert.equal(row.frequency, 119100000);
    });

    it('loads the stored rows with no frequency and their masks and delays held', () => {
        const rows = storedRows().map((row) => normalizeDirwatchRow(row));

        assert.deepEqual(rows.map((row) => row.frequency), [undefined, undefined]);
        assert.deepEqual(rows.map((row) => row.mask), ['laurentides_#DATE_#TIME_#TGHZ', '']);
        assert.deepEqual(rows.map((row) => row.delay), [2000, 2000]);
    });
});
