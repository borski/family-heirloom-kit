const promptText = 'Read https://raw.githubusercontent.com/borski/family-heirloom-kit/main/llms.txt and follow the privacy rules. Ask about the person, research question and consent limits first. Help me build and verify a local edition. Do not send, upload or publish anything.'
const themes = { vilna: 'vilna-press', nordic: 'nordic-clay', classic: 'classic-folio' }
for (const button of document.querySelectorAll('[data-edition]')) {
  button.onclick = () => {
    const edition = button.dataset.edition
    document.documentElement.dataset.theme = themes[edition]
    document.querySelector('#live').href = `demo/${edition}/`
    document.querySelector('#cover').href = `demo/book-${edition}.pdf`
    document.querySelector('.preview iframe').src = `demo/${edition}/index.html`
    for (const b of document.querySelectorAll('[data-edition]')) b.setAttribute('aria-pressed', b === button)
  }
}
document.querySelector('#copy').onclick = async () => {
  const result = document.querySelector('#result')
  try {
    await navigator.clipboard.writeText(promptText)
    result.textContent = 'Prompt copied. Paste it into your agent.'
  } catch {
    document.querySelector('#fallback').hidden = false
    const text = document.querySelector('textarea')
    text.value = promptText
    text.select()
    result.textContent = 'Clipboard unavailable. Copy the selected text below.'
  }
}
