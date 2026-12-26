let ctrlAssumed = false;
let ctrlMoving = false;

function setControlStatus(msg) {
    const el = document.getElementById('controlStatus');
    if (!el) return;
    if (!msg) {
        el.innerHTML = '';
        el.hidden = true;
        return;
    }
    el.hidden = false;
    el.innerHTML = `<p>${msg}</p>`;
}

function ctrlHelpOpen() {
    const m = document.getElementById('ctrlHelpModal');
    if (m) m.hidden = false;
}

function ctrlHelpClose() {
    const m = document.getElementById('ctrlHelpModal');
    if (m) m.hidden = true;
}

function ctrlHelpBackdrop(ev) {
    if (ev && ev.target && ev.target.id === 'ctrlHelpModal') ctrlHelpClose();
}

function ctrlRemoteHelpToggle(btn) {
    const card = btn && btn.closest ? btn.closest('[data-remote-panel]') : null;
    const box = card && card.querySelector('.ctrl-remote-explain');
    if (!box) return;
    const open = box.hasAttribute('hidden');
    if (open) box.removeAttribute('hidden');
    else box.setAttribute('hidden', '');
    btn.setAttribute('aria-expanded', open ? 'true' : 'false');
    const more = (typeof t === 'function') ? t('ctrl.remote_more', 'Chi tiết') : 'Chi tiết';
    const less = (typeof t === 'function') ? t('ctrl.remote_less', 'Thu gọn') : 'Thu gọn';
    btn.textContent = open ? less : more;
}

document.addEventListener('keydown', (ev) => {
    if (ev.key !== 'Escape') return;
    const m = document.getElementById('ctrlHelpModal');
    if (m && !m.hidden) ctrlHelpClose();
});

let ctrlDriveMode = 'pad';

function ctrlSetDriveMode(mode) {
    ctrlDriveMode = (mode === 'joy') ? 'joy' : 'pad';
    try { localStorage.setItem('wireos_ctrl_drive_mode', ctrlDriveMode); } catch (_) {}

    const grid = document.getElementById('ctrlGrid');
    const drive = document.getElementById('ctrlDrive');
    const padBtn = document.getElementById('ctrlModePadBtn');
    const joyBtn = document.getElementById('ctrlModeJoyBtn');
    const hint = document.getElementById('ctrlPadHint');

    if (grid) grid.hidden = ctrlDriveMode !== 'pad';
    if (drive) drive.hidden = ctrlDriveMode !== 'joy';
    if (padBtn) padBtn.classList.toggle('is-active', ctrlDriveMode === 'pad');
    if (joyBtn) joyBtn.classList.toggle('is-active', ctrlDriveMode === 'joy');

    if (hint) {
        const key = ctrlDriveMode === 'joy' ? 'ctrl.pad_hint_joy' : 'ctrl.pad_hint_grid';
        const fallback = ctrlDriveMode === 'joy'
            ? 'Kéo joystick để tới / lùi / rẽ — thả tay là dừng.'
            : 'Giữ nút để chạy — thả tay là dừng.';
        hint.setAttribute('data-i18n', key);
        hint.textContent = (typeof t === 'function') ? t(key, fallback) : fallback;
    }

    if (ctrlDriveMode !== 'joy' && typeof ctrlJoyReset === 'function') {
        ctrlJoyReset(true);
    }
    ctrlSetDriveEnabled(!!ctrlAssumed);
}

function ctrlSetDriveEnabled(on) {
    document.querySelectorAll('#control .ctrl-btn').forEach((b) => {
        b.disabled = !on;
    });
    const joy = document.getElementById('ctrlJoy');
    if (joy) {
        const joyOn = !!on && ctrlDriveMode === 'joy';
        joy.classList.toggle('is-disabled', !joyOn);
        if (!joyOn && typeof ctrlJoyReset === 'function') ctrlJoyReset(true);
    }
    const mirror = document.getElementById('ctrlMirrorSwitch');
    if (mirror) {
        mirror.disabled = !on;
        if (!on) mirror.checked = false;
    }
    const mic = document.getElementById('ctrlMicSwitch');
    if (mic) {
        mic.disabled = !on;
        if (!on) mic.checked = false;
    }
    const listen = document.getElementById('ctrlListenSwitch');
    if (listen) {
        listen.disabled = !on;
        if (!on) listen.checked = false;
    }
    ctrlMicTestSetEnabled(!!on);
    const sayIn = document.getElementById('ctrlSayText');
    const sayBtn = document.getElementById('ctrlSayBtn');
    if (sayIn) sayIn.disabled = !on;
    if (sayBtn) sayBtn.disabled = !on;
    const assume = document.getElementById('ctrlAssumeBtn');
    const release = document.getElementById('ctrlReleaseBtn');
    if (assume) assume.classList.toggle('is-active', !!on);
    if (release) release.classList.toggle('is-active', !on);
}

async function ctrlAssume() {
    try {
        setControlStatus('Đang chiếm quyền... (Assuming...)');
        const res = await fetch('/api/mods/Control/assume', { method: 'POST' });
        const j = await res.json().catch(() => ({}));
        if (!res.ok) {
            setControlStatus(`${j.status || 'error'}: ${j.message || res.status}`);
            return;
        }
        ctrlAssumed = true;
        ctrlSetDriveEnabled(true);
        setControlStatus('Đã chiếm quyền — đang mở camera. (Assumed — opening camera.)');
        ctrlCamStart();
    } catch (e) {
        setControlStatus(`Lỗi mạng (network error): ${e.message}`);
    }
}

async function ctrlRelease() {
    setControlStatus('Đang nhả quyền... (Releasing...)');
    try {
        await ctrlMicStop();
        await ctrlListenStop();
        await ctrlMicTestStop();
        await ctrlWheels(0, 0);
        await ctrlLift(0);
        await ctrlHead(0);
        await fetch('/api/mods/Control/release', { method: 'POST' });
        ctrlAssumed = false;
        ctrlMoving = false;
        ctrlSetDriveEnabled(false);
        ctrlCamStop();
        setControlStatus('Đã nhả — robot về trạng thái tự nhiên. (Released — freeplay / Xiaozhi.)');
    } catch (e) {
        setControlStatus(`Lỗi mạng (network error): ${e.message}`);
    }
}

