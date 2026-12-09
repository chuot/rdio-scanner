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

// Schedules the keypad beep and alert oscillator sequences.
// An empty sequence resolves immediately; the legacy promise never
// resolved for an empty array.

export function scheduleOscillators(context, sequence) {
  return new Promise((resolve) => {
    if (!context || !Array.isArray(sequence) || sequence.length === 0) {
      resolve();
      return;
    }

    const gain = context.createGain();

    gain.gain.value = 0.1;

    gain.connect(context.destination);

    sequence.forEach((data, index) => {
      const oscillator = context.createOscillator();

      oscillator.connect(gain);

      oscillator.frequency.value = data.frequency;

      oscillator.type = data.type;

      if (index === sequence.length - 1) {
        oscillator.onended = () => resolve();
      }

      oscillator.start(context.currentTime + data.begin);

      oscillator.stop(context.currentTime + data.end);
    });
  });
}
