// Only private site bundles include this form. The public showcase never
// receives intake code, an upload endpoint or the authenticated Worker.
function mountIntake(footer, tr) {
  footer.insertAdjacentHTML('beforeend', `<details><summary>${tr('Contribute', 'Colaborar')}</summary>
    <form id="intake"><p><label>${tr('Photo', 'Foto')} (PNG, JPEG, 5 MiB) <input type="file" accept="image/jpeg,image/png"></label></p>
    <p><label>${tr('Or a story', 'O una historia')} <textarea maxlength="16000"></textarea></label></p>
    <p><label><input type="checkbox" required> ${tr('I own this and consent to private review, including any photo metadata.', 'Es mío y acepto la revisión privada, incluidos los metadatos.')}</label></p>
    <button>${tr('Send for review', 'Enviar a revisión')}</button> <output aria-live="polite"></output></form></details>`)
  const form = footer.querySelector('#intake')
  form.onsubmit = async event => {
    event.preventDefault()
    const photo = form.querySelector('input').files[0]
    const story = form.querySelector('textarea').value.trim()
    const status = form.querySelector('output')
    if (!!photo === !!story) {
      status.textContent = tr('Choose one photo or one story.', 'Elige una foto o una historia.')
      return
    }
    if (photo && (!['image/jpeg', 'image/png'].includes(photo.type) || !photo.size || photo.size > 5 * 1024 * 1024)) {
      status.textContent = tr('Choose a JPEG or PNG up to 5 MiB.', 'Elige un archivo JPEG o PNG de hasta 5 MiB.')
      return
    }
    form.querySelector('button').disabled = true
    try {
      const response = await fetch('/upload', { method: 'POST', body: photo || story,
        headers: { 'X-Owner-Consent': 'yes', 'Content-Type': photo?.type || 'text/plain' } })
      if (response.status !== 202) throw new Error()
      form.reset()
      status.textContent = tr('Held for review.', 'En revisión.')
    } catch {
      status.textContent = tr('Could not confirm receipt.', 'No se pudo confirmar la recepción.')
    } finally {
      form.querySelector('button').disabled = false
    }
  }
}
