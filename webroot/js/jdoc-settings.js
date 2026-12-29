function setJdocStatus(status) {
    const el = document.getElementById('jdocStatus');
    el.innerHTML = `<p>${status}</p>`;
}

async function setLocation() {
    const v = document.getElementById('location').value;
    setJdocStatus("Đang lưu vị trí dự báo thời tiết...")
    try {
        const res = await fetch(`/api/mods/JdocSettings/setLocation?location=${v}`);
        if (!res.ok) {
            const e = await res.json();
            setJdocStatus(`${e.status}: ${e.message}`);
        } else {
            getLocation()
            setJdocStatus('Đã lưu vị trí dự báo thời tiết.');
        }
    } catch (e) {
        setJdocStatus(`Lỗi mạng (network error): ${e.message}`);
    }
}

function setTimeZoneStatus(text) {
    const el = document.getElementById('timeZoneStatus');
    if (!el) return;
    el.style.display = text ? 'block' : 'none';
    el.textContent = text || '';
}

async function setTimezone() {
    const v = document.getElementById('timezone').value;
    setTimeZoneStatus('Đang lưu múi giờ...');
    try {
        const res = await fetch(`/api/mods/JdocSettings/setTimezone?timezone=${encodeURIComponent(v)}`);
        if (!res.ok) {
            const e = await res.json();
            setTimeZoneStatus(`${e.status}: ${e.message}`);
        } else {
            await getTimezone();
            setTimeZoneStatus(v === 'Asia/Bangkok'
                ? 'Đã lưu múi giờ Asia/Bangkok.'
                : 'Đã lưu múi giờ ' + v + '.');
        }
    } catch (e) {
        setTimeZoneStatus(`Lỗi mạng (network error): ${e.message}`);
    }
}

function selectedTempUnit() {
    const checked = document.querySelector('input[name="tUnits"]:checked');
    return checked ? checked.value : 'c';
}

function setWeatherTempStatus(text) {
    const el = document.getElementById('weatherTempStatus');
    if (!el) return;
    el.style.display = text ? 'block' : 'none';
    el.textContent = text || '';
}

async function setTempUnits() {
    const v = selectedTempUnit();
    setWeatherTempStatus('Đang lưu đơn vị nhiệt độ thời tiết...');
    try {
        const res = await fetch(`/api/mods/JdocSettings/setFahrenheit?t=${v}`);
        if (!res.ok) {
            const e = await res.json();
            setWeatherTempStatus(`${e.status}: ${e.message}`);
        } else {
            await getTempUnits();
            setWeatherTempStatus(v === 'f'
                ? 'Đã lưu. Nhiệt độ thời tiết sẽ hiện theo °F.'
                : 'Đã lưu. Nhiệt độ thời tiết sẽ hiện theo °C.');
        }
    } catch (e) {
        setWeatherTempStatus(`Lỗi mạng (network error): ${e.message}`);
    }
}

async function getLocation() {
    try {
        const res = await fetch(`/api/mods/JdocSettings/getLocation`);
        if (!res.ok) {
            const e = await res.json();
            console.log(`${e.status}: ${e.message}`);
        } else {
            const e = await res.text();
            document.getElementById('location').value = e;
        }
    } catch (e) {
        console.log(`network error: ${e.message}`);
    }
}

async function getTimezone() {
    try {
        const res = await fetch(`/api/mods/JdocSettings/getTimezone`);
        if (!res.ok) {
            const e = await res.json();
            console.log(`${e.status}: ${e.message}`);
        } else {
            const e = (await res.text()).trim();
            const sel = document.getElementById('timezone');
            if (!sel) return;
            if (e && ![...sel.options].some((opt) => opt.value === e)) {
                const opt = document.createElement('option');
                opt.value = e;
                opt.textContent = e;
                sel.appendChild(opt);
            }
            if (e) sel.value = e;
        }
    } catch (e) {
        console.log(`network error: ${e.message}`);
    }
}

async function getTempUnits() {
    try {
        const res = await fetch(`/api/mods/JdocSettings/getFahrenheit`);
        if (!res.ok) {
            const e = await res.json();
            console.log(`${e.status}: ${e.message}`);
        } else {
            const e = (await res.text()).trim();
            document.querySelectorAll('input[name="tUnits"]').forEach((el) => {
                el.checked = el.value === e;
            });
        }
    } catch (e) {
        console.log(`network error: ${e.message}`);
    }
}

