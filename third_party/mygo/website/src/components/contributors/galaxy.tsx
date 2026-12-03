import * as React from "react"

import { areasOf, authorsOf, avatarOf, kinds, subtree, type Area, type Model, type Person, type Star } from "@/lib/contributors"

export type Mode = "kinds" | "owners"

/** What the pointer is over, where, in the canvas's pixels. */
export type Hover = { x: number; y: number; star?: Star; area?: Area } | null

type Props = {
  model: Model
  mode: Mode
  area: Area | null
  person: Person | null
  /** The time stars show up to: those added later don't, yet. */
  time: React.RefObject<number>
  /** How much of the canvas's right a panel covers, which the camera frames around. */
  inset: number
  onHover: (hover: Hover) => void
  onSelect: (area: Area) => void
  /** A plain scroll over the galaxy, which scrolls the page rather than zooming. */
  onScroll?: () => void
}

const day = 86400

/**
 * The repository as a galaxy: each directory a node and each file a star
 * around it, in the color of its language or of who wrote most of it. The
 * camera frames what is selected, and turns slowly while nothing is. Drawn
 * on a canvas each frame, the stars additively, as light adds up.
 */
export function Galaxy(props: Props) {
  const canvasRef = React.useRef<HTMLCanvasElement>(null)
  const live = React.useRef(props)
  live.current = props
  // A new selection frames itself: the reader's own zoom and pan go.
  const reset = React.useRef(() => {})
  React.useEffect(() => {
    reset.current()
  }, [props.area, props.person])

  React.useEffect(() => {
    const canvas = canvasRef.current!
    const ctx = canvas.getContext("2d")!
    const { model } = props
    const reduce = matchMedia("(prefers-reduced-motion: reduce)").matches

    let w = 0
    let h = 0
    let dpr = 1
    let background: HTMLCanvasElement | null = null
    const cam = { x: 0, y: 0, zoom: 0, turn: 0 }
    const user = { zoom: 1, x: 0, y: 0 }
    reset.current = () => {
      Object.assign(user, { zoom: 1, x: 0, y: 0 })
    }
    let hovered: Hover = null
    let drag: { x: number; y: number; moved: boolean } | null = null

    // Where each star and area last showed, for the pointer.
    const starX = new Float32Array(model.stars.length)
    const starY = new Float32Array(model.stars.length)
    const areaList = [...model.areas.values()]
    const areaX = new Float32Array(areaList.length)
    const areaY = new Float32Array(areaList.length)
    const subtrees = new Map<Area, Set<Area>>()
    const inside = (a: Area) => {
      let s = subtrees.get(a)
      if (!s) subtrees.set(a, (s = new Set(subtree(a))))
      return s
    }

    const sprites = new Map<string, HTMLCanvasElement>()
    const avatars = new Map<number, HTMLImageElement>()
    const avatar = (id: number) => {
      let img = avatars.get(id)
      if (!img) {
        img = new Image()
        img.decoding = "async"
        const src = avatarOf(model.byId[id]!, 64)
        if (src) img.src = src
        avatars.set(id, img)
      }
      return img.complete && img.naturalWidth > 0 ? img : null
    }

    const resize = () => {
      const r = canvas.getBoundingClientRect()
      dpr = Math.min(devicePixelRatio || 1, 2)
      w = r.width
      h = r.height
      canvas.width = Math.round(w * dpr)
      canvas.height = Math.round(h * dpr)
      background = paintBackground(canvas.width, canvas.height)
    }
    const observer = new ResizeObserver(resize)
    observer.observe(canvas)
    resize()

    const project = (x: number, y: number, out: { x: number; y: number }) => {
      const p = live.current
      const c = Math.cos(cam.turn)
      const s = Math.sin(cam.turn)
      const z = cam.zoom * user.zoom
      const dx = x - cam.x
      const dy = y - cam.y
      out.x = (w - p.inset) / 2 + (dx * c - dy * s) * z + user.x
      out.y = h / 2 + (dx * s + dy * c) * z + user.y
      return out
    }
    const pt = { x: 0, y: 0 }
    const pt2 = { x: 0, y: 0 }

    let last = performance.now()
    let frame = 0
    const draw = (now: number) => {
      frame = requestAnimationFrame(draw)
      if (w === 0 || h === 0) return
      const dt = Math.min(0.1, (now - last) / 1000)
      last = now
      const p = live.current
      const time = p.time.current
      const focus = p.area ? inside(p.area) : null
      const touched = (s: Star) => !p.person || s.authors.has(p.person.id)

      // Turn while nothing holds the eye.
      if (!reduce && !focus && !p.person && !drag && !hovered) cam.turn += dt * 0.012

      // Frame what is selected: most of its stars, a stray branch or two
      // left out, in the part of the canvas the panel leaves.
      const c = Math.cos(cam.turn)
      const s = Math.sin(cam.turn)
      const xs: number[] = []
      const ys: number[] = []
      for (const star of model.stars) {
        if (star.born > time || (focus && !focus.has(star.area)) || !touched(star)) continue
        xs.push(star.x * c - star.y * s)
        ys.push(star.x * s + star.y * c)
      }
      // The selected area's node too, with the ring of its writers.
      if (p.area) {
        const ring = Math.sqrt(p.area.count) * 4.6 + 30
        for (let i = 0; i < 8; i++) {
          const x = p.area.x + Math.cos((i / 8) * Math.PI * 2) * ring
          const y = p.area.y + Math.sin((i / 8) * Math.PI * 2) * ring
          for (let j = 0; j < Math.max(1, xs.length / 40); j++) {
            xs.push(x * c - y * s)
            ys.push(x * s + y * c)
          }
        }
      }
      if (xs.length === 0) {
        xs.push(0)
        ys.push(0)
      }
      xs.sort((a, b) => a - b)
      ys.sort((a, b) => a - b)
      const cut = Math.floor(xs.length * 0.02)
      const minX = xs[cut]! - 16
      const maxX = xs[xs.length - 1 - cut]! + 16
      const minY = ys[cut]! - 16
      const maxY = ys[ys.length - 1 - cut]! + 16
      const zoom = Math.min(6, Math.min((w - p.inset) * 0.86 / Math.max(maxX - minX, 80), h * 0.86 / Math.max(maxY - minY, 80)))
      const mx = (minX + maxX) / 2
      const my = (minY + maxY) / 2
      const tx = mx * c + my * s
      const ty = -mx * s + my * c
      const k = cam.zoom === 0 ? 1 : 1 - Math.exp(-dt * 2.6)
      cam.zoom = Math.exp(Math.log(cam.zoom || zoom) + (Math.log(zoom) - Math.log(cam.zoom || zoom)) * k)
      cam.x += (tx - cam.x) * k
      cam.y += (ty - cam.y) * k
      const z = cam.zoom * user.zoom

      ctx.setTransform(1, 0, 0, 1, 0, 0)
      ctx.globalCompositeOperation = "source-over"
      if (background) ctx.drawImage(background, 0, 0)
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0)

      // The branches, dim, and those of the selection bright.
      const lit = new Path2D()
      const dim = new Path2D()
      areaList.forEach((a, i) => {
        project(a.x, a.y, pt)
        areaX[i] = pt.x
        areaY[i] = pt.y
        if (!a.parent || a.born > time) return
        project(a.parent.x, a.parent.y, pt2)
        const path = focus?.has(a) ? lit : dim
        path.moveTo(pt2.x, pt2.y)
        path.lineTo(pt.x, pt.y)
      })
      ctx.lineWidth = Math.max(0.6, Math.min(1.4, z * 0.8))
      ctx.strokeStyle = focus || p.person ? "rgba(140,170,255,0.07)" : "rgba(140,170,255,0.16)"
      ctx.stroke(dim)
      ctx.strokeStyle = "rgba(170,200,255,0.42)"
      ctx.stroke(lit)

      // The stars.
      ctx.globalCompositeOperation = "lighter"
      const r = Math.max(0.9, Math.min(5, 1.5 * z))
      model.stars.forEach((star, i) => {
        project(star.x, star.y, pt)
        starX[i] = pt.x
        starY[i] = pt.y
        if (star.born > time) {
          starX[i] = -1e9
          return
        }
        let color = p.mode === "kinds" || star.owner < 0 ? kinds[star.kind]!.color : model.byId[star.owner]!.color
        let alpha = 0.9
        let size = r
        if (focus && !focus.has(star.area)) alpha = 0.1
        if (p.person) {
          if (touched(star)) {
            color = p.person.color
            size *= 1.5
          } else alpha = 0.06
        }
        // Stars just born, while the history plays, flare.
        const age = (time - star.born) / day
        if (time < model.end && age < 1.5) size *= 1 + 2 * (1 - age / 1.5)
        if (hovered?.star === star) size *= 2.2
        if (pt.x < -20 || pt.y < -20 || pt.x > w + 20 || pt.y > h + 20) return
        ctx.globalAlpha = alpha
        ctx.drawImage(spriteOf(sprites, color), pt.x - size * 4, pt.y - size * 4, size * 8, size * 8)
      })
      ctx.globalAlpha = 1
      ctx.globalCompositeOperation = "source-over"

      // Who writes the selected area, around it, with beams to the files
      // each wrote the most of; or the selected person, among theirs.
      if (p.area && p.area.born <= time) {
        project(p.area.x, p.area.y, pt)
        const ax = pt.x
        const ay = pt.y
        const ring = Math.max(46, Math.min(140, Math.sqrt(p.area.count) * 4.6 * z + 34))
        const top = authorsOf(p.area)
          .filter(([id]) => !model.byId[id]!.bot)
          .slice(0, 6)
        top.forEach(([id], j) => {
          const angle = -Math.PI / 2 + (j / top.length) * Math.PI * 2 + now / 9000
          const x = ax + Math.cos(angle) * ring
          const y = ay + Math.sin(angle) * ring
          beams(ctx, model, focus!, id, x, y, starX, starY, model.byId[id]!.color, time)
          drawAvatar(ctx, avatar(id), model.byId[id]!, x, y, j === 0 ? 15 : 12)
        })
      } else if (p.person) {
        let sx = 0
        let sy = 0
        let n = 0
        model.stars.forEach((star, i) => {
          if (star.born <= time && touched(star)) {
            sx += starX[i]!
            sy += starY[i]!
            n++
          }
        })
        if (n > 0) {
          // Beams to the areas they work in the most.
          const x = sx / n
          const y = sy / n
          const top = areasOf(p.person, model.root).slice(0, 8)
          const most = top[0]?.[1].commits ?? 1
          ctx.globalCompositeOperation = "lighter"
          for (const [a, st] of top) {
            if (a.born > time) continue
            project(a.x, a.y, pt)
            const g = ctx.createLinearGradient(x, y, pt.x, pt.y)
            g.addColorStop(0, withAlpha(p.person.color, 0.7))
            g.addColorStop(1, withAlpha(p.person.color, 0.15))
            ctx.strokeStyle = g
            ctx.lineWidth = 1 + 3 * (st.commits / most)
            ctx.beginPath()
            ctx.moveTo(x, y)
            ctx.lineTo(pt.x, pt.y)
            ctx.stroke()
          }
          ctx.globalCompositeOperation = "source-over"
          drawAvatar(ctx, avatar(p.person.id), p.person, x, y, 18)
        }
      }

      // The names of the areas: the top ones, and those inside the selection.
      ctx.font = "500 11px 'Geist Variable', system-ui, sans-serif"
      ctx.textBaseline = "middle"
      areaList.forEach((a, i) => {
        if (a.born > time || a.depth === 0) return
        const shown = p.area ? a === p.area || a.parent === p.area : a.depth === 1 && a.count >= 12
        if (!shown) return
        const x = areaX[i]!
        const y = areaY[i]!
        const out = a.angle + cam.turn
        const ox = Math.cos(out) * 9
        const oy = Math.sin(out) * 9
        ctx.textAlign = ox > 2 ? "left" : ox < -2 ? "right" : "center"
        ctx.fillStyle = a === p.area ? "rgba(255,255,255,0.95)" : "rgba(220,228,255,0.62)"
        ctx.fillText(a === p.area ? a.path : a.name, x + ox, y + oy)
      })
    }
    frame = requestAnimationFrame(draw)

    const hit = (x: number, y: number): Hover => {
      let best = -1
      let dist = 10 * 10
      for (let i = 0; i < starX.length; i++) {
        const dx = starX[i]! - x
        const dy = starY[i]! - y
        const d = dx * dx + dy * dy
        if (d < dist) {
          dist = d
          best = i
        }
      }
      let area = -1
      let areaDist = 9 * 9
      const time = live.current.time.current
      for (let i = 0; i < areaX.length; i++) {
        if (areaList[i]!.born > time) continue
        const dx = areaX[i]! - x
        const dy = areaY[i]! - y
        const d = dx * dx + dy * dy
        if (d < areaDist) {
          areaDist = d
          area = i
        }
      }
      if (area >= 0 && areaDist <= dist) return { x, y, area: areaList[area]! }
      if (best >= 0) return { x, y, star: model.stars[best]! }
      return null
    }
    const local = (e: PointerEvent | WheelEvent | MouseEvent) => {
      const r = canvas.getBoundingClientRect()
      return { x: e.clientX - r.left, y: e.clientY - r.top }
    }
    const onMove = (e: PointerEvent) => {
      const at = local(e)
      if (drag && e.pointerType === "mouse") {
        const dx = at.x - drag.x
        const dy = at.y - drag.y
        if (Math.abs(dx) + Math.abs(dy) > 3) drag.moved = true
        if (drag.moved) {
          user.x += dx
          user.y += dy
          drag.x = at.x
          drag.y = at.y
          canvas.style.cursor = "grabbing"
          return
        }
      }
      hovered = hit(at.x, at.y)
      canvas.style.cursor = hovered ? "pointer" : "grab"
      live.current.onHover(hovered)
    }
    const onDown = (e: PointerEvent) => {
      const at = local(e)
      drag = { ...at, moved: false }
    }
    const onUp = (e: PointerEvent) => {
      const at = local(e)
      if (drag && !drag.moved) {
        const target = hit(at.x, at.y)
        const area = target?.area ?? target?.star?.area
        if (area) live.current.onSelect(area)
      }
      drag = null
      canvas.style.cursor = hovered ? "pointer" : "grab"
    }
    const onLeave = () => {
      hovered = null
      drag = null
      live.current.onHover(null)
    }
    // Zoom toward the pointer with ⌘ or Ctrl held, or a trackpad's pinch,
    // which browsers report as a wheel with Ctrl held: a plain scroll
    // scrolls the page, and asks for the hint.
    const onWheel = (e: WheelEvent) => {
      if (!e.ctrlKey && !e.metaKey) {
        if (Math.abs(e.deltaY) > Math.abs(e.deltaX)) live.current.onScroll?.()
        return
      }
      e.preventDefault()
      const at = local(e)
      const old = user.zoom
      const delta = e.deltaY * (e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? h : 1)
      user.zoom = Math.max(0.3, Math.min(12, user.zoom * Math.exp(-delta * (e.ctrlKey ? 0.01 : 0.0025))))
      const f = user.zoom / old
      const cx = (w - live.current.inset) / 2
      const cy = h / 2
      user.x = at.x - cx - (at.x - cx - user.x) * f
      user.y = at.y - cy - (at.y - cy - user.y) * f
    }
    const onDouble = () => reset.current()
    canvas.addEventListener("pointermove", onMove)
    canvas.addEventListener("pointerdown", onDown)
    canvas.addEventListener("pointerup", onUp)
    canvas.addEventListener("pointerleave", onLeave)
    canvas.addEventListener("wheel", onWheel, { passive: false })
    canvas.addEventListener("dblclick", onDouble)
    canvas.style.cursor = "grab"
    return () => {
      cancelAnimationFrame(frame)
      observer.disconnect()
      canvas.removeEventListener("pointermove", onMove)
      canvas.removeEventListener("pointerdown", onDown)
      canvas.removeEventListener("pointerup", onUp)
      canvas.removeEventListener("pointerleave", onLeave)
      canvas.removeEventListener("wheel", onWheel)
      canvas.removeEventListener("dblclick", onDouble)
    }
    // The model is the galaxy; the rest the frames read as they draw.
  }, [props.model])

  return <canvas ref={canvasRef} className="absolute inset-0 h-full w-full" style={{ touchAction: "pan-y" }} aria-hidden />
}

