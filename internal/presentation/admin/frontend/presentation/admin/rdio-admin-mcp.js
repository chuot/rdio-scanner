// rdio-admin-mcp: the MCP Server section: the server's assistant surface — whether
// it answers, the key the administrator signs with, and every command it answers to.

import './section-shell.js';

const NAME = 'mcp';

class RdioAdminMcp extends HTMLElement {
  connectedCallback() {
    if (this.dataset.bound) return;
    this.dataset.bound = '1';

    const root = document.createElement('div');
    root.className = 'rdio-admin-card mcp';

    const intro = document.createElement('p');
    intro.className = 'caption';
    intro.textContent = 'The server answers the /mcp path for assistants. The switch decides whether it answers at all; the key is what the administrator signs with; the list below is every command the surface answers to.';

    root.append(intro);

    const bar = document.createElement('rdio-admin-section-bar');
    bar.dataset.section = NAME;
    root.append(bar);

    this.replaceChildren(root);
  }
}

customElements.define('rdio-admin-mcp', RdioAdminMcp);