async function getMasterVolume() {
    try {
        const res = await fetch(`/api/mods/JdocSettings/getVolume`);
        if (!res.ok) return;
        const v = (await res.text()).trim();
        document.querySelectorAll('input[name="vol"]').forEach((el) => {
            el.checked = el.value === v;
        });
    } catch (e) {
        console.log(`volume get: ${e.message}`);
    }
}

async function setMasterVolumeVal(level) {
    setJdocStatus('Đang đặt âm lượng... (Setting volume...)');
    try {
        const res = await fetch(`/api/mods/JdocSettings/setVolume?level=${level}`);
        if (!res.ok) {
            const e = await res.json();
            setJdocStatus(`${e.status}: ${e.message}`);
        } else {
            setJdocStatus('Đã cập nhật âm lượng. (Volume updated.)');
            getMasterVolume();
        }
    } catch (e) {
        setJdocStatus(`Lỗi mạng (network error): ${e.message}`);
    }
}

function eyeStyleStatus(msg) {
    const el = document.getElementById('eyeStyleStatus');
    if (!el) return;
    el.style.display = msg ? 'block' : 'none';
    el.textContent = msg || '';
}

function eyeStyleText(key, fallback) {
    return (typeof t === 'function') ? t(key, fallback) : fallback;
}

function wallyFreeplayStatus(msg) {
    const el = document.getElementById('wallyFreeplayStatus');
    if (!el) return;
    el.style.display = msg ? 'block' : 'none';
    el.textContent = msg || '';
}

function wallyFreeplayText(key, fallback) {
    return (typeof t === 'function') ? t(key, fallback) : fallback;
}

async function loadWallyFreeplay() {
    try {
        const res = await fetch('/api/mods/JdocSettings/getWallyFreeplay', { cache: 'no-store' });
        if (!res.ok) throw new Error('HTTP ' + res.status);
        const on = !!(await res.json()).enabled;
        document.querySelectorAll('input[name="wallyFreeplayMode"]').forEach((el) => {
            el.checked = (el.value === 'on') === on;
        });
        wallyFreeplayStatus(on
            ? wallyFreeplayText('wallyidle.st_on', 'Đang bật hành vi lúc rảnh.')
            : wallyFreeplayText('wallyidle.st_off', 'Đang tắt. Free play giữ như cũ.'));
    } catch (e) {
        wallyFreeplayStatus(wallyFreeplayText('wallyidle.err', 'Lỗi đọc công tắc:') + ' ' + (e.message || e));
    }
}

async function setWallyFreeplay(on) {
    wallyFreeplayStatus(wallyFreeplayText('wallyidle.saving', 'Đang lưu…'));
    try {
        const res = await fetch('/api/mods/JdocSettings/setWallyFreeplay?' + new URLSearchParams({ enabled: on ? '1' : '0' }).toString());
        if (!res.ok) {
            const e = await res.json().catch(() => ({}));
            throw new Error(e.message || ('HTTP ' + res.status));
        }
        await loadWallyFreeplay();
    } catch (e) {
        wallyFreeplayStatus(wallyFreeplayText('wallyidle.err_save', 'Lỗi lưu công tắc:') + ' ' + (e.message || e));
        await loadWallyFreeplay();
    }
}

async function loadEyeStyle() {
    try {
        const res = await fetch('/api/mods/JdocSettings/getEyeStyle', { cache: 'no-store' });
        if (!res.ok) throw new Error('HTTP ' + res.status);
        const style = (await res.json()).style === 'wally' ? 'wally' : 'wireos';
        document.querySelectorAll('input[name="eyeStyle"]').forEach((el) => {
            el.checked = el.value === style;
        });
        eyeStyleStatus(style === 'wally'
            ? eyeStyleText('eyes.style_on_wally', 'Đang dùng mắt kiểu WallyOS.')
            : eyeStyleText('eyes.style_on_wireos', 'Đang dùng mắt WireOS hiện tại.'));
    } catch (e) {
        eyeStyleStatus(eyeStyleText('eyes.style_err', 'Lỗi đọc kiểu mắt:') + ' ' + (e.message || e));
    }
}

