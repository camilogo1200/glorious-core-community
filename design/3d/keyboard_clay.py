# Builds the clay keyboard as real 3D geometry and renders one view.
#
#   blender -b -P keyboard_clay.py -- --shot three_quarter --yaw -24 --elev 46 --dist 44 [--theme dark]
#
# Shape and proportions were measured from the manufacturer's studio photos (top view and side profile):
#   - plan 17.5 x 8.05 key units; the top surface rises 0.1 per unit of depth (about 5.7 degrees)
#   - front 1.0 high, back 1.75; a thin top slab with wide chamfers left and right over a wedge base
#   - the back wall leans outward toward the desk, with a bay for the switches and the USB port
#   - side light bars run parallel to the top surface, 0.36 to 0.60 below it, over 59% of the depth
# Units: one key pitch = 1. X to the right, Y to the back, Z up. The desk is Z = 0.
import argparse
import colorsys
import json
import math
import os
import sys

import bmesh
import bpy
from bpy_extras.object_utils import world_to_camera_view
from mathutils import Vector

p = argparse.ArgumentParser()
p.add_argument('--shot', default='three_quarter')
p.add_argument('--yaw', type=float, default=-24.0)     # degrees; negative = camera to the left, 180 = behind
p.add_argument('--elev', type=float, default=46.0)     # degrees above the desk
p.add_argument('--dist', type=float, default=44.0)
p.add_argument('--lens', type=float, default=70.0)
p.add_argument('--shift-y', type=float, default=0.0)
p.add_argument('--theme', default='dark')              # dark | light
p.add_argument('--scale', type=int, default=100)       # render size in percent
p.add_argument('--samples', type=int, default=192)
p.add_argument('--keys', default='rainbow')            # rainbow | off | a hex colour
p.add_argument('--side', default='FF9F0A')             # hex colour or off
p.add_argument('--badge', default='off')               # hex colour or off
p.add_argument('--square', action='store_true')        # 1600 x 1600 instead of the stage size
p.add_argument('--res', default='')                    # e.g. 720x440; overrides the render size
p.add_argument('--transparent', action='store_true')   # no desk, transparent background, PNG output
p.add_argument('--out', default=os.path.join(os.path.dirname(os.path.abspath(__file__)), 'out'))
p.add_argument('--save-blend', action='store_true')
args = p.parse_args(sys.argv[sys.argv.index('--') + 1:] if '--' in sys.argv else [])
os.makedirs(args.out, exist_ok=True)

FONT = os.path.expandvars(r'%LOCALAPPDATA%\Microsoft\Windows\Fonts\Inter-VariableFont_opsz,wght.ttf')

# ---- layout: 16 units wide, six rows ------------------------------------------------------------
def k(label, w=1.0, kind='alpha'):
    return {'l': label, 'w': w, 'kind': kind}

def gap(w):
    return {'gap': w}

def many(labels, kind='alpha'):
    return [k(l, 1.0, kind) for l in labels]

ROWS = [
    [k('esc', 1, 'mod'), gap(.25)] + many(['F1', 'F2', 'F3', 'F4'], 'fn') + [gap(.25)] + many(['F5', 'F6', 'F7', 'F8'], 'fn')
    + [gap(.25)] + many(['F9', 'F10', 'F11', 'F12'], 'fn'),
    many(list('`1234567890-=')) + [k('backspace', 2, 'mod'), k('del', 1, 'mod')],
    [k('tab', 1.5, 'mod')] + many(list('QWERTYUIOP[]')) + [k('\\', 1.5), k('pgup', 1, 'mod')],
    [k('caps', 1.75, 'mod')] + many(list("ASDFGHJKL;'")) + [k('enter', 2.25, 'mod'), k('pgdn', 1, 'mod')],
    [k('shift', 2.25, 'mod')] + many(list('ZXCVBNM,./')) + [k('shift', 1.75, 'mod'), k('↑', 1, 'arrow'), k('end', 1, 'mod')],
    [k('ctrl', 1.25, 'mod'), k('win', 1.25, 'mod'), k('alt', 1.25, 'mod'), k('', 6.25, 'space'), k('alt', 1, 'mod'),
     k('fn', 1, 'mod'), gap(1), k('←', 1, 'arrow'), k('↓', 1, 'arrow'), k('→', 1, 'arrow')],
]
# Sculpted profile: keycap height at its front and back edge, per row (function row first).
PROFILE = [(0.50, 0.64), (0.48, 0.62), (0.45, 0.53), (0.44, 0.47), (0.48, 0.42), (0.50, 0.42)]

