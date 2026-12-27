# Glorious Core Community splash artwork

Compare the six embedded designs below. The export script produces a local comparison sheet and 3840 × 2400 PNG files.

| Concept | Visual idea |
| --- | --- |
| [Foundry](../../desktop/assets/splash/foundry.webp) | Individual gold threads meet in a single hammered emblem. |
| [Nocturne](../../desktop/assets/splash/nocturne.webp) | Light from a single copper key spills onto its neighbours. This is the three-second launch default. |
| [Porcelain](../../desktop/assets/splash/porcelain.webp) | Hundreds of small ceramic keycaps form the Glorious profile. |
| [Spectrum](../../desktop/assets/splash/spectrum.webp) | Two waves of coloured optical fibres frame the mark. |
| [Crystal](../../desktop/assets/splash/crystal.webp) | An exploded jade switch shows how the parts of a single key fit together. |
| [Assembly](../../desktop/assets/splash/assembly.webp) | Six builders work together to install the final key. |

## Editing and export

The [composition](composition.html) sets the title, community credit and logo placement. The original logo geometry in [mark.svg](mark.svg) comes from the locally installed Glorious CORE logomark. Glorious is the hardware brand. Glorious Core Community is an independent project.

The built-in ImageGen tool produced six 1586 × 992 background images in [art](art/). The [prompts](prompts.md) identify the reference images. The first three scenes incorporate the mark as part of the material. The other three use the vector mark. The renderer enlarges the background to fit the 16:10 composition and draws type and vector elements at export resolution.

To regenerate the PNGs, comparison sheet and [embedded WebP versions](../../desktop/assets/splash/), install the desktop npm dependencies and run `node design/splash/export.mjs` from the project root on Windows with Edge. The typefaces are Segoe UI, Georgia and Bahnschrift. Each export has a matching 480 × 300 WebP thumbnail for the picker.