async function setEyeStyle(style) {
    eyeStyleStatus(eyeStyleText('eyes.style_saving', 'Đang đổi kiểu mắt…'));
    try {
        const res = await fetch('/api/mods/JdocSettings/setEyeStyle?' + new URLSearchParams({ style }).toString());
        if (!res.ok) {
            const e = await res.json().catch(() => ({}));
            throw new Error(e.message || ('HTTP ' + res.status));
        }
        await loadEyeStyle();
    } catch (e) {
        eyeStyleStatus(eyeStyleText('eyes.style_err_save', 'Lỗi đổi kiểu mắt:') + ' ' + (e.message || e));
        await loadEyeStyle();
    }
}

async function getEyePreset() {
    try {
        const res = await fetch(`/api/mods/JdocSettings/getEyeColor`);
        if (!res.ok) return;
        const j = await res.json();
        if (j.iscustom) {
            document.querySelectorAll('input[name="eye"]').forEach((el) => { el.checked = false; });
            const hue = typeof j.hue === 'number' ? j.hue : 0.5;
            const sat = typeof j.saturation === 'number' ? j.saturation : 1;
            const hueEl = document.getElementById('eyeHue');
            const satEl = document.getElementById('eyeSat');
            if (hueEl) hueEl.value = String(hue);
            if (satEl) satEl.value = String(sat);
            syncEyeCustomUIFromSliders();
        } else if (typeof j.preset === 'number') {
            document.querySelectorAll('input[name="eye"]').forEach((el) => {
                el.checked = el.value === String(j.preset);
            });
        }
    } catch (e) {
        console.log(`eye get: ${e.message}`);
    }
}

async function setEyePresetVal(preset) {
    setJdocStatus('Đang đổi màu mắt... (Setting eye color...)');
    try {
        const res = await fetch(`/api/mods/JdocSettings/setEyeColor?preset=${preset}`);
        if (!res.ok) {
            const e = await res.json();
            setJdocStatus(`${e.status}: ${e.message}`);
        } else {
            setJdocStatus('Đã đổi màu mắt. (Eye color updated.)');
            getEyePreset();
        }
    } catch (e) {
        setJdocStatus(`Lỗi mạng (network error): ${e.message}`);
    }
}

function hsvToHex(h, s, v) {
    // h,s,v in 0..1
    const i = Math.floor(h * 6);
    const f = h * 6 - i;
    const p = v * (1 - s);
    const q = v * (1 - f * s);
    const t = v * (1 - (1 - f) * s);
    let r, g, b;
    switch (i % 6) {
        case 0: r = v; g = t; b = p; break;
        case 1: r = q; g = v; b = p; break;
        case 2: r = p; g = v; b = t; break;
        case 3: r = p; g = q; b = v; break;
        case 4: r = t; g = p; b = v; break;
        default: r = v; g = p; b = q;
    }
    const to = (x) => Math.round(x * 255).toString(16).padStart(2, '0');
    return `#${to(r)}${to(g)}${to(b)}`;
}

function hexToHsv(hex) {
    const m = /^#?([a-f\d]{2})([a-f\d]{2})([a-f\d]{2})$/i.exec(hex);
    if (!m) return { h: 0.5, s: 1, v: 1 };
    const r = parseInt(m[1], 16) / 255;
    const g = parseInt(m[2], 16) / 255;
    const b = parseInt(m[3], 16) / 255;
    const max = Math.max(r, g, b);
    const min = Math.min(r, g, b);
    const d = max - min;
    let h = 0;
    if (d !== 0) {
        switch (max) {
            case r: h = ((g - b) / d + (g < b ? 6 : 0)) / 6; break;
            case g: h = ((b - r) / d + 2) / 6; break;
            default: h = ((r - g) / d + 4) / 6; break;
        }
    }
    const s = max === 0 ? 0 : d / max;
    return { h, s, v: max };
}

function syncEyeCustomUIFromSliders() {
    const hue = parseFloat(document.getElementById('eyeHue').value);
    const sat = parseFloat(document.getElementById('eyeSat').value);
    document.getElementById('eyeHueVal').textContent = hue.toFixed(2);
    document.getElementById('eyeSatVal').textContent = sat.toFixed(2);
    const hex = hsvToHex(hue, sat, 1);
    const picker = document.getElementById('eyeColorPicker');
    const swatch = document.getElementById('eyeCustomSwatch');
    if (picker) picker.value = hex;
    if (swatch) swatch.style.background = hex;
}

