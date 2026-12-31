import type { State } from './port';
import { barsFollowKeys, rippleFade, rippleStep, staticHue, sideZ, type Ripple } from './preview';
import { barSamples, diffuseSideLights } from './diffuser';
import { waveBarHue, waveKeyHue } from './wave';
import * as T from 'three';
import { mergeGeometries } from 'three/addons/utils/BufferGeometryUtils.js';

// A single row of linear RGB values shared by the entire scene.
// 80 keys, 10 left and 10 right positions, two samples for the badge.
const lampCount = 102;
const values = new Float32Array(4 * lampCount);
const palette = new T.DataTexture(values, lampCount, 1, T.RGBAFormat, T.FloatType);
const diffused = new Float32Array(4 * barSamples * 2);
const bars = new T.DataTexture(diffused, barSamples, 2, T.RGBAFormat, T.FloatType);
export const paint = {
  lamps: { value: palette },
  diffusers: { value: bars },
  capTone: { value: new T.Color() },
  trim: { value: new T.Color() },
  base: { value: new T.Color() },
  dial: { value: new T.Color() },
  badgeTone: { value: new T.Color() },
  badgeMark: { value: null as T.Texture | null },
  lightMode: { value: 0 },
};
export const centres: [number, number][] = [];
const rgb = new T.Color(),
  srgb = new T.Color();
const dim = (f: number, v: number) => Math.round(255 * f * v) / 255;
// The LED samples run back-to-front on each bar. Their X coordinate
// stays fixed at its neighbouring column, regardless of camera rotation.
// Y only varies for genuinely two-dimensional patterns such as Spiral.
export function placeSideLights() {
  for (let j = 0; j < 10; j++) {
    const y = (sideZ(j) + 3) / 6;
    centres[80 + j] = [0.5 / 16, y];
    centres[90 + j] = [15.5 / 16, y];
  }
}

export function sideColour(i: number) {
  return '#' + srgb.fromArray(values, (80 + i) * 4).getHexString();
}

// A straight-on view of the same diffuser beside the ten source colours.
// It remains readable when the bar itself is obscured by the case.
export function barPreview(canvas: HTMLCanvasElement, side: number) {
  canvas.width = 1;
  canvas.height = barSamples;
  const ctx = canvas.getContext('2d');
  if (!ctx) {
    canvas.hidden = true;
    return () => {};
  }
  const image = ctx.createImageData(1, barSamples);
  const start = side * barSamples * 4;
  return () => {
    for (let i = 0; i < image.data.length; i += 4) {
      srgb.fromArray(diffused, start + i).convertLinearToSRGB();
      image.data[i] = 255 * srgb.r;
      image.data[i + 1] = 255 * srgb.g;
      image.data[i + 2] = 255 * srgb.b;
      image.data[i + 3] = 255;
    }
    ctx.putImageData(image, 0, 0);
  };
}

