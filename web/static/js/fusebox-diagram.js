// AutosScan — Reverse-engineered Interactive Vector Fusebox Engine (Zero dependencies)

function esc(s) {
  return String(s ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

function isCartridge(format) {
  return /^cartridge-/i.test(format || '');
}

function mountFuseboxWorkspace(ws) {
  if (!ws) return;
  const dataEl = ws.querySelector('script.fbx-data');
  const stage = ws.querySelector('.fbx-stage');
  const canvas = ws.querySelector('.fbx-canvas');
  const arrowSvg = ws.querySelector('.fbx-arrow-svg');
  const globe = ws.querySelector('.fbx-globe');
  const matchBar = ws.querySelector('.fbx-match-bar');
  const tableBody = ws.querySelector('tbody[data-fbx-tbody]');
  if (!dataEl || !stage || !canvas) return;

  const rawJson = dataEl.textContent || '{}';
  const sig = `${rawJson.length}:${rawJson.slice(0, 120)}`;
  if (ws._fbxSig === sig && canvas.childElementCount > 0) return;

  if (ws._fbxAbort) {
    ws._fbxAbort.abort();
  }
  const ac = new AbortController();
  const { signal } = ac;
  ws._fbxAbort = ac;
  ws._fbxSig = sig;

  let box;
  try {
    box = JSON.parse(rawJson);
  } catch {
    return;
  }

  const hotspots = Array.isArray(box.hotspots) ? box.hotspots : [];
  const vb = box.viewBox && box.viewBox.width > 0 ? box.viewBox : { top: 0, left: 0, width: 100, height: 100, aspectRatio: box.aspectRatio || 1.333 };

  const state = {
    selectedIdx: null,
    hoveredIdx: null,
    matchedIdxs: new Set(),
    highlightedIds: new Set(box.highlightedIds || []),
    rotation: 0,
    zoom: 1,
    showIds: true,
    photoMode: false,
    fullScreen: false,
    query: '',
  };

  // Map index -> DOM element & ID -> indices
  const elByIdx = new Map();
  const idxsById = new Map();

  // Compute CSS position relative to active coordinate space (cropped viewBox in vector mode, 0..100 in photo mode)
  function coordStyle(h, useFullFrame) {
    const baseL = useFullFrame ? 0 : vb.left;
    const baseT = useFullFrame ? 0 : vb.top;
    const baseW = useFullFrame ? 100 : vb.width;
    const baseH = useFullFrame ? 100 : vb.height;
    const left = ((h.left - baseL) / baseW) * 100;
    const top = ((h.top - baseT) / baseH) * 100;
    const width = (h.width / baseW) * 100;
    const height = (h.height / baseH) * 100;
    return { left, top, width, height };
  }

  function renderElements() {
    canvas.innerHTML = '';
    elByIdx.clear();
    idxsById.clear();

    // Aspect ratio of stage matches cropped viewBox in vector mode or box.aspectRatio in photo mode
    const ar = state.photoMode && box.aspectRatio > 0 ? box.aspectRatio : (vb.aspectRatio || box.aspectRatio || 1.333);
    stage.style.aspectRatio = String(Math.max(0.35, Math.min(3.2, ar)));

    // Optional photo background in photoMode
    if (state.photoMode && box.thumbnailUrl) {
      const img = document.createElement('img');
      img.src = box.thumbnailUrl;
      img.alt = `Fotografía de referencia de ${box.name || 'la caja de fusibles'}`;
      img.className = 'fbx-photo-bg';
      img.draggable = false;
      canvas.appendChild(img);
    }

    for (const h of hotspots) {
      if (!h.width || !h.height) continue;
      const pos = coordStyle(h, state.photoMode);

      // Chassis SVG outline layer
      if (h.type === 'svg' && Array.isArray(h.svgPaths) && h.svgPaths.length) {
        if (state.photoMode) continue;
        const wrap = document.createElement('div');
        wrap.className = 'fbx-chassis';
        wrap.style.left = `${pos.left}%`;
        wrap.style.top = `${pos.top}%`;
        wrap.style.width = `${pos.width}%`;
        wrap.style.height = `${pos.height}%`;
        const vh = h.svgViewBoxH || 100;
        const fill = h.color || '#1e293b';
        wrap.innerHTML = `<svg viewBox="-2 -${(vh * 0.02).toFixed(2)} 104 ${(vh * 1.04).toFixed(2)}" preserveAspectRatio="none" aria-hidden="true"><path d="${esc(h.svgPaths.join(' '))}" fill="${esc(fill)}" fill-rule="evenodd" stroke="rgba(148,163,184,0.35)" stroke-width="0.6"/></svg>`;
        canvas.appendChild(wrap);
        continue;
      }

      const el = document.createElement('div');
      const isInteractive = !h.npc && (h.description || h.amp || h.type === 'fuse' || h.type === 'relay' || h.type === 'other' || h.notUsed);
      const classes = ['fbx-item', `fbx-type-${h.type || 'other'}`];
      if (isCartridge(h.format)) classes.push('fbx-cartridge');
      if (h.notUsed) classes.push('fbx-unused');
      if (h.onlyBlockSelection) classes.push('fbx-transparent');
      if (state.photoMode) classes.push('fbx-over-photo');
      if (!isInteractive) classes.push('fbx-static');
      if (h.height > h.width * 1.18) classes.push('fbx-tall');

      el.className = classes.join(' ');
      el.dataset.fuseIdx = String(h.index);
      el.dataset.fuseId = String(h.id || '');
      el.style.left = `${pos.left}%`;
      el.style.top = `${pos.top}%`;
      el.style.width = `${pos.width}%`;
      el.style.height = `${pos.height}%`;
      el.style.zIndex = String(Math.max(2, Math.round((h.top + h.height) * 5)));

      const transforms = [];
      if (h.flipHorizontal) transforms.push('scaleX(-1)');
      if (h.rotation) transforms.push(`rotate(${h.rotation}deg)`);
      if (transforms.length) el.style.transform = transforms.join(' ');

      if (!state.photoMode && !h.onlyBlockSelection) {
        if (h.type === 'fuse' && !h.notUsed && h.ampColor) {
          el.style.setProperty('--fuse-bg', h.ampColor);
          el.style.setProperty('--fuse-fg', h.ampTextColor || '#ffffff');
        } else if (h.type === 'other' && h.ampColor) {
          el.style.setProperty('--fuse-bg', h.ampColor);
          el.style.setProperty('--fuse-fg', h.ampTextColor || '#ffffff');
        }
      }

      // Inner graphic content
      const counterRot = `rotate(${-(h.rotation || 0) - state.rotation}deg)`;
      let inner = '';
      if (h.type === 'fuse' && !h.notUsed && !h.onlyBlockSelection) {
        inner = `<span class="fbx-blade-cap"><span class="fbx-amp" style="transform:${counterRot}">${esc(h.ampValue || '')}</span></span>`;
      } else if (h.type === 'relay') {
        const lbl = h.hideText ? '' : (h.id || 'R');
        inner = `<span class="fbx-relay-cap"><span class="fbx-relay-id" style="transform:${counterRot}">${esc(lbl)}</span></span>`;
      } else if (h.type === 'other') {
        const lbl = h.amp || h.id || '';
        inner = `<span class="fbx-other-cap"><span class="fbx-amp" style="transform:${counterRot}">${esc(lbl)}</span></span>`;
      } else if (h.notUsed) {
        inner = `<span class="fbx-unused-cap" aria-hidden="true"></span>`;
      }

      const idTag = state.showIds && h.id && h.type !== 'relay' && !h.onlyBlockSelection
        ? `<span class="fbx-id-badge" style="transform:${counterRot}">${esc(h.id)}</span>`
        : '';

      el.innerHTML = inner + idTag;

      if (isInteractive) {
        const tip = [
          `${h.typeLabel || 'Fusible'} #${h.id}`,
          h.amp ? `(${h.amp})` : (h.notUsed ? '(No usado)' : ''),
          h.description ? `— ${h.description}` : ''
        ].filter(Boolean).join(' ');
        el.title = tip;

        el.addEventListener('pointerenter', (ev) => {
          if (ev.pointerType === 'mouse') setHover(h.index);
        });
        el.addEventListener('pointerleave', (ev) => {
          if (ev.pointerType === 'mouse' && state.hoveredIdx === h.index) setHover(null);
        });
        el.addEventListener('click', (ev) => {
          ev.stopPropagation();
          selectFuse(h.index, { scrollTable: true, scrollDiagram: false });
        });
      }

      canvas.appendChild(el);
      elByIdx.set(h.index, el);
      if (h.id) {
        if (!idxsById.has(h.id)) idxsById.set(h.id, []);
        idxsById.get(h.id).push(h.index);
      }
    }

    applyVisualState();
  }

  function applyTransform() {
    canvas.style.transform = `scale(${state.zoom}) rotate(${state.rotation}deg)`;
    // Keep text badges readable after rotation
    const labels = canvas.querySelectorAll('.fbx-amp, .fbx-relay-id, .fbx-id-badge');
    labels.forEach((lbl) => {
      const parent = lbl.closest('.fbx-item');
      const idx = parent ? Number(parent.dataset.fuseIdx) : -1;
      const h = hotspots.find((x) => x.index === idx);
      const baseRot = h?.rotation || 0;
      lbl.style.transform = `rotate(${-baseRot - state.rotation}deg)`;
    });
    const zoomLbl = ws.querySelector('[data-fbx-zoom-label]');
    if (zoomLbl) zoomLbl.textContent = `${Math.round(state.zoom * 100)}%`;
    const rotBtn = ws.querySelector('[data-fbx-action="rotate"]');
    if (rotBtn) rotBtn.textContent = `Rotar (${state.rotation}°)`;
    drawLeaderArrow();
  }

  function getActiveIndex() {
    if (state.hoveredIdx !== null) return state.hoveredIdx;
    return state.selectedIdx;
  }

  function applyVisualState() {
    const hasFilter = state.query.length > 0 || state.highlightedIds.size > 0;
    const activeIdx = getActiveIndex();

    for (const [idx, el] of elByIdx.entries()) {
      const fid = el.dataset.fuseId;
      const isSelected = state.selectedIdx === idx;
      const isHovered = state.hoveredIdx === idx;
      const isMatched = state.matchedIdxs.has(idx) || (state.query.length === 0 && state.highlightedIds.has(fid));

      el.classList.toggle('is-selected', isSelected);
      el.classList.toggle('is-hovered', isHovered && !isSelected);
      el.classList.toggle('is-matched', isMatched && !isSelected && !isHovered);
      el.classList.toggle('is-dimmed', hasFilter && !isMatched && !isSelected && !isHovered);
    }

    // Sync table row highlighting
    if (tableBody) {
      const rows = tableBody.querySelectorAll('tr[data-fuse-index]');
      rows.forEach((tr) => {
        const rIdx = Number(tr.dataset.fuseIndex);
        const rId = tr.dataset.fuseId;
        const sel = state.selectedIdx !== null && (rIdx === state.selectedIdx || (elByIdx.get(state.selectedIdx)?.dataset.fuseId === rId && rIdx === state.selectedIdx));
        const hov = state.hoveredIdx !== null && rIdx === state.hoveredIdx;
        tr.classList.toggle('is-selected', sel);
        tr.classList.toggle('is-hovered', hov && !sel);
      });
    }

    renderGlobe(activeIdx);
    drawLeaderArrow();
  }

  function renderGlobe(idx) {
    if (!globe) return;
    if (idx === null) {
      globe.innerHTML = `<div class="fbx-globe-empty"><span>👆</span><span>Pasa el cursor o haz clic en cualquier fusible o relé del diagrama (o en la tabla) para inspeccionar su función y amperaje.</span></div>`;
      globe.classList.remove('has-selection');
      return;
    }
    const h = hotspots.find((x) => x.index === idx);
    if (!h) return;

    const ampPill = h.amp
      ? `<span class="fbx-globe-amp" style="background:${esc(h.ampColor || '#334155')};color:${esc(h.ampTextColor || '#fff')}">${esc(h.amp)}</span>`
      : (h.notUsed ? `<span class="badge">No usado / Repuesto</span>` : '');

    const fmt = [h.typeLabel, h.formatLabel].filter(Boolean).join(' · ');
    const optBadge = h.totalOptions > 1 ? `<span class="badge badge--warn">Opción ${h.option} de ${h.totalOptions}</span>` : '';
    const lockTag = state.selectedIdx === idx ? `<span class="badge badge--primary">Fijado</span>` : `<span class="badge">Vista previa</span>`;

    const entitiesHtml = (h.relatedEntities && h.relatedEntities.length)
      ? `<div class="chip-row">${h.relatedEntities.map((e) => `<span class="badge">${esc(e)}</span>`).join('')}</div>`
      : '';

    const linksHtml = (h.problemLinks && h.problemLinks.length)
      ? `<div class="fbx-globe-links">${h.problemLinks.map((pl) => `<a class="btn" href="${esc(pl.urlWithAnchor || pl.url)}">${esc(pl.problemsTitle || pl.title || 'Ver problemas relacionados')} →</a>`).join('')}</div>`
      : '';

    const desc = h.description || (h.notUsed ? 'Ranura vacía o fusible de repuesto sin circuito activo.' : 'Sin descripción detallada disponible.');

    globe.classList.add('has-selection');
    globe.innerHTML = `
      <div class="fbx-globe-head">
        <div class="fbx-globe-id-row">
          <span class="fbx-globe-num">#${esc(h.id)}</span>
          ${ampPill}
          <span class="meta-pill">${esc(fmt)}</span>
          ${optBadge}
          ${lockTag}
        </div>
        <div class="fbx-globe-actions">
          ${state.selectedIdx === idx ? `<button type="button" class="btn fbx-mini-btn" data-fbx-scroll-table="${h.index}">Ver en tabla</button><button type="button" class="btn fbx-mini-btn" data-fbx-clear>Cerrar</button>` : ''}
        </div>
      </div>
      <p class="fbx-globe-desc">${esc(desc)}</p>
      ${entitiesHtml}
      ${linksHtml}
    `;

    const clearBtn = globe.querySelector('[data-fbx-clear]');
    if (clearBtn) {
      clearBtn.addEventListener('click', (e) => {
        e.stopPropagation();
        selectFuse(null);
      });
    }
    const scrollBtn = globe.querySelector('[data-fbx-scroll-table]');
    if (scrollBtn) {
      scrollBtn.addEventListener('click', (e) => {
        e.stopPropagation();
        scrollToTableRow(h.index);
      });
    }
  }

  function drawLeaderArrow() {
    if (!arrowSvg) return;
    const idx = getActiveIndex();
    if (idx === null) {
      arrowSvg.innerHTML = '';
      return;
    }
    const el = elByIdx.get(idx);
    if (!el) {
      arrowSvg.innerHTML = '';
      return;
    }
    const stageRect = stage.getBoundingClientRect();
    const elRect = el.getBoundingClientRect();
    if (!stageRect.width || !stageRect.height) return;

    const cx = elRect.left - stageRect.left + elRect.width / 2;
    const cy = elRect.top - stageRect.top + elRect.height / 2;
    const tx = stageRect.width / 2;
    const ty = stageRect.height - 2;
    const r = Math.max(8, Math.min(18, Math.max(elRect.width, elRect.height) * 0.45));

    arrowSvg.setAttribute('viewBox', `0 0 ${stageRect.width} ${stageRect.height}`);
    arrowSvg.innerHTML = `
      <line x1="${cx.toFixed(1)}" y1="${cy.toFixed(1)}" x2="${tx.toFixed(1)}" y2="${ty.toFixed(1)}" stroke="oklch(0.84 0.17 85)" stroke-width="2.5" stroke-dasharray="5 4" stroke-linecap="round"/>
      <circle cx="${cx.toFixed(1)}" cy="${cy.toFixed(1)}" r="${r.toFixed(1)}" fill="none" stroke="oklch(0.84 0.17 85)" stroke-width="2.5"/>
      <circle cx="${cx.toFixed(1)}" cy="${cy.toFixed(1)}" r="3.5" fill="oklch(0.84 0.17 85)"/>
    `;
  }

  function scrollToTableRow(idx) {
    if (!tableBody) return;
    const tr = tableBody.querySelector(`tr[data-fuse-index="${idx}"]`);
    if (tr) {
      tr.scrollIntoView({ behavior: 'smooth', block: 'center' });
    }
  }

  function setHover(idx) {
    if (state.hoveredIdx === idx) return;
    state.hoveredIdx = idx;
    applyVisualState();
  }

  function selectFuse(idx, opts = {}) {
    if (idx !== null && state.selectedIdx === idx && !opts.force) {
      state.selectedIdx = null;
    } else {
      state.selectedIdx = idx;
    }
    state.hoveredIdx = null;
    applyVisualState();

    if (state.selectedIdx !== null && opts.scrollDiagram) {
      stage.scrollIntoView({ behavior: 'smooth', block: 'center' });
    } else if (state.selectedIdx !== null && opts.scrollTable) {
      scrollToTableRow(state.selectedIdx);
    }
  }

  function applySearch(qRaw) {
    const q = (qRaw || '').trim().toLowerCase();
    state.query = q;
    state.matchedIdxs.clear();

    const matchedList = [];
    if (q) {
      for (const h of hotspots) {
        if (h.type === 'svg' || h.npc) continue;
        const hay = [
          h.id,
          `#${h.id}`,
          h.amp,
          h.typeLabel,
          h.formatLabel,
          h.description,
          ...(h.relatedEntities || []),
        ].join(' ').toLowerCase();
        if (hay.includes(q)) {
          state.matchedIdxs.add(h.index);
          matchedList.push(h);
        }
      }
    }

    // Filter table rows instantaneously without losing interactive sync
    if (tableBody) {
      let visibleCount = 0;
      const rows = tableBody.querySelectorAll('tr[data-fuse-index]');
      rows.forEach((tr) => {
        const rIdx = Number(tr.dataset.fuseIndex);
        const text = (tr.textContent || '').toLowerCase();
        const show = !q || state.matchedIdxs.has(rIdx) || text.includes(q);
        tr.hidden = !show;
        if (show) visibleCount++;
      });
      const emptyRow = tableBody.querySelector('tr[data-fbx-empty]');
      if (emptyRow) emptyRow.hidden = visibleCount > 0;
    }

    // Match pills right above diagram
    if (matchBar) {
      if (!q) {
        matchBar.hidden = true;
        matchBar.innerHTML = '';
      } else {
        matchBar.hidden = false;
        const pills = matchedList.slice(0, 8).map((h) =>
          `<button type="button" class="chip" data-fbx-jump="${h.index}">#${esc(h.id)}${h.amp ? ` · ${esc(h.amp)}` : ''}</button>`
        ).join('');
        matchBar.innerHTML = `
          <span class="meta-pill"><strong>${matchedList.length}</strong> ${matchedList.length === 1 ? 'coincidencia iluminada' : 'coincidencias iluminadas'} en el diagrama</span>
          <div class="chip-row">${pills}</div>
        `;
        matchBar.querySelectorAll('[data-fbx-jump]').forEach((btn) => {
          btn.addEventListener('click', () => {
            selectFuse(Number(btn.dataset.fbxJump), { force: true, scrollDiagram: false });
          });
        });
      }
    }

    applyVisualState();
  }

  // Click empty canvas clears selection
  stage.addEventListener('click', () => {
    if (state.selectedIdx !== null) selectFuse(null);
  }, { signal });

  // Continuous touch scrubbing across fuses
  stage.addEventListener('touchmove', (ev) => {
    if (ev.touches.length !== 1) return;
    const t = ev.touches[0];
    const hit = document.elementFromPoint(t.clientX, t.clientY)?.closest('.fbx-item[data-fuse-idx]');
    if (hit) {
      setHover(Number(hit.dataset.fuseIdx));
    }
  }, { passive: true, signal });

  // Bind table row hover & click -> diagram sync
  if (tableBody) {
    tableBody.addEventListener('pointerover', (ev) => {
      if (ev.pointerType !== 'mouse') return;
      const tr = ev.target.closest('tr[data-fuse-index]');
      if (tr) setHover(Number(tr.dataset.fuseIndex));
    }, { signal });
    tableBody.addEventListener('pointerleave', () => setHover(null), { signal });
    tableBody.addEventListener('click', (ev) => {
      if (ev.target.closest('a')) return; // let problem links navigate normally
      const tr = ev.target.closest('tr[data-fuse-index]');
      if (tr) {
        selectFuse(Number(tr.dataset.fuseIndex), { force: true, scrollDiagram: true });
      }
    }, { signal });
  }

  // Toolbar controls
  ws.querySelectorAll('[data-fbx-action]').forEach((btn) => {
    btn.addEventListener('click', (ev) => {
      ev.stopPropagation();
      const act = btn.dataset.fbxAction;
      if (act === 'rotate') {
        state.rotation = (state.rotation + 90) % 360;
        applyTransform();
      } else if (act === 'zoom-in') {
        state.zoom = Math.min(2.5, +(state.zoom + 0.25).toFixed(2));
        applyTransform();
      } else if (act === 'zoom-out') {
        state.zoom = Math.max(0.75, +(state.zoom - 0.25).toFixed(2));
        applyTransform();
      } else if (act === 'reset') {
        state.zoom = 1;
        state.rotation = 0;
        selectFuse(null);
        applyTransform();
      } else if (act === 'toggle-ids') {
        state.showIds = !state.showIds;
        btn.setAttribute('aria-pressed', String(state.showIds));
        renderElements();
        applyTransform();
      } else if (act === 'toggle-photo') {
        state.photoMode = !state.photoMode;
        btn.setAttribute('aria-pressed', String(state.photoMode));
        btn.textContent = state.photoMode ? 'Vista Vector' : 'Vista Foto';
        renderElements();
        applyTransform();
      } else if (act === 'fullscreen') {
        state.fullScreen = !state.fullScreen;
        ws.classList.toggle('is-fullscreen', state.fullScreen);
        btn.setAttribute('aria-pressed', String(state.fullScreen));
        btn.textContent = state.fullScreen ? 'Salir pantalla completa' : 'Pantalla completa';
        requestAnimationFrame(drawLeaderArrow);
      }
    }, { signal });
  });

  // Escape exits fullscreen or clears selection
  document.addEventListener('keydown', (ev) => {
    if (ev.key !== 'Escape') return;
    if (state.fullScreen) {
      state.fullScreen = false;
      ws.classList.remove('is-fullscreen');
      const fsBtn = ws.querySelector('[data-fbx-action="fullscreen"]');
      if (fsBtn) {
        fsBtn.setAttribute('aria-pressed', 'false');
        fsBtn.textContent = 'Pantalla completa';
      }
      requestAnimationFrame(drawLeaderArrow);
    } else if (state.selectedIdx !== null) {
      selectFuse(null);
    }
  }, { signal });

  // Bind global search input on the page to real-time diagram highlighting
  const searchInput = document.getElementById('fuse-search');
  if (searchInput) {
    const onInput = () => applySearch(searchInput.value);
    searchInput.addEventListener('input', onInput, { signal });
    if (searchInput.value) applySearch(searchInput.value);
  }

  // Redraw leader arrow on resize
  if (typeof ResizeObserver !== 'undefined') {
    const ro = new ResizeObserver(() => drawLeaderArrow());
    ro.observe(stage);
    signal.addEventListener('abort', () => ro.disconnect());
  }

  // Initial render
  renderElements();
  applyTransform();

  // Auto-select pre-highlighted fuse (e.g. individual fuse page or ?selected=ID)
  const initialSelectedId = ws.dataset.initialSelected || (box.highlightedIds && box.highlightedIds[0]) || '';
  if (initialSelectedId && idxsById.has(initialSelectedId)) {
    selectFuse(idxsById.get(initialSelectedId)[0], { force: true, scrollDiagram: false, scrollTable: false });
  }
}

function scanAll() {
  document.querySelectorAll('[data-fbx-workspace]').forEach(mountFuseboxWorkspace);
}

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', scanAll);
} else {
  scanAll();
}

// Re-mount cleanly whenever Datastar morphs #fusebox-workspace (e.g. box switcher tabs)
new MutationObserver(() => scanAll()).observe(document.documentElement, {
  childList: true,
  subtree: true,
});