async function ctrlWheels(lw, rw) {
    try {
        await fetch(`/api/mods/Control/wheels?lw=${lw}&rw=${rw}`, { method: 'POST' });
    } catch (e) {
        console.log('wheels', e);
    }
}

async function ctrlLift(speed) {
    try {
        await fetch(`/api/mods/Control/lift?speed=${speed}`, { method: 'POST' });
    } catch (e) {
        console.log('lift', e);
    }
}

async function ctrlHead(speed) {
    try {
        await fetch(`/api/mods/Control/head?speed=${speed}`, { method: 'POST' });
    } catch (e) {
        console.log('head', e);
    }
}

function ctrlHold(lw, rw, ev) {
    if (ev) {
        ev.preventDefault();
        try { ev.currentTarget.setPointerCapture(ev.pointerId); } catch (_) {}
    }
    if (!ctrlAssumed) {
        setControlStatus('Cần chiếm quyền trước. (Assume control first.)');
        return;
    }
    ctrlMoving = true;
    ctrlWheels(lw, rw);
}

function ctrlStop(ev) {
    if (ev) ev.preventDefault();
    ctrlMoving = false;
    if (ctrlAssumed) ctrlWheels(0, 0);
}

function ctrlStopAll(ev) {
    if (ev) ev.preventDefault();
    ctrlMoving = false;
    if (typeof ctrlJoyReset === 'function') ctrlJoyReset(true);
    if (!ctrlAssumed) return;
    ctrlWheels(0, 0);
    ctrlLift(0);
    ctrlHead(0);
}

/* Circular drive joystick — maps stick XY → left/right wheel speeds. */
const CTRL_JOY_MAX = 150;
const CTRL_JOY_DEAD = 0.12;
const CTRL_JOY_SEND_MS = 60;

let ctrlJoyActive = false;
let ctrlJoyPointerId = null;
let ctrlJoyLastSent = 0;
let ctrlJoyPending = null;
let ctrlJoyLastLw = 0;
let ctrlJoyLastRw = 0;

function ctrlJoyClamp(v, lo, hi) {
    return Math.max(lo, Math.min(hi, v));
}

function ctrlJoySetKnob(nx, ny) {
    const knob = document.getElementById('ctrlJoyKnob');
    const joy = document.getElementById('ctrlJoy');
    if (!knob || !joy) return;
    const maxPx = joy.clientWidth * 0.28;
    knob.style.transform = `translate(${nx * maxPx}px, ${ny * maxPx}px)`;
}

function ctrlJoySend(lw, rw, force) {
    const now = Date.now();
    if (!force && now - ctrlJoyLastSent < CTRL_JOY_SEND_MS) {
        ctrlJoyPending = { lw, rw };
        return;
    }
    ctrlJoyLastSent = now;
    ctrlJoyPending = null;
    if (lw === ctrlJoyLastLw && rw === ctrlJoyLastRw && !force) return;
    ctrlJoyLastLw = lw;
    ctrlJoyLastRw = rw;
    ctrlWheels(lw, rw);
}

function ctrlJoyFlushPending() {
    if (!ctrlJoyPending) return;
    const p = ctrlJoyPending;
    ctrlJoyPending = null;
    ctrlJoySend(p.lw, p.rw, true);
}

function ctrlJoyFromNorm(nx, ny) {
    const mag = Math.hypot(nx, ny);
    if (mag < CTRL_JOY_DEAD) {
        ctrlMoving = false;
        ctrlJoySend(0, 0, true);
        return;
    }
    const scale = Math.min(1, mag);
    const ux = nx / mag;
    const uy = ny / mag;
    // Screen Y down → reverse so stick up = forward.
    const forward = (-uy) * scale * CTRL_JOY_MAX;
    const turn = ux * scale * CTRL_JOY_MAX;
    let lw = Math.round(forward + turn);
    let rw = Math.round(forward - turn);
    lw = ctrlJoyClamp(lw, -CTRL_JOY_MAX, CTRL_JOY_MAX);
    rw = ctrlJoyClamp(rw, -CTRL_JOY_MAX, CTRL_JOY_MAX);
    ctrlMoving = true;
    ctrlJoySend(lw, rw, false);
}

function ctrlJoyNormFromEvent(ev) {
    const joy = document.getElementById('ctrlJoy');
    if (!joy) return { nx: 0, ny: 0 };
    const rect = joy.getBoundingClientRect();
    const cx = rect.left + rect.width / 2;
    const cy = rect.top + rect.height / 2;
    let dx = ev.clientX - cx;
    let dy = ev.clientY - cy;
    const maxR = Math.min(rect.width, rect.height) * 0.42;
    const mag = Math.hypot(dx, dy) || 1;
    if (mag > maxR) {
        dx = (dx / mag) * maxR;
        dy = (dy / mag) * maxR;
    }
    return { nx: dx / maxR, ny: dy / maxR };
}

function ctrlJoyReset(sendStop) {
    ctrlJoyActive = false;
    ctrlJoyPointerId = null;
    ctrlJoyPending = null;
    ctrlJoySetKnob(0, 0);
    const joy = document.getElementById('ctrlJoy');
    if (joy) joy.classList.remove('is-active');
    if (sendStop) {
        ctrlMoving = false;
        ctrlJoyLastLw = 0;
        ctrlJoyLastRw = 0;
        if (ctrlAssumed) ctrlWheels(0, 0);
    }
}

function ctrlJoyOnPointerDown(ev) {
    if (!ctrlAssumed) {
        setControlStatus('Cần chiếm quyền trước. (Assume control first.)');
        return;
    }
    const joy = document.getElementById('ctrlJoy');
    if (!joy || joy.classList.contains('is-disabled')) return;
    ev.preventDefault();
    ctrlJoyActive = true;
    ctrlJoyPointerId = ev.pointerId;
    joy.classList.add('is-active');
    try { joy.setPointerCapture(ev.pointerId); } catch (_) {}
    const { nx, ny } = ctrlJoyNormFromEvent(ev);
    ctrlJoySetKnob(nx, ny);
    ctrlJoyFromNorm(nx, ny);
}

function ctrlJoyOnPointerMove(ev) {
    if (!ctrlJoyActive || ev.pointerId !== ctrlJoyPointerId) return;
    ev.preventDefault();
    const { nx, ny } = ctrlJoyNormFromEvent(ev);
    ctrlJoySetKnob(nx, ny);
    ctrlJoyFromNorm(nx, ny);
}

