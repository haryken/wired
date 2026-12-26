/*
 * Desk follow page. Default off.
 *
 * The switch writes follow_person through /api/mods/Xiaozhi/set_follow_person.
 * vic-engine rereads that key from xiaozhi.json. vic-cloud must keep the same key
 * when it saves the file, or a later cloud save turns follow back off.
 *
 * The live view opens only while this section is visible and the switch is on.
 * vic-engine writes face boxes, body boxes, and the current action to
 * /tmp/wireos-follow-view.json. wired returns that file from follow_view.
 * A view older than 2 seconds is shown as waiting.
 *
 * Camera: wired allows one cam-stream at a time. Free time, Control, and this page
 * share it. Stopping a stream stores the stop request in window.wireosCamStop.
 * This page waits for that stop, then opens a fresh image with a cache-busting URL.
 * A watchdog reopens the stream if no frame arrives within 3 seconds, or if Control
 * status says the camera is off for more than 1.5 seconds. Leaving the section
 * stops the stream so Free time and Control can use the camera again.
 */

let followViewOn = false;
let followViewTimer = null;
let followViewSnap = null;
let followFlowKey = '';
let followFlowItems = [];

function followPersonT(key, fallback) {
    return (typeof t === 'function') ? t(key, fallback) : fallback;
}

function followPersonStatus(msg) {
    const el = document.getElementById('followPersonStatus');
    if (!el) return;
    el.style.display = msg ? 'block' : 'none';
    el.textContent = msg || '';
}

function followSeesText(snap) {
    if (!snap || snap.stale) {
        return followPersonT('follow.sees_wait', 'Đang chờ engine báo lại…');
    }
    if (snap.seesFace && snap.seesBody) {
        return followPersonT('follow.sees_both', 'Mặt người và dáng người');
    }
    if (snap.seesFace) {
        return followPersonT('follow.sees_face', 'Mặt người');
    }
    if (snap.seesBody) {
        return followPersonT('follow.sees_body', 'Dáng người');
    }
    return followPersonT('follow.sees_none', 'Chưa thấy người');
}

function followDoesText(snap) {
    if (!snap || snap.stale) {
        return followPersonT('follow.does_wait', 'Đang chờ…');
    }
    const action = snap.action || 'wait';
    const map = {
        off: ['follow.does_off', 'Đang tắt'],
        wait: ['follow.does_wait_person', 'Đang chờ thấy người'],
        looking: ['follow.does_looking', 'Đã thấy người, chuẩn bị nhìn theo'],
        track_face: ['follow.does_track', 'Đang nhìn theo mặt'],
        turn_body: ['follow.does_turn', 'Đang xoay theo dáng người'],
        drive: ['follow.does_drive', 'Đang chạy lại gần'],
        reverse_cliff: ['follow.does_cliff', 'Đang lùi vì mép bàn'],
        reverse_back: ['follow.does_back', 'Đang tiến vào trong vì mép phía sau'],
        reverse_chest: ['follow.does_chest', 'Đang lùi vì vật trước ngực'],
        fist_bump: ['follow.does_bump', 'Đang rủ đập tay'],
        lost: ['follow.does_lost', 'Vừa mất dấu, đang tìm lại'],
        yield: ['follow.does_yield', 'Tạm dừng vì đang làm việc khác'],
        paused: ['follow.does_paused', 'Tạm dừng: đang sạc, bị nhấc lên, hoặc đang ngủ'],
    };
    const row = map[action] || map.wait;
    return followPersonT(row[0], row[1]);
}

function followDrawLabel(ctx, text, x, y, fill) {
    ctx.font = '13px sans-serif';
    const tw = ctx.measureText(text).width + 8;
    const top = Math.max(0, y - 18);
    ctx.fillStyle = 'rgba(0,0,0,0.6)';
    ctx.fillRect(x, top, tw, 18);
    ctx.fillStyle = fill;
    ctx.fillText(text, x + 4, top + 13);
}

