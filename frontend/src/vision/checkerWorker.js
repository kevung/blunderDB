/** Point d'entrée du Worker du lecteur de pions ; chargé comme `worker.js`. */

import { createCheckerWorkerCore } from './checkerWorkerCore.js';
import { createModelLoader } from './nets/models.js';

const core = createCheckerWorkerCore({ post: (message) => self.postMessage(message), loader: createModelLoader() });
self.onmessage = (e) => void core.handle(e.data);
