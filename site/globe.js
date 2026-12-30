// The sphere and the offline fallback use the same public domain land outlines.
function mountGlobe(host, places, describe, initial) {
  const canvas = host.querySelector('canvas')
  const buttons = [...host.querySelectorAll('button')]
  const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches
  let context
  try {
    context = canvas.getContext('webgl2', { alpha: true, antialias: true })
  } catch {
    // Some browser privacy policies block creation instead of returning null.
  }
  let selected = initial ?? 0
  function choose(i) {
    selected = i
    buttons.forEach((button, index) => button.setAttribute('aria-pressed', index === i))
    describe(i)
  }
  function fallback() {
    host.dataset.mode = 'map'
    const points = places.map(p => [p.lon, -p.lat])
    canvas.replaceWith(document.createElementNS('http://www.w3.org/2000/svg', 'svg'))
    const svg = host.querySelector('svg')
    svg.setAttribute('viewBox', '-180 -90 360 180')
    svg.innerHTML = `<path d="${coastline}" fill="#c6ae79" fill-rule="evenodd"/>
      <polyline points="${points.join(' ')}" stroke="#982931" stroke-width="1.4" fill="none"/>
      ${points.map(([x, y]) => `<circle cx="${x}" cy="${y}" r="2.5" fill="#982931"/>`).join('')}`
    buttons.forEach((button, index) => {
      button.removeAttribute('style')
      button.hidden = false
      button.onclick = () => choose(index)
    })
    choose(selected)
    return () => {}
  }
  if (!context || !window.THREE) return fallback()
  const T = window.THREE
  let renderer
  try {
    renderer = new T.WebGLRenderer({ canvas, context, antialias: true, alpha: true })
  } catch {
    return fallback()
  }
  host.dataset.mode = 'globe'
  renderer.setPixelRatio(Math.min(devicePixelRatio, 2))
  const scene = new T.Scene()
  const camera = new T.OrthographicCamera(-1.2, 1.2, 1.2, -1.2, .1, 12)
  camera.position.z = 6
  const earth = new T.Group()
  scene.add(earth)
  const sheet = document.createElement('canvas')
  sheet.width = 3072
  sheet.height = 1536
  const paper = sheet.getContext('2d')
  paper.fillStyle = '#dfd8b7'
  paper.fillRect(0, 0, sheet.width, sheet.height)
  paper.scale(sheet.width / 360, sheet.height / 180)
  paper.translate(180, 90)
  const land = new Path2D(coastline)
  paper.strokeStyle = '#92846055'
  paper.lineWidth = 1.2
  paper.stroke(land)
  paper.fillStyle = '#b29a68'
  paper.fill(land, 'evenodd')
  paper.strokeStyle = '#635233'
  paper.lineWidth = .19
  paper.stroke(land)
  paper.strokeStyle = '#715e4280'
  paper.lineWidth = .095
  for (let n = -180; n < 180; n += 10) {
    paper.beginPath()
    paper.moveTo(n, -90)
    paper.lineTo(n, 90)
    paper.moveTo(-180, n)
    paper.lineTo(180, n)
    paper.stroke()
  }
  // Faint, deterministic ink stipple keeps the map legible in print captures.
  let seed = 73
  const random = () => (seed = seed * 16807 % 2147483647) / 2147483647
  paper.fillStyle = '#65492320'
  for (let n = 0; n < 72000; n++) paper.fillRect(random() * 360 - 180, random() * 180 - 90, .23, .14)
  const texture = new T.CanvasTexture(sheet)
  texture.colorSpace = T.SRGBColorSpace
  const sphere = new T.Mesh(new T.SphereGeometry(1, 128, 80).rotateY(-Math.PI / 2),
    new T.MeshStandardMaterial({ map: texture, roughness: .86 }))
  earth.add(sphere)
  const sunlight = new T.DirectionalLight(0xfff4d9, 2.24)
  sunlight.position.set(-3, 4, 5)
  scene.add(sunlight, new T.AmbientLight(0xfff7e9, 1.6))
  const brass = new T.MeshStandardMaterial({ color: 0xc69854, roughness: .37, metalness: .32 })
  for (const [radius, width] of [[1.03, .013], [1.107, .008]]) {
    scene.add(new T.Mesh(new T.TorusGeometry(radius, width, 10, 210), brass))
  }
  const ticks = []
  for (let n = 0; n < 180; n++) {
    const angle = n * Math.PI / 90
    for (const r of [n % 5 ? 1.073 : 1.044, 1.096]) ticks.push(r * Math.cos(angle), r * Math.sin(angle), 0)
  }
  const marks = new T.BufferGeometry()
  marks.setAttribute('position', new T.Float32BufferAttribute(ticks, 3))
  scene.add(new T.LineSegments(marks, new T.LineBasicMaterial({ color: 0xd4ac69 })))
  const rad = Math.PI / 180
  const points = places.map(p => new T.Vector3(Math.cos(p.lat * rad) * Math.sin(p.lon * rad),
    Math.sin(p.lat * rad), Math.cos(p.lat * rad) * Math.cos(p.lon * rad)))
  const arcs = []
  for (const [i, a] of points.entries()) {
    if (!i) continue
    const b = points[i - 1]
    const angle = a.angleTo(b)
    if (angle < .00001) continue
    const axis = new T.Vector3().crossVectors(b, a)
    if (axis.lengthSq() < 1e-10) axis.crossVectors(b, new T.Vector3(0, 0, 1))
    if (axis.lengthSq() < 1e-10) axis.crossVectors(b, new T.Vector3(1, 0, 0))
    axis.normalize()
    const curve = new T.Curve()
    curve.getPoint = (t, v = new T.Vector3()) => v.copy(b).applyAxisAngle(axis, t * angle)
      .multiplyScalar(1.008 + Math.min(.18, angle / 6) * Math.sin(Math.PI * t))
    earth.add(new T.Mesh(new T.TubeGeometry(curve, 72, .005, 7, false), new T.MeshBasicMaterial({ color: 0x9b2726 })))
    const bead = new T.Mesh(new T.SphereGeometry(.017, 12, 8), new T.MeshBasicMaterial({ color: 0xffe08d }))
    earth.add(bead)
    arcs.push({ curve, bead })
  }
  const center = points[initial] ?? points.reduce((acc, p) => acc.add(p), new T.Vector3()).normalize()
  let lon = Math.atan2(center.x, center.z)
  let lat = Math.asin(center.y)
  let goalLon = lon
  let goalLat = lat
  let dragging
  let frame
  let onscreen = true
  let dirty = true
  let last = 0
  function draw(now) {
    frame = 0
    if (!onscreen) return
    const blend = reduced ? 1 : 1 - Math.exp(-Math.min(60, now - last) / 135)
    last = now
    lon += (goalLon - lon) * blend
    lat += (goalLat - lat) * blend
    earth.rotation.set(lat, -lon, 0, 'XYZ')
    for (const { curve, bead } of arcs) curve.getPoint(reduced ? .5 : (now / 4900) % 1, bead.position)
    const moving = Math.abs(goalLat - lat) + Math.abs(goalLon - lon) > .0001
    if (dirty || moving) {
      // Stable placement order and constant hit areas. Hover changes only ink,
      // never the geometry under a pointer in a tight cluster.
      const used = []
      for (const [i, point] of points.entries()) {
        const v = point.clone().applyEuler(earth.rotation)
        const button = buttons[i]
        button.hidden = v.z < .02
        if (button.hidden) continue
        const radius = canvas.clientWidth / 2.4
        const x = (1.2 + v.x) * radius
        const y = (1.2 - v.y) * radius
        let left = x
        let top = y
        for (let n = 1; n < 160 && (left < 15 || top < 15 || left > canvas.clientWidth - 15 ||
          top > canvas.clientHeight - 15 || used.some(([a, b]) => Math.hypot(a - left, b - top) < 31)); n++) {
          const d = 33 * Math.ceil(Math.sqrt(n / 7))
          left = x + Math.cos(n * 2.4) * d
          top = y + Math.sin(n * 2.4) * d
        }
        used.push([left, top])
        button.style.left = `${left}px`
        button.style.top = `${top}px`
        button.style.setProperty('--stem', `${Math.hypot(left - x, top - y)}px`)
        button.style.setProperty('--turn', `${Math.atan2(y - top, x - left)}rad`)
      }
      dirty = moving
    }
    renderer.render(scene, camera)
    if (moving || (!reduced && arcs.length)) schedule()
  }
  function schedule() {
    if (!frame && onscreen) frame = requestAnimationFrame(draw)
  }
  function fly(i) {
    choose(i)
    const delta = places[i].lon * rad - lon
    goalLon = lon + Math.atan2(Math.sin(delta), Math.cos(delta))
    goalLat = places[i].lat * rad
    dirty = true
    schedule()
  }
  buttons.forEach((button, i) => { button.onclick = () => fly(i) })
  canvas.onpointerdown = event => {
    canvas.setPointerCapture(event.pointerId)
    dragging = [event.clientX, event.clientY, lon, lat]
  }
  canvas.onpointermove = event => {
    if (!dragging) return
    const scale = 3 / canvas.clientWidth
    goalLon = dragging[2] - (event.clientX - dragging[0]) * scale
    goalLat = Math.max(-1.5, Math.min(1.5, dragging[3] + (event.clientY - dragging[1]) * scale))
    dirty = true
    schedule()
  }
  canvas.onlostpointercapture = () => { dragging = null }
  const resize = new ResizeObserver(() => {
    renderer.setSize(canvas.clientWidth, canvas.clientWidth, false)
    dirty = true
    schedule()
  })
  resize.observe(canvas)
  const observe = new IntersectionObserver(([entry]) => {
    onscreen = entry.isIntersecting
    schedule()
  })
  observe.observe(host)
  function dispose() {
    resize.disconnect()
    observe.disconnect()
    cancelAnimationFrame(frame)
    scene.traverse(obj => {
      obj.geometry?.dispose()
      obj.material?.dispose()
    })
    texture.dispose()
    renderer.dispose()
  }
  canvas.addEventListener('webglcontextlost', () => {
    dispose()
    fallback()
  }, { once: true })
  choose(selected)
  schedule()
  return dispose
}