function ctrlJoyOnPointerUp(ev) {
    if (ev && ctrlJoyPointerId != null && ev.pointerId !== ctrlJoyPointerId) return;
    if (ev) ev.preventDefault();
    ctrlJoyFlushPending();
    ctrlJoyReset(true);
}

function ctrlJoyInit() {
    const joy = document.getElementById('ctrlJoy');
    if (!joy || joy.dataset.joyReady) return;
    joy.dataset.joyReady = '1';
    joy.addEventListener('pointerdown', ctrlJoyOnPointerDown);
    joy.addEventListener('pointermove', ctrlJoyOnPointerMove);
    joy.addEventListener('pointerup', ctrlJoyOnPointerUp);
    joy.addEventListener('pointercancel', ctrlJoyOnPointerUp);
    joy.addEventListener('lostpointercapture', ctrlJoyOnPointerUp);
    // Flush throttled wheel commands when stick held still near edge.
    setInterval(() => {
        if (ctrlJoyActive) ctrlJoyFlushPending();
    }, CTRL_JOY_SEND_MS);
}

function ctrlLiftHold(speed, ev) {
    if (ev) {
        ev.preventDefault();
        try { ev.currentTarget.setPointerCapture(ev.pointerId); } catch (_) {}
    }
    if (!ctrlAssumed) {
        setControlStatus('Cần chiếm quyền trước. (Assume control first.)');
        return;
    }
    ctrlLift(speed);
}

function ctrlLiftStop(ev) {
    if (ev) ev.preventDefault();
    if (ctrlAssumed) ctrlLift(0);
}

function ctrlHeadHold(speed, ev) {
    if (ev) {
        ev.preventDefault();
        try { ev.currentTarget.setPointerCapture(ev.pointerId); } catch (_) {}
    }
    if (!ctrlAssumed) {
        setControlStatus('Cần chiếm quyền trước. (Assume control first.)');
        return;
    }
    ctrlHead(speed);
}

function ctrlHeadStop(ev) {
    if (ev) ev.preventDefault();
    if (ctrlAssumed) ctrlHead(0);
}

async function ctrlMirror(on) {
    if (!ctrlAssumed) {
        setControlStatus('Cần chiếm quyền trước. (Assume control first.)');
        const sw = document.getElementById('ctrlMirrorSwitch');
        if (sw) sw.checked = false;
        return;
    }
    try {
        const res = await fetch(`/api/mods/Control/mirror?enable=${on}`, { method: 'POST' });
        const j = await res.json().catch(() => ({}));
        if (!res.ok) {
            setControlStatus(`${j.status || 'error'}: ${j.message || res.status}`);
            const sw = document.getElementById('ctrlMirrorSwitch');
            if (sw) sw.checked = !on;
            return;
        }
        const sw = document.getElementById('ctrlMirrorSwitch');
        if (sw) sw.checked = !!on;
        setControlStatus(on ? 'Gương bật (Mirror ON)' : 'Gương tắt (Mirror OFF)');
    } catch (e) {
        setControlStatus(`Lỗi mạng (network error): ${e.message}`);
        const sw = document.getElementById('ctrlMirrorSwitch');
        if (sw) sw.checked = !on;
    }
}

function ctrlMirrorToggle(on) {
    ctrlMirror(!!on);
}

function ctrlCamPlaceholderHTML() {
    return '<div class="ctrl-cam-placeholder">Camera tắt — bật switch bên dưới hoặc Chiếm quyền.<br><em>Camera off — flip the switch below or Assume.</em></div>';
}

function ctrlSetCamSwitch(on) {
    const sw = document.getElementById('ctrlCamSwitch');
    if (sw) sw.checked = !!on;
}

function ctrlCamToggle(on) {
    if (on) ctrlCamStart();
    else ctrlCamStop();
}

function ctrlCamStart() {
    const box = document.getElementById('ctrlCamBox');
    if (!box) return;
    box.innerHTML = '';
    const img = document.createElement('img');
    img.alt = 'camera';
    img.decoding = 'sync';
    img.loading = 'eager';
    // Bust caches / prior MJPEG connections when restarting.
    img.src = '/api/mods/Control/cam-stream?t=' + Date.now();
    box.appendChild(img);
    ctrlSetCamSwitch(true);
    setControlStatus('Camera bật (Camera ON)');
}

function ctrlCamStop() {
    const box = document.getElementById('ctrlCamBox');
    if (box) {
        box.innerHTML = ctrlCamPlaceholderHTML();
    }
    ctrlSetCamSwitch(false);
    // Follow and free time wait on this promise before they open the shared camera stream.
    window.wireosCamStop = fetch('/api/mods/Control/stop_cam', { method: 'POST' }).catch(() => {});
    setControlStatus('Camera tắt (Camera OFF)');
}

window.addEventListener('beforeunload', () => {
    ctrlMicStop();
    if (ctrlAssumed) {
        navigator.sendBeacon('/api/mods/Control/release');
    }
});

/* ---- Robot mic → phone speaker (anim tap @ 16 kHz) ---- */
let ctrlListenOn = false;
let ctrlListenWS = null;
let ctrlListenCtx = null;
let ctrlListenNext = 0;

/* Per-channel mic test (raw Ch0–Ch3 → PC speaker) */
let ctrlMicTestOn = false;
let ctrlMicTestCh = 0;
let ctrlMicTestWS = null;
let ctrlMicTestCtx = null;
let ctrlMicTestNext = 0;
let ctrlMicTestLevelsTimer = null;

function ctrlListenToggle(on) {
    if (on) ctrlListenStart();
    else ctrlListenStop();
}

function ctrlMicTestSetStatus(msg) {
    const el = document.getElementById('ctrlMicTestStatus');
    if (!el) return;
    if (!msg) {
        el.hidden = true;
        el.textContent = '';
        return;
    }
    el.hidden = false;
    el.textContent = msg;
}

function ctrlMicTestSetEnabled(on) {
    // Channel buttons stay clickable while testing so switching mic restarts the stream.
    document.querySelectorAll('.ctrl-mictest-ch').forEach((btn) => {
        btn.disabled = !on;
    });
    const start = document.getElementById('ctrlMicTestStartBtn');
    const stop = document.getElementById('ctrlMicTestStopBtn');
    if (start) start.disabled = !on || ctrlMicTestOn;
    if (stop) stop.disabled = !on || !ctrlMicTestOn;
}