# ---- measured case geometry ---------------------------------------------------------------------
W, D = 17.5, 8.05                 # plan size at the desk
Y0 = -4.0                         # front of the case (Y is centred near the middle)
SLOPE = 0.1                       # rise of the top surface per unit of depth
THETA = math.atan(SLOPE)
TOP_FRONT, TOP_BACK = 0.14, 7.65  # where the top surface starts and ends, from the front
TOP_HALF = 8.08                   # half width of the top surface (the chamfers take the rest)
SLAB = 0.35                       # thickness of the top slab
FRONT_H = 1.0                     # height of the top surface at its front edge
BAR_FROM, BAR_TO, BAR_T, BAR_DROP = 1.49, 6.24, 0.22, 0.48
KEYS_FRONT = 0.68                 # from the top surface's front edge to the first key row, along the slope
FROW_GAP = 0.25
KEY_GAP, KEY_FLOAT = 0.07, 0.05

def z_top(y):                     # height of the top surface above the desk at plan position y
    return FRONT_H + SLOPE * ((y - Y0) - TOP_FRONT)

# ---- helpers ------------------------------------------------------------------------------------
bpy.ops.wm.read_factory_settings(use_empty=True)
scene = bpy.context.scene
coll = scene.collection

def hex_rgb(h):
    h = h.lstrip('#')
    return tuple(int(h[i:i + 2], 16) / 255 for i in (0, 2, 4))

def lin(c):  # sRGB to linear
    return tuple(((v + 0.055) / 1.055) ** 2.4 if v > 0.04045 else v / 12.92 for v in c)

def principled(name, color, rough=0.55, sss=0.0):
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    b = m.node_tree.nodes['Principled BSDF']
    b.inputs['Base Color'].default_value = (*color, 1)
    b.inputs['Roughness'].default_value = rough
    for key in ('Subsurface Weight', 'Subsurface'):
        if key in b.inputs and sss:
            b.inputs[key].default_value = sss
            break
    return m

def emitter(name, strength):
    """Emission whose colour comes from the object's colour, so one material serves every LED."""
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    nt = m.node_tree
    nt.nodes.clear()
    out = nt.nodes.new('ShaderNodeOutputMaterial')
    em = nt.nodes.new('ShaderNodeEmission')
    info = nt.nodes.new('ShaderNodeObjectInfo')
    em.inputs['Strength'].default_value = strength
    nt.links.new(info.outputs['Color'], em.inputs['Color'])
    nt.links.new(em.outputs['Emission'], out.inputs['Surface'])
    return m

def finish(obj, mat, bevel=0.05, segments=3, angle=None):
    obj.data.materials.append(mat)
    for poly in obj.data.polygons:
        poly.use_smooth = True
    if bevel:
        mod = obj.modifiers.new('Bevel', 'BEVEL')
        mod.width, mod.segments = bevel, segments
        if angle is not None:
            mod.limit_method = 'ANGLE'
            mod.angle_limit = math.radians(angle)
        try:
            obj.modifiers.new('Normals', 'WEIGHTED_NORMAL')
        except Exception as e:  # shading only
            print('weighted normal unavailable:', e)
    return obj

def new_object(name, bm, parent=None):
    mesh = bpy.data.meshes.new(name)
    bm.to_mesh(mesh)
    bm.free()
    obj = bpy.data.objects.new(name, mesh)
    coll.objects.link(obj)
    if parent:
        obj.parent = parent
    return obj

def ring(x_half, y_from, y_to, r, zf, seg=8):
    """A rounded rectangle in plan (y measured from the case front), with heights from zf."""
    pts = []
    ya, yb = Y0 + y_from, Y0 + y_to
    for cx, cy, a0 in ((x_half - r, yb - r, 0), (-x_half + r, yb - r, 90), (-x_half + r, ya + r, 180), (x_half - r, ya + r, 270)):
        for i in range(seg + 1):
            a = math.radians(a0 + 90 * i / seg)
            x, y = cx + r * math.cos(a), cy + r * math.sin(a)
            pts.append((x, y, zf(y)))
    return pts

