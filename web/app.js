"use strict"
const $ = s => document.querySelector(s),
  all = s => [...document.querySelectorAll(s)]
const paths = {
  studio: 'M17 10a7 7 0 1 1-14 0 7 7 0 1 1 14 0 M15 15l6 6',
  sky: 'M3 17h.1M6 10h.1M10 15h.1M14 6h.1M17 13h.1M21 4h.1M19 19h.1M4 4h.1M12 20h.1',
  lab: 'M9 3h6m-5 0v7L4 20q0 1 1 1h14q1 0 1-1l-6-10V3M8 14h8',
  vault: 'M3 5h7l2 3h9v12H3z',
  eval: 'M4 3v17h17M8 15v-4m5 4V6m5 9V9',
  keyword: 'M4 6V4h16v2M12 4v16m-4 0h8',
  exact: 'M3 20 20 3m-9 0h9v9M3 14V4h3m5 16h9v-3',
  ivf: 'M12 3 3 8l9 5 9-5zM3 12l9 5 9-5M3 16l9 5 9-5',
  hybrid: 'M15 4h5v5M4 6h3q3 0 6 6t6 6h1m-5-3 5 3-5 3M4 18h2q3 0 5-4M14 9l6-5',
  arrow: 'M4 12h16m-7-7 7 7-7 7',
  compare: 'M3 4h7v16H3zM14 4h7v16h-7z',
  filter: 'M3 7h5m4 0h9M3 17h9m4 0h5M8 4v6M16 14v6',
  time: 'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M12 7v5l4 2',
  plus: 'M4 12h16M12 4v16',
  expand: 'M8 4h12v12m0-12L4 20'
}
const icon = name => `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="${name==='sky'?4:1.8}" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="${paths[name]}"/></svg>`
const views = {
  studio: ['Search Studio', 'Find Meaning, Not Just Matches.', 'Retrieval workspace'],
  sky: ['Vector Observatory', 'Explore document neighborhoods in a two-dimensional PCA projection.', 'Embedding space'],
  lab: ['Index Laboratory', 'Measure how many candidates you can skip while preserving nearest neighbors.', 'Inverted file index'],
  vault: ['Document Vault', 'Browse, import and edit the collection behind every live search.', 'Persistent collection'],
  eval: ['Retrieval Evaluation', 'Compare search accuracy, relevance and speed on controlled workloads.', 'Experiment history']
}
const modes = {
  keyword: 'Keyword',
  exact: 'Exact vector',
  ivf: 'IVF',
  hybrid: 'Hybrid'
}
const labels = {
  keyword: 'BM25',
  exact: 'Cosine',
  ivf: 'Cosine',
  hybrid: 'RRF'
}
const esc = v => String(v ?? '').replace(/[&<>"']/g, x => ({
  '&': '&amp;',
  '<': '&lt;',
  '>': '&gt;',
  '"': '&quot;',
  "'": '&#39;'
} [x]))
const fmt = v => Number(v).toLocaleString('en-US', {
    maximumFractionDigits: 1
  }),
  pct = v => (v * 100).toFixed(1) + '%',
  ms = v => v.toFixed(3) + ' ms'
const options = (values, chosen, first) => (first ? `<option value="">${first}</option>` : '') + values.map(v => `<option ${v===chosen?'selected':''}>${esc(v)}</option>`).join('')
const tag = (s, gray = false) => `<span class="tag ${gray?'gray':''}">${esc(s)}</span>`
const fields = rows => rows.map(([k, v]) => `<div class="between detailrow"><span class="muted">${k}</span><b>${esc(v)}</b></div>`).join('')
const stats = rows => `<div class="numbers">${rows.map(([k,v])=>`<div><p>${k}</p><strong>${v}</strong></div>`).join('')}</div>`
const table = (titles, rows) => `<div class="scroll"><table><thead><tr>${titles.map(t=>`<th>${t}</th>`).join('')}</tr></thead><tbody>${rows.join('')}</tbody></table></div>`
const tr = (cells, attrs = '') => `<tr ${attrs}>${cells.map(v=>`<td>${v}</td>`).join('')}</tr>`
let info, view, points, compare = false,
  filterOpen = false,
  req = 0,
  timer, redraw = () => {}
let state = {
  query: 'Slow database queries after migration',
  mode: 'hybrid',
  metric: 'cosine',
  k: 10,
  nprobe: 4,
  category: '',
  source: '',
  tag: ''
}
let vaultFilter = '',
  offset = 0

