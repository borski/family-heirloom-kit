if (location.hash === '#audit') window.addEventListener('load', async () => {
  await document.fonts.ready
  const sheets = [...document.querySelectorAll('.sheet')]
  const fits = sheets.every(p => {
    const bounds = p.getBoundingClientRect()
    return p.scrollHeight <= p.clientHeight && p.scrollWidth <= p.clientWidth &&
      p.offsetWidth === 816 && p.offsetHeight === 1056 &&
      [...p.querySelectorAll('section, header, footer, figure, img, aside, p, h1, h2, table')].every(child => {
        const r = child.getBoundingClientRect()
        return !r.width || (r.left >= bounds.left - 1 && r.right <= bounds.right + 1 &&
          r.top >= bounds.top - 1 && r.bottom <= bounds.bottom + 1)
      })
  })
  const fonts = [...document.fonts].every(font => font.status !== 'error') &&
    document.fonts.check('12pt serif') && document.fonts.check('12pt sans-serif')
  if (fits && fonts && [...document.images].every(i => i.complete && i.naturalWidth &&
    i.naturalWidth * 96 >= i.clientWidth * 150 && i.naturalHeight * 96 >= i.clientHeight * 150)) {
    document.body.dataset.checked = sheets.length
  }
  document.body.replaceChildren()
})
