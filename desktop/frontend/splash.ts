// These are app preferences, independent of the connected keyboard and its profiles.
const concepts = [
  ['Foundry', 'Gold filaments forming the Glorious emblem'],
  ['Nocturne', 'A copper Glorious key glowing on a graphite keyboard'],
  ['Porcelain', 'Hundreds of ceramic keycaps forming the Glorious emblem'],
  ['Spectrum', 'The Glorious emblem surrounded by waves of coloured light'],
  ['Crystal', 'A jade switch separated into its individual parts'],
  ['Assembly', 'A team fitting a glowing key into a giant keyboard'],
].map(([name, description]) => ({ id: name.toLowerCase(), name, description }));
const defaultSplash = concepts.find(({ id }) => id === 'nocturne')!;

export function setupSplash() {
  const key = 'gmmk.splash';
  const screen = document.querySelector<HTMLDialogElement>('#splash')!;
  const image = screen.querySelector('img')!;
  const picker = document.querySelector<HTMLDialogElement>('#splashPicker')!;
  const choices = picker.querySelector('#splashChoices')!;
  const enabled = picker.querySelector<HTMLInputElement>('#splashEnabled')!;
  const error = picker.querySelector('p')!;
  let selected = defaultSplash;
  let showAtLaunch = true;
  try {
    const saved = JSON.parse(localStorage.getItem(key) ?? 'null');
    selected = concepts.find((item) => item.id === saved?.id) ?? selected;
    showAtLaunch = saved?.enabled !== false;
  } catch {
    // Unavailable storage or invalid preferences must not prevent the app from starting.
  }

  function show(concept: typeof selected, preview = false) {
    image.alt = concept.description;
    image.onerror = () => {
      screen.close();
      if (preview) {
        error.textContent = 'Unable to open this preview.';
        error.hidden = false;
      }
    };
    // Count from the image loading, not the start of the file read. A manual
    // preview stays open until dismissed. Discovery continues in both cases.
    image.onload = preview ? null : () => {
      const timeout = window.setTimeout(() => screen.close(), 3000);
      screen.addEventListener('close', () => clearTimeout(timeout), { once: true });
    };
    image.src = 'splash/' + concept.id + '.webp';
    screen.showModal();
  }
  screen.querySelector('button')!.onclick = () => screen.close();
  screen.onclose = () => image.removeAttribute('src');
  if (showAtLaunch && (!location.search || location.search === '?preview=1')) show(selected);

  let draft = selected;
  function openPicker() {
    enabled.checked = showAtLaunch;
    error.hidden = true;
    draft = selected;
    choices.replaceChildren(
      ...concepts.map((concept) => {
        const label = document.createElement('label');
        const thumb = new Image();
        thumb.alt = '';
        thumb.src = 'splash/' + concept.id + '-thumb.webp';
        const radio = document.createElement('input');
        radio.type = 'radio';
        radio.name = 'splash';
        radio.checked = radio.autofocus = concept === selected;
        radio.onchange = () => {
          draft = concept;
          error.hidden = true;
        };
        label.append(thumb, radio, concept.name);
        return label;
      }),
    );
    picker.showModal();
  }
  document.querySelectorAll('[data-splash-picker]').forEach((button) => {
    button.addEventListener('click', openPicker);
  });
  picker.querySelector<HTMLButtonElement>('#splashCancel')!.onclick = () => picker.close();
  picker.querySelector<HTMLButtonElement>('#splashPreview')!.onclick = () => show(draft, true);
  picker.querySelector('form')!.onsubmit = (event) => {
    try {
      localStorage.setItem(key, JSON.stringify({ id: draft.id, enabled: enabled.checked }));
      selected = draft;
      showAtLaunch = enabled.checked;
    } catch {
      event.preventDefault();
      error.textContent = 'Could not save your choice. Local storage is unavailable.';
      error.hidden = false;
    }
  };
}