export function updateLights(
  { zones, keys, sides }: State,
  codes: string[],
  t: number,
  wavePhase: number | undefined,
  sideCodes: string[],
  capsLock?: { red: boolean },
  pulses: readonly Ripple[] = [],
) {
  const linkedBars = barsFollowKeys(zones);
  for (let i = 0; i < lampCount; i++) {
    if (capsLock && codes[i] === 'CapsLock') {
      // Only the bars blink. Keep the key lit throughout the dark interval.
      rgb.setRGB(1, 0, 0).toArray(values, i * 4);
      values[i * 4 + 3] = 1;
      continue;
    }
    // The lock indicator owns both phases, including the dark interval.
    // Override the samples before diffusion so reflections and strips agree.
    if (capsLock && i >= 80 && i < 100) {
      // LEDv104 drives red at 128/255 intensity. The texture stores linear light.
      const level = capsLock.red ? 128 / 255 : 0;
      rgb.setRGB(level, 0, 0).toArray(values, i * 4);
      values[i * 4 + 3] = level;
      continue;
    }
    const custom = i < 80 ? keys[codes[i]] : i < 100 ? sides[sideCodes[i - 80]] : undefined;
    const z = custom ?? zones[i < 80 ? 0 : i < 100 ? 1 : 2];
    const [x, y] = centres[i];
    const edge = i >= 80 && i < 100 && !custom && linkedBars;
    // Only the pattern follows Keys. Each bar keeps its own power and level.
    const pattern = edge ? zones[0] : z;
    const phase = t * (0.05 + (0.35 * pattern.speed) / 100);
    const r = Math.hypot(x - 0.5, y - 0.5);
    let v = z.on ? z.level / 100 : 0;
    let h = x * 0.82;
    switch (pattern.fx) {
      case 'Static':
        if (pattern.cycle) h = staticHue(i);
        break;
      case 'Breathing':
        v *= 0.08 + 0.92 * (0.5 + 0.5 * Math.cos(6.283 * phase));
        break;
      case 'Wave':
        if (pattern.cycle) {
          if (i < 80) h = waveKeyHue(i, wavePhase ?? phase);
          else if (edge) h = waveBarHue(i >= 90, wavePhase ?? phase, pattern.speed);
          else {
            // Standalone side Wave keeps its own speed and previous palette.
            const turns = phase - ((16 * x - 0.5) / 15) * (11 / 12);
            const hue = turns - Math.floor(turns);
            if (hue <= 0.5) h = hue;
            else if (hue <= 0.6) h = 0.5 + ((hue - 0.5) * 5) / 3;
            else h = 2 / 3 + ((hue - 0.6) * 5) / 6;
          }
        } else {
          h -= phase;
          v *= 0.18 + 0.82 * (0.5 + 0.5 * Math.cos(h * 6.283));
        }
        break;
      case 'Spiral':
        h = Math.atan2(y - 0.5, x - 0.5) / 6.283 + r - phase;
        v *= 0.3 + 0.7 * (0.5 + 0.5 * Math.cos(h * 6.283));
        break;
      case 'Ripple': {
        // Convert the normalised mesh coordinates back to key widths. Each
        // lamp fades from the most recent wavefront that actually reached it.
        let intensity = 0;
        for (const pulse of pulses) {
          const [cx, cy] = centres[pulse.slot];
          const ring = Math.round(Math.hypot(16 * (x - cx), 6 * (y - cy)));
          const age = pulse.age - ring * rippleStep(pattern.speed);
          if (age < 0 || age >= rippleFade) continue;
          const level = 1 - age / rippleFade;
          if (level >= intensity) {
            intensity = level;
            h = pulse.hue + ring / 6;
          }
        }
        v *= intensity * intensity;
        break;
      }
      case 'Glorious':
      case 'Rainbow':
        h -= phase;
        break;
    }
    if ((pattern.fx === 'Static' || pattern.fx === 'Wave') && pattern.cycle)
      rgb.setHSL(h, 1, 0.5, T.SRGBColorSpace);
    else if (pattern.cycle || pattern.fx === 'Rainbow') rgb.setHSL(h, 0.94, 0.55, T.SRGBColorSpace);
    else rgb.set(pattern.colour);
    if (custom || i >= 100) {
      rgb.getRGB(srgb, T.SRGBColorSpace);
      rgb.setRGB(dim(srgb.r, v), dim(srgb.g, v), dim(srgb.b, v), T.SRGBColorSpace);
    } else rgb.multiplyScalar(v);
    rgb.toArray(values, i * 4);
    values[i * 4 + 3] = v;
  }
  palette.needsUpdate = true;
  diffuseSideLights(values, diffused);
  bars.needsUpdate = true;
}

const vertexShader = `
 attribute vec3 lampData;
 varying vec3 point, normalW, info;
 void main(){
   point=position;
   normalW=normal;
   info=lampData;
   gl_Position=projectionMatrix*modelViewMatrix*vec4(position,1.);
 }`;
