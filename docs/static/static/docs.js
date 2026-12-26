const themeButtons = document.querySelectorAll('.theme-switch button');

function setTheme(theme) {
  document.documentElement.style.colorScheme = theme;
  for (const button of themeButtons) {
    button.setAttribute('aria-pressed', button.value === theme);
  }
}

setTheme(document.documentElement.style.colorScheme);
for (const button of themeButtons) {
  button.onclick = () => {
    setTheme(button.value);
    try {
      if (button.value) localStorage.setItem('theme', button.value);
      else localStorage.removeItem('theme');
    } catch {}
  };
}

const search = document.querySelector('input[type="search"]');
const results = document.querySelector('#results');
const menu = document.querySelector('[data-sidebar] nav');

menu.querySelector('[aria-current]').scrollIntoView({ block: 'nearest' });

search.addEventListener('input', () => {
  const query = search.value.trim().toLowerCase();
  menu.hidden = !!query;
  results.hidden = !query;
  results.replaceChildren();
  if (!query) return;

  for (const { title, body, url } of window.searchIndex) {
    const index = body.toLowerCase().indexOf(query);
    if (index < 0 && !title.toLowerCase().includes(query)) continue;

    const link = document.createElement('a');
    link.className = 'flex-col gap-1 mb-2';
    link.href = url;
    link.textContent = title;
    if (index > 0) {
      const snippet = document.createElement('small');
      snippet.className = 'text-light';
      const start = Math.max(0, index - 30);
      snippet.textContent = '…' + body.slice(start, index + 55).replaceAll('&gt;', '>') + '…';
      link.append(snippet);
    }
    results.append(link);
  }
  if (!results.childElementCount) results.textContent = 'No results';
});

for (const code of document.querySelectorAll('pre code')) {
  if (!navigator.clipboard) break;
  const button = document.createElement('button');
  button.className = 'small';
  button.dataset.variant = 'secondary';
  button.textContent = 'Copy';
  button.onclick = async () => {
    await navigator.clipboard.writeText(code.textContent);
    button.textContent = 'Copied';
    setTimeout(() => button.textContent = 'Copy', 1500);
  };
  code.before(button);
}
