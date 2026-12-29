if (location.hash === '#audit') window.addEventListener('load', async () => {
  await document.fonts.ready
  const pages = [...document.querySelectorAll('.sheet')]
  const fits = pages.every(p => p.scrollHeight <= p.clientHeight && p.scrollWidth <= p.clientWidth &&
    p.offsetWidth === 720 && p.offsetHeight === 960)
  const fonts = [...document.fonts].every(font => font.status !== 'error') &&
    document.fonts.check('12pt serif') && document.fonts.check('12pt sans-serif')
  if (fits && fonts && [...document.images].every(i => i.complete && i.naturalWidth)) {
    document.body.dataset.checked = pages.length
  }
})
