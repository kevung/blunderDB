import { get } from 'svelte/store';
import { t } from '../../i18n';

/**
 * The labels of the menu items of the context menu `testid`, first level only.
 * @param {string} testid
 */
export function menuLabels(testid) {
    const menu = document.querySelector(`[data-testid="${testid}"]`);
    return Array.from(menu?.querySelectorAll('[role="menuitem"]') ?? []).map((b) => (b.textContent ?? '').trim());
}

/** Whether the context menu `testid` holds the « Envoyer » group. @param {string} testid */
export function hasSendGroup(testid) {
    const send = get(t)('actions.group.send');
    return menuLabels(testid).some((l) => l.startsWith(send));
}
