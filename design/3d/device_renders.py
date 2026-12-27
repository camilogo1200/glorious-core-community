"""Blender -b -P design/3d/device_renders.py -- unplugged graphite mouse"""
from pathlib import Path
import sys
import runpy
import bpy

root = Path(__file__).resolve().parent
jobs = sys.argv[sys.argv.index('--')+1:] if '--' in sys.argv else ['unplugged', 'graphite', 'mouse']

def render(shot):
    settings = {
        'unplugged': '--yaw 0 --elev 74 --dist 41 --res 1400x720 --keys off --side off',
        'graphite': '--yaw -30 --elev 34 --dist 45 --res 900x550 --keys 6198FF --side 689FFF',
        'mouse': '--yaw -138 --elev 34 --dist 27 --res 900x550 --keys off --side off'
    }
    sys.argv = [__file__, '--', '--shot', shot, '--transparent', '--samples', '64', *settings[shot].split()]
    studio = runpy.run_path(str(root / 'keyboard_clay.py'))
    scene = studio['scene']
    def finish(name, color):
        mat = bpy.data.materials[name].node_tree.nodes['Principled BSDF']
        mat.inputs['Base Color'].default_value = (*studio['lin'](studio['hex_rgb'](color)), 1)
    if shot == 'unplugged':
        bpy.data.lights['Key'].energy = 2800
        bpy.data.lights['Fill'].energy = 1050
        finish('Clay keys', 'E8E8EF')
        finish('Legend', '747581')
        finish('Clay case', 'A5A5B3')
    if shot == 'graphite':
        finish('Clay keys', '292932')
        finish('Clay case', '373740')
        finish('Clay knob', '1C1C23')
        studio['area']('Edge light', (5, 11, 4), 9, 1500, (.60,.72,1))
    if shot == 'mouse':
        for o in scene.objects:
            if o.type in ('MESH','FONT'):
                o.hide_render = True
        runpy.run_path(str(root / 'mouse.py'), init_globals=studio)
    bpy.ops.render.render(write_still=True)

for shot in jobs:
    render(shot)
