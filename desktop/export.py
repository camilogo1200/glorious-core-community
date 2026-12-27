"""Run from desktop with the project's keyboard_clay.blend in background mode.
This is an in-memory export. Do not save the blend after running this script.
"""
from pathlib import Path
import bpy

out = Path(__file__).resolve().parent / "assets" / "clay.glb"
scene = bpy.context.scene
bpy.ops.object.select_all(action='DESELECT')
selected = [o for o in scene.objects if o.type in {'MESH', 'FONT'} and not o.hide_render and o.name != 'Ground']
for obj in selected:
    obj.select_set(True)
bpy.context.view_layer.objects.active = selected[0]
# Bake bevels, the cutout and the font outlines into triangles.
bpy.ops.object.convert(target='MESH')
parts = list(bpy.context.selected_objects)
keys = sorted([o for o in parts if o.name.startswith('Key ')], key=lambda k: (-k.location.y, k.location.x))
def closest(o):
    # Modifier legends align with their left edge, including on wide keys.
    candidates = [i for i, k in enumerate(keys) if
                  abs(o.location.y - k.location.y) < .45 and
                  abs(o.location.x - k.location.x) <= k.dimensions.x/2]
    assert len(candidates) == 1, (o.name, candidates)
    return candidates[0]
for obj in parts:
    name = obj.name
    if name.startswith('Key '):
        obj['part'], obj['slot'] = 'cap', keys.index(obj)
    elif name.startswith('LED'):
        obj['part'], obj['slot'] = 'light', closest(obj)
    elif name.startswith('Legend '):
        obj['part'], obj['slot'] = 'legend', closest(obj)
    elif name.startswith('Side light'):
        obj['part'], obj['slot'] = 'side', 80 if name.endswith('left') else 81
    else:
        obj['part'] = {'Case / Base':'bottom', 'Case / Top':'top', 'Badge light':'strip',
            'Badge':'badge', 'Knob':'knob'}.get(name, 'port')
    obj.data.materials.clear()
assert len(keys) == 80
for kind, n in [('light',80), ('cap',80), ('legend',79), ('side',2)]:
    assert len({o['slot'] for o in parts if o['part'] == kind}) == n, kind
print('Exporting', len(parts), 'objects', sum(len(o.data.loop_triangles) for o in parts), 'triangles')
bpy.ops.export_scene.gltf(filepath=str(out), export_format='GLB', use_selection=True,
    export_extras=True, export_materials='NONE', export_animations=False, export_yup=True,
    export_cameras=False, export_lights=False)
print(out, out.stat().st_size)
