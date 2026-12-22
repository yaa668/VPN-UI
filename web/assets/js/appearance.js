// Apply before the first paint. Only the appearance preference is persisted.
(function () {
    'use strict';
    const key = 'vpn-ui.appearance.v1';
    const names = {
        blue: '极简科技蓝', dark: '暗夜黑', violet: '星空紫',
        green: '翡翠绿', orange: '活力橙', silver: '极简银灰', auto: '跟随系统'
    };
    const root = document.documentElement;
    const scheme = window.matchMedia('(prefers-color-scheme: dark)');
    let choice = 'blue';
    function apply(value) {
        choice = Object.prototype.hasOwnProperty.call(names, value) ? value : 'blue';
        root.dataset.skin = choice === 'auto' ? (scheme.matches ? 'dark' : 'blue') : choice;
        root.dataset.preference = choice;
    }
    try { apply(localStorage.getItem(key)); } catch (_) { apply('blue'); }
    const sync = () => { if (choice === 'auto') apply('auto'); };
    if (scheme.addEventListener) scheme.addEventListener('change', sync);
    else if (scheme.addListener) scheme.addListener(sync);

    document.addEventListener('DOMContentLoaded', () => {
        const picker = document.getElementById('appearance');
        if (!picker) return;
        const trigger = picker.querySelector('.theme-trigger');
        const panel = picker.querySelector('.theme-panel');
        const list = picker.querySelector('.theme-options');
        const options = Object.keys(names).map(value => {
            const button = document.createElement('button');
            button.type = 'button';
            button.dataset.skin = value;
            button.className = 'theme-option';
            const sample = document.createElement('span');
            sample.className = 'theme-sample';
            sample.setAttribute('aria-hidden', 'true');
            button.append(sample, document.createTextNode(names[value]));
            list.appendChild(button);
            button.addEventListener('click', () => {
                apply(value);
                update();
                try { localStorage.setItem(key, value); } catch (_) { /* Session only */ }
                close(true);
            });
            return button;
        });
        function update() {
            for (const item of options) {
                item.setAttribute('aria-pressed', String(item.dataset.skin === choice));
            }
            trigger.title = '切换主题 · ' + names[choice];
            trigger.setAttribute('aria-label', trigger.title);
        }
        function close(restoreFocus) {
            panel.hidden = true;
            trigger.setAttribute('aria-expanded', 'false');
            if (restoreFocus) trigger.focus({preventScroll: true});
        }
        trigger.addEventListener('click', () => {
            if (!panel.hidden) return close(false);
            panel.hidden = false;
            trigger.setAttribute('aria-expanded', 'true');
            panel.querySelector('[aria-pressed="true"]').focus({preventScroll: true});
        });
        document.addEventListener('click', e => {
            if (!panel.hidden && !picker.contains(e.target)) close(false);
        });
        document.addEventListener('focusin', e => {
            if (!panel.hidden && !picker.contains(e.target)) close(false);
        });
        picker.addEventListener('keydown', e => {
            if (e.key === 'Escape' && !panel.hidden) close(true);
        });
        window.addEventListener('storage', e => {
            if (e.key === key || e.key === null) {
                apply(e.newValue);
                update();
            }
        });
        update();
    });
})();
