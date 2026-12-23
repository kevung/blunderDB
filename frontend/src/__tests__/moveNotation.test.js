import { expect, test } from 'vitest';
import { engineMarksHits } from '../utils/moveNotation.js';

// The Go twin is engine.EngineMarksHits: an engine unknown on one side only would have its hits
// read as another play there.
test("Grebe écrit ses prises, comme gammonNet ; un rollout stocké n'en répond pas", () => {
    expect(engineMarksHits('Grebe 483a344b-d6bd25f1')).toBe(true);
    expect(engineMarksHits('gammonNet v1.9.0')).toBe(true);
    expect(engineMarksHits('blunderDB rollout v1 / gammonNet v1.9.0')).toBe(false);
    expect(engineMarksHits('GNUbg')).toBe(false);
    expect(engineMarksHits('inconnu')).toBeUndefined();
});
