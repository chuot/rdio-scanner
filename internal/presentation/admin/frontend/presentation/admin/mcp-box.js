// presentational box: the section hands it one kind's group of the command
// list; each capability is a detail row — the summary line carries the name,
// the effect, and the reach, and it opens on the description the surface
// registers for it. The box never issues requests.

class RdioAdminMcpBox extends HTMLElement {
  connectedCallback() {
    if (this.dataset.bound) return;
    this.dataset.bound = '1';

    const group = this.group;

    if (!group) return;

    const box = document.createElement('div');
    box.className = 'rdio-admin-mcp-box';

    // The title and the icon are built as nodes, not markup: the title falls
    // back to the kind's own name, and a string from the wire travels verbatim.
    const title = document.createElement('p');
    title.className = 'box-title';

    const icon = document.createElement('i');
    icon.className = 'material-icons';
    icon.setAttribute('aria-hidden', 'true');
    icon.textContent = group.icon;

    const words = document.createElement('span');
    words.textContent = group.title;

    title.append(icon, words);

    box.append(title);

    const list = document.createElement('div');
    list.className = 'capability-list';

    for (const capability of group.capabilities ?? []) {
      list.append(this.row(capability));
    }

    box.append(list);

    this.replaceChildren(box);
  }

  row(capability) {
    const row = document.createElement('details');
    row.className = 'capability';

    const summary = document.createElement('summary');

    const name = document.createElement('code');
    name.className = 'capability-name';
    name.textContent = capability.name;

    const effect = document.createElement('span');
    effect.className = `capability-effect effect-${capability.effect}`;
    effect.textContent = capability.effect;

    const reach = document.createElement('span');
    reach.className = 'capability-reach';
    reach.textContent = capability.reach;

    summary.append(name, effect, reach);

    row.append(summary);

    // a capability without a description carries no detail: an empty opening
    // would promise words that are not there.
    if (capability.description) {
      const detail = document.createElement('div');
      detail.className = 'capability-detail';

      const description = document.createElement('p');
      description.className = 'capability-description';
      description.textContent = capability.description;

      detail.append(description);

      row.append(detail);
    }

    return row;
  }
}

customElements.define('rdio-admin-mcp-box', RdioAdminMcpBox);
