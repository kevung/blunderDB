"""Draws board-play.mp4: an invented position, a 3-1 played 13/10 6/5 eight seconds in, the
opponent's 4-2 at sixteen. Nothing in it comes from a match. Usage: board-play.py OUT_DIR, then
ffmpeg -framerate 2 -i OUT_DIR/%03d.png -c:v libx264 -crf 30 -g 4 -pix_fmt yuv420p board-play.mp4"""

import sys

import cv2
import numpy as np

W, H, X0, Y0, S = 640, 480, 40, 25, 0.84
FELT, BAR, DARK, LIGHT = (70, 95, 60), (40, 50, 70), (45, 35, 40), (235, 240, 240)
START = {24: (2, 1), 13: (4, 1), 11: (2, 1), 8: (3, 1), 6: (3, 1), 4: (1, 1), 1: (2, 0), 12: (4, 0), 14: (2, 0), 17: (3, 0), 19: (3, 0), 21: (1, 0)}


def column(p):
    c = 12 - p if p <= 12 else p - 13
    return (c + 0.5) * 50 + (60 if c >= 6 else 0)


def draw(board):
    im = np.full((520, 660, 3), FELT, np.uint8)
    im[:, 300:360] = BAR
    for p in range(1, 25):
        x, base = column(p), (519, 310) if p <= 12 else (0, 210)
        tint = (60, 70, 130) if p % 2 else (150, 170, 180)
        cv2.fillPoly(im, [np.int32([[x - 22, base[0]], [x + 22, base[0]], [x, base[1]]])], tint, cv2.LINE_AA)
        n, light = board.get(p, (0, 0))
        for k in range(n):
            y = 22 + 43 * k
            c = (int(x), int(520 - y if p <= 12 else y))
            colour = LIGHT if light else DARK
            cv2.circle(im, c, 22, [0.6 * v for v in colour], -1, cv2.LINE_AA)
            cv2.circle(im, c, 19, colour, -1, cv2.LINE_AA)
    frame = np.full((H, W, 3), (55, 80, 110), np.uint8)
    frame[Y0 : Y0 + int(520 * S), X0 : X0 + int(660 * S)] = cv2.resize(im, (int(660 * S), int(520 * S)), interpolation=cv2.INTER_AREA)
    return frame


played = {**START, 13: (3, 1), 10: (1, 1), 6: (2, 1), 5: (1, 1)}
answered = {**played, 14: (1, 0), 18: (1, 0), 17: (2, 0), 19: (4, 0)}
for i in range(52):
    t = i / 2
    cv2.imwrite(f"{sys.argv[1]}/{i + 1:03d}.png", draw(START if t < 8 else played if t < 16 else answered))