function onEyeSliderInput() {
    syncEyeCustomUIFromSliders();
}

function onEyePickerInput() {
    const hex = document.getElementById('eyeColorPicker').value;
    const { h, s } = hexToHsv(hex);
    document.getElementById('eyeHue').value = String(h);
    document.getElementById('eyeSat').value = String(Math.max(s, 0.15)); // keep some sat for eyes
    syncEyeCustomUIFromSliders();
}

async function applyCustomEyeColor() {
    const hue = parseFloat(document.getElementById('eyeHue').value);
    const sat = parseFloat(document.getElementById('eyeSat').value);
    setJdocStatus('Đang áp màu tùy chỉnh... (Applying custom eye color...)');
    try {
        const qs = new URLSearchParams({
            hue: String(hue),
            saturation: String(sat),
        });
        const res = await fetch(`/api/mods/JdocSettings/setCustomEyeColor?${qs.toString()}`);
        if (!res.ok) {
            const e = await res.json();
            setJdocStatus(`${e.status}: ${e.message}`);
        } else {
            document.querySelectorAll('input[name="eye"]').forEach((el) => { el.checked = false; });
            setJdocStatus('Đã áp màu tùy chỉnh. (Custom eye color applied.)');
            getEyePreset();
        }
    } catch (e) {
        setJdocStatus(`Lỗi mạng (network error): ${e.message}`);
    }
}

function botBackLabel() {
    if (window.WireOSI18n && typeof window.WireOSI18n.t === 'function') {
        return window.WireOSI18n.t('bot.back', '← Quay lại');
    }
    return '← Quay lại';
}

function ensureBotBackButtons() {
    document.querySelectorAll('#botsettings .bot-section').forEach((sec) => {
        if (sec.querySelector('.bot-back-btn')) return;
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'bot-back-btn';
        btn.setAttribute('data-i18n', 'bot.back');
        btn.textContent = botBackLabel();
        btn.addEventListener('click', () => showBotSettingsHome());
        sec.insertBefore(btn, sec.firstChild);
    });
}

function showBotSettingsHome() {
    ensureBotBackButtons();
    const home = document.getElementById('botsettings-home');
    if (home) home.style.display = '';
    document.querySelectorAll('#botsettings .bot-section').forEach((el) => {
        el.style.display = 'none';
    });
    document.querySelectorAll('.bot-nav-item').forEach((el) => el.classList.remove('active'));
    if (typeof stimStop === 'function') stimStop();
    // Leaving bot settings must release the shared camera used by the follow view.
    if (typeof followViewStop === 'function') followViewStop();
    if (typeof bluetoothSpeakerLeave === 'function') bluetoothSpeakerLeave();
    const root = document.getElementById('botsettings');
    if (root) root.classList.remove('botsettings-drill');
}

