// Board geometry for the vision pipeline: pure functions over numbers and
// ImageData-shaped buffers, usable from the main thread and from a Worker.

export { computeHomography, applyHomography, invertHomography } from './homography.js';
export * from './boardModel.js';
export { calibrateBoard } from './calibration.js';
export { rectifyZone, sampleImage } from './rectify.js';
export { presenceScore, presenceMask, nextPresence, createPresenceTracker, PRESENCE_LOST, PRESENCE_FOUND, PRESENCE_RECT, FRAME_BAND } from './presence.js';
export { boardRois, WITNESS_MAX } from './rois.js';
export { BOARD_SIZE, IDENTITY, TABLE_CORNERS, bandAt, checkerColor, cutBands, homeOnRight, rectifyBoard, tablesFromCorners } from './tables.js';
export { prepareRegistration, registerFrame } from './registration.js';
export { chooseRest, REST_THUMBNAIL_VERSION, restInstants, restThumbnail } from './rest.js';