function toast(text) {
  if ($('dialog').open) {
    $('#error').textContent = text;
    return
  }
  $('#toast').textContent = text;
  $('#toast').hidden = false
  clearTimeout(timer);
  timer = setTimeout(() => $('#toast').hidden = true, 3500)
}
async function api(path, data, method = data === undefined ? 'GET' : 'POST', csv = false) {
  const r = await fetch('/api/' + path, {
    method,
    headers: {
      'Content-Type': csv ? 'text/csv' : 'application/json'
    },
    body: csv ? data : JSON.stringify(data)
  })
  const body = await r.json()
  if (!r.ok) throw Error(body.error || 'Request failed')
  return body
}
window.onunhandledrejection = e => {
  toast(e.reason.message);
  console.error(e.reason)
}

function canvas(el) {
  const w = el.clientWidth,
    h = el.clientHeight,
    d = Math.min(devicePixelRatio, 2)
  el.width = w * d;
  el.height = h * d
  const c = el.getContext('2d');
  c.scale(d, d);
  return [c, w, h]
}

function wave() {
  const [c, w, h] = canvas($('#wave'))
  const grad = c.createLinearGradient(0, 0, w, 0)
  grad.addColorStop(0, '#ac76ff');
  grad.addColorStop(.5, '#4933fe');
  grad.addColorStop(1, '#9665ff')
  c.fillStyle = grad
  for (let j = 0; j < 31; j++) {
    const v = j / 30
    c.globalAlpha = .42 + v * .45
    for (let i = 0; i < 107; i++) {
      const u = i / 106
      const x = w * u
      const y = h * (.51 + .22 * Math.sin(u * 8.2 + v * 3.1) + .15 * Math.cos(u * 5.9 - v * 3.4) + .21 * (v - .5))
      c.beginPath();
      c.arc(x, y, .68 + v * .77, 0, 7);
      c.fill()
    }
  }
}
window.onresize = () => {
  wave();
  redraw()
}
async function route() {
  const id = ++req
  view = Object.hasOwn(views, location.hash.slice(1)) ? location.hash.slice(1) : 'studio'
  const [name, sub, over] = views[view]
  document.title = 'RecallGrid · ' + name
  $('nav').innerHTML = Object.keys(views).map(k => `<a class="${k===view?'active':''}" href="#${k}" aria-label="${views[k][0]}">${icon(k)}<span>${views[k][0]}</span><b>${({studio:"Studio",sky:"Vectors",lab:"Index",vault:"Vault",eval:"Evaluate"})[k]}</b></a>`).join('')
  $('h1').textContent = name;
  $('#subtitle').textContent = sub;
  $('#eyebrow').textContent = over
  $('#page').innerHTML = '<p>Loading…</p>';
  redraw = () => {};
  wave()
  window.scrollTo(0, 0)
  const data = await api('index');
  if (id !== req) return
  info = data
  $('#status').textContent = 'Local · ' + fmt(info.count) + ' docs'
  state.k = Math.min(state.k, info.limits.K);
  state.nprobe = Math.min(state.nprobe, info.limits.Probe)
  for (const [k, list] of [
      ['category', info.categories],
      ['source', info.sources],
      ['tag', info.tags]
    ])
    if (!list.includes(state[k])) state[k] = ''
  await ({
    studio,
    sky,
    lab,
    vault,
    eval: evaluation
  } [view])()
}
window.onhashchange = route

function queryBar() {
  return `<div class="row query">${icon('studio')}<input id="query" type="search" aria-label="Search query" required maxlength="${info.limits.Query}" value="${esc(state.query)}" placeholder="Ask about a topic…"><button class="primary" type="submit">Search ${icon('arrow')}</button></div>`
}

function probeControl() {
  return `<label class="control">nprobe <input type="number" id="probe" min="1" max="${info.limits.Probe}" value="${state.nprobe}" required></label>`
}

