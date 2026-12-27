"""Companion mouse concept. Shares the clay material, camera and studio of device_renders.py."""
from math import pi, cos, sin, exp, atan, radians
import bpy
from mathutils import Vector

area('Key rim', (4, -6, 6), 7, 800, (.68,.75,1))
area('Front softbox', (-5, 6, 6), 6, 700, (.94,.94,1))
cam_data.lens = 78
mat = lambda name, hex, r=.5: principled(name, lin(hex_rgb(hex)), r)
shell = mat('Graphite', '35353E', .38)
panel = mat('Palm rest', '303039', .45)
side = mat('Side grip', '22222B', .53)
rubber = mat('Rubber', '191921')
trim = mat('Trim', '0C0C12')
vent_mat = mat('Inner cavity', '08080D', .95)
vent_mat.node_tree.nodes['Principled BSDF'].inputs['Specular IOR Level'].default_value = .02
keys = mat('Thumb buttons', '41424A', .39)
glow = emitter('Light pipe', 3)
blue = (*lin(hex_rgb('6285FF')), 1)

def grid(name, sample, nu, nv, m, depth=0, bevel=0):
    points = [sample(u/nu, v/nv) for v in range(nv+1) for u in range(nu+1)]
    faces = [(i, i+1, i+nu+2, i+nu+1) for v in range(nv) for i in range(v*(nu+1),v*(nu+1)+nu)]
    mesh = bpy.data.meshes.new(name)
    mesh.from_pydata(points, [], faces)
    obj = bpy.data.objects.new(name,mesh)
    coll.objects.link(obj)
    if depth:
        obj.modifiers.new('Shell thickness','SOLIDIFY').thickness = depth
    finish(obj, m, bevel=bevel, segments=3, angle=20)
    return obj

# t follows the spine from heel to nose. u runs across the grip.
def width(t):
    return (1.66+.15*exp(-((t+.48)/.34)**2)-.105*exp(-((t-.14)/.43)**2)) * (1-abs(t)**(3.3 if t<0 else 7))**.36

def crown(t,u):
    z = .70 + (1.44-.54*t-.35*t*t) * max(0,1-abs(t)**(2.6 if t<0 else 9))**.50
    curve = .53 * (1-.58*t) * (1-abs(t)**3)**.4
    return z-curve*(1-(1-.98*u*u)**.58) - .12*exp(-((abs(u)-.46)/.33)**2)*max(t,0)

def surface(t,u,dz=0):
    return Vector((width(t)*u, 3.44*t, crown(t,u)+dz))

def edge(t,v,s):
    return (s*width(t)*(.92+.08*v-.034*sin(pi*v)),3.44*t,.09+v*(crown(t,1)-.09))

grid('Under shell', lambda a,b:surface(1.999*b-.9995,(2*a-1)*.999,-.077),72,160,trim)
grid('Palm rest', lambda a,b:surface(-.9995+1.087*b,2*a-1),100,86,panel,.067,.02)
for s in (-1,1):
    def click(a,b):
        t = .100+.897*b
        g = .023+.145*exp(-((t-.58)/.31)**6)
        return surface(t,s*(g+(1-g)*(a if s>0 else 1-a)))
    grid('Click',click,48,64,shell,.065,.025)
    grid('Grip',lambda a,b:edge(s*(2*a-1)*.9995,b*.97,s),188,24,side,.035,.015)
    grid('Base',lambda a,b:edge(s*(2*a-1)*.998,b*.12,s),188,6,trim,.034,.01).scale=(1.01,1.003,1)
    def light(a,b):
        t = s*(a-.5)*1.63-.015
        x,y,z = edge(t,.92,s)
        return x*1.003,y,z+.061*(b-.5)*min(1,60*min(a,1-a))
    grid('LED strip', light,140,4,glow).color = blue

def box(name,loc,dims,r,m,tilt=0):
    bpy.ops.mesh.primitive_cube_add(size=1,location=loc)
    ob=bpy.context.object
    ob.name=name
    ob.dimensions=dims
    bpy.ops.object.transform_apply(location=False,rotation=False,scale=True)
    ob.rotation_euler.x=tilt
    return finish(ob,m,r,5,25)

box('Front bumper',(0,3.32,.398),(1.02,.27,.64),.12,side)
box('USB-C port',(0,3.456,.389),(.51,.044,.19),.021,trim)
box('USB-C insert',(0,3.479,.389),(.34,.018,.042),.007,keys)
for t in (-.020,.198):
    x,y,z=edge(t,.69,-1)
    box('Thumb button',(x-.045,y,z),(.18,.677,.225),.073,keys,-.08)
box('DPI button',(0,.70,crown(.2,0)-.008),(.264,.53,.108),.047,keys,-.19)
def wheel(name,x,r,depth,m):
    bpy.ops.mesh.primitive_cylinder_add(vertices=96,radius=r,depth=depth,location=(x,2.04,1.394),rotation=(0,pi/2,0))
    ob=bpy.context.object
    ob.name=name
    return finish(ob,m,.012,3,25)
wheel('Wheel',0,.52,.4,rubber)
for s in (-1,1):
    wheel('Illuminated ring',s*.176,.524,.039,glow).color = blue
for n in range(48):
    a = 2*pi*n/48
    box('Wheel tread',(0,2.04-.525*sin(a),1.394+.525*cos(a)),(.27,.045,.035),.013,side,a)
# Shallow, inset vent pattern follows the curvature of the rear cover.
for row in range(9):
    t = -.095-row*.08
    for col in range(-5,6):
        u = (col+.5*(row%2))*.279/width(t)
        if abs(u)>.76 or (t<-.685 and abs(u)>.6): continue
        def vent(a,b):
            angle = 2*pi*a
            r = .104*b
            v=t+sin(angle)*r/3.44
            return surface(v,(u*width(t)+cos(angle)*r)/width(v),.004)
        grid('Vent',vent,16,3,vent_mat)