def loft(name, bottom, top):
    bm = bmesh.new()
    vb, vt = [bm.verts.new(q) for q in bottom], [bm.verts.new(q) for q in top]
    n = len(vb)
    for i in range(n):
        j = (i + 1) % n
        bm.faces.new((vb[i], vb[j], vt[j], vt[i]))
    bm.faces.new(vt)
    bm.faces.new(list(reversed(vb)))
    bmesh.ops.recalc_face_normals(bm, faces=bm.faces)
    return new_object(name, bm)

def hexahedron(name, bottom, top, parent=None, back_z=None):
    """Eight corners: bottom and top are (x0, x1, y0, y1, z); back_z raises the back edge of the top."""
    bm = bmesh.new()
    def quad(x0, x1, y0, y1, z, zb=None):
        zb = z if zb is None else zb
        return [bm.verts.new(q) for q in ((x0, y0, z), (x1, y0, z), (x1, y1, zb), (x0, y1, zb))]
    b, t = quad(*bottom), quad(*top, back_z)
    for i in range(4):
        j = (i + 1) % 4
        bm.faces.new((b[i], b[j], t[j], t[i]))
    bm.faces.new(t)
    bm.faces.new(list(reversed(b)))
    bmesh.ops.recalc_face_normals(bm, faces=bm.faces)
    return new_object(name, bm, parent)

def stadium(name, length, height, depth, seg=10):
    """A bar with round ends: length along Y, height along Z, depth along X, centred on the origin."""
    bm = bmesh.new()
    r, half = height / 2, length / 2 - height / 2
    arc = [(r * math.cos(math.radians(-90 + 180 * i / seg)), r * math.sin(math.radians(-90 + 180 * i / seg))) for i in range(seg + 1)]
    outline = [(half + c, s) for c, s in arc] + [(-half - c, -s) for c, s in arc]
    face = bm.faces.new([bm.verts.new((-depth / 2, y, z)) for y, z in outline])
    ext = bmesh.ops.extrude_face_region(bm, geom=[face])
    bmesh.ops.translate(bm, vec=(depth, 0, 0), verts=[e for e in ext['geom'] if isinstance(e, bmesh.types.BMVert)])
    bmesh.ops.recalc_face_normals(bm, faces=bm.faces)
    return new_object(name, bm)

def led(frac):
    return colorsys.hls_to_rgb(frac * 300 / 360, 0.56, 0.96) if args.keys == 'rainbow' else hex_rgb(args.keys)

# ---- materials ----------------------------------------------------------------------------------
dark = args.theme == 'dark'
clay = principled('Clay keys', lin((0.94, 0.94, 0.95)), 0.50, 0.12)
clay_case = principled('Clay case', lin((0.66, 0.665, 0.69)), 0.46, 0.04)
clay_dark = principled('Clay knob', lin((0.34, 0.345, 0.365)), 0.45)
black = principled('Badge', lin((0.07, 0.07, 0.08)), 0.5)
ink = principled('Legend', lin((0.36, 0.365, 0.41)), 0.7)
groove = principled('Groove', lin((0.55, 0.55, 0.59)), 0.6)
hole = principled('Port', lin((0.05, 0.05, 0.06)), 0.6)
ground_mat = principled('Ground', lin((0.16, 0.16, 0.18)) if dark else lin((0.86, 0.86, 0.875)), 0.62)
key_light = emitter('Key LED', 3.6 if dark else 5.5)
legend_light = emitter('Legend LED', 1.0 if dark else 0.85)
side_light = emitter('Side LED', 12.0 if dark else 22.0)

# ---- case: wedge base, then the top slab with its side chamfers ---------------------------------
base = loft('Case / Base', ring(W / 2 - 0.03, 0.06, D, 0.30, lambda y: 0.0),
            ring(W / 2 - 0.02, 0.02, 7.745, 0.31, lambda y: z_top(y) - SLAB - 0.02))
slab = loft('Case / Top', ring(W / 2, 0.0, 7.74, 0.32, lambda y: z_top(y) - SLAB),
            ring(TOP_HALF, TOP_FRONT, TOP_BACK, 0.22, z_top))

