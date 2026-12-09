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

// admin token session: sessionStorage rdio-scanner-admin-token, the raw JWT.
// the admin app holds no listener state and never touches localStorage.

export const ADMIN_TOKEN_KEY = 'rdio-scanner-admin-token';

export function createTokenStorage({ sessionStorage }) {
  return {
    getAdminToken() {
      return sessionStorage.getItem(ADMIN_TOKEN_KEY) || '';
    },

    setAdminToken(token) {
      sessionStorage.setItem(ADMIN_TOKEN_KEY, token);
    },

    clearAdminToken() {
      sessionStorage.removeItem(ADMIN_TOKEN_KEY);
    },
  };
}
