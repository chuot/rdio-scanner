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

// the log view's auto-refresh decision: no clock, no DOM; the element hands in the
// poll and the timer.

export const LOG_REFRESH_DELAY = 10000;

export function createRefreshSchedule({
  poll,
  delay = LOG_REFRESH_DELAY,
  isBusy = () => false,
  setTimer = (fn, ms) => setTimeout(fn, ms),
  clearTimer = (id) => clearTimeout(id),
}) {
  let timer = null;

  function step() {
    // the next poll is scheduled before this one runs: a failed poll does not end the
    // refresh.
    timer = setTimer(step, delay);

    if (isBusy()) return;

    poll();
  }

  return {
    start() {
      if (timer !== null) return;

      timer = setTimer(step, delay);
    },

    stop() {
      if (timer === null) return;

      clearTimer(timer);

      timer = null;
    },

    isRunning: () => timer !== null,
  };
}
