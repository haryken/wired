function timeStatus(text) {
    const el = document.getElementById('timeSettingsStatus');
    if (!el) return;
    el.style.display = text ? 'block' : 'none';
    el.textContent = text || '';
}

function clockSelfControlOn() {
    const on = document.querySelector('input[name="clockSelfControlMode"][value="on"]');
    return !!(on && on.checked);
}

function syncClockDetails() {
    const details = document.getElementById('timeDetails');
    if (!details) return;
    const show = clockSelfControlOn();
    details.hidden = !show;
    details.style.display = show ? '' : 'none';
}

function setClockSelfControlMode(enabled) {
    document.querySelectorAll('input[name="clockSelfControlMode"]').forEach((el) => {
        el.checked = enabled ? el.value === 'on' : el.value === 'off';
    });
    syncClockDetails();
}

async function onClockSelfControlToggle() {
    syncClockDetails();
    await saveClockSettings(clockSelfControlOn()
        ? 'Đã bật hỏi giờ.'
        : 'Đã tắt hỏi giờ.');
    if (clockSelfControlOn() && typeof getTimezone === 'function') {
        await getTimezone();
    }
}

async function loadClockSettings() {
    try {
        const res = await fetch('/api/mods/Xiaozhi/clock_settings');
        if (!res.ok) return;
        const data = await res.json();
        setClockSelfControlMode(!!data.enabled);
        if (data.enabled && typeof getTimezone === 'function') {
            await getTimezone();
        }
    } catch (e) {
        timeStatus('Không tải được cài đặt hỏi giờ.');
    }
}

async function saveClockSettings(doneText) {
    const params = new URLSearchParams({
        enabled: clockSelfControlOn() ? 'true' : 'false',
    });
    timeStatus('Đang lưu...');
    try {
        const res = await fetch('/api/mods/Xiaozhi/set_clock_settings?' + params.toString(), { method: 'POST' });
        if (!res.ok) {
            timeStatus('Lưu cài đặt hỏi giờ thất bại.');
            await loadClockSettings();
            return;
        }
        await loadClockSettings();
        timeStatus(doneText || 'Đã lưu cài đặt hỏi giờ.');
    } catch (e) {
        timeStatus('Lỗi mạng khi lưu hỏi giờ.');
    }
}