async function ctrlMicTestSelect(ch) {
    ch = ch | 0;
    if (ch < 0 || ch > 3) return;
    if (ctrlMicTestOn && ch === ctrlMicTestCh) return;
    ctrlMicTestCh = ch;
    document.querySelectorAll('.ctrl-mictest-ch').forEach((btn) => {
        const n = parseInt(btn.getAttribute('data-ch'), 10);
        btn.classList.toggle('is-active', n === ctrlMicTestCh);
        btn.classList.toggle('is-live', ctrlMicTestOn && n === ctrlMicTestCh);
    });
    if (ctrlMicTestOn) {
        ctrlMicTestSetStatus('Đang chuyển sang Ch' + ctrlMicTestCh + '…');
        await ctrlMicTestStop();
        await ctrlMicTestStart();
        return;
    }
    ctrlMicTestSetStatus('Đã chọn Ch' + ctrlMicTestCh + ' — bấm Bắt đầu test rồi gõ nhẹ lỗ mic đó (nhìn số/thanh nhảy).');
}

function ctrlMicTestMarkLive(on) {
    document.querySelectorAll('.ctrl-mictest-ch').forEach((btn) => {
        const n = parseInt(btn.getAttribute('data-ch'), 10);
        btn.classList.toggle('is-live', !!on && n === ctrlMicTestCh);
        btn.classList.toggle('is-active', n === ctrlMicTestCh);
    });
}

async function ctrlMicTestStart() {
    if (!ctrlAssumed) {
        ctrlMicTestSetStatus('Cần Chiếm quyền trước.');
        setControlStatus('Cần Chiếm quyền trước khi test micro.');
        return;
    }
    if (ctrlMicTestOn) return;
    if (ctrlListenOn) {
        await ctrlListenStop();
    }
    try {
        ctrlMicTestSetStatus('Đang mở Ch' + ctrlMicTestCh + '…');
        setControlStatus('Đang mở test micro Ch' + ctrlMicTestCh + '…');
        ctrlMicTestCtx = new (window.AudioContext || window.webkitAudioContext)({ sampleRate: 16000 });
        if (ctrlMicTestCtx.state === 'suspended') await ctrlMicTestCtx.resume();
        ctrlMicTestNext = ctrlMicTestCtx.currentTime;
        const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
        const wsUrl = proto + '//' + location.host + '/api/mods/Control/robot-mic-stream?ch=' + ctrlMicTestCh;
        ctrlMicTestWS = new WebSocket(wsUrl);
        ctrlMicTestWS.binaryType = 'arraybuffer';
        await new Promise((resolve, reject) => {
            const t = setTimeout(() => reject(new Error('WebSocket timeout')), 8000);
            ctrlMicTestWS.onopen = () => { clearTimeout(t); resolve(); };
            ctrlMicTestWS.onerror = () => { clearTimeout(t); reject(new Error('WebSocket error')); };
        });
        ctrlMicTestWS.onclose = () => {
            if (ctrlMicTestOn) {
                ctrlMicTestOn = false;
                ctrlMicTestMarkLive(false);
                ctrlMicTestSetEnabled(ctrlAssumed);
                ctrlMicTestSetStatus('Test micro đã dừng (kết nối đóng).');
                setControlStatus('Test micro đã tắt.');
            }
            ctrlMicTestCleanup();
        };
        ctrlMicTestWS.onmessage = (ev) => {
            if (typeof ev.data === 'string') {
                if (ev.data.indexOf('"error"') >= 0) {
                    ctrlMicTestSetStatus('Lỗi: ' + ev.data);
                    setControlStatus('Test micro lỗi: ' + ev.data);
                }
                return;
            }
            ctrlMicTestPlayPCM(ev.data);
        };
        ctrlMicTestOn = true;
        ctrlMicTestMarkLive(true);
        ctrlMicTestSetEnabled(true);
        ctrlMicTestLevelsStart();
        ctrlMicTestSetStatus('Đang nghe Ch' + ctrlMicTestCh + ' trên loa máy — chỉ kênh này phát loa; thanh bên dưới hiện mức cả 4 mic. Gõ nhẹ từng lỗ để so sánh.');
        setControlStatus('Test micro Ch' + ctrlMicTestCh + ' — âm thanh phát ra loa máy tính.');
    } catch (e) {
        ctrlMicTestSetStatus('Không mở được: ' + e.message);
        setControlStatus('Không mở được test micro: ' + e.message);
        await ctrlMicTestStop();
    }
}

function ctrlMicTestLevelsStart() {
    const box = document.getElementById('ctrlMicTestMeters');
    if (box) box.hidden = false;
    ctrlMicTestLevelsStopTimer();
    ctrlMicTestLevelsTick();
    ctrlMicTestLevelsTimer = setInterval(ctrlMicTestLevelsTick, 200);
}

function ctrlMicTestLevelsStopTimer() {
    if (ctrlMicTestLevelsTimer) {
        clearInterval(ctrlMicTestLevelsTimer);
        ctrlMicTestLevelsTimer = null;
    }
}

function ctrlMicTestLevelsStop() {
    ctrlMicTestLevelsStopTimer();
    const box = document.getElementById('ctrlMicTestMeters');
    if (box) box.hidden = true;
}

async function ctrlMicTestLevelsTick() {
    if (!ctrlMicTestOn) return;
    try {
        const res = await fetch('/api/mods/Control/mic-test-levels', { cache: 'no-store' });
        const j = await res.json();
        if (!j || !j.ok || !Array.isArray(j.rms)) return;
        // Absolute log scale (not relative-to-max) so quiet ambient is low
        // and a tap/voice makes that bar jump instead of all looking "full".
        const floor = 80;   // mean-abs below this ≈ idle noise
        const ceil = 4000;  // hard tap / close speech
        document.querySelectorAll('.ctrl-mictest-meter').forEach((el) => {
            const i = parseInt(el.getAttribute('data-m'), 10);
            const v = Number(j.rms[i]) || 0;
            const meanAbs = Math.sqrt(Math.max(0, v));
            let pct = 0;
            if (meanAbs > floor) {
                const t = (Math.log(meanAbs) - Math.log(floor)) / (Math.log(ceil) - Math.log(floor));
                pct = Math.max(0, Math.min(100, Math.round(t * 100)));
            }
            el.classList.toggle('is-sel', i === j.sel);
            const bar = el.querySelector('i');
            if (bar) bar.style.setProperty('--lvl', pct + '%');
            const b = el.querySelector('b');
            if (b) b.textContent = String(Math.round(meanAbs));
        });
        if (typeof j.sel === 'number' && j.sel === ctrlMicTestCh) {
            // keep status informative while levels move
        } else if (typeof j.sel === 'number' && j.sel !== ctrlMicTestCh) {
            ctrlMicTestSetStatus('Cảnh báo: robot đang phát Ch' + j.sel + ' (UI chọn Ch' + ctrlMicTestCh + ') — bấm lại kênh để đồng bộ.');
        }
    } catch (_) {}
}

