# Renders the map's device pictures. Run from the repository root:
#   Blender --background --factory-startup --python design/render.py
import math
import os

import bpy
import numpy as np
from bpy_extras.object_utils import world_to_camera_view
from mathutils import Vector

OUT = os.path.abspath('internal/server/web/img')
SIZE = 320


def material(name, color, rough=0.4, metal=0.0, glow=0.0):
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    b = m.node_tree.nodes['Principled BSDF']
    rgb = [((int(color[i:i + 2], 16) / 255) ** 2.2) for i in (0, 2, 4)] + [1]
    b.inputs['Base Color'].default_value = rgb
    b.inputs['Roughness'].default_value = rough
    b.inputs['Metallic'].default_value = metal
    if glow:
        b.inputs['Emission Color'].default_value = rgb
        b.inputs['Emission Strength'].default_value = glow
    return m


def finish(o, mat, bevel):
    o.data.materials.append(mat)
    if bevel:
        mod = o.modifiers.new('bevel', 'BEVEL')
        mod.width, mod.segments, mod.limit_method = bevel, 5, 'ANGLE'
    for p in o.data.polygons:
        p.use_smooth = True
    return o


def box(size, at, mat, bevel=0.05, rot=(0, 0, 0)):
    bpy.ops.mesh.primitive_cube_add(size=1, location=at, rotation=rot)
    o = bpy.context.object
    o.scale = size
    bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
    return finish(o, mat, bevel)


def cylinder(r, h, at, mat, bevel=0.015, rot=(0, 0, 0)):
    bpy.ops.mesh.primitive_cylinder_add(radius=r, depth=h, location=at, rotation=rot, vertices=48)
    return finish(bpy.context.object, mat, bevel)


def sphere(r, at, mat):
    bpy.ops.mesh.primitive_uv_sphere_add(radius=r, location=at, segments=64, ring_count=32)
    return finish(bpy.context.object, mat, 0)


def torus(major, minor, at, mat, rot=(0, 0, 0)):
    bpy.ops.mesh.primitive_torus_add(major_radius=major, minor_radius=minor, location=at, rotation=rot,
                                     major_segments=96, minor_segments=12)
    return finish(bpy.context.object, mat, 0)


def materials():
    return dict(
        white=material('white', 'e4e7ee', 0.32), grey=material('grey', '9aa1b1', 0.4),
        dark=material('dark', '2a2e38', 0.3), black=material('black', '0b0d12', 0.08),
        alu=material('alu', 'c3c8d2', 0.28, 0.9), blue=material('blue', '2f7df6', 0.25),
        screen=material('screen', '3f8cf5', 0.15, glow=0.9), led=material('led', '30e060', 0.3, glow=4),
    )


def modem(m):
    box((1.55, 1.0, 0.3), (0, 0, 0.2), m['white'], 0.1)
    box((1.4, 0.02, 0.13), (0, -0.505, 0.2), m['black'], 0.005)
    for i in range(6):
        sphere(0.022, (-0.5 + i * 0.16, -0.52, 0.2), m['led'])
    for i in range(7):
        box((0.9, 0.035, 0.012), (0, -0.25 + i * 0.09, 0.352), m['grey'], 0.005)
    for x, lean in ((-0.62, -0.12), (0, 0), (0.62, 0.12)):
        cylinder(0.075, 0.14, (x, 0.5, 0.3), m['dark'])
        cylinder(0.048, 0.95, (x + math.sin(lean) * 0.47, 0.52, 0.82), m['dark'], 0.02, (0, lean, 0))


def repeater(m):
    box((0.72, 0.5, 1.05), (0, 0, 0.6), m['white'], 0.15)
    box((0.44, 0.02, 0.4), (0, -0.255, 0.42), m['grey'], 0.01)
    for i in range(5):
        box((0.36, 0.02, 0.025), (0, -0.27, 0.28 + i * 0.07), m['dark'], 0.006)
    for i in range(3):
        sphere(0.03, (-0.14 + i * 0.14, -0.255, 0.92), m['led'])
    for x in (-0.44, 0.44):
        box((0.09, 0.14, 0.85), (x, 0.05, 1.2), m['dark'], 0.04)


def phone(m):
    box((0.8, 0.11, 1.6), (0, 0, 0.82), m['alu'], 0.05)
    box((0.73, 0.02, 1.51), (0, -0.058, 0.82), m['black'], 0.008)
    box((0.67, 0.012, 1.43), (0, -0.07, 0.82), m['screen'], 0.004)
    box((0.24, 0.012, 0.06), (0, -0.078, 1.46), m['black'], 0.005)