function followDrawOverlay(snap) {
    const canvas = document.getElementById('followOverlay');
    const box = document.getElementById('followCamBox');
    if (!canvas) return;
    const ctx = canvas.getContext('2d');
    const w = (box && box.clientWidth) || 640;
    const h = Math.round(w * ((snap && snap.imgH) || 360) / ((snap && snap.imgW) || 640));
    if (canvas.width !== w || canvas.height !== h) {
        canvas.width = w;
        canvas.height = h;
    }
    ctx.clearRect(0, 0, canvas.width, canvas.height);
    if (!snap || snap.stale) return;

    const iw = snap.imgW || 640;
    const ih = snap.imgH || 360;
    const sx = canvas.width / iw;
    const sy = canvas.height / ih;

    if (Array.isArray(snap.people)) {
        snap.people.forEach((p) => {
            const x = p.x * sx;
            const y = p.y * sy;
            const rw = p.w * sx;
            const rh = p.h * sy;
            ctx.strokeStyle = '#fb923c';
            ctx.lineWidth = 2;
            ctx.strokeRect(x, y, rw, rh);
            followDrawLabel(ctx, followPersonT('follow.box_body', 'Dáng người'), x, y, '#fdba74');
        });
    }

    if (Array.isArray(snap.faces)) {
        snap.faces.forEach((f) => {
            const x = f.x * sx;
            const y = f.y * sy;
            const rw = f.w * sx;
            const rh = f.h * sy;
            ctx.strokeStyle = '#4ade80';
            ctx.lineWidth = 2;
            ctx.strokeRect(x, y, rw, rh);
            ctx.beginPath();
            ctx.ellipse(x + rw / 2, y + rh / 2, Math.max(4, rw / 2), Math.max(4, rh / 2), 0, 0, Math.PI * 2);
            ctx.strokeStyle = 'rgba(74, 222, 128, 0.85)';
            ctx.stroke();
            const name = f.name ? (' · ' + f.name) : '';
            followDrawLabel(ctx, followPersonT('follow.box_face', 'Mặt người') + name, x, y, '#bbf7d0');
        });
    }
}

function followRenderFlow() {
    const list = document.getElementById('followFlow');
    if (!list) return;
    list.innerHTML = followFlowItems.map((item, i) => {
        const cls = i === followFlowItems.length - 1 ? ' class="follow-flow-now"' : '';
        return `<li${cls}>${item}</li>`;
    }).join('');
}

function followPushFlow(snap) {
    const sees = followSeesText(snap);
    const does = followDoesText(snap);
    const key = sees + '|' + does;
    if (key === followFlowKey) return;
    const appeared = snap && !snap.stale && (snap.seesFace || snap.seesBody);
    const wasEmpty = followFlowItems.length === 0;
    followFlowKey = key;
    if (wasEmpty || appeared || (snap && snap.action && snap.action !== 'wait')) {
        followFlowItems.push(followPersonT('follow.flow_line', 'Robot thấy: {sees}. Robot làm: {does}')
            .replace('{sees}', sees)
            .replace('{does}', does));
        if (followFlowItems.length > 8) followFlowItems.shift();
        followRenderFlow();
    }
}

function followShowSnap(snap) {
    followViewSnap = snap;
    const sees = document.getElementById('followSeesVal');
    const does = document.getElementById('followDoesVal');
    if (sees) sees.textContent = followSeesText(snap);
    if (does) does.textContent = followDoesText(snap);
    followDrawOverlay(snap);
    followPushFlow(snap);
}

async function followPollOnce() {
    if (!followViewOn) return;
    try {
        const r = await fetch('/api/mods/Xiaozhi/follow_view', { cache: 'no-store' });
        if (!r.ok) return;
        followShowSnap(await r.json());
    } catch (_) { /* ignore */ }
}

let followCamTimer = null;
let followCamHashAt = 0;
let followCamStarting = false;

function followCamReleaseOthers() {
    // Drop the other page's image first so its MJPEG connection cannot keep the only stream.
    const ftImg = document.getElementById('ftCamImg');
    if (ftImg && ftImg.getAttribute('src')) {
        ftImg.removeAttribute('src');
        ftImg.hidden = true;
    }
    const ctrlBox = document.getElementById('ctrlCamBox');
    const ctrlImg = ctrlBox && ctrlBox.querySelector('img');
    if (ctrlImg) {
        ctrlImg.removeAttribute('src');
        if (typeof ctrlCamPlaceholderHTML === 'function') {
            ctrlBox.innerHTML = ctrlCamPlaceholderHTML();
        }
        if (typeof ctrlSetCamSwitch === 'function') ctrlSetCamSwitch(false);
    }
}

function followCamWatchStop() {
    if (followCamTimer) {
        clearInterval(followCamTimer);
        followCamTimer = null;
    }
}

function followCamWatchStart() {
    if (followCamTimer) return;
    followCamTimer = setInterval(() => { followCamWatch(); }, 1000);
}

async function followCamWatch() {
    if (!followViewOn || followCamStarting) return;
    const img = document.getElementById('followCamImg');
    const missingFrame = !img || !img.getAttribute('src') || img.naturalWidth === 0;
    // A late stop from Thời gian tự do or Điều khiển can leave this picture blank
    // while the stream flag is already owned by a request this image never shows.
    if (missingFrame) {
        if (Date.now() - followCamHashAt > 3000) followCamStart();
        return;
    }
    try {
        const r = await fetch('/api/mods/Control/status', { cache: 'no-store' });
        if (!r.ok) return;
        const camOn = !!(await r.json()).cam;
        if (!camOn && Date.now() - followCamHashAt > 1500) followCamStart();
    } catch (_) { /* keep the current stream */ }
}

