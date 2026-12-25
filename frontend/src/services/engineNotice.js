// What a choice of gammonNet saved by an earlier version became, said once: Config.TakeEngineNotice
// answers true the first time only.

import { GetAnalysisSettings, GetDisplaySettings, TakeEngineNotice } from '../../wailsjs/go/main/Config.js';
import { translate } from '../i18n';
import { MODAL, configInitialTabStore, openModal } from '../stores/uiStore.js';
import { levelText } from '../utils/depthLabel.js';
import { logger } from '../utils/logger.js';
import { confirmAction } from './confirmService.js';

/** @param {{ engine: string, level: string }} settings */
const named = ({ engine, level }) => `${engine} ${levelText(level)}`;

export async function sayEngineConverted() {
    try {
        if (!(await TakeEngineNotice())) return;
        const [display, analysis] = await Promise.all([GetDisplaySettings(), GetAnalysisSettings()]);
        const message = translate('config.engineNotice', { display: named(display), analysis: named(analysis) });
        const change = await confirmAction(message, { confirmLabel: translate('config.gammonnetTitle'), cancelLabel: translate('common.close'), tone: 'primary' });
        if (!change) return;
        configInitialTabStore.set('gammonnet');
        openModal(MODAL.CONFIG);
    } catch (error) {
        logger.error('could not say what the engine setting became:', error);
    }
}
