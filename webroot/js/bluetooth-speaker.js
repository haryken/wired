/* Bot Settings: scan, save, and reconnect one classic Bluetooth speaker. */

let btSpeakerTimer = null;
let btSpeakerBusy = false;
let btSpeakerLast = null;
let btSpeakerRenderKey = '';
let btSpeakerHoldUntil = 0;
let btSpeakerEditing = '';

function btT(key, fallback) {
    if (window.I18N && typeof I18N.t === 'function') return I18N.t(key, fallback);
    return fallback;
}

function btSpeakerStatus(msg) {
    const el = document.getElementById('btSpeakerStatus');
    if (!el) return;
    el.hidden = !msg;
    el.textContent = msg || '';
    if (msg) btSpeakerRenderKey = '';
}

function btEsc(value) {
    return String(value == null ? '' : value).replace(/[&<>"']/g, (c) => ({
        '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
    }[c]));
}

function btAddr(value) {
    const addr = String(value || '').toLowerCase();
    return /^([0-9a-f]{2}:){5}[0-9a-f]{2}$/.test(addr) ? addr : '';
}

function btSpeakerErrorText(code) {
    const map = {
        'A2DP chua san sang': btT('bt.err_a2dp', 'Bluetooth loa chưa sẵn sàng trên robot này.'),
        'Khong ket noi duoc loa': btT('bt.err_connect', 'Không kết nối được loa.'),
        'Ghep noi that bai': btT('bt.err_bond', 'Ghép nối thất bại. Bật loa ở chế độ ghép nối rồi thử lại.'),
        'Quet that bai': btT('bt.err_scan', 'Quét Bluetooth thất bại.'),
        'Dia chi khong hop le': btT('bt.err_addr', 'Địa chỉ loa không hợp lệ.'),
        'ten loa qua dai': btT('bt.err_alias_long', 'Tên loa tối đa 40 ký tự.'),
        'ten loa da dung': btT('bt.err_alias_dup', 'Tên này đã dùng cho loa khác.'),
        'khong co loa nay': btT('bt.err_unknown', 'Loa này không còn trong danh sách đã lưu.'),
        'toi da 5 loa': btT('bt.err_full', 'Đã lưu đủ 5 loa. Hãy quên bớt một loa rồi thử lại.'),
    };
    return map[code] || code;
}

const btSpeakerIcon = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">'
    + '<path d="M4 15v-3a8 8 0 0 1 16 0v3"/><rect x="3" y="14" width="4" height="7" rx="2"/><rect x="17" y="14" width="4" height="7" rx="2"/></svg>';

function btSpeakerBadge(text, kind) {
    return '<span class="bt-badge bt-badge-' + kind + '">' + btEsc(text) + '</span>';
}

function btSpeakerButton(label, action, addr, kind) {
    return '<button type="button" class="bt-btn bt-btn-' + kind + '" data-bt-action="' + action + '" data-bt-addr="' + addr + '">'
        + btEsc(label) + '</button>';
}

function btSpeakerRow(dev, opts) {
    const addr = btAddr(dev.addr);
    const name = opts.label || dev.alias || dev.name || dev.addr || '';
    const sub = dev.alias && dev.name && dev.name !== dev.addr ? dev.name + ' · ' + dev.addr : dev.addr;
    const badges = [];
    if (opts.connected) badges.push(btSpeakerBadge(btT('bt.connected', 'đã kết nối'), 'on'));
    else if (opts.selected) badges.push(btSpeakerBadge(btT('bt.picked', 'đã chọn'), 'pick'));
    else if (opts.saved) badges.push(btSpeakerBadge(btT('bt.saved', 'đã lưu'), 'saved'));
    let buttons = '';
    if (addr) {
        if (!opts.connected) buttons = btSpeakerButton(btT('bt.connect', 'Kết nối'), 'connect', addr, 'primary');
        if (opts.forget) buttons += btSpeakerButton(btT('bt.rename', 'Đổi tên'), 'rename', addr, 'ghost');
        if (opts.forget) buttons += btSpeakerButton(btT('bt.forget', 'Quên'), 'forget', addr, 'danger');
    }
    return '<div class="bt-row' + (opts.connected ? ' is-on' : '') + (opts.selected ? ' is-picked' : '') + '">'
        + '<div class="bt-row-ico" aria-hidden="true">' + btSpeakerIcon + '</div>'
        + '<div class="bt-row-body">'
        + '<div class="bt-row-name"><span class="bt-row-title">' + btEsc(name) + '</span>' + badges.join('') + '</div>'
        + '<div class="bt-row-addr">' + btEsc(sub) + '</div>'
        + '</div>'
        + '<div class="bt-row-actions">' + buttons + '</div>'
        + '</div>';
}

