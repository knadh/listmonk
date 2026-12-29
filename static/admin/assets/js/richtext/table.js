// Custom table plugin for the Squire-based <richtext-editor>
import { t, closestInSelection, styleValue } from './data.js';

const GRID = 10;
const TABLE_STYLE = 'border-collapse:collapse;width:100%';
const CELL_STYLE = 'border:1px solid #ccc;padding:8px';

const tableHTML = (rows, cols) => {
  const row = `<tr>${`<td style="${CELL_STYLE}"><br></td>`.repeat(cols)}</tr>`;
  return `<table style="${TABLE_STYLE}" border="1"><tbody>${row.repeat(rows)}</tbody></table>`;
};

const newCell = (like) => {
  const el = document.createElement(like?.nodeName || 'TD');
  el.setAttribute('style', like?.getAttribute('style') ?? CELL_STYLE);
  el.append(document.createElement('br'));

  return el;
};

// Column positions include the space taken up by merged cells.
const columns = (row) => [...row.cells].flatMap((c) => Array(c.colSpan).fill(c));

// Row/column/table operations relative to the given cell.
function run(op, cell) {
  const row = cell.parentNode;
  const table = cell.closest('table');
  const cols = columns(row);
  const idx = cols.indexOf(cell);
  const rows = [...table.rows];

  switch (op) {
    case 'rowAbove':
    case 'rowBelow': {
      const tr = document.createElement('tr');
      tr.append(...cols.map(newCell));
      row.parentNode.insertBefore(tr, op === 'rowAbove' ? row : row.nextSibling);

      break;
    }
    case 'rowDelete':
      if (rows.length > 1) {
        row.remove();
      } else {
        table.remove();
      }

      break;
    case 'colLeft':
    case 'colRight': {
      const at = op === 'colLeft' ? idx : idx + cell.colSpan;
      for (const r of rows) {
        const cells = columns(r);
        const ref = cells[at];
        if (ref && ref === cells[at - 1]) {
          ref.colSpan += 1;
        } else {
          r.insertBefore(newCell(ref || r.lastElementChild), ref || null);
        }
      }

      break;
    }
    case 'colDelete':
      if (cols.length > 1) {
        for (const r of rows) {
          const ref = columns(r)[idx];
          if (ref?.colSpan > 1) {
            ref.colSpan -= 1;
          } else {
            ref?.remove();
          }
        }
      } else {
        table.remove();
      }

      break;
    case 'mergeRight': {
      const next = cell.nextElementSibling;
      cell.colSpan += next.colSpan;
      if (next.innerHTML !== '<br>') {
        if (cell.innerHTML === '<br>') {
          cell.replaceChildren();
        } else if (cell.lastChild) {
          cell.append(document.createElement('br'));
        }
        cell.append(...next.childNodes);
      }
      next.remove();
      break;
    }
    case 'splitCell':
      for (let i = 1; i < cell.colSpan; i += 1) {
        const sibling = newCell(cell);
        if (cell.rowSpan !== 1) {
          sibling.rowSpan = cell.rowSpan;
        }
        cell.after(sibling);
      }
      cell.removeAttribute('colspan');
      break;
    case 'tableDelete':
      table.remove();

      break;
    default:
      break;
  }
}

function openProperties(cmp, cell) {
  const d = cmp.querySelector('[data-rte-dialog="table"]');
  const f = d.querySelector('form');
  const row = cell.parentNode;
  const table = cell.closest('table');
  const header = [...row.cells].every((c) => c.matches('th'));
  const attrs = {
    width: 'width', textAlign: 'align', backgroundColor: 'bgcolor',
    border: 'border', padding: 'cellpadding', borderSpacing: 'cellspacing',
  };
  // Each scope's element and the cells in it.
  const scopes = {
    table: [table, [...table.rows].flatMap((r) => [...r.cells])],
    row: [row, row.cells],
    cell: [cell, [cell]],
  };

  f.header.checked = header;
  const fields = [...f.querySelectorAll('[data-scope] :is(input:not([type="checkbox"]), select)')].map((field) => {
    const key = field.name;
    const [el, cells] = scopes[field.closest('[data-scope]').dataset.scope];
    const { style } = key === 'padding' || (el === row && key === 'border') ? cell : el;
    field.value = style[key] || el.getAttribute(attrs[key]) || '';
    return { field, key, el, cells, initial: field.value };
  });

  f.onsubmit = (e) => {
    e.preventDefault();
    e.stopPropagation();
    cmp.editor.saveUndoState();
    for (const { field, key, el, cells, initial } of fields) {
      if (field.value === initial) {
        continue;
      }
      const value = styleValue(field);
      el.removeAttribute(attrs[key]);
      // Apply padding and borders directly to cells for email clients.
      let nodes = [el];
      if (key === 'padding') {
        nodes = cells;
      } else if (key === 'border' && el !== cell) {
        nodes = [el, ...cells];
      }
      for (const node of nodes) {
        node.style[key] = value;
      }
      if (key === 'borderSpacing') {
        table.style.borderCollapse = value ? 'separate' : 'collapse';
      }
    }

    if (f.header.checked !== header) {
      for (const c of [...row.cells]) {
        const el = document.createElement(header ? 'td' : 'th');
        for (const attr of c.attributes) {
          el.setAttribute(attr.name, attr.value);
        }
        el.append(...c.childNodes);
        c.replaceWith(el);
      }
    }
    d.close();
    cmp.editor.focus();
    cmp.sync();
  };
  d.showModal();
}

