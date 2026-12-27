// Distances are in LED spacings along one bar. Eight intervals per LED
// retain the peaks when just one position is on, even in a close side view.
const spacing = 8;
export const barSamples = 10 * spacing + 1;

// Approximation from LEDv104 observations: alternating red/blue looked
// mostly purple, while the two green/off patterns still visibly shifted.
// Normalise each sample at the ends too, so solid colours stay uniform.
const sigma = 0.74;
const weights = Array.from({ length: barSamples }, (_, sample) => {
  const centre = Math.max(0, Math.min(9, sample / spacing - 0.5));
  const row = Array.from({ length: 10 }, (_, led) => {
    const distance = (centre - led) / sigma;
    return Math.exp(-0.5 * distance * distance);
  });
  const total = row.reduce((a, b) => a + b);
  return row.map((weight) => weight / total);
});

// The two rows of the output texture are independent. Only mix linear
// light, after brightness, animation and individual settings are applied.
export function diffuseSideLights(lamps: Float32Array, output: Float32Array) {
  let dst = 0;
  for (const start of [80, 90]) {
    for (const row of weights) {
      let r = 0,
        g = 0,
        b = 0,
        power = 0;
      for (let i = 0; i < 10; i++) {
        const offset = 4 * (start + i);
        const red = lamps[offset],
          green = lamps[offset + 1],
          blue = lamps[offset + 2];
        const w = row[i];
        r += w * red;
        g += w * green;
        b += w * blue;
        // A 100% black override must cast no light, just like a 0% LED.
        power += w * Math.max(red, green, blue);
      }
      output[dst++] = r;
      output[dst++] = g;
      output[dst++] = b;
      output[dst++] = power;
    }
  }
}