function studio() {
  const active = state.category || state.source || state.tag
  const comparing = compare ? 'Exit comparison' : 'Compare'
  $('#page').innerHTML = `<form class="searchbox">${queryBar()}
 <div class="tools"><div class="tabs">${Object.keys(modes).map(m=>`<button type="button" data-mode="${m}" class="${!compare&&state.mode===m?'on':''}">${icon(m)}${modes[m]}</button>`).join('')}</div>
 <label class="control">Top K <input required type="number" id="k" min="1" max="${info.limits.K}" value="${state.k}"></label>
 ${!compare&&state.mode==='ivf'?probeControl():''}
 <div class="actions"><button type="button" id="filter">${icon('filter')} Filters${active?' •':''}</button><button type="button" id="compare">${icon('compare')} ${comparing}</button></div></div>
 <div id="filters" ${filterOpen?'':'hidden'}>${[['category',info.categories,'All categories'],['source',info.sources,'All sources'],['tag',info.tags,'All tags'],['metric',['cosine','dot','euclidean'],'']].map(([key,arr,first])=>`<label class="control">${key}<select id="${key}">${options(arr,state[key],first)}</select></label>`).join('')}</div>
 </form><div class="results"></div>`
  const form = $('form')
  form.onsubmit = e => {
    e.preventDefault();
    state.query = $('#query').value.trim();
    showResults()
  }
  form.onchange = e => {
    const k = e.target.id
    if (!e.target.checkValidity() || k === 'query') return
    state[k === 'probe' ? 'nprobe' : k] = e.target.type === 'number' ? +e.target.value : e.target.value
    state.query = $('#query').value;
    studio()
  }
  $('#filter').onclick = () => {
    filterOpen = !filterOpen;
    $('#filters').hidden = !filterOpen
  }
  $('#compare').onclick = () => {
    compare = !compare;
    state.query = $('#query').value;
    studio()
  }
  all('[data-mode]').forEach(b => b.onclick = () => {
    state.mode = b.dataset.mode;
    compare = false;
    state.query = $('#query').value;
    studio()
  })
  return showResults()
}

function hitList(r, mode) {
  const metric = mode === 'hybrid' || mode === 'keyword' ? labels[mode] : ({
    cosine: 'Cosine',
    euclidean: 'Distance',
    dot: 'Dot'
  })[state.metric]
  return `<div><div class="between sectionhead"><h2>${compare?modes[mode]:'Ranked results'} <span>· ${r.hits.length}</span></h2><div class="statline"><span>${icon('ivf')} ${fmt(r.candidates)} candidates</span><span>${icon('time')} ${ms(r.ms)}</span></div></div>
 ${r.unknown?'<div class="notice">Outside the encoder vocabulary. Only keyword matches are available.</div>':''}
 ${r.hits.map((d,i)=>`<article class="result" data-id="${d.id}"><span class="rank mono">${String(i+1).padStart(2,'0')}</span>
 <div class="between"><h3><button>${esc(d.title)}</button></h3><span class="score">${metric} ${d.score.toFixed(mode==='hybrid'?5:4)}</span></div>
 <p>${esc(d.text.slice(0,245))}${d.text.length>245?'…':''}</p>
 <div class="badges">${tag(d.category)}<small>${d.id}</small>${d.keywordRank?tag('BM25 #'+d.keywordRank,true):''}${d.vectorRank?tag('Vector #'+d.vectorRank,true):''}</div></article>`).join('')||'<div class="empty">No matches. Try a different query, remove filters or increase nprobe.</div>'}</div>`
}

function bindDocs() {
  all('[data-id]').forEach(el => el.onclick = () => inspect(el.dataset.id))
}
async function showResults() {
  const ticket = ++req,
    el = $('.results')
  el.textContent = 'Searching…';
  redraw = () => {}
  try {
    if (compare) {
      const [a, b] = await Promise.all(['keyword', 'exact'].map(mode => api('search', {
        ...state,
        mode
      })))
      if (ticket !== req) return
      el.innerHTML = `<div class="duo compare">${hitList(a,'keyword')}${hitList(b,'exact')}</div>`
    } else {
      const [r, cloud] = await Promise.all([api('search', state), points || api('points')]);
      if (ticket !== req) return
      points = cloud
      const explanation = {
        hybrid: 'Reciprocal rank fusion adds 1 / (60 + rank) from each of the top 100 keyword and exact vector lists. A missing rank adds zero.',
        exact: 'Every eligible vector is scored. Larger cosine and dot scores are closer. Smaller Euclidean distances are closer.',
        keyword: 'BM25 rewards rare query terms and repeated matches while adjusting for document length.',
        ivf: 'Only vectors in the nearest ' + state.nprobe + ' lists are scored. More probes inspect more of the collection.'
      }
      el.innerHTML = `<div class="grid">${hitList(r,state.mode)}<aside class="stack">
 <div class="panel dark"><div class="between"><h3>Vector neighborhood</h3><a href="#sky" aria-label="Open observatory">${icon('expand')}</a></div><canvas id="mini" class="map" aria-label="PCA of the collection"></canvas>${legend()}</div>
 <div class="panel"><div class="kicker">Ranking method</div><h3 style="margin-top:8px">${modes[state.mode]} search</h3><p class="description">${explanation[state.mode]}</p>${fields([['Encoder','TF-IDF + SVD'],['Dimensions',info.dimensions],['IVF lists',info.sizes.length]])}</div></aside></div>`
      redraw = () => plot($('#mini'), r, false);
      redraw()
    }
    bindDocs()
  } catch (e) {
    if (ticket === req) el.textContent = e.message
  }
}

