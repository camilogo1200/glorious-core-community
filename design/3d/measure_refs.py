# Measures proportions in the reference photos (run inside Blender for its numpy and image loaders).
#   blender -b -P measure_refs.py -- <top.png> <side.png> <threequarter.png>
import sys

import bpy
import numpy as np

paths = sys.argv[sys.argv.index('--') + 1:]


def load(path):
    img = bpy.data.images.load(path)
    w, h = img.size
    px = np.array(img.pixels[:], dtype=np.float32).reshape(h, w, 4)[::-1, :, :3] * 255  # top row first
    return px, w, h


def classes(px):
    luma = px.mean(axis=2)
    sat = px.max(axis=2) - px.min(axis=2)
    bg = px[4, 4]
    is_bg = (np.abs(px - bg).max(axis=2) < 7)
    return luma, sat, is_bg


def runs(col_classes):
    out, start = [], 0
    for i in range(1, len(col_classes) + 1):
        if i == len(col_classes) or col_classes[i] != col_classes[start]:
            out.append(f'{col_classes[start]}{start}-{i - 1}')
            start = i
    return ' '.join(out)


def label(px):
    """b background, w white, g mid grey, d dark, c coloured."""
    luma, sat, is_bg = classes(px)
    lab = np.full(luma.shape, 'g', dtype='<U1')
    lab[luma >= 250] = 'w'
    lab[luma < 95] = 'd'
    lab[sat > 70] = 'c'
    lab[is_bg] = 'b'
    return lab


# ---- top view ------------------------------------------------------------------------------------
px, w, h = load(paths[0])
luma, sat, is_bg = classes(px)
print(f'TOP {w}x{h} bg={px[4, 4].round()}')
case = (luma < 222) & (sat < 40)              # the silver case, without its soft shadow
cols = np.where(case.sum(axis=0) > 25)[0]
rows = np.where(case.sum(axis=1) > 60)[0]
x0, x1, y0, y1 = cols.min(), cols.max(), rows.min(), rows.max()
print(f' case bbox x {x0}..{x1} ({x1 - x0 + 1})  y {y0}..{y1} ({y1 - y0 + 1})  ratio {(x1 - x0 + 1) / (y1 - y0 + 1):.3f}')
print(' top edge y by x:', ' '.join(f'{x}:{np.argmax(case[:, x])}' for x in range(x0 + 6, x1 - 4, 24)))
print(' bottom edge y by x:', ' '.join(f'{x}:{h - 1 - np.argmax(case[::-1, x])}' for x in range(x0 + 6, x1 - 4, 48)))
colour = sat > 70
cc, cr = np.where(colour.sum(axis=0) > 6)[0], np.where(colour.sum(axis=1) > 12)[0]
print(f' coloured light bbox x {cc.min()}..{cc.max()}  y {cr.min()}..{cr.max()}')
dark = luma < 70
dc, dr = np.where(dark.sum(axis=0) > 3)[0], np.where(dark.sum(axis=1) > 3)[0]
print(f' dark parts (badge, knob) x {dc.min()}..{dc.max()}  y {dr.min()}..{dr.max()}')
lab = label(px)
for y in (int(y0 + 0.17 * (y1 - y0)), int(y0 + 0.5 * (y1 - y0)), int(y0 + 0.9 * (y1 - y0))):
    print(f' row {y}:', runs(list(lab[y, x0 - 6:x1 + 7])), f'(offset {x0 - 6})')
for x in (int(x0 + 0.08 * (x1 - x0)), int(x0 + 0.5 * (x1 - x0)), int(x0 + 0.955 * (x1 - x0))):
    print(f' col {x}:', runs(list(lab[y0 - 6:y1 + 7, x])), f'(offset {y0 - 6})')

# ---- side view -----------------------------------------------------------------------------------
px, w, h = load(paths[1])
luma, sat, is_bg = classes(px)
lab = label(px)
print(f'SIDE {w}x{h} bg={px[4, 4].round()}')
obj = ~is_bg
cols = np.where(obj.sum(axis=0) > 4)[0]
rows = np.where(obj.sum(axis=1) > 4)[0]
print(f' object bbox x {cols.min()}..{cols.max()}  y {rows.min()}..{rows.max()}')
for x in range(cols.min() + 10, cols.max(), 45):
    print(f' col {x}:', runs(list(lab[:, x]))[:230])
bar = sat > 90
bc = np.where(bar.sum(axis=0) > 3)[0]
print(f' light bar x {bc.min()}..{bc.max()}')
for x in np.linspace(bc.min() + 12, bc.max() - 12, 6).astype(int):
    ys = np.where(bar[:, x])[0]
    print(f'   x={x}: y {ys.min()}..{ys.max()} (thickness {ys.max() - ys.min() + 1})')

# ---- three-quarter view --------------------------------------------------------------------------
if len(paths) > 2:
    px, w, h = load(paths[2])
    luma, sat, is_bg = classes(px)
    print(f'THREE-QUARTER {w}x{h}')
    obj = (luma < 235) | (sat > 40)
    cols = np.where(obj.sum(axis=0) > 6)[0]
    rows = np.where(obj.sum(axis=1) > 6)[0]
    print(f' object bbox x {cols.min()}..{cols.max()}  y {rows.min()}..{rows.max()}')