# The bay at the back: a trapezoid opening that holds two switches and the USB port.
bay = hexahedron('Bay cutter', (-2.2, 2.2, Y0 + 7.42, Y0 + 8.4, -0.1), (-1.85, 1.85, Y0 + 7.42, Y0 + 8.4, 0.74))
bay.hide_render = True
bay.display_type = 'WIRE'
cut = base.modifiers.new('Bay', 'BOOLEAN')
cut.operation, cut.object = 'DIFFERENCE', bay
finish(base, clay_case, bevel=0.035, segments=2, angle=30)
finish(slab, clay_case, bevel=0.03, segments=2, angle=25)

wall = Y0 + 7.42
port = finish(stadium('USB port', 0.47, 0.17, 0.05), hole, bevel=0)
port.rotation_euler = (0, 0, math.radians(90))
port.location = (0, wall, 0.34)
for sx in (-1.05, 1.05):
    slot = finish(stadium('Switch slot', 0.56, 0.2, 0.05), hole, bevel=0)
    slot.rotation_euler = (0, 0, math.radians(90))
    slot.location = (sx, wall, 0.34)
    bm = bmesh.new()
    bmesh.ops.create_cone(bm, cap_ends=True, segments=24, radius1=0.075, radius2=0.075, depth=0.09)
    nub = finish(new_object('Switch', bm), clay, bevel=0.015, segments=2, angle=40)
    nub.rotation_euler = (math.radians(90), 0, 0)
    nub.location = (sx + (0.12 if sx < 0 else -0.12), wall + 0.05, 0.34)

# ---- side light bars: just under the slab, parallel to the top surface --------------------------
bars = {}
bar_len = (BAR_TO - BAR_FROM) / math.cos(THETA)
bar_mid = Y0 + (BAR_FROM + BAR_TO) / 2
for name, sx in (('left', -1), ('right', 1)):
    bar = stadium('Side light ' + name, bar_len, BAR_T, 0.06)
    bar.rotation_euler = (THETA, 0, 0)
    bar.location = (sx * (W / 2 - 0.018), bar_mid, z_top(bar_mid) - BAR_DROP)
    if args.side == 'off':
        bar.data.materials.append(groove)
    else:
        bar.data.materials.append(side_light)
        bar.color = (*lin(hex_rgb(args.side)), 1)
    bars[name] = bar

# ---- everything that sits on the inclined top surface -------------------------------------------
deck = bpy.data.objects.new('Deck', None)        # origin: front edge of the top surface, on the centre line
deck.location = (0, Y0 + TOP_FRONT, FRONT_H)
deck.rotation_euler = (THETA, 0, 0)
coll.objects.link(deck)

try:
    font = bpy.data.fonts.load(FONT)
except Exception as e:
    print('font not loaded, using the built-in one:', e)
    font = None

lit = args.keys != 'off'

def legend(text, x, v, n, tilt, size, colour, left=False):
    cu = bpy.data.curves.new('Legend ' + text, 'FONT')
    cu.body, cu.size = text, size
    cu.align_x, cu.align_y = ('LEFT' if left else 'CENTER'), 'CENTER'
    if font:
        cu.font = font
    obj = bpy.data.objects.new('Legend ' + text, cu)
    obj.parent = deck
    obj.location = (x, v, n)
    obj.rotation_euler = (tilt, 0, 0)
    if colour:
        obj.data.materials.append(legend_light)
        obj.color = (*lin(colour), 1)
    else:
        obj.data.materials.append(ink)
    coll.objects.link(obj)

INSET_X, INSET_FRONT, INSET_BACK = 0.12, 0.08, 0.15   # how far the top of a cap is inset from its base