function legend() {
  return `<div class="legend">${[['#afa4ff','Documents'],['#ff9574','Retrieved'],['#d9ff70','Query']].map(([c,k])=>`<span><i style="background:${c}"></i>${k}</span>`).join('')}</div>`
}

function plot(el, r, large) {
  if (!el) return
  const [c, w, h] = canvas(el), pad = large ? 28 : 14
  const cloud = points.points
  const coords = cloud.map(d => d.p).concat(points.centers)
  if (!r.unknown) coords.push(r.point)
  const scales = [0, 1].map(i => {
    const values = coords.map(p => p[i]),
      min = Math.min(...values),
      range = Math.max(...values) - min || 1
    return x => pad + (x - min) / range * ((i ? h : w) - pad * 2)
  })
  const x = p => scales[0](p[0]),
    y = p => h - scales[1](p[1])
  c.lineWidth = 1;
  c.strokeStyle = '#ffffff10'
  for (let i = 1; i < 10; i++) {
    c.beginPath();
    c.moveTo(w * i / 10, 0);
    c.lineTo(w * i / 10, h);
    c.moveTo(0, h * i / 10);
    c.lineTo(w, h * i / 10);
    c.stroke()
  }
  const dot = (p, size, color) => {
    c.fillStyle = color;
    c.beginPath();
    c.arc(x(p), y(p), size, 0, 7);
    c.fill()
  }
  const chosen = large ? $('#cluster').value : ''
  const visible = cloud.filter(d => chosen === '' || d.cluster === +chosen)
  const hits = new Set(r.hits.map(d => d.id))
  for (const d of visible) dot(d.p, large ? 2.8 : 1.65, `hsla(${205+d.cluster*47%77},95%,77%,.7)`)
  if (large && $('#centers').checked) {
    c.strokeStyle = '#ffffffbd';
    c.lineWidth = 1.5
    points.centers.forEach((p, i) => {
      if (chosen !== '' && +chosen !== i) return
      c.strokeRect(x(p) - 4, y(p) - 4, 8, 8)
    })
  }
  for (const d of visible)
    if (hits.has(d.id)) {
      if (!r.unknown) {
        c.strokeStyle = '#ff957466';
        c.beginPath();
        c.moveTo(x(d.p), y(d.p));
        c.lineTo(x(r.point), y(r.point));
        c.stroke()
      }
      dot(d.p, large ? 5 : 3.5, '#ff9574')
    }
  if (!r.unknown) {
    dot(r.point, 13, '#d9ff702f');
    dot(r.point, 7, '#1b1942');
    dot(r.point, 5, '#d9ff70')
  }
  if (large) {
    c.fillStyle = '#ccc9f9';
    c.font = '12px monospace';
    c.fillText('PC 1 →', w - 56, h - 5);
    c.fillText('PC 2 ↑', 5, 15)
    const nearest = e => {
      let best = 196,
        found
      for (const d of visible) {
        const dist = (x(d.p) - e.offsetX) ** 2 + (y(d.p) - e.offsetY) ** 2
        if (dist < best) {
          best = dist;
          found = d
        }
      }
      return found
    }
    el.onmousemove = e => {
      const d = nearest(e)
      $('#tip').textContent = d ? `${d.id} · List ${d.cluster} · ${d.title}` : 'Hover for details or click a point to open its document.'
    }
    el.onclick = e => {
      const d = nearest(e);
      if (d) inspect(d.id)
    }
  } else el.onclick = () => location.hash = 'sky'
}
async function sky() {
  $('#page').innerHTML = `<div class="stack"><form class="searchbox">${queryBar()}<div class="tools"><span class="tag">${modes[state.mode]}</span><span class="muted">Using Search Studio settings</span><a href="#studio">Change settings →</a></div></form><div class="observatory"><div class="panel dark">
 <div class="between"><h2>Projection · PC 1 × PC 2</h2><label class="check"><input type="checkbox" id="centers" checked> □ Centroids</label></div>
 <canvas class="map" id="large" aria-label="Interactive PCA projection"></canvas><div id="tip">Hover for details or click a point to open its document.</div>${legend()}</div><aside class="stack"><div class="panel"><h3>Cluster membership</h3><p class="description">Filter points by their assigned IVF list. Rankings use all ${info.dimensions} dimensions. Nearby dots can be far apart in the original space.</p><select aria-label="Cluster" class="full" id="cluster"><option value="">All lists</option>${info.sizes.map((n,i)=>`<option value="${i}">List ${i} · ${n} vectors</option>`).join('')}</select></div><div class="panel" id="near">Searching…</div></aside></div></div>`
  $('form').onsubmit = e => {
    e.preventDefault();
    state.query = $('#query').value;
    sky()
  }
  const id = ++req
  const [r, cloud] = await Promise.all([api('search', state), points || api('points')]);
  if (req !== id) return
  points = cloud
  $('#near').innerHTML = `<h3>Retrieved documents</h3>${r.unknown?'<p>Query outside vocabulary</p>':''}${r.hits.map(d=>`<div class="between detailrow"><button data-id="${d.id}" class="ghost" title="${esc(d.title)}">${d.id} ${icon('expand')}</button><small>${d.cluster<0?'No vector':'List '+d.cluster}</small></div>`).join('')||'<p>No matches</p>'}`
  bindDocs()
  redraw = () => plot($('#large'), r, true)
  $('#centers').onchange = $('#cluster').onchange = redraw;
  redraw()
}