function showBotSection(id) {
    // Legacy: silence nudge + removed fixed~6s mic tile → mic-open behavior.
    if (id === 'bot-silence' || id === 'bot-listen') id = 'bot-conv';
    if (id === 'bot-temp') id = 'bot-location';
    if (id === 'bot-timezone') id = 'bot-clock';
    if (id === 'bot-ttsplays') {
        showBotSettingsHome();
        return;
    }
    if (id === 'bot-wifi-setup' || id === 'bot-dns' || id === 'bot-remote') id = 'bot-network';

    // Gate engine-specific tiles → popup with jump to Engine đánh thức
    if ((id === 'bot-sens' || id === 'bot-cww') && typeof isWakeThf === 'function' && isWakeThf()) {
        if (typeof openWakeEngineGate === 'function') {
            openWakeEngineGate(id === 'bot-cww' ? 'cww' : 'sens');
        }
        return;
    }
    if (id === 'bot-locale' && typeof isWakeThf === 'function' && !isWakeThf()) {
        if (typeof openWakeEngineGate === 'function') {
            openWakeEngineGate('locale');
        }
        return;
    }

    ensureBotBackButtons();
    const home = document.getElementById('botsettings-home');
    if (home) home.style.display = 'none';
    document.querySelectorAll('#botsettings .bot-section').forEach((el) => {
        el.style.display = 'none';
    });
    document.querySelectorAll('.bot-nav-item').forEach((el) => el.classList.remove('active'));
    const sec = document.getElementById(id);
    if (sec) sec.style.display = 'block';
    const root = document.getElementById('botsettings');
    if (root) root.classList.add('botsettings-drill');
    // Keep matching nav state for deep-links; list is hidden while drilled in.
    document.querySelectorAll('.bot-nav-item').forEach((btn) => {
        if (btn.getAttribute('onclick') && btn.getAttribute('onclick').includes("'" + id + "'")) {
            btn.classList.add('active');
        }
    });
    try {
        sec && sec.scrollIntoView({ block: 'start', behavior: 'smooth' });
    } catch (_) {}
    if (id === 'bot-faces') facesRefresh();
    if (id === 'bot-photos' && typeof photosRefresh === 'function') photosRefresh();
    if (id === 'bot-volume') {
        getMasterVolume();
        if (typeof xzLoadGain === 'function') xzLoadGain();
    }
    if (id === 'bot-eyes') {
        getEyePreset();
        loadEyeStyle();
    }
    if (id === 'bot-wake' && typeof loadWakeEngine === 'function') loadWakeEngine();
    if (id === 'bot-sens' && typeof setSensitivity === 'function') setSensitivity();
    if (id === 'bot-locale' && typeof loadWakeLocale === 'function') loadWakeLocale();
    if (id === 'bot-stim' && typeof stimStart === 'function') stimStart();
    else if (typeof stimStop === 'function') stimStop();
    if (id === 'bot-stats' && typeof statsRefresh === 'function') statsRefresh();
    if (id === 'bot-network' || id === 'bot-wifi-setup') {
        if (typeof loadWifiSetupMode === 'function') loadWifiSetupMode();
    }
    if (id === 'bot-network' || id === 'bot-remote') {
        if (typeof ctrlRemoteRefresh === 'function') ctrlRemoteRefresh();
    }
    if (id === 'bot-alexa' && typeof alexaRefresh === 'function') alexaRefresh();
    if (id === 'bot-conv') {
        if (typeof loadConversationMode === 'function') loadConversationMode();
        if (typeof loadSilencePrompt === 'function') loadSilencePrompt();
    }
    if (id === 'bot-location') {
        if (typeof getLocation === 'function') getLocation();
        if (typeof getTempUnits === 'function') getTempUnits();
        if (typeof loadWeatherSettings === 'function') loadWeatherSettings();
    }
    if (id === 'bot-facegreet' && typeof loadFaceGreet === 'function') loadFaceGreet();
    if (id !== 'bot-follow' && typeof followViewStop === 'function') followViewStop();
    if (id === 'bot-follow' && typeof loadFollowPerson === 'function') loadFollowPerson();
    if (id === 'bot-wallyidle') loadWallyFreeplay();
    if (id === 'bot-selfctrl' && typeof loadSelfControlResume === 'function') loadSelfControlResume();
    if ((id === 'bot-dns' || id === 'bot-network') && typeof loadDnsSettings === 'function') loadDnsSettings();
    if (id === 'bot-clock') {
        if (typeof loadClockSettings === 'function') loadClockSettings();
        else if (typeof getTimezone === 'function') getTimezone();
    }
    if (id === 'bot-music' && typeof loadMusicSettings === 'function') loadMusicSettings();
    if (id !== 'bot-btspeaker' && typeof bluetoothSpeakerLeave === 'function') bluetoothSpeakerLeave();
    if (id === 'bot-btspeaker' && typeof loadBluetoothSpeaker === 'function') loadBluetoothSpeaker();
    if (id === 'bot-perf' && typeof GetCurrent === 'function') {
        GetCurrent('FreqChange').then((data) => {
            document.getElementsByName('frequency').forEach((rb) => {
                if (rb.value == data) rb.checked = true;
            });
        }).catch(() => {});
    }
}

// Init: list home visible; back buttons ready for drill-in.
if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', ensureBotBackButtons);
} else {
    ensureBotBackButtons();
}

// Back-compat no-ops if old callers exist
async function setMasterVolume() {
    const checked = document.querySelector('input[name="vol"]:checked');
    if (checked) setMasterVolumeVal(checked.value);
}
async function setEyePreset() {
    const checked = document.querySelector('input[name="eye"]:checked');
    if (checked) setEyePresetVal(checked.value);
}