for r, row in enumerate(ROWS):
    ux = 0.0
    v = KEYS_FRONT + (5 - r) + 0.5 + (FROW_GAP if r == 0 else 0)
    hf, hb = PROFILE[r]
    for item in row:
        if 'gap' in item:
            ux += item['gap']
            continue
        w = item['w']
        x = -8.0 + ux + w / 2
        frac = (ux + w / 2) / 16
        ux += w
        fw, fd = w - KEY_GAP, 1 - KEY_GAP
        cap = hexahedron('Key ' + (item['l'] or 'space'), (-fw / 2, fw / 2, -fd / 2, fd / 2, 0.0),
                         (-fw / 2 + INSET_X, fw / 2 - INSET_X, -fd / 2 + INSET_FRONT, fd / 2 - INSET_BACK, hf), deck, back_z=hb)
        finish(cap, clay, bevel=0.045, segments=3)
        cap.location = (x, v, KEY_FLOAT)
        if lit:
            e = 0.0
            glow = hexahedron('LED', (-fw / 2 - e, fw / 2 + e, -fd / 2 - e, fd / 2 + e, 0.0), (-fw / 2 - e, fw / 2 + e, -fd / 2 - e, fd / 2 + e, 0.012), deck)
            glow.data.materials.append(key_light)
            glow.location = (x, v, 0.003)
            glow.color = (*lin(led(frac)), 1)
            glow.visible_shadow = False
        if item['l']:
            tilt = math.atan2(hb - hf, fd - INSET_FRONT - INSET_BACK)
            mid_v = v + (INSET_FRONT - INSET_BACK) / 2
            mid_n = KEY_FLOAT + (hf + hb) / 2 + 0.004
            colour = led(frac) if lit else None
            if item['kind'] == 'mod':
                legend(item['l'], x - fw / 2 + 0.25, mid_v - 0.14, mid_n - 0.14 * math.tan(tilt), tilt, 0.17, colour, left=True)
            else:
                legend(item['l'], x, mid_v, mid_n, tilt, 0.19 if item['kind'] == 'fn' else 0.26, colour)

# Badge: a dark plate beside F12 that reaches the back of the top surface, with its own small light.
f_row_front = KEYS_FRONT + 5 + FROW_GAP
plate = finish(hexahedron('Badge', (-0.45, 0.45, 0, 1.5, 0.0), (-0.43, 0.43, 0.02, 1.48, 0.07), deck), black, bevel=0.02, segments=2)
plate.location = (-8.0 + 14.35, f_row_front + 0.03, 0.0)
badge_bar = stadium('Badge light', 0.5, 0.16, 0.03)
badge_bar.parent = deck
badge_bar.rotation_euler = (0, math.radians(90), math.radians(90))
badge_bar.location = (-8.0 + 14.35, f_row_front + 0.38, 0.085)
if args.badge == 'off':
    badge_bar.data.materials.append(groove)
else:
    badge_bar.data.materials.append(side_light)
    badge_bar.color = (*lin(hex_rgb(args.badge)), 1)

# Knob: a knurled cylinder at the back right.
bm = bmesh.new()
bmesh.ops.create_cone(bm, cap_ends=True, segments=120, radius1=0.5, radius2=0.5, depth=0.62)
for vert in bm.verts:
    if round(math.atan2(vert.co.y, vert.co.x) / (2 * math.pi / 120)) % 2 == 0:
        vert.co.x *= 0.972
        vert.co.y *= 0.972
bmesh.ops.translate(bm, vec=(0, 0, 0.31), verts=bm.verts)
knob = finish(new_object('Knob', bm, deck), clay_dark, bevel=0.04, segments=2, angle=50)
knob.location = (-8.0 + 15.5, f_row_front + 0.5, 0.02)

# ---- ground, light, world, camera ---------------------------------------------------------------
bm = bmesh.new()
bmesh.ops.create_grid(bm, x_segments=1, y_segments=1, size=160)
ground = new_object('Ground', bm)
ground.data.materials.append(ground_mat)

def area(name, loc, size, power, color=(1, 1, 1)):
    data = bpy.data.lights.new(name, 'AREA')
    data.shape, data.size, data.energy, data.color = 'DISK', size, power, color
    obj = bpy.data.objects.new(name, data)
    obj.location = loc
    obj.rotation_euler = (Vector((0, 0, 0.7)) - Vector(loc)).to_track_quat('-Z', 'Y').to_euler()
    coll.objects.link(obj)

area('Key', (-7, -9, 17), 16, 3300 if dark else 1000)
area('Fill', (10, 6, 12), 20, 500 if dark else 150, (0.92, 0.95, 1.0))

world = bpy.data.worlds.new('World')
world.use_nodes = True
bg = world.node_tree.nodes['Background']
bg.inputs['Color'].default_value = (*(lin((0.05, 0.05, 0.06)) if dark else lin((0.95, 0.95, 0.96))), 1)
bg.inputs['Strength'].default_value = 0.35 if dark else 0.80
scene.world = world