function btSpeakerEditRow(sp) {
    const addr = btAddr(sp.addr);
    return '<form class="bt-row bt-edit" data-bt-edit="' + addr + '">'
        + '<div class="bt-row-ico" aria-hidden="true">' + btSpeakerIcon + '</div>'
        + '<div class="bt-row-body">'
        + '<input type="text" class="bt-edit-input" maxlength="40" autocomplete="off" value="' + btEsc(sp.alias || sp.name || '') + '"'
        + ' placeholder="' + btEsc(sp.name || sp.addr) + '" aria-label="' + btEsc(btT('bt.rename', 'Đổi tên')) + '">'
        + '<div class="bt-edit-hint">' + btEsc(btT('bt.rename_hint', 'Đặt tên dễ gọi để ra lệnh cho AI. Để trống sẽ dùng lại tên gốc.')) + '</div>'
        + '</div>'
        + '<div class="bt-row-actions">'
        + '<button type="submit" class="bt-btn bt-btn-primary">' + btEsc(btT('bt.rename_save', 'Lưu')) + '</button>'
        + btSpeakerButton(btT('bt.rename_cancel', 'Hủy'), 'cancel', addr, 'ghost')
        + '</div></form>';
}

function btSpeakerEmpty(text) {
    return '<div class="bt-empty">' + btEsc(text) + '</div>';
}

function btSpeakerSetCard(state, stateText, title, note) {
    const card = document.getElementById('btSpeakerCard');
    if (!card) return;
    card.dataset.state = state;
    document.getElementById('btSpeakerStateText').textContent = stateText;
    document.getElementById('btSpeakerTitle').textContent = title;
    if (note != null) document.getElementById('btSpeakerNote').textContent = note;
}

function btSpeakerWireList(el) {
    if (!el || el.dataset.wired) return;
    el.dataset.wired = '1';
    el.addEventListener('click', (ev) => {
        const btn = ev.target.closest('[data-bt-action]');
        if (!btn) return;
        const addr = btn.dataset.btAddr;
        if (btn.dataset.btAction === 'connect') btSpeakerConnect(addr);
        else if (btn.dataset.btAction === 'forget') btSpeakerForget(addr);
        else if (btn.dataset.btAction === 'rename') btSpeakerStartEdit(addr);
        else if (btn.dataset.btAction === 'cancel') btSpeakerEndEdit();
    });
    el.addEventListener('submit', (ev) => {
        const form = ev.target.closest('[data-bt-edit]');
        if (!form) return;
        ev.preventDefault();
        btSpeakerRename(form.dataset.btEdit, form.querySelector('.bt-edit-input').value);
    });
    el.addEventListener('keydown', (ev) => {
        if (ev.key === 'Escape' && ev.target.closest('[data-bt-edit]')) btSpeakerEndEdit();
    });
}

