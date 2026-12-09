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

// Search pagination: server pages of 200, client pages of 10, as the
// legacy search component did.

export function serverOffset(pageIndex, clientPage, serverPage) {
  return Math.floor((pageIndex * clientPage) / serverPage) * serverPage;
}

export function needsRefetch(windowStart, currentServerOffset, serverPage) {
  return windowStart >= currentServerOffset + serverPage || windowStart < currentServerOffset;
}

// The client window that wraps the server page boundary is built by the
// wrap-around concatenation, not the legacy modulo slice.
export function clientSlice(results, windowStart, windowEnd, serverPage, clientPage) {
  const from = windowStart % serverPage;
  const to = windowEnd % serverPage + 1;

  const calls = from < to
    ? results.slice(from, to)
    : [...results.slice(from), ...results.slice(0, to)];

  while (calls.length < clientPage) calls.push(null);

  return calls;
}
