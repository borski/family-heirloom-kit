// Only private site bundles include this form. The public showcase never
// receives intake code, an upload endpoint or the authenticated Worker.
function mountIntake(footer, tr, previous) {
  // Move the live form, not a copy of the draft, file selection or consent.
  if (previous) footer.append(previous)
  else footer.insertAdjacentHTML('beforeend', `<details><summary></summary>
    <form id="intake"><p><label><span data-photo></span> (PNG, JPEG, 5 MiB) <input type="file" accept="image/jpeg,image/png"></label></p>
    <p><label><span data-story></span> (64 KiB) <textarea></textarea></label></p>
    <p><label><input type="checkbox" required> <span data-consent></span></label></p>
    <button></button> <output aria-live="polite"></output></form></details>`)
  footer.querySelector('summary').textContent = tr('Contribute', 'Colaborar')
  footer.querySelector('[data-photo]').textContent = tr('Photo', 'Foto')
  footer.querySelector('[data-story]').textContent = tr('Or a story', 'O una historia')
  footer.querySelector('[data-consent]').textContent = tr('I own this and consent to private review, including any photo metadata.',
    'Es mío y acepto la revisión privada, incluidos los metadatos.')
  footer.querySelector('#intake button').textContent = tr('Send for review', 'Enviar a revisión')
  if (previous) return
  const form = footer.querySelector('#intake')
  form.onsubmit = async event => {
    event.preventDefault()
    if (form.querySelector('button').disabled) return
    const photo = form.querySelector('input').files[0]
    const text = form.querySelector('textarea').value
    const story = text.trim() ? text : ''
    const status = form.querySelector('output')
    if (!!photo === !!story) {
      status.textContent = tr('Choose one photo or one story.', 'Elige una foto o una historia.')
      return
    }
    if (new TextEncoder().encode(story).length > 65536) {
      status.textContent = tr('Keep the story to 64 KiB or less.', 'La historia no debe superar los 64 KiB.')
      return
    }
    if (photo && (!['image/jpeg', 'image/png'].includes(photo.type) || !photo.size || photo.size > 5 * 1024 * 1024)) {
      status.textContent = tr('Choose a JPEG or PNG up to 5 MiB.', 'Elige un archivo JPEG o PNG de hasta 5 MiB.')
      return
    }
    const controls = form.querySelectorAll('input, textarea, button')
    for (const control of controls) control.disabled = true
    try {
      const response = await fetch('/upload', { method: 'POST', body: photo || story,
        headers: { 'X-Owner-Consent': 'yes', 'Content-Type': photo?.type || 'text/plain' } })
      if (response.status !== 202) throw new Error()
      form.reset()
      status.textContent = tr('Held for review.', 'En revisión.')
    } catch {
      status.textContent = tr('Could not confirm receipt.', 'No se pudo confirmar la recepción.')
    } finally {
      for (const control of controls) control.disabled = false
    }
  }
}