export function setupTable(cmp) {
  const ed = cmp.editor;
  const currentCell = () => closestInSelection(ed, cmp.content, 'td,th');

  // Grid-size picker.
  const grid = cmp.querySelector('[data-rte-tablegrid]');
  const label = cmp.querySelector('[data-rte-tablegrid-label]');
  const cells = Array.from({ length: GRID * GRID }, (_, i) => {
    const cell = document.createElement('span');
    cell.className = 'rte-tablegrid-cell';
    Object.assign(cell.dataset, { r: Math.floor(i / GRID) + 1, c: (i % GRID) + 1 });
    grid.append(cell);
    return cell;
  });
  const paint = (rows, cols) => {
    cells.forEach((cell) => cell.classList.toggle('is-active', cell.dataset.r <= rows && cell.dataset.c <= cols));
    label.textContent = rows ? `${rows} × ${cols}` : '';
  };

  paint(0, 0);

  grid.addEventListener('mouseover', (e) => {
    const cell = e.target.closest('.rte-tablegrid-cell');
    if (cell) {
      paint(+cell.dataset.r, +cell.dataset.c);
    }
  });

  grid.addEventListener('mouseleave', () => paint(0, 0));

  grid.addEventListener('click', (e) => {
    const cell = e.target.closest('.rte-tablegrid-cell');
    if (!cell) {
      return;
    }
    ed.focus();
    ed.insertHTML(tableHTML(+cell.dataset.r, +cell.dataset.c));
    paint(0, 0);
    grid.closest('[popover]')?.hidePopover();
  });

  // Floating cell toolbar.
  const base = (cmp.querySelector('.rte-toolbar svg.icon use')?.getAttribute('href') ?? '').split('#')[0];
  const btn = (op, icon, glyph = '') => `<button type="button" class="ghost" data-op="${op}" title="${t(`editor.${op}`)}">`
    + `<svg class="icon"><use href="${base}#icon-${icon}"></use></svg>${glyph && `<span>${glyph}</span>`}</button>`;

  const bar = document.createElement('div');
  bar.className = 'rte-table-tools';
  bar.hidden = true;
  bar.innerHTML = btn('rowAbove', 'plus', '↑') + btn('rowBelow', 'plus', '↓') + btn('rowDelete', 'trash-2', '—')
    + btn('colLeft', 'plus', '←') + btn('colRight', 'plus', '→') + btn('colDelete', 'trash-2', '|')
    + btn('mergeRight', 'table', '→') + btn('splitCell', 'table', '↔')
    + btn('tableProperties', 'table') + btn('tableDelete', 'trash-2');
  cmp.append(bar);

  const reposition = () => {
    const cell = currentCell();
    bar.hidden = !cell;
    if (!cell) {
      return;
    }

    bar.querySelector('[data-op="mergeRight"]').disabled = cell.nextElementSibling?.rowSpan !== cell.rowSpan;
    bar.querySelector('[data-op="splitCell"]').disabled = cell.colSpan === 1;
    const wrap = cmp.getBoundingClientRect();
    const r = cell.closest('table').getBoundingClientRect();
    bar.style.top = `${r.top - wrap.top - bar.offsetHeight - 4 + cmp.scrollTop}px`;
    bar.style.left = `${r.left - wrap.left}px`;
  };

  ed.addEventListener('pathChange', reposition);
  ed.addEventListener('select', reposition);
  ed.addEventListener('blur', () => { bar.hidden = true; });
  cmp.content.addEventListener('mouseup', reposition);

  bar.addEventListener('mousedown', (e) => e.preventDefault());
  bar.addEventListener('click', (e) => {
    const b = e.target.closest('[data-op]');
    const cell = b && currentCell();
    if (!cell) {
      return;
    }

    e.preventDefault();
    if (b.dataset.op === 'tableProperties') {
      openProperties(cmp, cell);
      return;
    }
    ed.saveUndoState();
    run(b.dataset.op, cell);
    cmp.sync();
    setTimeout(reposition, 0);
  });
}
