import { expect, test } from 'vitest';
import { engineAt, engineName } from '../utils/engineLabel.js';

test('a build of Grebe reads as its name and level, any other engine as stored', () => {
    expect(engineAt('Grebe 483a344b-d6bd25f1', 'Smart')).toBe('Grebe 2-ply (Smart)');
    expect(engineName('Grebe 483a344b-d6bd25f1')).toBe('Grebe');
    expect(engineAt('XG 2.19', '3-ply')).toBe('XG 2.19');
    expect(engineAt(undefined, undefined)).toBe('');
});
