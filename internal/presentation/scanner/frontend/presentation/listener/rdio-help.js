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

// rdio-help: support snackbar linking to the configured email or the Rdio Scanner discussions
// page, with a 10 s countdown before it dismisses itself.

import { dismissSnackbar, escapeHtml, showSnackbar } from '../../../../common/frontend/presentation/ui/primitives.js';

export function showHelp(email) {
  const content = document.createElement('div');
  content.className = 'rdio-support';

  const message = document.createElement('span');

  if (email) {
    // the email is free text the administrator configured: it shows
    // as the text it is and plants no element.
    const safe = escapeHtml(email);

    message.innerHTML = `For further assistance please contact <b><a href="mailto:${safe}" target="_blank">${safe}</a></b>`;
  } else {
    message.innerHTML =
      'For further assistance please go to <b><a href="https://github.com/chuot/rdio-scanner/discussions" target="_blank">Rdio&nbsp;Scanner&nbsp;discussions</a></b>';
  }

  const countdown = startCountdown();

  content.append(message, countdown.node);
  showSnackbar(content, null);
}

// shared 10 s countdown footer used by the help and promo snackbars; the tag makes the native
// footer a flex row like every other row of that component.
export function startCountdown(tag = 'span') {
  const node = document.createElement(tag);
  node.className = 'countdown';

  let remaining = 10;
  node.textContent = `${remaining}`;

  const timer = setInterval(() => {
    remaining--;

    if (remaining < 1) {
      clearInterval(timer);
      dismissSnackbar();
    } else {
      node.textContent = `${remaining}`;
    }
  }, 1000);

  return { node, timer };
}
