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

// admin alert audition: a private playback AudioContext; the gain lives in
// domain/oscillator; the sequence resolves on the last oscillator's onended.

import { scheduleOscillators } from '../../../../common/frontend/domain/oscillator.js';

let audioContext = null;

export function playAlert(alerts, name) {
  const sequence = name ? alerts?.[name] : null;

  if (!sequence?.length) return Promise.resolve();

  audioContext ??= new globalThis.AudioContext({ latencyHint: 'playback' });

  return scheduleOscillators(audioContext, sequence);
}
