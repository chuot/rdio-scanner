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

// tests for domain/replay-history: the last five calls kept for replay
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import { advanceReplayOffset, recordHistory } from '../domain/replay-history.js';

describe('domain/replay-history — last 5 history', () => {
    it('records played calls, newest first, capped at 5', () => {
        let history = new Array(5).fill(null);

        for (let i = 1; i <= 7; i++) {
            history = recordHistory(history, { id: i });
        }

        assert.deepEqual(history.map((c) => c?.id), [7, 6, 5, 4, 3]);
    });

    it('does not duplicate a call already in the history', () => {
        let history = recordHistory(recordHistory(new Array(5).fill(null), { id: 1 }), { id: 1 });

        assert.equal(history.filter((c) => c?.id === 1).length, 1);
    });

    it('ignores null calls', () => {
        const history = recordHistory(new Array(5).fill(null), null);

        assert.deepEqual(history, new Array(5).fill(null));
    });
});

describe('domain/replay-history — replayOffset walking', () => {
    it('first press replays the current call (offset stays 0)', () => {
        assert.equal(advanceReplayOffset(-1, 5), 0);
    });

    it('repeated presses walk the history: 1st, 2nd, 3rd item', () => {
        let offset = advanceReplayOffset(-1, 5);
        offset = advanceReplayOffset(offset, 5);
        assert.equal(offset, 1);
        offset = advanceReplayOffset(offset, 5);
        assert.equal(offset, 2);
    });

    it('the offset never exceeds the history length', () => {
        let offset = 4;
        offset = advanceReplayOffset(offset, 5);
        assert.equal(offset, 5);
        offset = advanceReplayOffset(offset, 5);
        assert.equal(offset, 5);
    });
});
