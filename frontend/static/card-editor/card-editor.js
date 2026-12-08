document.addEventListener("DOMContentLoaded", function() {
  const listEl = document.getElementById('block-list');
  const jsonInput = document.getElementById('id_blocks_json');
  const addBtn = document.getElementById('add-block');
  const typeSel = document.getElementById('add-block-type');
  const previewFrame = document.getElementById('preview-frame');
  const paletteSel = document.querySelector('select[name="palette"]');
  const fontSel = document.querySelector('select[name="font"]');

  // Если это не страница редактора, выходим
  if (!listEl || !jsonInput) return;

  let blocks = [];
  try {
    const initialData = jsonInput.value;
    if (initialData && initialData !== '[]') blocks = JSON.parse(initialData);
  } catch (e) {
    console.error("Ошибка парсинга блоков:", e);
  }

  function escapeHtml(s) {
    return String(s || '').replace(/[&<>"']/g, (c) => ({
      '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
    }[c]));
  }

  function sync() {
    jsonInput.value = JSON.stringify(blocks);
  }

  function updatePreview() {
    if (!previewFrame || !paletteSel || !fontSel) return;

    const theme = {
      palette: paletteSel.value,
      font: fontSel.value
    };

    const isDark = theme.palette === 'dark';
    const isWarm = theme.palette === 'warm';
    const fontFamily = theme.font === 'serif' ? "'Georgia', serif" : "'Inter', -apple-system, sans-serif";
    
    const bg = isDark ? '#1a1a1a' : (isWarm ? '#fdfbf7' : '#f8f9fa');
    const text = isDark ? '#f0f0f0' : '#333';
    const cardBg = isDark ? '#2a2a2a' : '#ffffff';
    const accent = isDark ? '#4a90e2' : (isWarm ? '#d97736' : '#0d6efd');

    let blocksHtml = '';
    if (blocks.length === 0) {
      blocksHtml = '<div style="text-align:center; color:#888; margin-top:50px;">Пока нет блоков</div>';
    }

    blocks.forEach(b => {
      blocksHtml += `<div class="block block-${b.type}">`;
      if (b.type === 'hero') {
        blocksHtml += `<h1>${escapeHtml(b.data.title || 'Имя репетитора')}</h1>`;
        blocksHtml += `<p>${escapeHtml(b.data.text || '')}</p>`;
      } else {
        blocksHtml += `<h2>${escapeHtml(b.data.title || b.type)}</h2>`;
        blocksHtml += `<p>${escapeHtml(b.data.text || '')}</p>`;
      }
      blocksHtml += `</div>`;
    });

    const html = `
      <!DOCTYPE html>
      <html>
      <head>
      <style>
        body { margin:0; padding:40px 20px; background:${bg}; color:${text}; font-family:${fontFamily}; line-height:1.6; }
        .block { background:${cardBg}; padding:30px; border-radius:12px; margin-bottom:20px; box-shadow:0 4px 6px rgba(0,0,0,0.05); max-width:800px; margin-left:auto; margin-right:auto; }
        .block-hero { text-align:center; padding:60px 20px; }
        .block-hero h1 { font-size:2.5rem; margin-bottom:10px; }
        h2 { margin-top:0; color:${accent}; }
        p { white-space:pre-wrap; }
      </style>
      </head>
      <body>${blocksHtml}</body>
      </html>
    `;
    
    previewFrame.srcdoc = html;
  }

  function renderBlocks() {
    listEl.innerHTML = '';
    blocks.forEach((block, index) => {
      const div = document.createElement('div');
      div.className = 'block-card';
      div.innerHTML = `
        <div class="block-header">
          <span class="block-title">${escapeHtml(block.type)}</span>
          <div class="block-controls">
            <button type="button" class="btn-up" ${index === 0 ? 'disabled' : ''}>↑</button>
            <button type="button" class="btn-down" ${index === blocks.length - 1 ? 'disabled' : ''}>↓</button>
            <button type="button" class="btn-del" style="background:#ef4444;">✕</button>
          </div>
        </div>
        <div class="block-fields">
          <input type="text" placeholder="Заголовок" data-field="title" value="${escapeHtml(block.data.title || '')}">
          <textarea placeholder="Текст" data-field="text" rows="3">${escapeHtml(block.data.text || '')}</textarea>
        </div>
      `;

      div.querySelector('.btn-up').onclick = () => move(index, -1);
      div.querySelector('.btn-down').onclick = () => move(index, 1);
      div.querySelector('.btn-del').onclick = () => remove(index);

      div.querySelectorAll('[data-field]').forEach(el => {
        el.oninput = (e) => {
          block.data[el.getAttribute('data-field')] = e.target.value;
          sync();
          updatePreview();
        };
      });

      listEl.appendChild(div);
    });
    sync();
    updatePreview();
  }

  function move(index, delta) {
    const target = index + delta;
    if (target < 0 || target >= blocks.length) return;
    [blocks[index], blocks[target]] = [blocks[target], blocks[index]];
    renderBlocks();
  }

  function remove(index) {
    blocks.splice(index, 1);
    renderBlocks();
  }

  addBtn.onclick = () => {
    blocks.push({
      id: String(Date.now()),
      type: typeSel.value,
      data: { title: '', text: '' },
    });
    renderBlocks();
  };

  if (paletteSel) paletteSel.onchange = updatePreview;
  if (fontSel) fontSel.onchange = updatePreview;

  renderBlocks();
});