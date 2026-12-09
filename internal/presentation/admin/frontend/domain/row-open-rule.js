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

// row-list sections keep one row open at a time; opening one closes the others;
// both functions are arithmetic over section state: no DOM, store, or clock.

// close the open rows that are not the opened row: one open row remains; a row the
// operator closed closes nothing.
export function rowsToClose(openKeys, openedKey) {
  if (!openKeys.includes(openedKey)) return [];

  return openKeys.filter((key) => key !== openedKey);
}

// the scroll a section gives back when rows above collapse: how far the opened row
// moved, plus the scroller offset; zero when a measurement is missing.
export function scrollCompensation(topBefore, topAfter) {
  if (!Number.isFinite(topBefore) || !Number.isFinite(topAfter)) return 0;

  return topAfter - topBefore;
}