/** Beams from (x, y) to the stars of an area its author wrote the most of. */
function beams(ctx: CanvasRenderingContext2D, model: Model, focus: Set<Area>, id: number, x: number, y: number, starX: Float32Array, starY: Float32Array, color: string, time: number) {
  ctx.globalCompositeOperation = "lighter"
  ctx.lineWidth = 0.8
  let n = 0
  model.stars.forEach((star, i) => {
    if (star.owner !== id || star.born > time || !focus.has(star.area) || n >= 60) return
    n++
    const g = ctx.createLinearGradient(x, y, starX[i]!, starY[i]!)
    g.addColorStop(0, withAlpha(color, 0.5))
    g.addColorStop(1, withAlpha(color, 0.04))
    ctx.strokeStyle = g
    ctx.beginPath()
    ctx.moveTo(x, y)
    ctx.lineTo(starX[i]!, starY[i]!)
    ctx.stroke()
  })
  ctx.globalCompositeOperation = "source-over"
}

function drawAvatar(ctx: CanvasRenderingContext2D, img: HTMLImageElement | null, person: Person, x: number, y: number, r: number) {
  ctx.save()
  ctx.shadowColor = withAlpha(person.color, 0.8)
  ctx.shadowBlur = 16
  ctx.beginPath()
  ctx.arc(x, y, r + 2, 0, Math.PI * 2)
  ctx.fillStyle = person.color
  ctx.fill()
  ctx.restore()
  ctx.save()
  ctx.beginPath()
  ctx.arc(x, y, r, 0, Math.PI * 2)
  ctx.clip()
  if (img) ctx.drawImage(img, x - r, y - r, r * 2, r * 2)
  else {
    ctx.fillStyle = "#1e2440"
    ctx.fillRect(x - r, y - r, r * 2, r * 2)
    ctx.fillStyle = "white"
    ctx.font = `600 ${Math.round(r)}px system-ui, sans-serif`
    ctx.textAlign = "center"
    ctx.textBaseline = "middle"
    ctx.fillText((person.name[0] ?? "?").toUpperCase(), x, y + 1)
  }
  ctx.restore()
}

