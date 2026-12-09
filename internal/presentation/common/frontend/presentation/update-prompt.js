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

// The update prompt both applications ask: a waiting worker says a new build is waiting, the page
// asks its operator, and only a yes hands that worker its skip and reloads the page.

import { openDialog } from './ui/primitives.js';

let asked = false;

export function promptForUpdate(question) {
  navigator.serviceWorker?.addEventListener('message', (event) => {
    if (event.data?.type !== 'AppUpdateAvailable' || asked) return;

    asked = true;

    openDialog({
      title: 'New version available',
      content: question,
      actions: [
        { label: 'No' },
        {
          label: 'Yes',
          onClick: async () => {
            const registration = await navigator.serviceWorker.getRegistration();

            registration?.waiting?.postMessage({ type: 'SKIP_WAITING' });

            document.location.reload();
          },
        },
      ],
    });
  });
}