target = Vector((0, 0.0, 0.85))
yaw, elev = math.radians(args.yaw), math.radians(args.elev)
cam_data = bpy.data.cameras.new('Camera')
cam_data.lens, cam_data.shift_y = args.lens, args.shift_y
cam_data.clip_end = 2000
cam = bpy.data.objects.new('Camera', cam_data)
cam.location = target + Vector((math.sin(yaw) * math.cos(elev), -math.cos(yaw) * math.cos(elev), math.sin(elev))) * args.dist
cam.rotation_euler = (target - cam.location).to_track_quat('-Z', 'Y').to_euler()
coll.objects.link(cam)
scene.camera = cam

# ---- render settings ----------------------------------------------------------------------------
scene.render.engine = 'CYCLES'
scene.cycles.samples = args.samples
scene.cycles.use_denoising = True
try:
    prefs = bpy.context.preferences.addons['cycles'].preferences
    for kind in ('OPTIX', 'CUDA'):
        prefs.compute_device_type = kind
        (prefs.refresh_devices if hasattr(prefs, 'refresh_devices') else prefs.get_devices)()
        used = [d for d in prefs.devices if d.type == kind]
        if used:
            for d in prefs.devices:
                d.use = d.type == kind
            scene.cycles.device = 'GPU'
            break
except Exception as e:
    print('GPU setup failed, using CPU:', e)

scene.render.resolution_x, scene.render.resolution_y = (1600, 1600) if args.square else (2208, 1688)
if args.res:
    scene.render.resolution_x, scene.render.resolution_y = (int(v) for v in args.res.split('x'))
scene.render.resolution_percentage = args.scale
scene.render.image_settings.file_format = 'JPEG'
scene.render.image_settings.quality = 93
scene.view_settings.view_transform = 'Standard'
scene.render.filepath = os.path.join(args.out, f'{args.shot}-{args.theme}.jpg')
if args.transparent:
    ground.hide_render = True
    scene.render.film_transparent = True
    scene.render.image_settings.file_format = 'PNG'
    scene.render.image_settings.color_mode = 'RGBA'
    scene.render.filepath = os.path.join(args.out, f'{args.shot}-{args.theme}.png')

# ---- where things land on screen, for the selection outlines in Figma ---------------------------
bpy.context.view_layer.update()

def project(pt):
    v = world_to_camera_view(scene, cam, Vector(pt))
    return [round(v.x, 5), round(1 - v.y, 5)]          # 0..1 from the top-left corner

def hull(points):
    pts = sorted(set(map(tuple, points)))
    def half(seq):
        out = []
        for q in seq:
            while len(out) >= 2 and (out[-1][0] - out[-2][0]) * (q[1] - out[-2][1]) - (out[-1][1] - out[-2][1]) * (q[0] - out[-2][0]) <= 0:
                out.pop()
            out.append(q)
        return out[:-1]
    return [list(q) for q in half(pts) + half(list(reversed(pts)))]

def outline(obj):
    return hull([project(obj.matrix_world @ vert.co) for vert in obj.data.vertices])

deck_len = (TOP_BACK - TOP_FRONT) / math.cos(THETA)
meta = {
    'shot': args.shot, 'theme': args.theme, 'yaw': args.yaw, 'elev': args.elev,
    'bars': {name: outline(obj) for name, obj in bars.items()},
    'top': [project(deck.matrix_world @ Vector(c)) for c in ((-TOP_HALF, 0, 0), (TOP_HALF, 0, 0), (TOP_HALF, deck_len, 0), (-TOP_HALF, deck_len, 0))],
    'case': hull([project(c) for c in ring(W / 2, 0, D, 0.3, lambda y: 0.0)] + [project(c) for c in ring(TOP_HALF, TOP_FRONT, TOP_BACK, 0.22, lambda y: z_top(y) + 0.7)]),
}
if __name__ == '__main__':
    with open(os.path.join(args.out, f'{args.shot}-{args.theme}.json'), 'w') as f:
        json.dump(meta, f)
    if args.save_blend:
        bpy.ops.wm.save_as_mainfile(filepath=os.path.join(args.out, 'keyboard_clay.blend'))
    bpy.ops.render.render(write_still=True)
    print('saved', scene.render.filepath)