/** A star of a color: a white-hot core in a halo of it, drawn once and stamped many times. */
function spriteOf(sprites: Map<string, HTMLCanvasElement>, color: string) {
  let s = sprites.get(color)
  if (s) return s
  s = document.createElement("canvas")
  s.width = s.height = 64
  const g = s.getContext("2d")!
  const grad = g.createRadialGradient(32, 32, 0, 32, 32, 32)
  grad.addColorStop(0, "rgba(255,255,255,1)")
  grad.addColorStop(0.1, withAlpha(color, 1))
  grad.addColorStop(0.24, withAlpha(color, 0.45))
  grad.addColorStop(0.5, withAlpha(color, 0.1))
  grad.addColorStop(1, withAlpha(color, 0))
  g.fillStyle = grad
  g.fillRect(0, 0, 64, 64)
  sprites.set(color, s)
  return s
}

/** A color of the page (#rrggbb or hsl(…)) with an alpha. */
export function withAlpha(color: string, a: number) {
  if (color.startsWith("#")) {
    const n = parseInt(color.slice(1), 16)
    return `rgba(${n >> 16},${(n >> 8) & 255},${n & 255},${a})`
  }
  return color.replace(/\)$/, ` / ${a})`)
}

/** Deep space: a dark nebula and faint stars, painted once for each size. */
function paintBackground(width: number, height: number) {
  const c = document.createElement("canvas")
  c.width = width
  c.height = height
  const g = c.getContext("2d")!
  g.fillStyle = "#04050c"
  g.fillRect(0, 0, width, height)
  const glow = (x: number, y: number, r: number, color: string) => {
    const grad = g.createRadialGradient(x, y, 0, x, y, r)
    grad.addColorStop(0, color)
    grad.addColorStop(1, "rgba(0,0,0,0)")
    g.fillStyle = grad
    g.fillRect(0, 0, width, height)
  }
  glow(width * 0.28, height * 0.3, Math.max(width, height) * 0.55, "rgba(88,40,160,0.22)")
  glow(width * 0.72, height * 0.72, Math.max(width, height) * 0.5, "rgba(14,120,160,0.16)")
  glow(width * 0.45, height * 0.5, Math.max(width, height) * 0.35, "rgba(40,60,140,0.18)")
  let seed = 7
  const rand = () => ((seed = (seed * 16807) % 2147483647) - 1) / 2147483646
  const n = Math.round((width * height) / 2600)
  for (let i = 0; i < n; i++) {
    const a = rand() * rand() * 0.8
    g.fillStyle = `rgba(210,220,255,${a})`
    const size = rand() < 0.04 ? 2 : 1
    g.fillRect(rand() * width, rand() * height, size, size)
  }
  return c
}