def computer(m):
    box((1.65, 1.1, 0.09), (0, -0.15, 0.06), m['alu'], 0.04)
    box((1.4, 0.55, 0.01), (0, 0.04, 0.108), m['dark'], 0.004)
    box((0.55, 0.3, 0.008), (0, -0.48, 0.108), m['grey'], 0.004)
    tilt = math.radians(-14)
    at = Vector((0, 0.53, 0.64))
    box((1.65, 0.06, 1.08), at, m['alu'], 0.025, (tilt, 0, 0))
    up = Vector((0, -math.sin(tilt), 0))
    front = Vector((0, -math.cos(tilt), -math.sin(tilt)))
    box((1.56, 0.012, 0.99), at + front * 0.034, m['black'], 0.004, (tilt, 0, 0))
    box((1.48, 0.01, 0.9), at + front * 0.044, m['screen'], 0.003, (tilt, 0, 0))


def tv(m):
    box((0.8, 0.45, 0.06), (0, 0, 0.04), m['dark'], 0.02)
    box((0.16, 0.1, 0.34), (0, 0.04, 0.22), m['dark'], 0.03)
    box((1.9, 0.1, 1.12), (0, 0, 0.92), m['dark'], 0.03)
    box((1.8, 0.012, 1.02), (0, -0.056, 0.92), m['screen'], 0.003)


def other(m):
    box((0.95, 0.95, 0.42), (0, 0, 0.25), m['white'], 0.2)
    torus(0.24, 0.018, (0, 0, 0.465), m['blue'])
    sphere(0.05, (0, 0, 0.47), m['blue'])
    sphere(0.028, (0, -0.48, 0.25), m['led'])


def internet(m):
    c = (0, 0, 0.9)
    sphere(0.72, c, m['blue'])
    for i in range(4):
        torus(0.722, 0.012, c, m['white'], (math.pi / 2, 0, i * math.pi / 4))
    for lat in (-40, 0, 40):
        a = math.radians(lat)
        torus(0.722 * math.cos(a), 0.012, (0, 0, 0.9 + 0.722 * math.sin(a)), m['white'])


def soften_edges(path):
    """Fades the faint floor shadow out before it reaches the picture's edge."""
    image = bpy.data.images.load(path)
    pixels = np.array(image.pixels[:], dtype=np.float32).reshape(SIZE, SIZE, 4)
    ramp = np.clip(np.minimum(np.arange(SIZE), np.arange(SIZE)[::-1]) / (SIZE * 0.14), 0, 1)
    pixels[..., 3] *= np.outer(ramp, ramp)
    image.pixels = pixels.ravel()
    image.save()


def stage():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    s = bpy.context.scene
    s.render.engine = 'CYCLES'
    s.cycles.samples = 96
    s.cycles.use_denoising = True
    s.render.film_transparent = True
    s.render.resolution_x = s.render.resolution_y = SIZE
    s.view_settings.view_transform = 'Standard'
    s.world = bpy.data.worlds.new('w')
    s.world.use_nodes = True
    bg = s.world.node_tree.nodes['Background']
    bg.inputs['Color'].default_value = (0.75, 0.8, 0.9, 1)
    bg.inputs['Strength'].default_value = 0.55

    sun = bpy.data.lights.new('sun', 'SUN')
    sun.energy, sun.angle = 2.2, math.radians(25)
    o = bpy.data.objects.new('sun', sun)
    o.rotation_euler = (math.radians(20), math.radians(-14), 0)
    s.collection.objects.link(o)

    bpy.ops.mesh.primitive_plane_add(size=12)
    bpy.context.object.is_shadow_catcher = True

    cam = bpy.data.cameras.new('cam')
    cam.type, cam.ortho_scale = 'ORTHO', 2.7
    o = bpy.data.objects.new('cam', cam)
    o.rotation_euler = (math.radians(62), 0, math.radians(32))
    o.location = Vector((0, 0, 0.72)) + o.rotation_euler.to_matrix() @ Vector((0, 0, 8))
    s.collection.objects.link(o)
    s.camera = o
    return s


for build in (modem, repeater, phone, computer, tv, other, internet):
    scene = stage()
    build(materials())
    bpy.context.view_layer.update()
    base = world_to_camera_view(scene, scene.camera, Vector((0, 0, 0)))
    print('BASE', build.__name__, round(base.x, 3), round(1 - base.y, 3))
    scene.render.filepath = os.path.join(OUT, build.__name__ + '.png')
    bpy.ops.render.render(write_still=True)
    soften_edges(scene.render.filepath)