const setup = `
 varying vec3 point, normalW, info;
 uniform sampler2D lamps;
 uniform sampler2D diffusers;
 uniform sampler2D badgeMark;
 uniform vec3 capTone, trim, base, dial, badgeTone;
 uniform float lightMode;
 vec4 led(float x){ return texture2D(lamps,vec2((x+.5)/${lampCount}.,.5)); }
 vec4 strip(float rightBar,float f){
   // Explicit interpolation also works without linear float texture filtering.
   float k=clamp(f,0.,1.)*${barSamples - 1}.;
   float y=.25+.5*rightBar;
   vec2 x=(vec2(floor(k),ceil(k))+.5)/${barSamples}.;
   return mix(texture2D(diffusers,vec2(x.x,y)),texture2D(diffusers,vec2(x.y,y)),fract(k));
 }
 // The side lenses sit along the sloped seam between the two case halves.
 vec3 caseGlow(vec3 p){
   float z=p.z-.135;
   if(abs(p.x)<8. || abs(z)>3.1) return vec3(0.);
   float height=p.y-.8925+.1*z;
   vec3 delta=vec3(abs(p.x)-8.732,height,max(abs(z)-2.27,0.));
   float distanceToLens=max(0.,length(delta)-.11);
   float bounce=.13*exp(-14.*distanceToLens)+.055*exp(-4.8*distanceToLens);
   return strip(step(0.,p.x),.5+z/4.75).rgb*bounce;
 }
 float rect(vec2 p,vec2 b,float r){
   vec2 q=abs(p)-b+r;
   return length(max(q,0.))+min(max(q.x,q.y),0.)-r;
 }
 void main(){
   vec3 n=normalize(normalW);
   vec3 viewDir=normalize(cameraPosition-point);
   vec3 l=normalize(vec3(-.5,1.,.72));
   float diff=.33+.65*max(0.,dot(n,l))+.17*max(0.,dot(n,normalize(vec3(.66,.55,-.62))));
   float spec=pow(max(0.,dot(n,normalize(l+viewDir))),12.);
   float rim=pow(1.-max(dot(viewDir,n),0.),3.);
   float studio=.89+.13*lightMode-.013*point.x+.012*point.z;
   vec4 lamp=led(info.x);
   vec3 c=vec3(.05);
   float alpha=1.;
`;
const surface = {
  cap: `
    float h=clamp(info.y*2.,0.,1.);
    float skirt=pow(1.-h,1.32);
    float side=1.-smoothstep(.74,.995,n.y);
    float cavity=1.-side*(.49-.27*h)-.22*skirt;
    c=(capTone*diff+spec*.052+rim*.043)*studio*cavity;
    c=c*(1.-.25*skirt*lamp.a)+lamp.rgb*(1.27*skirt+.105*side+.025);
  `,
  // Choose ink by linear luminance. Mixing inks around mid-grey made Silver
  // unreadable, and a red-channel threshold failed for coloured keycaps.
  legend: `
    float luminance=dot(capTone,vec3(.2126,.7152,.0722));
    c=luminance>.18 ? vec3(.004,.005,.008) : vec3(.94,.96,1.);
  `,
  light: `c=base*.26+lamp.rgb*2.5;`,
  bottom: `c=base*diff*studio*(.26+.19*smoothstep(.0,1.1,point.y))+spec*.018+caseGlow(point);`,
  top: `c=(trim*diff+spec*.038)*studio*(.67+.27*max(n.y,0.))+rim*.016+caseGlow(point);`,
  // The machined face reflects two broad bands of light. Use the actual
  // knurled surface normals on the sides, including the bevel.
  dial: `
    float radius=length(info.yz);
    vec2 radial=info.yz/max(radius,.001);
    vec2 axis=normalize(vec2(.8,.6)+.48*viewDir.xz);
    float band=abs(dot(radial,axis));
    float polish=.66+.47*pow(band,4.)+.32*pow(band,26.);
    float edge=smoothstep(.43,.475,radius);
    vec3 face=dial*polish*(1.-.28*edge)+.075*band;
    vec3 wall=dial*(.17+.58*max(0.,dot(n,l)))+.26*spec+.09*rim;
    c=mix(wall,face,smoothstep(.67,.98,n.y));
    c+=.32*exp(-abs(radius-.463)*150.);
  `,
  badge: `
    vec2 uv=(info.yz-vec2(0.,1.01))/vec2(.60,.40)+.5;
    float mark=texture2D(badgeMark,uv).a;
    float sweep=info.y+.36*(info.z-.75)+.4*viewDir.x;
    float sheen=exp(-10.*sweep*sweep);
    c=badgeTone*(.68+.56*sheen)*diff+.10*sheen*spec;
    c+=.22*spec*(1.-smoothstep(.75,.98,n.y));
    if(all(lessThan(abs(uv-.5),vec2(.5))) && n.y>.95){
      vec3 engraving=dot(badgeTone,vec3(.2126,.7152,.0722))>.18
        ? vec3(.035,.018,.004) : vec3(.93,.88,.76);
      c=mix(c,engraving,mark);
    }
  `,
  port: `c=vec3(.019)*diff;`,
  side: `
     vec4 bar=strip(step(0.,point.x), .5+(point.z-.135)/4.75);
     // Round the light across the frosted lens without clipping the blend.
     float core=1.-smoothstep(.0,.11,abs(info.y));
     c=vec3(.063+.02*diff)+bar.rgb*(1.5-.5*bar.a)*(.82+.4*core);
  `,
  strip: `c=vec3(.115)+mix(led(100.),led(101.),clamp((point.x-6.1)*2.,0.,1.)).rgb*2.95;`,
  // The key footprint casts a tinted pool on the sloped plate. One transparent
  // draw for all 80, with analytic falloff so the keys still occlude it.
  spill: `
     float d=rect(info.yz,vec2(hw,.465),.075);
     float mask=exp(-max(0.,d)*8.);
    c=lamp.rgb*1.24;
     alpha=mask*(.52+.38*lamp.a);
  `,
  desk: `
    vec2 p=point.xz;
    float edge=max(rect(p-vec2(.04,-.04),vec2(8.75,4.),.32),0.);
    float ds=max(0.,rect(p-vec2(.19,-.18),vec2(8.8,4.12),.38));
    float shadow=min(1.,.58*exp(-edge*5.)+.48*exp(-ds*1.45)+.22*exp(-ds*.64));
    float halo=exp(-1.55*length(vec2(abs(abs(p.x)-8.8),max(0.,abs(p.y-.13)-1.8))));
    // Light spreads farther along the desk as it travels away from the bar.
    float rightBar=step(0.,p.x);
    float along=.5+(p.y-.135)/4.75;
    float spread=min(.12,.02+.07*abs(abs(p.x)-8.8));
    vec4 bar=strip(rightBar,along)*.50
      + (strip(rightBar,along-spread)+strip(rightBar,along+spread))*.25;
    float intensity=halo*bar.a;
    alpha=clamp(shadow*(.88-.65*lightMode)+intensity*.67,0.,.93);
    c=bar.rgb*halo*(.27+1.45*lightMode)/max(alpha,.001)+.19*intensity*lightMode;
  `,
};
function material(kind: keyof typeof surface) {
  const effects = kind === 'spill' || kind === 'desk';
  const vs =
    kind === 'spill'
      ? 'attribute float halfWidth; varying float hw; ' +
        vertexShader.replace('point=position;', 'hw=halfWidth; point=position;')
      : vertexShader;
  return new T.ShaderMaterial({
    uniforms: paint,
    vertexShader: vs,
    transparent: effects,
    depthWrite: !effects,
    fragmentShader:
      (kind === 'spill' ? 'varying float hw; ' : '') +
      setup +
      surface[kind] +
      `
      gl_FragColor=vec4(c,alpha);
      #include <colorspace_fragment>
    }`,
  });
}
export function assemble(root: T.Object3D) {
  root.updateMatrixWorld(true);
  const groups: Record<string, T.BufferGeometry[]> = {};
  const batch = (type: string, g: T.BufferGeometry) => (groups[type] ??= []).push(g);
  root.traverse((mesh) => {
    if (!(mesh instanceof T.Mesh)) return;
    let { part, slot = 0 } = mesh.userData;
    if (part === 'knob') part = 'dial';
    const g = mesh.geometry.clone();
    // The GLB stores each legend in its own key's inclined plane. Enlarge
    // there, before batching, to preserve modifier alignment and key picking.
    if (part === 'legend') g.scale(1.75, 1, 1.75);
    const local = g.getAttribute('position'),
      params: number[] = [];
    const index = part === 'side' ? (slot === 80 ? 80 : 90) : slot;
    for (let j = 0; j < local.count; j++) {
      if (part === 'badge' || part === 'dial') params.push(index, local.getX(j), -local.getZ(j));
      else params.push(index, local.getY(j), 0);
    }
    g.setAttribute('lampData', new T.Float32BufferAttribute(params, 3));
    if (part === 'light') {
      centres[slot] = [(mesh.position.x + 8) / 16, (mesh.position.z + 3) / 6];
      g.computeBoundingBox();
      const half = g.boundingBox.max.x;
      const p = new T.PlaneGeometry(half * 2 + 0.7, 1.58);
      p.rotateX(-Math.PI / 2);
      p.translate(0, 0.018, 0);
      const arr: number[] = [],
        pos = p.attributes.position;
      for (let j = 0; j < pos.count; j++) arr.push(slot, pos.getX(j), pos.getZ(j));
      p.setAttribute('lampData', new T.Float32BufferAttribute(arr, 3));
      p.deleteAttribute('uv');
      batch('spill', p.applyMatrix4(mesh.matrixWorld));
      // The X and Z extents vary by key.
      const sizes = new Array(pos.count).fill(half);
      p.setAttribute('halfWidth', new T.Float32BufferAttribute(sizes, 1));
    }
    batch(part, g.applyMatrix4(mesh.matrixWorld));
  });
  placeSideLights();
  centres[100] = [0.16, 0.3];
  centres[101] = [0.84, 0.3];
  const floor = new T.PlaneGeometry(150, 150);
  floor.rotateX(-Math.PI / 2);
  floor.translate(0, -0.012, 0);
  floor.setAttribute('lampData', new T.Float32BufferAttribute(new Float32Array(12), 3));
  batch('desk', floor);
  const scene = new T.Scene();
  for (const [type, list] of Object.entries(groups)) {
    const geom = mergeGeometries(list);
    const obj = new T.Mesh(geom, material(type as keyof typeof surface));
    obj.name = type;
    obj.userData.zone = (
      { cap: 0, light: 0, legend: 0, side: 1, badge: 2, strip: 2 } as Record<string, number>
    )[type];
    obj.renderOrder = type === 'spill' ? 2 : type === 'desk' ? 1 : 0;
    scene.add(obj);
  }
  return scene;
}