function ctrlMicTestPlayPCM(buf) {
    if (!ctrlMicTestCtx || !buf || buf.byteLength < 2) return;
    const samples = buf.byteLength >> 1;
    const i16 = new Int16Array(buf);
    const f32 = new Float32Array(samples);
    for (let i = 0; i < samples; i++) f32[i] = i16[i] / 32768;
    const ab = ctrlMicTestCtx.createBuffer(1, samples, 16000);
    ab.copyToChannel(f32, 0);
    const src = ctrlMicTestCtx.createBufferSource();
    src.buffer = ab;
    src.connect(ctrlMicTestCtx.destination);
    const now = ctrlMicTestCtx.currentTime;
    if (ctrlMicTestNext < now + 0.02) ctrlMicTestNext = now + 0.02;
    src.start(ctrlMicTestNext);
    ctrlMicTestNext += ab.duration;
}

function ctrlMicTestCleanup() {
    try { if (ctrlMicTestWS) ctrlMicTestWS.close(); } catch (_) {}
    ctrlMicTestWS = null;
    try { if (ctrlMicTestCtx) ctrlMicTestCtx.close(); } catch (_) {}
    ctrlMicTestCtx = null;
    ctrlMicTestNext = 0;
}

async function ctrlMicTestStop() {
    const wasOn = ctrlMicTestOn;
    ctrlMicTestOn = false;
    ctrlMicTestMarkLive(false);
    ctrlMicTestLevelsStop();
    ctrlMicTestCleanup();
    ctrlMicTestSetEnabled(ctrlAssumed);
    if (wasOn) {
        try { await fetch('/api/mods/Control/robot-mic-stop', { method: 'POST' }); } catch (_) {}
        ctrlMicTestSetStatus('Đã dừng test Ch' + ctrlMicTestCh + '.');
        setControlStatus('Đã dừng test micro.');
    }
}

function ctrlSetListenSwitch(on) {
    const sw = document.getElementById('ctrlListenSwitch');
    if (sw) sw.checked = !!on;
}

function ctrlListenPlayPCM(buf) {
    if (!ctrlListenCtx || !buf || buf.byteLength < 2) return;
    const samples = buf.byteLength >> 1;
    const i16 = new Int16Array(buf);
    const f32 = new Float32Array(samples);
    for (let i = 0; i < samples; i++) f32[i] = i16[i] / 32768;
    const ab = ctrlListenCtx.createBuffer(1, samples, 16000);
    ab.copyToChannel(f32, 0);
    const src = ctrlListenCtx.createBufferSource();
    src.buffer = ab;
    src.connect(ctrlListenCtx.destination);
    const now = ctrlListenCtx.currentTime;
    if (ctrlListenNext < now + 0.02) ctrlListenNext = now + 0.02;
    src.start(ctrlListenNext);
    ctrlListenNext += ab.duration;
}

async function ctrlListenStart() {
    if (!ctrlAssumed) {
        setControlStatus('Cần Chiếm quyền trước khi bật Nghe robot.');
        ctrlSetListenSwitch(false);
        return;
    }
    if (ctrlListenOn) return;
    if (ctrlMicTestOn) {
        await ctrlMicTestStop();
    }
    try {
        setControlStatus('Đang mở nghe mic robot…');
        ctrlListenCtx = new (window.AudioContext || window.webkitAudioContext)({ sampleRate: 16000 });
        if (ctrlListenCtx.state === 'suspended') await ctrlListenCtx.resume();
        ctrlListenNext = ctrlListenCtx.currentTime;
        const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
        const wsUrl = proto + '//' + location.host + '/api/mods/Control/robot-mic-stream';
        ctrlListenWS = new WebSocket(wsUrl);
        ctrlListenWS.binaryType = 'arraybuffer';
        await new Promise((resolve, reject) => {
            const t = setTimeout(() => reject(new Error('WebSocket timeout')), 8000);
            ctrlListenWS.onopen = () => { clearTimeout(t); resolve(); };
            ctrlListenWS.onerror = () => { clearTimeout(t); reject(new Error('WebSocket error')); };
        });
        ctrlListenWS.onclose = () => {
            if (ctrlListenOn) {
                ctrlListenOn = false;
                ctrlSetListenSwitch(false);
                setControlStatus('Nghe robot đã tắt (kết nối đóng).');
            }
            ctrlListenCleanup();
        };
        ctrlListenWS.onmessage = (ev) => {
            if (typeof ev.data === 'string') {
                if (ev.data.indexOf('"error"') >= 0) setControlStatus('Nghe robot lỗi: ' + ev.data);
                return;
            }
            ctrlListenPlayPCM(ev.data);
        };
        ctrlListenOn = true;
        ctrlSetListenSwitch(true);
        setControlStatus('Đang nghe mic robot — nói gần Vector sẽ phát ra loa máy bạn. Bật cả Micro để đàm thoại 2 chiều (nên dùng tai nghe để tránh hú).');
    } catch (e) {
        setControlStatus('Không mở được Nghe robot: ' + e.message);
        ctrlSetListenSwitch(false);
        await ctrlListenStop();
    }
}

function ctrlListenCleanup() {
    try { if (ctrlListenWS) ctrlListenWS.close(); } catch (_) {}
    ctrlListenWS = null;
    try { if (ctrlListenCtx) ctrlListenCtx.close(); } catch (_) {}
    ctrlListenCtx = null;
    ctrlListenNext = 0;
}

async function ctrlListenStop() {
    ctrlListenOn = false;
    ctrlSetListenSwitch(false);
    ctrlListenCleanup();
    try { await fetch('/api/mods/Control/robot-mic-stop', { method: 'POST' }); } catch (_) {}
}

