/** Point d'entrée d'un Worker de la passe des dés ; chargé comme `worker.js`. */

import { createDiceWorkerCore } from './diceWorkerCore.js';
import { createModelLoader } from './nets/models.js';

const core = createDiceWorkerCore({ post: (message) => self.postMessage(message), loader: createModelLoader() });
self.onmessage = (e) => void core.handle(e.data);