function curveTable(rows, focus = -1) {
  return table(['Search', 'Recall@10', 'Candidates', 'Median', 'P95', 'Queries/s'], rows.map(d => tr([d.probe ? 'IVF · ' + d.probe : 'Exact', pct(d.recall), fmt(d.candidates), ms(d.median), ms(d.p95), fmt(d.qps)], d.probe === focus ? 'class="focus"' : '')))
}

function lineChart(el, rows, key, focus) {
  const [c, w, h] = canvas(el), digits = key === 'recall'
  const max = digits ? 1 : Math.max(...rows.map(d => d[key])) * 1.08 || 1
  const y = v => h - 32 - v / max * (h - 52),
    x = i => 54 + (w - 77) * i / Math.max(1, rows.length - 1)
  c.font = '11px monospace';
  c.textAlign = 'right'
  for (let i = 0; i <= 4; i++) {
    const v = max * i / 4
    c.fillStyle = '#635f79';
    c.fillText(digits ? Math.round(v * 100) + '%' : v.toFixed(max < 1 ? 3 : 2), 44, y(v) + 4)
    c.strokeStyle = '#e6e5ed';
    c.beginPath();
    c.moveTo(50, y(v));
    c.lineTo(w - 16, y(v));
    c.stroke()
  }
  c.textAlign = 'center';
  c.strokeStyle = digits ? '#4939e6' : '#bc521f';
  c.lineWidth = 2.5;
  c.beginPath()
  rows.forEach((d, i) => c.lineTo(x(i), y(d[key])));
  c.stroke()
  rows.forEach((d, i) => {
    c.fillStyle = '#635f79';
    c.fillText(d.probe || 'Ex', x(i), h - 9)
    c.fillStyle = c.strokeStyle;
    c.beginPath();
    c.arc(x(i), y(d[key]), d.probe === focus ? 6 : 3.5, 0, 7);
    c.fill()
  })
}