/* ---- Live mic → robot speaker (ExternalAudio @ 8 kHz) ---- */
let ctrlMicOn = false;
let ctrlMicStream = null;
let ctrlMicCtx = null;
let ctrlMicProc = null;
let ctrlMicSource = null;
let ctrlMicWS = null;
let ctrlMicGain = null;

function ctrlMicToggle(on) {
    if (on) ctrlMicStart();
    else ctrlMicStop();
}

function ctrlSetMicSwitch(on) {
    const sw = document.getElementById('ctrlMicSwitch');
    if (sw) sw.checked = !!on;
}

async function ctrlMicStart() {
    if (!ctrlAssumed) {
        setControlStatus('Cần Chiếm quyền trước khi bật micro.');
        ctrlSetMicSwitch(false);
        return;
    }
    if (ctrlMicOn) return;

    // Chrome/Edge/Safari block getUserMedia on plain HTTP LAN pages.
    // Google Meet works because it is HTTPS. Use wired :8443 instead.
    const hasMedia = !!(navigator.mediaDevices && navigator.mediaDevices.getUserMedia);
    if (!window.isSecureContext || !hasMedia) {
        if (location.pathname.startsWith('/portal/')) {
            setControlStatus(
                'Trình duyệt chặn micro trên cổng hotspot HTTP. ' +
                'Các nút lái, camera, tay, đầu và loa vẫn dùng được; micro trình duyệt cần HTTPS sau khi robot đã vào WiFi nhà.'
            );
            ctrlSetMicSwitch(false);
            return;
        }
        const httpsURL = 'https://' + location.hostname + ':8443/' + (location.hash || '#control');
        setControlStatus(
            'Trình duyệt chặn micro trên HTTP (Không bảo mật). ' +
            'Mở trang HTTPS: <a href="' + httpsURL + '" style="color:#67e8f9">' + httpsURL + '</a> ' +
            '→ Advanced / Tiếp tục vào site → rồi bật Micro. Meet dùng HTTPS nên mic vẫn được.'
        );
        const el = document.getElementById('controlStatus');
        if (el) el.innerHTML = '<p>' +
            'Trình duyệt chặn micro trên <b>HTTP</b> (trang Không bảo mật). ' +
            'Hãy mở: <a href="' + httpsURL + '" style="color:#67e8f9;font-weight:600">' + httpsURL + '</a> ' +
            '(bấm Advanced → Proceed / Tiếp tục). Google Meet dùng HTTPS nên mic vẫn hoạt động.' +
            '</p>';
        ctrlSetMicSwitch(false);
        return;
    }
    try {
        setControlStatus('Đang xin quyền micro…');
        ctrlMicStream = await navigator.mediaDevices.getUserMedia({
            audio: {
                echoCancellation: true,
                noiseSuppression: true,
                autoGainControl: true,
                channelCount: 1
            },
            video: false
        });
        const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
        const wsUrl = proto + '//' + location.host + '/api/mods/Control/mic-stream';
        ctrlMicWS = new WebSocket(wsUrl);
        ctrlMicWS.binaryType = 'arraybuffer';

        await new Promise((resolve, reject) => {
            const t = setTimeout(() => reject(new Error('WebSocket timeout')), 8000);
            ctrlMicWS.onopen = () => { clearTimeout(t); resolve(); };
            ctrlMicWS.onerror = () => { clearTimeout(t); reject(new Error('WebSocket error')); };
        });

        ctrlMicWS.onclose = () => {
            if (ctrlMicOn) {
                ctrlMicOn = false;
                ctrlSetMicSwitch(false);
                setControlStatus('Micro đã tắt (kết nối đóng).');
            }
            ctrlMicCleanupAudio();
        };
        ctrlMicWS.onmessage = (ev) => {
            if (typeof ev.data === 'string' && ev.data.indexOf('"error"') >= 0) {
                setControlStatus('Micro lỗi: ' + ev.data);
            }
        };

        ctrlMicCtx = new (window.AudioContext || window.webkitAudioContext)();
        if (ctrlMicCtx.state === 'suspended') await ctrlMicCtx.resume();
        ctrlMicSource = ctrlMicCtx.createMediaStreamSource(ctrlMicStream);
        // ScriptProcessor: widely supported on phone browsers for PCM tap.
        const bufferSize = 4096;
        ctrlMicProc = ctrlMicCtx.createScriptProcessor(bufferSize, 1, 1);
        ctrlMicGain = ctrlMicCtx.createGain();
        ctrlMicGain.gain.value = 0; // mute local monitor — only robot speaks
        const inRate = ctrlMicCtx.sampleRate;
        const outRate = 8000;
        // Laptop/phone mics are often quiet after echoCancellation — boost before send.
        const MIC_GAIN = 2.4;
        let frac = 0;
        ctrlMicProc.onaudioprocess = (e) => {
            if (!ctrlMicOn || !ctrlMicWS || ctrlMicWS.readyState !== 1) return;
            const input = e.inputBuffer.getChannelData(0);
            const ratio = inRate / outRate;
            const outLen = Math.floor((input.length - frac) / ratio);
            if (outLen <= 0) return;
            const pcm = new Int16Array(outLen);
            let i = frac;
            for (let o = 0; o < outLen; o++) {
                const i0 = Math.floor(i);
                const i1 = Math.min(i0 + 1, input.length - 1);
                const f = i - i0;
                let s = (input[i0] * (1 - f) + input[i1] * f) * MIC_GAIN;
                if (s > 1) s = 1;
                if (s < -1) s = -1;
                pcm[o] = (s * 0x7fff) | 0;
                i += ratio;
            }
            frac = i - input.length;
            if (frac < 0) frac = 0;
            try {
                ctrlMicWS.send(pcm.buffer);
            } catch (_) {}
        };
        ctrlMicSource.connect(ctrlMicProc);
        ctrlMicProc.connect(ctrlMicGain);
        ctrlMicGain.connect(ctrlMicCtx.destination);

        ctrlMicOn = true;
        ctrlSetMicSwitch(true);
        setControlStatus('Micro BẬT — nói vào máy, robot phát loa. (Mic ON)');
    } catch (e) {
        setControlStatus('Không bật được micro: ' + (e && e.message ? e.message : e));
        await ctrlMicStop();
    }
}