function btSpeakerRender(data) {
    btSpeakerLast = data;
    const lang = window.I18N && typeof I18N.getLang === 'function' ? I18N.getLang() : '';
    const key = lang + JSON.stringify(data);
    const autoEl = document.getElementById('btSpeakerAutoconnect');
    if (autoEl) autoEl.checked = !!data.autoconnect;
    const micEl = document.getElementById('btSpeakerMic');
    if (micEl) micEl.checked = !!data.mic;
    if (key === btSpeakerRenderKey) return;
    btSpeakerRenderKey = key;

    const foundEl = document.getElementById('btSpeakerFound');
    const savedEl = document.getElementById('btSpeakerSaved');
    const speakers = data.speakers || [];
    const found = data.found || [];
    const selected = btAddr(data.selected);
    const active = data.connected ? btAddr(data.address) : '';
    const savedAddrs = new Set(speakers.map((sp) => btAddr(sp.addr)));
    const nameOf = (addr) => btSpeakerNameOf(data, addr) || addr;

    const route = data.connected
        ? btT('bt.audio_note', 'Tiếng đang phát ở loa Bluetooth. Loa trong của robot đang im.')
        : btT('bt.audio_idle', 'Chưa nối loa Bluetooth thì tiếng phát ở loa trong của robot.');
    if (!data.daemon) {
        btSpeakerSetCard('error', btT('bt.state_off', 'Chưa sẵn sàng'), btT('sec.btspeaker', 'Loa Bluetooth'),
            btT('bt.no_daemon', 'Chưa nói chuyện được với Bluetooth của robot. Cần bản ankibluetoothd mới.'));
    } else if (data.connected) {
        btSpeakerSetCard('on', btT('bt.now_connected', 'Đang kết nối'), btSpeakerConnectedName(data, active), route);
    } else if (data.bonding) {
        btSpeakerSetCard('busy', btT('bt.bonding', 'Đang ghép nối loa…'), selected ? nameOf(selected) : btT('sec.btspeaker', 'Loa Bluetooth'), route);
    } else if (data.scanning) {
        btSpeakerSetCard('busy', btT('bt.scanning', 'Đang quét loa Bluetooth…'), selected ? nameOf(selected) : btT('sec.btspeaker', 'Loa Bluetooth'), route);
    } else if (selected) {
        btSpeakerSetCard('idle', btT('bt.state_idle', 'Chưa kết nối'), nameOf(selected), route);
    } else {
        btSpeakerSetCard('idle', btT('bt.state_idle', 'Chưa kết nối'), btT('bt.idle', 'Chưa chọn loa. Bấm Quét rồi chọn loa.'), route);
    }

    const alertEl = document.getElementById('btSpeakerStatus');
    if (alertEl) {
        alertEl.hidden = !data.error;
        alertEl.textContent = data.error ? btSpeakerErrorText(data.error) : '';
    }
    const discEl = document.getElementById('btSpeakerDisconnect');
    if (discEl) discEl.hidden = !(data.connected || data.bonding);
    const scanEl = document.getElementById('btSpeakerScan');
    if (scanEl) {
        scanEl.classList.toggle('is-busy', !!data.scanning);
        scanEl.disabled = !data.daemon || !!data.scanning;
    }
    const micStateEl = document.getElementById('btSpeakerMicState');
    if (micStateEl) {
        micStateEl.hidden = !(data.mic && data.connected);
        micStateEl.classList.toggle('is-on', !!data.mic_ready);
        micStateEl.textContent = data.mic_ready
            ? btT('bt.mic_ready', 'Thiết bị có micro. AI sẽ nghe qua micro của thiết bị.')
            : btT('bt.mic_fallback', 'Chưa dùng được micro của thiết bị. Robot đang dùng micro của robot.');
    }
    const countEl = document.getElementById('btSpeakerSavedCount');
    if (countEl) countEl.textContent = speakers.length + '/5';

    if (foundEl) {
        btSpeakerWireList(foundEl);
        foundEl.innerHTML = found.length
            ? found.map((dev) => {
                const addr = btAddr(dev.addr);
                const known = speakers.find((sp) => btAddr(sp.addr) === addr);
                return btSpeakerRow(dev, {
                    label: known && known.alias,
                    connected: !!dev.connected || (!!addr && addr === active),
                    saved: !!dev.bonded || savedAddrs.has(addr),
                });
            }).join('')
            : btSpeakerEmpty(data.scanning
                ? btT('bt.scanning', 'Đang quét loa Bluetooth…')
                : btT('bt.none_found', 'Chưa thấy loa nào.'));
    }

    if (savedEl) {
        btSpeakerWireList(savedEl);
        const editing = savedEl.querySelector('[data-bt-edit]');
        if (btSpeakerEditing && !savedAddrs.has(btSpeakerEditing)) btSpeakerEditing = '';
        if (editing && editing.dataset.btEdit === btSpeakerEditing) return;
        savedEl.innerHTML = speakers.length
            ? speakers.map((sp) => {
                const addr = btAddr(sp.addr);
                if (addr && addr === btSpeakerEditing) return btSpeakerEditRow(sp);
                return btSpeakerRow(sp, {
                    connected: !!addr && addr === active,
                    selected: !!addr && addr === selected,
                    forget: true,
                });
            }).join('')
            : btSpeakerEmpty(btT('bt.none_saved', 'Chưa lưu loa nào.'));
    }
}

function btSpeakerNameOf(data, addr) {
    if (!addr) return '';
    const hit = (data.speakers || []).concat(data.found || []).find((d) => btAddr(d.addr) === addr && (d.alias || d.name));
    return hit ? (hit.alias || hit.name) : '';
}

function btSpeakerConnectedName(data, addr) {
    const name = btSpeakerNameOf(data, addr);
    if (name && btAddr(name) !== addr) return name;
    return data.name || name || addr;
}

function btSpeakerRerender() {
    btSpeakerRenderKey = '';
    if (btSpeakerLast) btSpeakerRender(btSpeakerLast);
}

function btSpeakerStartEdit(addr) {
    btSpeakerEditing = addr;
    btSpeakerRerender();
    const input = document.querySelector('#btSpeakerSaved .bt-edit-input');
    if (input) {
        input.focus();
        input.select();
    }
}

function btSpeakerEndEdit() {
    btSpeakerEditing = '';
    btSpeakerRerender();
}

async function btSpeakerRename(addr, value) {
    const sp = ((btSpeakerLast && btSpeakerLast.speakers) || []).find((d) => btAddr(d.addr) === addr);
    let alias = String(value || '').trim();
    if (sp && alias === sp.name) alias = '';
    btSpeakerBusy = true;
    try {
        const data = await btSpeakerFetch('rename?addr=' + encodeURIComponent(addr) + '&name=' + encodeURIComponent(alias), { method: 'POST' });
        btSpeakerEditing = '';
        btSpeakerRenderKey = '';
        btSpeakerRender(data);
    } catch (e) {
        btSpeakerFail(btT('bt.save_err', 'Lỗi lưu:'), e);
    }
    btSpeakerBusy = false;
}

