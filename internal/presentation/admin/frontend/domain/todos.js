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

// admin panel todo list derivation.

export function computeTodos(config, { passwordNeedChange } = {}) {
  const todos = [];

  if (passwordNeedChange) {
    todos.push({
      level: 'warn',
      message: 'You are using the default admin password, please change it from the tools / admin password menu.',
    });
  }

  if (!config?.systems?.length) {
    todos.push({
      level: 'info',
      message: 'No systems defined. Define one from the Systems menu, or turn on Options ▸ Auto Populate to have them created for you.',
      // the todo names the control that clears it: the operator follows the stated path.
      step: { section: 'options', control: 'autoPopulate' },
    });
  }

  if (!config?.apikeys?.length && !config?.dirwatch?.length) {
    todos.push({
      level: 'info',
      message: 'No apikeys or dirwatch defined. Set at least one to allow ingesting audio files.',
    });
  }

  return todos;
}
