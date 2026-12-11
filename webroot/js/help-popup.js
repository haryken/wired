/* Shared “Cách dùng” chip → modal (same pattern as Control). */

function helpPopupEls() {
    return {
        modal: document.getElementById('helpPopupModal'),
        title: document.getElementById('helpPopupTitle'),
        body: document.getElementById('helpPopupBody'),
    };
}

function helpPopupOpenFromBox(box) {
    const { modal, title, body } = helpPopupEls();
    if (!modal || !body || !box) return;

    const strong = box.querySelector(':scope > strong');
    if (title) {
        title.textContent = strong ? strong.textContent.trim() : ((typeof t === 'function') ? t('common.howto', 'Cách dùng') : 'Cách dùng');
    }

    body.innerHTML = '';
    Array.from(box.childNodes).forEach((node) => {
        if (node.nodeType === 1 && node.tagName === 'STRONG') return;
        body.appendChild(node.cloneNode(true));
    });
    modal.hidden = false;
}

function helpPopupClose() {
    const { modal, body } = helpPopupEls();
    if (modal) modal.hidden = true;
    if (body) body.innerHTML = '';
}

function helpPopupBackdrop(ev) {
    if (ev && ev.target && ev.target.id === 'helpPopupModal') helpPopupClose();
}

function helpChipLabel(key, fallback) {
    if (typeof t === 'function') return t(key, fallback);
    return fallback;
}

function helpShouldWire(box) {
    if (!box || box.dataset.helpWired === '1') return false;
    if (box.classList.contains('mode-switch-box')) return false;
    if (box.classList.contains('xz-config-help')) return false;
    if (box.id && /(EngineLock|Guide|Hint)$/.test(box.id)) return false;
    // Keep conditional / status boxes inline.
    if (box.id === 'wakeThfHint' || box.id === 'wifiModeGuideBle' || box.id === 'wifiModeGuideHotspot') return false;

    const strong = box.querySelector(':scope > strong[data-i18n]');
    if (!strong) return false;
    const key = strong.getAttribute('data-i18n');
    return key === 'common.howto' || key === 'common.howworks';
}

function helpPlaceChip(box, chip) {
    const prev = box.previousElementSibling;
    if (prev && /^H[1-4]$/i.test(prev.tagName)) {
        const head = document.createElement('div');
        head.className = 'sec-head';
        prev.parentNode.insertBefore(head, prev);
        head.appendChild(prev);
        head.appendChild(chip);
        return;
    }
    if (prev && (prev.classList.contains('vol-part-title') || prev.classList.contains('xz-voice-label'))) {
        const head = document.createElement('div');
        head.className = 'sec-head sec-head-sub';
        prev.parentNode.insertBefore(head, prev);
        head.appendChild(prev);
        head.appendChild(chip);
        return;
    }
    box.parentNode.insertBefore(chip, box);
}

function wireHelpPopups() {
    document.querySelectorAll('.help-box').forEach((box) => {
        if (!helpShouldWire(box)) return;
        box.dataset.helpWired = '1';

        const strong = box.querySelector(':scope > strong[data-i18n]');
        const key = strong.getAttribute('data-i18n') || 'common.howto';
        const fallback = key === 'common.howworks' ? 'Cách hoạt động' : 'Cách dùng';

        const chip = document.createElement('button');
        chip.type = 'button';
        chip.className = 'help-chip';
        chip.setAttribute('aria-haspopup', 'dialog');
        chip.innerHTML =
            '<span class="help-chip-ico" aria-hidden="true">?</span>' +
            '<span data-i18n="' + key + '">' + helpChipLabel(key, fallback) + '</span>';
        chip.addEventListener('click', () => helpPopupOpenFromBox(box));

        helpPlaceChip(box, chip);
        box.hidden = true;
        box.classList.add('help-box-popup-src');
    });
}

document.addEventListener('DOMContentLoaded', () => {
    wireHelpPopups();
});

document.addEventListener('keydown', (ev) => {
    if (ev.key !== 'Escape') return;
    const modal = document.getElementById('helpPopupModal');
    if (modal && !modal.hidden) helpPopupClose();
});
