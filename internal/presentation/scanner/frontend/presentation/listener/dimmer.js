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

// display dimmer: lights the display when a call arrives or a control is pressed, and dims it
// again DIMMER_DELAY_MS later; the delay is a domain constant, and timers are injected so a
// fake clock can observe the timing.

export const DIMMER_DELAY_MS = 5000;

export function createDimmer({
  setTimeoutImpl = globalThis.setTimeout,
  clearTimeoutImpl = globalThis.clearTimeout,
  setDimmed,
}) {
  let timer = null;

  return {
    arm() {
      setDimmed(false);

      clearTimeoutImpl(timer);

      timer = setTimeoutImpl(() => setDimmed(true), DIMMER_DELAY_MS);
    },

    stop() {
      clearTimeoutImpl(timer);

      timer = null;
    },
  };
}