function ctrlMicCleanupAudio() {
    try {
        if (ctrlMicProc) {
            ctrlMicProc.onaudioprocess = null;
            ctrlMicProc.disconnect();
        }
    } catch (_) {}
    try { if (ctrlMicSource) ctrlMicSource.disconnect(); } catch (_) {}
    try { if (ctrlMicGain) ctrlMicGain.disconnect(); } catch (_) {}
    try { if (ctrlMicCtx) ctrlMicCtx.close(); } catch (_) {}
    try {
        if (ctrlMicStream) {
            ctrlMicStream.getTracks().forEach((t) => t.stop());
        }
    } catch (_) {}
    ctrlMicProc = null;
    ctrlMicSource = null;
    ctrlMicGain = null;
    ctrlMicCtx = null;
    ctrlMicStream = null;
}

async function ctrlMicStop() {
    const wasOn = ctrlMicOn;
    ctrlMicOn = false;
    ctrlSetMicSwitch(false);
    try {
        if (ctrlMicWS) {
            try { ctrlMicWS.close(); } catch (_) {}
            ctrlMicWS = null;
        }
    } catch (_) {}
    ctrlMicCleanupAudio();
    try {
        await fetch('/api/mods/Control/mic-stop', { method: 'POST' });
    } catch (_) {}
    if (wasOn) setControlStatus('Micro TẮT. (Mic OFF)');
}

async function ctrlSayText() {
    const inp = document.getElementById('ctrlSayText');
    const text = (inp && inp.value || '').trim();
    if (!text) {
        setControlStatus('Nhập nội dung trước. (Enter text first.)');
        return;
    }
    if (!ctrlAssumed) {
        setControlStatus('Cần Chiếm quyền trước. (Assume control first.)');
        return;
    }
    try {
        setControlStatus('Đang gửi Say Text... (Saying...)');
        const res = await fetch('/api/mods/Control/say_text?text=' + encodeURIComponent(text), { method: 'POST' });
        const j = await res.json().catch(() => ({}));
        if (!res.ok) {
            setControlStatus(`${j.status || 'error'}: ${j.message || res.status}`);
            return;
        }
        setControlStatus('Đã gửi Say Text. (Sent.)');
    } catch (e) {
        setControlStatus(`Lỗi mạng: ${e.message}`);
    }
}

let ctrlProcessedAudioBlob = null;

document.addEventListener('DOMContentLoaded', () => {
    const fileInput = document.getElementById('ctrlAudioFile');
    if (!fileInput) return;
    const nameEl = document.getElementById('ctrlAudioFileName');
    const noFileLabel = () => (typeof t === 'function' ? t('ctrl.no_file', 'Chưa chọn file') : 'Chưa chọn file');
    fileInput.addEventListener('change', async () => {
        ctrlProcessedAudioBlob = null;
        const sendBtn = document.getElementById('ctrlAudioSendBtn');
        if (sendBtn) sendBtn.hidden = true;
        if (!fileInput.files.length) {
            if (nameEl) nameEl.textContent = noFileLabel();
            return;
        }
        const file = fileInput.files[0];
        if (nameEl) nameEl.textContent = file.name;
        try {
            setControlStatus('Đang xử lý WAV… (Processing WAV…)');
            const arrayBuffer = await file.arrayBuffer();
            const audioContext = new (window.AudioContext || window.webkitAudioContext)();
            const audioBuffer = await audioContext.decodeAudioData(arrayBuffer);
            let mono = audioBuffer;
            if (audioBuffer.numberOfChannels > 1) {
                mono = audioContext.createBuffer(1, audioBuffer.length, audioBuffer.sampleRate);
                const out = mono.getChannelData(0);
                const c0 = audioBuffer.getChannelData(0);
                const c1 = audioBuffer.getChannelData(1);
                for (let i = 0; i < audioBuffer.length; i++) out[i] = 0.5 * (c0[i] + c1[i]);
            }
            const newSampleRate = 8000;
            const newLength = Math.round(mono.length * newSampleRate / mono.sampleRate);
            const resampled = audioContext.createBuffer(1, newLength, newSampleRate);
            const oldData = mono.getChannelData(0);
            const newData = resampled.getChannelData(0);
            for (let i = 0; i < newLength; i++) {
                const oldIndex = i * mono.sampleRate / newSampleRate;
                const i0 = Math.floor(oldIndex);
                const i1 = Math.min(i0 + 1, oldData.length - 1);
                const f = oldIndex - i0;
                newData[i] = oldData[i0] * (1 - f) + oldData[i1] * f;
            }
            ctrlProcessedAudioBlob = ctrlBufferToWave(resampled);
            const prev = document.getElementById('ctrlAudioPreview');
            if (prev) {
                prev.src = URL.createObjectURL(ctrlProcessedAudioBlob);
            }
            if (sendBtn) sendBtn.hidden = false;
            setControlStatus('WAV sẵn sàng — bấm Gửi file. (Ready — Send Audio.)');
        } catch (e) {
            setControlStatus(`Lỗi xử lý audio: ${e.message}`);
        }
    });
});

function ctrlBufferToWave(abuffer) {
    const numOfChannels = 1;
    const length = abuffer.length * numOfChannels * 2 + 44;
    const buffer = new ArrayBuffer(length);
    const view = new DataView(buffer);
    let offset = 0;
    const setStr = (o, s) => { for (let i = 0; i < s.length; i++) view.setUint8(o + i, s.charCodeAt(i)); };
    setStr(offset, 'RIFF'); offset += 4;
    view.setUint32(offset, length - 8, true); offset += 4;
    setStr(offset, 'WAVE'); offset += 4;
    setStr(offset, 'fmt '); offset += 4;
    view.setUint32(offset, 16, true); offset += 4;
    view.setUint16(offset, 1, true); offset += 2;
    view.setUint16(offset, numOfChannels, true); offset += 2;
    view.setUint32(offset, 8000, true); offset += 4;
    view.setUint32(offset, 8000 * numOfChannels * 2, true); offset += 4;
    view.setUint16(offset, numOfChannels * 2, true); offset += 2;
    view.setUint16(offset, 16, true); offset += 2;
    setStr(offset, 'data'); offset += 4;
    view.setUint32(offset, length - offset - 4, true); offset += 4;
    const channelData = abuffer.getChannelData(0);
    for (let i = 0; i < channelData.length; i++) {
        view.setInt16(offset, channelData[i] * 0x7FFF, true);
        offset += 2;
    }
    return new Blob([buffer], { type: 'audio/wav' });
}