function charts(rows, focus = -1) {
  $('#charts').innerHTML = `<div class="duo"><div><h3>Recall@10</h3><canvas class="chart" id="recall"></canvas></div><div><h3>Median latency · ms</h3><canvas class="chart" id="latency"></canvas></div></div><p class="description">Ex = exact search · Numbers indicate IVF lists probed (nprobe).</p>${curveTable(rows,focus)}`
  redraw = () => {
    lineChart($('#recall'), rows, 'recall', focus);
    lineChart($('#latency'), rows, 'median', focus)
  }
  redraw()
}
async function lab() {
  const max = Math.max(...info.sizes, 1)
  $('#page').innerHTML = `<div class="stack">
 <div class="panel"><div class="between">${stats([['Indexed vectors',fmt(info.vectors)],['Dimensions',info.dimensions],['Clusters',info.sizes.length],['Vocabulary',fmt(info.vocabulary)]])}<button id="rebuild">${icon('ivf')} Rebuild lists</button></div>
 <hr><div class="between"><h3>Cluster size distribution</h3><span id="clusterRead" class="mono">Largest list · ${max} vectors</span></div>
 <div class="clusterbar">${info.sizes.map((v,i)=>`<button data-bar="${i}" aria-label="List ${i}, ${v} vectors" style="height:${100*v/max}%"></button>`).join('')}</div>
 <div class="between"><small>List 0</small><small>IVF list ID</small><small>${info.sizes.length-1}</small></div></div>
 <form class="searchbox">${queryBar()}<div class="tools">${probeControl()}<input aria-label="Lists probed" type="range" id="range" min="1" max="${info.limits.Probe}" value="${state.nprobe}" style="max-width:320px"><small>Cosine · top ${Math.min(info.limits.K,10)} · all categories</small></div></form>
 <div class="panel"><div id="trade"></div><hr><div id="charts"></div></div>
 <div class="panel"><h3>Build history</h3><p class="description">Rebuilds load stored vectors and reconstruct BM25 and IVF lists. Training remains offline.</p>${table(['Time · UTC','Operation','Documents','Build time'],info.history.map(h=>tr([h.at,h.operation,h.count,ms(h.ms)])))}</div></div>`
  all('[data-bar]').forEach(b => b.onfocus = b.onmouseover = b.onclick = () => $('#clusterRead').textContent = `List ${b.dataset.bar} · ${info.sizes[b.dataset.bar]} vectors`)
  $('#rebuild').onclick = async e => {
    e.target.disabled = true;
    await api('rebuild', {});
    await route();
    toast('Lists rebuilt from SQLite')
  }
  $('form').onsubmit = e => {
    e.preventDefault();
    state.query = $('#query').value;
    sweep()
  }
  $('#range').oninput = () => $('#probe').value = $('#range').value
  $('#range').onchange = $('#probe').onchange = () => {
    if (!$('#probe').checkValidity()) return;
    state.nprobe = +$('#probe').value;
    $('#range').value = state.nprobe;
    state.query = $('#query').value;
    sweep()
  }
  return sweep()
}
async function sweep() {
  const id = ++req
  $('#trade').textContent = 'Measuring candidate sets…';
  $('#charts').innerHTML = '';
  redraw = () => {}
  const settings = [0, ...new Set([1, 2, 4, 8, 16, 32, 64, state.nprobe, info.limits.Probe].filter(p => p <= info.limits.Probe).sort((a, b) => a - b))]
  const rows = [];
  let truth
  for (const p of settings) {
    let r
    try {
      r = await api('search', {
        query: state.query,
        k: Math.min(info.limits.K, 10),
        mode: p ? 'ivf' : 'exact',
        nprobe: p || 1
      })
    } catch (e) {
      if (id === req) $('#trade').textContent = e.message;
      return
    }
    if (id !== req) return
    if (!p) truth = new Set(r.hits.map(d => d.id))
    if (!truth.size) {
      $('#trade').textContent = 'No eligible exact neighbors. Try a query in the vocabulary.';
      return
    }
    const recall = r.hits.filter(d => truth.has(d.id)).length / truth.size
    rows.push({
      probe: p,
      recall,
      candidates: r.candidates,
      median: r.ms
    })
  }
  const selected = rows.find(d => d.probe === state.nprobe)
  $('#trade').innerHTML = stats([
    ['IVF nprobe', selected.probe],
    ['Recall@' + truth.size, pct(selected.recall)],
    ['Vectors examined', fmt(selected.candidates)],
    ['IVF latency', ms(selected.median)],
    ['Exact latency', ms(rows[0].median)]
  ])
  $('#charts').innerHTML = `<div class="duo"><div><h3>Recall vs. exact</h3><canvas class="chart" id="recall"></canvas></div><div><h3>Latency · ms</h3><canvas class="chart" id="latency"></canvas></div></div><p class="description">Ex = exact search · Horizontal axis shows nprobe. One timed run per setting. For aggregate results see <a href="#eval">Retrieval Evaluation</a>.</p>${table(['Search','Recall','Candidates','Latency'],rows.map(d=>tr([d.probe?'IVF · '+d.probe:'Exact',pct(d.recall),fmt(d.candidates),ms(d.median)],d===selected?'class="focus"':'')))}`
  redraw = () => {
    for (const key of ['recall', 'median']) lineChart($(key === 'recall' ? '#recall' : '#latency'), rows, key, state.nprobe)
  };
  redraw()
}
const dialog = $('dialog')
$('#close').onclick = () => dialog.close()