async function followCamStart() {
    // Wait for a previous stop before attaching. A late stop_cam would otherwise blank this image.
    const box = document.getElementById('followCamBox');
    const ph = document.getElementById('followCamPlaceholder');
    if (!box || followCamStarting) return;
    followCamStarting = true;
    followCamReleaseOthers();
    if (ph) ph.hidden = true;
    followCamHashAt = Date.now();
    // Let a previous page finish stopping the shared stream before this one attaches.
    if (window.wireosCamStop) {
        try { await window.wireosCamStop; } catch (_) { /* start anyway */ }
        window.wireosCamStop = null;
    }
    if (!followViewOn) {
        followCamStarting = false;
        return;
    }
    // Same live path as Điều khiển: a fresh image, sync decode, and a cache-busting stream URL.
    const img = document.createElement('img');
    img.id = 'followCamImg';
    img.className = 'ft-cam-img';
    img.alt = '';
    img.decoding = 'sync';
    img.loading = 'eager';
    img.src = '/api/mods/Control/cam-stream?t=' + Date.now();
    img.addEventListener('load', () => followDrawOverlay(followViewSnap));
    const old = document.getElementById('followCamImg');
    if (old) old.replaceWith(img);
    else {
        const overlay = document.getElementById('followOverlay');
        if (overlay) box.insertBefore(img, overlay);
        else box.appendChild(img);
    }
    followCamHashAt = Date.now();
    followCamStarting = false;
    followCamWatchStart();
}

function followCamStop() {
    followCamWatchStop();
    const img = document.getElementById('followCamImg');
    const ph = document.getElementById('followCamPlaceholder');
    if (img) {
        img.removeAttribute('src');
        img.hidden = true;
    }
    if (ph) ph.hidden = false;
    window.wireosCamStop = fetch('/api/mods/Control/stop_cam', { method: 'POST' }).catch(() => {});
}

function followViewStart() {
    const panel = document.getElementById('followView');
    if (panel) panel.hidden = false;
    if (followViewOn) return;
    followViewOn = true;
    followFlowKey = '';
    followFlowItems = [];
    followRenderFlow();
    followCamStart();
    followPollOnce();
    followViewTimer = setInterval(followPollOnce, 150);
}

function followViewStop() {
    const panel = document.getElementById('followView');
    if (panel) panel.hidden = true;
    if (followViewTimer) {
        clearInterval(followViewTimer);
        followViewTimer = null;
    }
    if (!followViewOn) {
        followCamStopSoft();
        return;
    }
    followViewOn = false;
    followViewSnap = null;
    followFlowKey = '';
    followFlowItems = [];
    followCamStop();
    const canvas = document.getElementById('followOverlay');
    if (canvas) {
        const ctx = canvas.getContext('2d');
        ctx.clearRect(0, 0, canvas.width, canvas.height);
    }
}

function followCamStopSoft() {
    followCamWatchStop();
    const img = document.getElementById('followCamImg');
    if (img && img.getAttribute('src')) {
        img.removeAttribute('src');
        img.hidden = true;
    }
}

function followPersonShow(cfg) {
    const on = !!cfg.follow_person;
    document.querySelectorAll('input[name="followPersonMode"]').forEach((el) => {
        el.checked = el.value === (on ? 'on' : 'off');
    });
    followPersonStatus(on
        ? followPersonT('follow.st_on', 'Đang bật: robot đi theo khi thấy mặt hoặc thấy người.')
        : followPersonT('follow.st_off', 'Đang tắt.'));
    const section = document.getElementById('bot-follow');
    const visible = section && section.style.display !== 'none';
    if (on && visible) followViewStart();
    else followViewStop();
}

async function loadFollowPerson() {
    try {
        const r = await fetch('/api/mods/Xiaozhi/get', { cache: 'no-store' });
        if (!r.ok) throw new Error('HTTP ' + r.status);
        followPersonShow(await r.json());
    } catch (e) {
        followPersonStatus(followPersonT('follow.err_load', 'Lỗi đọc cài đặt đi theo:') + ' ' + (e.message || e));
    }
}

async function setFollowPerson(on) {
    followPersonStatus(followPersonT('follow.saving', 'Đang lưu…'));
    try {
        const r = await fetch('/api/mods/Xiaozhi/set_follow_person?' + new URLSearchParams({
            enabled: on ? 'true' : 'false',
        }).toString(), { method: 'POST' });
        const j = await r.json().catch(() => ({}));
        if (!r.ok || j.status !== 'success') throw new Error(j.message || ('HTTP ' + r.status));
        if (j.config) followPersonShow(j.config);
        else await loadFollowPerson();
    } catch (e) {
        followPersonStatus(followPersonT('follow.err_save', 'Lỗi lưu cài đặt đi theo:') + ' ' + (e.message || e));
        await loadFollowPerson();
    }
}

window.addEventListener('resize', () => followDrawOverlay(followViewSnap));
