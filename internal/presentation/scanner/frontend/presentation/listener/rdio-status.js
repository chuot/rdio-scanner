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

// rdio-status: branding line and server LED.

import { getAppContext } from '../../application/context.js';
import { LED_COLORS, resolveLedColor } from '../../domain/alert-priority.js';

class RdioStatus extends HTMLElement {
  connectedCallback() {
    const { store } = getAppContext();

    this.innerHTML = `
      <div class="branding"></div>
      <div class="led off" role="img" aria-label="Server status"></div>
    `;

    this.branding = this.querySelector('.branding');
    this.led = this.querySelector('.led');

    this.unsubscribe = store.subscribe(['config', 'call', 'pause', 'listeners'], () => this.render());
    this.render();
  }

  disconnectedCallback() {
    this.unsubscribe?.();
  }

  render() {
    const { config, call, pause } = getAppContext().store.getState();

    this.branding.textContent = config?.branding ?? '';

    const style = call && pause ? 'on paused' : call ? 'on' : 'off';

    const color = call ? resolveLedColor(call, LED_COLORS) : 'green';

    this.led.className = `led ${style} ${color}`;
    this.led.setAttribute('aria-label', `Server status: ${style}`);
  }
}

customElements.define('rdio-status', RdioStatus);
