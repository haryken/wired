function weatherStatus(text) {
    const el = document.getElementById('weatherSettingsStatus');
    if (!el) return;
    el.style.display = text ? 'block' : 'none';
    el.textContent = text || '';
}

function weatherSelfControlOn() {
    const on = document.querySelector('input[name="weatherSelfControlMode"][value="on"]');
    return !!(on && on.checked);
}

function syncWeatherSelfControlBox() {
    const enabled = document.getElementById('weatherSelfControl');
    if (enabled) enabled.checked = weatherSelfControlOn();
}

function syncWeatherDetails() {
    const details = document.getElementById('weatherDetails');
    if (!details) return;
    const show = weatherSelfControlOn();
    details.hidden = !show;
    details.style.display = show ? '' : 'none';
}

function syncWeatherKeyFields() {
    const custom = document.querySelector('input[name="weatherKeyMode"][value="custom"]');
    const row = document.getElementById('weatherKeyRow');
    if (row) row.style.display = custom && custom.checked ? '' : 'none';
}

function setWeatherSelfControlMode(enabled) {
    document.querySelectorAll('input[name="weatherSelfControlMode"]').forEach((el) => {
        el.checked = enabled ? el.value === 'on' : el.value === 'off';
    });
    syncWeatherSelfControlBox();
    syncWeatherDetails();
}

async function onWeatherSelfControlToggle() {
    syncWeatherSelfControlBox();
    syncWeatherDetails();
    await saveWeatherSettings(weatherSelfControlOn()
        ? 'Đã bật dự báo thời tiết.'
        : 'Đã tắt dự báo thời tiết.');
}

async function loadWeatherSettings() {
    try {
        const res = await fetch('/api/mods/Xiaozhi/weather_settings');
        if (!res.ok) return;
        const data = await res.json();
        setWeatherSelfControlMode(!!data.enabled);
        const mode = data.key_mode === 'custom' ? 'custom' : 'default';
        document.querySelectorAll('input[name="weatherKeyMode"]').forEach((el) => {
            el.checked = el.value === mode;
        });
        const key = document.getElementById('weatherApiKey');
        if (key) key.value = mode === 'custom' ? (data.api_key || '') : '';
        syncWeatherKeyFields();
    } catch (e) {
        weatherStatus('Không tải được cài đặt thời tiết.');
    }
}

async function saveWeatherSettings(doneText) {
    const custom = document.querySelector('input[name="weatherKeyMode"][value="custom"]');
    const key = document.getElementById('weatherApiKey');
    const params = new URLSearchParams({
        enabled: weatherSelfControlOn() ? 'true' : 'false',
        key_mode: custom && custom.checked ? 'custom' : 'default',
        api_key: custom && custom.checked && key ? key.value.trim() : '',
    });
    weatherStatus('Đang lưu...');
    try {
        const res = await fetch('/api/mods/Xiaozhi/set_weather_settings?' + params.toString(), { method: 'POST' });
        if (!res.ok) {
            weatherStatus('Lưu cài đặt thời tiết thất bại.');
            await loadWeatherSettings();
            return;
        }
        await loadWeatherSettings();
        weatherStatus(doneText || 'Đã lưu cài đặt thời tiết.');
    } catch (e) {
        weatherStatus('Lỗi mạng khi lưu thời tiết.');
    }
}