function btSpeakerPending(text, addr) {
    btSpeakerRenderKey = '';
    btSpeakerStatus('');
    const data = btSpeakerLast || {};
    const target = btAddr(addr || data.selected);
    btSpeakerSetCard('busy', text, btSpeakerNameOf(data, target) || target || btT('sec.btspeaker', 'Loa Bluetooth'));
}

function btSpeakerFail(prefix, e) {
    const raw = String(e.message || e).trim();
    if (btSpeakerLast) {
        btSpeakerRenderKey = '';
        btSpeakerRender(btSpeakerLast);
    }
    btSpeakerStatus(prefix + ' ' + btSpeakerErrorText(raw));
    btSpeakerHoldUntil = Date.now() + 5000;
}

async function btSpeakerFetch(path, opts) {
    const r = await fetch('/api/mods/Bluetooth/' + path, Object.assign({ cache: 'no-store' }, opts || {}));
    const text = await r.text();
    let data = {};
    try { data = JSON.parse(text); } catch (_) { data = { error: text }; }
    if (!r.ok) throw new Error(data.error || text || ('HTTP ' + r.status));
    return data;
}

async function loadBluetoothSpeaker() {
    try {
        btSpeakerRender(await btSpeakerFetch('status'));
    } catch (e) {
        btSpeakerFail(btT('bt.load_err', 'Lỗi đọc loa Bluetooth:'), e);
    }
    if (btSpeakerTimer) clearInterval(btSpeakerTimer);
    btSpeakerTimer = setInterval(() => {
        const sec = document.getElementById('bot-btspeaker');
        if (!sec || sec.style.display === 'none') {
            bluetoothSpeakerLeave();
            return;
        }
        if (!btSpeakerBusy && Date.now() >= btSpeakerHoldUntil) loadBluetoothSpeakerQuiet();
    }, 1500);
}

async function loadBluetoothSpeakerQuiet() {
    try {
        const data = await btSpeakerFetch('status');
        if (!btSpeakerBusy && Date.now() >= btSpeakerHoldUntil) btSpeakerRender(data);
    } catch (_) {}
}

function bluetoothSpeakerLeave() {
    btSpeakerEditing = '';
    if (btSpeakerTimer) {
        clearInterval(btSpeakerTimer);
        btSpeakerTimer = null;
    }
}

async function btSpeakerScan() {
    btSpeakerBusy = true;
    btSpeakerPending(btT('bt.scanning', 'Đang quét loa Bluetooth…'));
    try {
        btSpeakerRender(await btSpeakerFetch('scan', { method: 'POST' }));
    } catch (e) {
        btSpeakerFail(btT('bt.scan_err', 'Lỗi quét:'), e);
    }
    btSpeakerBusy = false;
}

async function btSpeakerConnect(addr) {
    btSpeakerBusy = true;
    btSpeakerPending(btT('bt.bonding', 'Đang ghép nối loa…'), addr);
    try {
        btSpeakerRender(await btSpeakerFetch('connect?addr=' + encodeURIComponent(addr), { method: 'POST' }));
    } catch (e) {
        btSpeakerFail(btT('bt.connect_err', 'Lỗi kết nối:'), e);
    }
    btSpeakerBusy = false;
}

async function btSpeakerDisconnect() {
    btSpeakerBusy = true;
    try {
        btSpeakerRender(await btSpeakerFetch('disconnect', { method: 'POST' }));
    } catch (e) {
        btSpeakerFail(btT('bt.connect_err', 'Lỗi kết nối:'), e);
    }
    btSpeakerBusy = false;
}

async function btSpeakerForget(addr) {
    btSpeakerBusy = true;
    try {
        btSpeakerRender(await btSpeakerFetch('forget?addr=' + encodeURIComponent(addr), { method: 'POST' }));
    } catch (e) {
        btSpeakerFail(btT('bt.forget_err', 'Lỗi quên loa:'), e);
    }
    btSpeakerBusy = false;
}

async function btSpeakerSetAutoconnect(on) {
    try {
        btSpeakerRender(await btSpeakerFetch('autoconnect?on=' + (on ? '1' : '0'), { method: 'POST' }));
    } catch (e) {
        btSpeakerFail(btT('bt.save_err', 'Lỗi lưu:'), e);
    }
}

async function btSpeakerSetMic(on) {
    try {
        btSpeakerRender(await btSpeakerFetch('mic?on=' + (on ? '1' : '0'), { method: 'POST' }));
    } catch (e) {
        btSpeakerFail(btT('bt.save_err', 'Lỗi lưu:'), e);
    }
}