function modal(content) {
  $('#modal').innerHTML = content + '<p id="error" class="danger" role="alert"></p>'
  dialog.showModal()
}
async function inspect(id) {
  const {
    doc: d,
    cluster,
    vector,
    encoder
  } = await api('documents/' + id)
  modal(`<div class="kicker">${id} · ${esc(d.source)}</div><h2>${esc(d.title)}</h2><div class="badges">${tag(d.category)}${(d.tags||[]).map(t=>tag(t,true)).join('')}</div><hr><p style="white-space:pre-wrap">${esc(d.text)}</p><hr>${fields([['Encoder',encoder],['IVF list',cluster<0?'Outside vocabulary':cluster],['Dimensions',vector.length]])}<details><summary>Vector values</summary><small>${vector.map(x=>x.toFixed(5)).join(' · ')}</small></details><hr><div class="between"><button class="danger" id="delete">Delete</button><button class="primary" id="edit">Edit document</button></div>`)
  $('#edit').onclick = () => editor(d)
  $('#delete').onclick = () => {
    modal(`<h2>Delete ${id}?</h2><p>This permanently removes the record and its vector from the live collection.</p><hr><button class="danger" id="confirm">Confirm deletion</button>`)
    $('#confirm').onclick = () => mutate('documents/' + id, undefined, 'DELETE')
  }
}
async function mutate(path, data, method, csv = false) {
  const result = await api(path, data, method, csv)
  dialog.close();
  points = null;
  offset = 0;
  vaultFilter = ''
  await route();
  toast('Collection updated · ' + fmt(result.count) + ' documents')
}

function editor(d = {}) {
  modal(`<h2>${d.id?'Edit':'New'} document</h2><form class="editor stack">
 ${['id','title','category','source','tags'].map(k=>`<label>${({id:'Document ID',title:'Title',category:'Category',source:'Source',tags:'Tags · comma separated'})[k]}<input name="${k}" ${k==='id'&&d.id?'readonly':''} value="${esc(k==='tags'?(d.tags||[]).join(', '):d[k])}" ${k==='tags'?'':'required'}></label>`).join('')}
 <label>Text<textarea rows="5" name="text" required>${esc(d.text)}</textarea></label><button class="primary">Save document</button></form>`)
  $('.editor').onsubmit = e => {
    e.preventDefault()
    const data = Object.fromEntries(new FormData(e.target))
    data.tags = data.tags ? data.tags.split(',').map(t => t.trim()) : []
    mutate('documents' + (d.id ? '/' + d.id : ''), data, d.id ? 'PUT' : 'POST')
  }
}

function importer() {
  modal(`<h2>Import documents</h2><p>Choose a JSON array or a UTF-8 CSV with this header</p><p class="mono">id,title,text,category,source,tags</p><p class="description">Use an array for JSON tags or separate CSV tags with |. Up to 500 documents and 2 MiB. Invalid rows or duplicate IDs cancel the whole import.</p><form class="stack editor"><input type="file" accept=".json,.csv" required><button class="primary">Import file</button></form>`)
  $('.editor').onsubmit = async e => {
    e.preventDefault()
    const file = $('input[type=file]').files[0]
    if (file.size > 2097152) return toast('File exceeds 2 MiB')
    const csv = /\.csv$/i.test(file.name)
    const res = await fetch('/api/import', {
      method: 'POST',
      headers: {
        'Content-Type': csv ? 'text/csv' : 'application/json'
      },
      body: file
    })
    const r = await res.json()
    if (!res.ok) return toast(r.error)
    dialog.close();
    points = null;
    offset = 0;
    vaultFilter = '';
    await route();
    toast('Import committed')
  }
}

function vault() {
  $('#page').innerHTML = `<div class="panel stack"><div class="between"><form class="row"><input type="search" id="find" value="${esc(vaultFilter)}" placeholder="Title, text or ID" aria-label="Find document"><button>Find</button></form><div class="actions"><button id="import">Import CSV / JSON</button><button class="primary" id="new">${icon('plus')} New document</button></div></div><div class="between"><small id="count"></small><small>${info.encoder} · ${info.dimensions} dimensions · SQLite</small></div><div id="docs" class="stack"></div></div>`
  $('#new').onclick = () => editor();
  $('#import').onclick = importer
  $('form').onsubmit = e => {
    e.preventDefault();
    vaultFilter = $('#find').value;
    offset = 0;
    browse()
  }
  return browse()
}
async function browse() {
  const id = ++req
  const {
    docs,
    total
  } = await api('documents?offset=' + offset + '&q=' + encodeURIComponent(vaultFilter));
  if (id !== req) return
  $('#count').textContent = total ? `${offset+1}–${offset+docs.length} of ${fmt(total)} records` : 'No matching records'
  $('#docs').innerHTML = table(['Document ID', 'Title', 'Category', 'Source'], docs.map(d => tr([`<small>${d.id}</small>`, `<button class="ghost">${esc(d.title)}</button>`, tag(d.category), esc(d.source)], `data-id="${d.id}"`))) + `<div class="between"><button id="prev" ${!offset?'disabled':''}>Previous</button><button id="next" ${offset+30>=total?'disabled':''}>Next</button></div>`
  bindDocs()
  for (const [key, n] of [
      ['prev', -30],
      ['next', 30]
    ]) $('#' + key).onclick = () => {
    offset += n;
    browse();
    window.scrollTo(0, 0)
  }
}
let runChoice = 0,
  workload = 'text'
