(function () {
  var root = document.currentScript ? document.currentScript.dataset.root : '';
  var COPY = '<svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><rect x="5.5" y="5.5" width="8" height="8" rx="1.5" fill="none" stroke="currentColor" stroke-width="1.4"/><path d="M10.5 3.5v-.5A1.5 1.5 0 0 0 9 1.5H4A1.5 1.5 0 0 0 2.5 3v5A1.5 1.5 0 0 0 4 9.5h.5" fill="none" stroke="currentColor" stroke-width="1.4"/></svg>';

  // Run a copy, then say how it went on the button for a moment.
  function onCopy(btn, label, copy) {
    var text = label.textContent, timer;
    btn.addEventListener('click', function () {
      copy().then(function () {
        btn.dataset.state = 'done';
        label.textContent = 'Copied';
      }, function () {
        label.textContent = 'Copy failed';
      }).then(function () {
        clearTimeout(timer);
        timer = setTimeout(function () { delete btn.dataset.state; label.textContent = text; }, 1800);
      });
    });
  }

  if (navigator.clipboard) {
    document.querySelectorAll('.codeblock').forEach(function (block) {
      var code = block.querySelector('code');
      var btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'copy';
      btn.innerHTML = COPY + '<span aria-live="polite">Copy</span>';
      onCopy(btn, btn.querySelector('span'), function () {
        // From a terminal session, copy what you'd type, not the output.
        var cmds = Array.prototype.map.call(code.querySelectorAll('.cmd'), function (c) { return c.textContent; });
        return navigator.clipboard.writeText(cmds.length ? cmds.join('\n') : code.textContent.replace(/\n$/, ''));
      });
      block.querySelector('.code-head').appendChild(btn);
    });

    var page = document.querySelector('.copy-page');
    if (page) {
      page.hidden = false;
      onCopy(page, page.querySelector('span'), function () {
        var md = fetch(page.dataset.md).then(function (r) {
          if (!r.ok) throw new Error(r.status);
          return r.text();
        });
        // Safari only allows a copy that starts inside the click, so hand it
        // the text as a promise where that's supported.
        if (window.ClipboardItem) {
          return navigator.clipboard.write([new ClipboardItem({
            'text/plain': md.then(function (t) { return new Blob([t], { type: 'text/plain' }); })
          })]);
        }
        return md.then(function (t) { return navigator.clipboard.writeText(t); });
      });
    }
  }

  // Close the small-screen menu on Escape or a click elsewhere.
  var menu = document.querySelector('.mobile-nav');
  document.addEventListener('click', function (e) { if (!menu.contains(e.target)) menu.open = false; });
  menu.addEventListener('keydown', function (e) {
    if (e.key === 'Escape') { menu.open = false; menu.querySelector('summary').focus(); }
  });

  // Mark the section being read in "On this page".
  var links = document.querySelectorAll('.toc a');
  if (links.length) {
    var heads = Array.prototype.map.call(links, function (a) { return document.getElementById(a.hash.slice(1)); });
    var mark = function () {
      var at = -1;
      heads.forEach(function (h, i) { if (h.getBoundingClientRect().top < 140) at = i; });
      if (at >= 0 && window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 2) at = heads.length - 1;
      links.forEach(function (a, i) { a.classList.toggle('here', i === at); });
    };
    addEventListener('scroll', mark, { passive: true });
    mark();
  }

  // Search
  var box = document.querySelector('.search');
  var input = document.getElementById('q');
  var list = document.getElementById('results');
  var index, loading, active = 0;
  box.hidden = false;

  function load() {
    loading = loading || fetch(root + 'search.json').then(function (r) {
      if (!r.ok) throw new Error(r.status);
      return r.json();
    }).then(function (d) { index = d; }, function () { loading = null; });
    return loading;
  }

  function find(q) {
    var words = q.toLowerCase().split(/\s+/).filter(Boolean);
    return index.map(function (e, i) {
      var title = (e.t || e.p).toLowerCase(), page = e.p.toLowerCase(), text = e.x.toLowerCase(), score = 0;
      var all = words.every(function (w) {
        var s = (title.split(/\W+/).indexOf(w) >= 0 ? 12 : title.indexOf(w) >= 0 ? 8 : 0) +
          (page.indexOf(w) >= 0 ? 3 : 0) + (text.indexOf(w) >= 0 ? 1 : 0);
        score += s;
        return s > 0;
      });
      return { e: e, i: i, score: all ? score + (e.t ? 0 : 2) : 0 };
    }).filter(function (r) { return r.score; })
      .sort(function (a, b) { return b.score - a.score || a.i - b.i; }).slice(0, 8);
  }

  function snippet(text, q) {
    var at = text.toLowerCase().indexOf(q.toLowerCase().split(/\s+/)[0]);
    var from = at > 50 ? text.lastIndexOf(' ', at - 20) + 1 : 0;
    return (from ? '… ' : '') + text.slice(from, from + 140);
  }

  function select(i) {
    var items = list.querySelectorAll('a');
    if (!items.length) return;
    active = (i + items.length) % items.length;
    items.forEach(function (a, n) { a.setAttribute('aria-selected', n === active); });
    input.setAttribute('aria-activedescendant', items[active].id);
    items[active].scrollIntoView({ block: 'nearest' });
  }

  function close() {
    list.hidden = true;
    input.setAttribute('aria-expanded', 'false');
    input.removeAttribute('aria-activedescendant');
  }

  function show() {
    var q = input.value.trim();
    if (!q) return close();
    list.textContent = '';
    if (!index) {
      load().then(function () { if (index) show(); });
      return;
    }
    var found = find(q);
    found.forEach(function (r, i) {
      var a = document.createElement('a'), b = document.createElement('b'), s = document.createElement('span');
      a.id = 'r' + i;
      a.setAttribute('role', 'option');
      a.tabIndex = -1;
      a.href = root + r.e.h;
      b.textContent = r.e.t ? r.e.p + ' › ' + r.e.t : r.e.p;
      s.textContent = snippet(r.e.x, q);
      a.append(b, s);
      list.appendChild(a);
    });
    if (!found.length) {
      var p = document.createElement('p');
      p.textContent = 'Nothing matches “' + q + '”.';
      list.appendChild(p);
    }
    list.hidden = false;
    input.setAttribute('aria-expanded', 'true');
    select(0);
  }

  input.addEventListener('focus', load);
  input.addEventListener('input', show);
  input.addEventListener('keydown', function (e) {
    if (e.key === 'ArrowDown') { e.preventDefault(); select(active + 1); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); select(active - 1); }
    else if (e.key === 'Escape') { if (list.hidden) input.blur(); close(); }
    else if (e.key === 'Enter') {
      var a = !list.hidden && list.querySelectorAll('a')[active];
      if (a) { close(); a.click(); }
    }
  });
  list.addEventListener('click', close);
  document.addEventListener('click', function (e) { if (!box.contains(e.target)) close(); });
  document.addEventListener('keydown', function (e) {
    if (e.key !== '/' || e.metaKey || e.ctrlKey || e.altKey || /^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName)) return;
    e.preventDefault();
    input.focus();
  });
})();
