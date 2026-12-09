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

// the progress row rides the audio clock: the engine anchors the
// elapsed reading to the recording's own position, which the replaced
// wall clock could not keep true across a replay or a pause.

import assert from 'node:assert/strict';
import { afterEach, beforeEach, describe, it } from 'node:test';

import './dom-shim.js';

import '../../../common/frontend/presentation/ui/primitives.js';
import '../../../common/frontend/presentation/display-format.js';

import '../presentation/listener/rdio-display.js';

import { connectFields, findAll } from './dom-shim.js';

import { getAppContext } from '../application/context.js';

import { formatTime, progressDate } from '../../../common/frontend/presentation/display-format.js';

const CALL = {
  id: 7,
  system: 1,
  talkgroup: 10,
  talkgroupData: { label: 'Fire dispatch', name: 'Fire dispatch' },
  systemData: { label: 'Metro' },
  frequency: 155000,
  dateTime: 1721692800000,
  audio: { data: [1] },
};

let el;
let ticks;
let realSetInterval;
let realClearInterval;
let realAudio;

beforeEach(() => {
  document.body.replaceChildren();

  const context = getAppContext();

  realAudio = context.audio;

  let elapsed = null;
  context.audio = {
    playbackElapsed: () => elapsed,
    setElapsed: (seconds) => {
      elapsed = seconds;
    },
  };

  ticks = [];
  realSetInterval = globalThis.setInterval;
  realClearInterval = globalThis.clearInterval;
  globalThis.setInterval = (cb, delay) => {
    ticks.push({ cb, delay });
    return 0;
  };
  globalThis.clearInterval = () => {};

  el = document.createElement('rdio-display');
  el.connectedCallback();
  connectFields(el);
});

afterEach(() => {
  el.disconnectedCallback();
  globalThis.setInterval = realSetInterval;
  globalThis.clearInterval = realClearInterval;
  getAppContext().audio = realAudio;
});

const progressTick = () => ticks.filter((t) => t.delay === 500)[0].cb;

const progressText = () =>
  findAll(el, (node) => node.tag === 'span' && node.className.split(/\s+/).includes('call-progress'))[0].textContent;

describe('presentation/listener/rdio-display — the progress row rides the audio clock', () => {
  const reading = (elapsed) => formatTime(progressDate(CALL.dateTime, elapsed));

  it('steps with the engine clock, holds while the clock is frozen, and restarts on a new recording', () => {
    const { store } = getAppContext();
    store.setState({ ...store.getState(), call: CALL });

    const tick = progressTick();
    const audio = getAppContext().audio;

    audio.setElapsed(0);
    tick();
    assert.equal(progressText(), reading(0), 'a fresh recording starts at the call start');

    audio.setElapsed(65);
    tick();
    assert.equal(progressText(), reading(65), 'the row steps with the recording, not with wall time');

    tick();
    assert.equal(progressText(), reading(65), 'a frozen clock — a suspended context — holds the reading');

    audio.setElapsed(130);
    tick();
    assert.equal(progressText(), reading(130), 'the recording continues where it froze');

    audio.setElapsed(0);
    tick();
    assert.equal(progressText(), reading(0), 'a new recording restarts the row at the call start');
  });
});