async function evaluation() {
  const id = ++req
  const {
    report,
    history
  } = await api('benchmarks');
  if (id !== req) return
  const runs = history.length ? history : report ? [{
    kind: 'benchmark',
    at: report.at,
    result: report
  }] : []
  const run = runs[runChoice] || runs[0]
  const e = run?.result.text || run?.result
  const numeric = run?.result.numeric || report?.numeric
  if (!numeric) workload = 'text'
  $('#page').innerHTML = `<div class="stack"><div class="between"><div class="actions"><select aria-label="Run history" id="history">${runs.map((r,i)=>`<option value="${i}" ${i===runChoice?'selected':''}>${r.kind} · ${r.kind==='benchmark'?r.result.at:r.at}</option>`).join('')}</select><button id="download">JSON ↓</button></div><button class="primary" id="evaluate">Run text evaluation</button></div><div id="report" class="stack"></div></div>`
  $('#evaluate').onclick = async e => {
    e.target.disabled = true;
    e.target.textContent = 'Evaluating…'
    try {
      await api('evaluate', {});
      runChoice = 0;
      workload = 'text';
      if (view === 'eval') await evaluation()
    } finally {
      e.target.disabled = false;
      e.target.textContent = 'Run text evaluation'
    }
  }
  if (!e) {
    $('#report').textContent = 'Run the evaluation to create a baseline.';
    $('#download').disabled = true;
    return
  }
  $('#history').onchange = () => {
    runChoice = +$('#history').value;
    evaluation()
  }
  $('#download').onclick = () => {
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([JSON.stringify({
      run,
      numeric
    }, null, 2)], {
      type: 'application/json'
    }));
    a.download = 'recallgrid-results.json';
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 5000)
  }
  const rows = workload === 'text' ? e.curve : numeric.curve.filter(d => d.workers === Number(workload))
  $('#report').innerHTML = `<div class="panel"><div class="between"><h2>Approximate vs. exact</h2><div class="tabs"><button data-work="text">Text</button>${numeric?'<button data-work="1">Numeric · 1 worker</button><button data-work="2">2 workers</button>':''}</div></div>
 <p class="description">${workload==='text'?fmt(e.count)+' original documents · '+e.cases.length+' held-out queries · includes encoding and ranking':fmt(numeric.count)+' synthetic vectors · '+numeric.queries+' queries · vector search only · offline benchmark'}</p>
 <div id="charts"></div></div>
 <div class="panel"><h2>Text relevance</h2><p class="description">Mean scores at 10 on the frozen seed collection. Each query has 64 relevant documents by topic. Edits to the live collection do not change these labels.</p>
 ${table(['Method','Precision','Recall','MRR','nDCG'],['keyword','exact','hybrid'].map(k=>tr([modes[k],...['precision','recall','mrr','ndcg'].map(m=>e.modes[k][m].toFixed(4))])))}</div>
 <div class="panel stack"><div class="between"><h2>Held-out queries</h2><label class="check"><input id="miss" type="checkbox"> Only hybrid misses</label></div><p>Compare precision@10 and IVF recall against exact. Open a query in the live studio to investigate.</p><div id="cases"></div></div>`
  charts(rows)
  all('[data-work]').forEach(b => {
    b.classList.toggle('on', b.dataset.work === workload);
    b.onclick = () => {
      workload = b.dataset.work;
      evaluation()
    }
  })

  function cases() {
    $('#cases').innerHTML = table(['Query', 'Keyword', 'Vector', 'Hybrid', 'IVF · 1', 'IVF · 8'], e.cases.filter(d => !$('#miss').checked || !d.modes.hybrid.precision).map(d => tr([`<button class="ghost">${esc(d.query)}</button>`, ...['keyword', 'exact', 'hybrid'].map(k => pct(d.modes[k].precision)), pct(d.recall[1]), pct(d.recall[8])], `data-query="${esc(d.query)}"`)))
    all('[data-query]').forEach(b => b.onclick = () => {
      Object.assign(state, {
        query: b.dataset.query,
        category: '',
        source: '',
        tag: '',
        metric: 'cosine',
        mode: 'hybrid',
        k: Math.min(10, info.limits.K)
      });
      compare = false;
      location.hash = 'studio'
    })
  }
  $('#miss').onchange = cases;
  cases()
}
route()