async function ctrlSendAudio() {
    if (!ctrlAssumed) {
        setControlStatus('Cần Chiếm quyền trước. (Assume control first.)');
        return;
    }
    if (!ctrlProcessedAudioBlob) {
        setControlStatus('Chưa có file đã xử lý. (No processed audio.)');
        return;
    }
    try {
        setControlStatus('Đang gửi audio… (Uploading…)');
        const fd = new FormData();
        fd.append('sound', ctrlProcessedAudioBlob, 'processed.wav');
        const res = await fetch('/api/mods/Control/play_sound', { method: 'POST', body: fd });
        const j = await res.json().catch(() => ({}));
        if (!res.ok) {
            setControlStatus(`${j.status || 'error'}: ${j.message || res.status}`);
            return;
        }
        setControlStatus('Đã phát audio trên robot. (Playing on robot.)');
    } catch (e) {
        setControlStatus(`Lỗi gửi audio: ${e.message}`);
    }
}

let ctrlRemotePoll = null;

function ctrlRemotePanels() {
    return Array.from(document.querySelectorAll('[data-remote-panel]'));
}

function ctrlRemoteSetButtons(on) {
    ctrlRemotePanels().forEach((panel) => {
        const onBtn = panel.querySelector('[data-remote-on]');
        const offBtn = panel.querySelector('[data-remote-off]');
        if (onBtn) onBtn.classList.toggle('is-active', !!on);
        if (offBtn) offBtn.classList.toggle('is-active', !on);
        panel.classList.toggle('is-on', !!on);
    });
}

function ctrlRemoteSetUI(st) {
    const panels = ctrlRemotePanels();
    if (!panels.length) return;

    const busy = !!(st && (st.phase === 'downloading' || st.phase === 'starting'));
    const on = !!(st && (st.enabled || busy || st.phase === 'ready') && st.phase !== 'error' && st.phase !== 'idle');
    ctrlRemoteSetButtons(on);

    let msg = '';
    let ready = false;
    let err = false;
    if (!st || st.phase === 'idle') {
        msg = '';
    } else if (st.phase === 'downloading') {
        msg = st.error || 'Đang tải tunnel…';
    } else if (st.phase === 'starting') {
        msg = 'Đang tạo link công khai…';
    } else if (st.phase === 'ready') {
        msg = 'Đang bật — link không tự hết hạn (tắt bằng nút Tắt).';
        ready = true;
    } else if (st.phase === 'error') {
        msg = st.error || 'Lỗi';
        err = true;
        ctrlRemoteSetButtons(false);
    }

    panels.forEach((panel) => {
        const box = panel.querySelector('[data-remote-box]');
        const url = panel.querySelector('[data-remote-url]');
        const status = panel.querySelector('[data-remote-status]');
        if (!box || !url || !status) return;

        box.hidden = !on && !err;
        if (st && st.url) {
            url.value = st.url;
            box.hidden = false;
        } else if (!on) {
            url.value = '';
        }
        if (err) box.hidden = false;

        status.classList.remove('is-ready', 'is-error');
        if (ready) status.classList.add('is-ready');
        if (err) status.classList.add('is-error');
        status.textContent = msg;
    });
}

async function ctrlRemoteRefresh() {
    try {
        const res = await fetch('/api/mods/Control/remote-status');
        const st = await res.json();
        ctrlRemoteSetUI(st);
        if (st.phase === 'ready' || st.phase === 'error' || st.phase === 'idle') {
            if (ctrlRemotePoll) {
                clearInterval(ctrlRemotePoll);
                ctrlRemotePoll = null;
            }
        }
        return st;
    } catch (e) {
        console.log('remote-status', e);
        return null;
    }
}

function ctrlRemoteStartPoll() {
    if (ctrlRemotePoll) clearInterval(ctrlRemotePoll);
    ctrlRemotePoll = setInterval(ctrlRemoteRefresh, 1500);
}

async function ctrlRemoteToggle(on) {
    try {
        if (on) {
            ctrlRemoteSetButtons(true);
            ctrlRemotePanels().forEach((panel) => {
                const box = panel.querySelector('[data-remote-box]');
                const status = panel.querySelector('[data-remote-status]');
                if (box) box.hidden = false;
                if (status) {
                    status.classList.remove('is-ready', 'is-error');
                    status.textContent = 'Đang bật…';
                }
            });
            const res = await fetch('/api/mods/Control/remote-enable', { method: 'POST' });
            const st = await res.json();
            ctrlRemoteSetUI(st);
            if (st.phase === 'downloading' || st.phase === 'starting') {
                ctrlRemoteStartPoll();
            }
        } else {
            const res = await fetch('/api/mods/Control/remote-disable', { method: 'POST' });
            const st = await res.json();
            ctrlRemoteSetUI(st);
            if (ctrlRemotePoll) {
                clearInterval(ctrlRemotePoll);
                ctrlRemotePoll = null;
            }
        }
    } catch (e) {
        ctrlRemotePanels().forEach((panel) => {
            const status = panel.querySelector('[data-remote-status]');
            if (status) {
                status.classList.add('is-error');
                status.textContent = 'Lỗi mạng: ' + e.message;
            }
        });
        ctrlRemoteSetButtons(false);
    }
}

async function ctrlRemoteCopy() {
    const url = document.querySelector('[data-remote-url]');
    const val = url && url.value;
    if (!val) {
        // Prefer a filled input if another panel already has the URL.
        const filled = Array.from(document.querySelectorAll('[data-remote-url]')).find((el) => el.value);
        if (!filled || !filled.value) return;
        try {
            await navigator.clipboard.writeText(filled.value);
        } catch (_) {
            filled.select();
            document.execCommand('copy');
        }
        setControlStatus('Đã copy link. (Link copied.)');
        return;
    }
    try {
        await navigator.clipboard.writeText(val);
        setControlStatus('Đã copy link. (Link copied.)');
    } catch (_) {
        url.select();
        document.execCommand('copy');
        setControlStatus('Đã copy link. (Link copied.)');
    }
}

document.addEventListener('DOMContentLoaded', () => {
    ctrlRemoteRefresh();
    ctrlJoyInit();
    let mode = 'pad';
    try { mode = localStorage.getItem('wireos_ctrl_drive_mode') || 'pad'; } catch (_) {}
    ctrlSetDriveMode(mode);
});
