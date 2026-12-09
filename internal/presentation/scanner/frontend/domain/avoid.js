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

// AVOID button cycle state machine: active, avoided indefinitely,
// 30M, 60M, 120M, back to active.

import { cloneMap } from './livefeed-map.js';

export function nextAvoidStep({ avoided, minutes }) {
  if (!avoided) return { status: false };

  switch (minutes) {
    case 30:
      return { minutes: 60, status: false };
    case 60:
      return { minutes: 120, status: false };
    case 120:
      return { status: true };
    default:
      return { minutes: 30, status: false };
  }
}

// timed-avoid expiry: re-activates and clears.
export function expireAvoid(map, systemRef, talkgroupRef) {
  const next = cloneMap(map);
  const lfm = next?.[systemRef]?.[talkgroupRef];
  if (lfm) {
    lfm.active = true;
    delete lfm.minutes;
  }
  return next;
}
