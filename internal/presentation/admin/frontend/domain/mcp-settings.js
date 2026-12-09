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

// The MCP Server section's settings: whether the server's assistant surface
// answers, and the key the administrator signs with at /mcp.

// The section cannot be saved keyless: the server refuses a save that carries no
// admin key, so the working copy holds none while the key is empty, and the save
// bar holds the save until the field carries a key again.
export function mcpSettingsInvalid(settings) {
  return !settings?.adminKey;
}
