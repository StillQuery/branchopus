<script lang="ts">
export interface TreeNode {
  id: number
  parentId: number
  name: string
  path: string
  extension: string
  kind: 'directory' | 'file'
  depth: number
  matched: boolean
  hiddenMatches: number
  leafCount: number
}
</script>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'

const props = defineProps<{ nodes: TreeNode[]; autoExpand: boolean; maxDepth: number; revision: number; depthRevision: number; filtered: boolean }>()
const emit = defineEmits<{ expand: [node: TreeNode]; context: [node: TreeNode, x: number, y: number]; canvasContext: [x: number, y: number] }>()
const canvas = ref<HTMLCanvasElement | null>(null)
const tooltipElement = ref<HTMLDivElement | null>(null)

interface TooltipState { node: TreeNode; x: number; y: number }
const tooltip = ref<TooltipState | null>(null)

interface PlacedNode extends TreeNode { x: number; y: number; hitWidth: number; hasRenderedChildren: boolean }
let placed: PlacedNode[] = []
let byID = new Map<number, PlacedNode>()
let ctx: CanvasRenderingContext2D | null = null
let frame = 0
let width = 0
let height = 0
let dpr = 1
let scale = 1
let offsetX = 72
let offsetY = 70
let dragging = false
let moved = false
let lastX = 0
let lastY = 0
let hoverID = -1
let resizeObserver: ResizeObserver | null = null
let expanded = new Set<number>()
let depthPresetPending = true
let queryExpandPending = false
let fitPending = true
let anchorNodeID: number | null = null
let tooltipTimer = 0
let tooltipTargetID = -1
let tooltipPointerX = 0
let tooltipPointerY = 0

function hideTooltip() {
  window.clearTimeout(tooltipTimer)
  tooltipTimer = 0
  tooltipTargetID = -1
  tooltip.value = null
}

function placeTooltip(node: TreeNode) {
  const element = tooltipElement.value
  const margin = 10
  const gapX = 14
  const gapY = 16
  const tooltipWidth = element?.offsetWidth || 360
  const tooltipHeight = element?.offsetHeight || 82
  const preferredX = tooltipPointerX + gapX + tooltipWidth <= window.innerWidth - margin
    ? tooltipPointerX + gapX
    : tooltipPointerX - tooltipWidth - gapX
  const preferredY = tooltipPointerY + gapY + tooltipHeight <= window.innerHeight - margin
    ? tooltipPointerY + gapY
    : tooltipPointerY - tooltipHeight - gapY
  tooltip.value = {
    node,
    x: Math.max(margin, Math.min(preferredX, window.innerWidth - tooltipWidth - margin)),
    y: Math.max(margin, Math.min(preferredY, window.innerHeight - tooltipHeight - margin)),
  }
}

async function showTooltip(node: TreeNode) {
  placeTooltip(node)
  await nextTick()
  if (tooltip.value?.node.id === node.id) placeTooltip(node)
}

function updateTooltip(node: TreeNode | undefined, event: PointerEvent) {
  tooltipPointerX = event.clientX
  tooltipPointerY = event.clientY
  if (!node) {
    hideTooltip()
    return
  }
  if (tooltip.value?.node.id === node.id) {
    placeTooltip(node)
    return
  }
  if (tooltipTargetID === node.id) return
  window.clearTimeout(tooltipTimer)
  tooltip.value = null
  tooltipTargetID = node.id
  tooltipTimer = window.setTimeout(() => {
    tooltipTimer = 0
    if (!dragging && tooltipTargetID === node.id) showTooltip(node)
  }, 320)
}

function nodeMeta(node: TreeNode) {
  if (node.kind === 'directory') {
    const suffix = props.filtered ? '个匹配文件' : '个文件'
    return `文件夹 · ${node.leafCount.toLocaleString()}${suffix}`
  }
  if (!node.extension || node.extension === '无扩展名') return '无扩展名文件'
  return `${node.extension.replace(/^\./, '').toUpperCase()} 文件`
}

function buildSortedChildren() {
  const children = new Map<number, TreeNode[]>()
  for (const node of props.nodes) {
    if (!children.has(node.parentId)) children.set(node.parentId, [])
    children.get(node.parentId)!.push(node)
  }
  for (const list of children.values()) {
    list.sort((a, b) => a.kind === b.kind ? a.name.localeCompare(b.name, 'zh-CN') : a.kind === 'directory' ? -1 : 1)
  }
  return children
}

function layout() {
  const children = buildSortedChildren()

  const prevByID = byID
  const prevAnchor = !fitPending && anchorNodeID !== null ? prevByID.get(anchorNodeID) : undefined
  placed = []
  byID = new Map()
  const root = props.nodes.find(node => node.parentId < 0)
  if (!root) return
  if (queryExpandPending) {
    // Expand only branches that actually lead to a visible result. A folder
    // that is itself the deepest match stays closed instead of suggesting
    // that its unrelated children are part of the search result.
    expanded = new Set(props.nodes
      .filter(node => node.kind === 'directory' && (children.get(node.id)?.length || 0) > 0)
      .map(node => node.id))
    queryExpandPending = false
    depthPresetPending = false
  } else if (depthPresetPending) {
    expanded = new Set()
    const applyPreset = (node: TreeNode, visualDepth: number) => {
      if (node.kind === 'directory' && (props.maxDepth <= 0 || visualDepth < props.maxDepth - 1)) expanded.add(node.id)
      for (const child of children.get(node.id) || []) applyPreset(child, visualDepth + 1)
    }
    applyPreset(root, 0)
    depthPresetPending = false
  }
  let leafY = 0
  const visit = (node: TreeNode, visualDepth = 0): number => {
    const kids = expanded.has(node.id) ? (children.get(node.id) || []) : []
    let y: number
    if (kids.length === 0) {
      y = leafY * 34
      leafY++
    } else {
      const ys = kids.map(child => visit(child, visualDepth + 1))
      y = (ys[0] + ys[ys.length - 1]) / 2
    }
    const item: PlacedNode = {
      ...node,
      x: visualDepth * 218,
      y,
      hitWidth: prevByID.get(node.id)?.hitWidth ?? (Math.min(node.name.length, 25) * 8 + 35),
      hasRenderedChildren: kids.length > 0,
    }
    placed.push(item)
    byID.set(item.id, item)
    return y
  }
  visit(root)
  if (fitPending) {
    fitToView()
  } else {
    if (prevAnchor) {
      const nextAnchor = byID.get(prevAnchor.id)
      if (nextAnchor) {
        offsetX += (prevAnchor.x - nextAnchor.x) * scale
        offsetY += (prevAnchor.y - nextAnchor.y) * scale
      }
    }
    drawSoon()
  }
}

function fitToView() {
  if (!placed.length || !width || !height) return
  const maxX = Math.max(...placed.map(n => n.x)) + 190
  const maxY = Math.max(...placed.map(n => n.y)) + 40
  scale = Math.min(1, Math.max(0.22, Math.min((width - 100) / Math.max(maxX, 1), (height - 100) / Math.max(maxY, 1))))
  offsetX = 58
  const root = placed.find(node => node.parentId < 0)
  offsetY = root ? height / 2 - root.y * scale : 52
  fitPending = false
  drawSoon()
}

function resetView() {
  anchorNodeID = null
  fitPending = true
  fitToView()
}

function resize() {
  const el = canvas.value
  if (!el) return
  const rect = el.getBoundingClientRect()
  width = rect.width
  height = rect.height
  dpr = Math.min(window.devicePixelRatio || 1, 2)
  el.width = Math.round(width * dpr)
  el.height = Math.round(height * dpr)
  ctx = el.getContext('2d')
  if (fitPending) fitToView()
  else drawSoon()
}

function drawSoon() {
  if (frame) return
  frame = requestAnimationFrame(() => { frame = 0; draw() })
}

interface RenderTreeOptions {
  renderScale: number
  cullBounds?: { left: number; right: number; top: number; bottom: number }
  hoverNodeID: number
  updateHitWidth: boolean
  leafShortenMax?: number
}

function labelForNode(node: PlacedNode, renderScale: number, leafShortenMax?: number) {
  if (leafShortenMax !== undefined) {
    return shorten(node.name, node.hasRenderedChildren ? 25 : leafShortenMax)
  }
  return shorten(node.name, renderScale < .55 ? 16 : 25)
}

function renderTree(targetCtx: CanvasRenderingContext2D, options: RenderTreeOptions) {
  const { renderScale, cullBounds, hoverNodeID, updateHitWidth, leafShortenMax } = options

  targetCtx.lineWidth = 1.35 / renderScale
  targetCtx.strokeStyle = '#cbd8d3'
  targetCtx.beginPath()
  for (const node of placed) {
    if (node.parentId < 0) continue
    const parent = byID.get(node.parentId)
    if (!parent) continue
    if (cullBounds) {
      // Cull by the complete edge bounds, not just the child endpoint. The
      // Bezier control points stay between the two endpoints, so this box
      // safely covers the whole curve. If it intersects the viewport, some
      // part of the line can still be visible and must be drawn.
      const edgeLeft = Math.min(parent.x + 8, node.x - 8)
      const edgeRight = Math.max(parent.x + 8, node.x - 8)
      const edgeTop = Math.min(parent.y, node.y)
      const edgeBottom = Math.max(parent.y, node.y)
      if (edgeRight < cullBounds.left || edgeLeft > cullBounds.right || edgeBottom < cullBounds.top || edgeTop > cullBounds.bottom) continue
    }
    const midX = parent.x + (node.x - parent.x) * 0.52
    targetCtx.moveTo(parent.x + 8, parent.y)
    targetCtx.bezierCurveTo(midX, parent.y, midX, node.y, node.x - 8, node.y)
  }
  targetCtx.stroke()

  for (const node of placed) {
    if (cullBounds && (node.x < cullBounds.left || node.x > cullBounds.right || node.y < cullBounds.top || node.y > cullBounds.bottom)) continue
    const hovered = node.id === hoverNodeID
    const isDir = node.kind === 'directory'
    targetCtx.beginPath()
    targetCtx.arc(node.x, node.y, hovered ? 6.5 : 5, 0, Math.PI * 2)
    targetCtx.fillStyle = node.matched ? '#d77752' : isDir ? '#356f63' : '#94a39e'
    targetCtx.fill()
    if (hovered) {
      targetCtx.lineWidth = 3 / renderScale
      targetCtx.strokeStyle = 'rgba(53,111,99,.22)'
      targetCtx.stroke()
    }

    const label = labelForNode(node, renderScale, leafShortenMax)
    targetCtx.font = `${node.matched ? 600 : 500} ${Math.max(11, 13 / Math.max(renderScale, .72))}px "Segoe UI", "Microsoft YaHei", sans-serif`
    targetCtx.textBaseline = 'middle'
    const textWidth = targetCtx.measureText(label).width
    if (updateHitWidth) node.hitWidth = textWidth + 31
    if (hovered || node.matched) {
      targetCtx.fillStyle = hovered ? '#ffffff' : '#fff0e9'
      roundRect(targetCtx, node.x + 11, node.y - 13, textWidth + 13, 26, 7)
      targetCtx.fill()
    }
    targetCtx.fillStyle = node.matched ? '#a84f30' : '#2f3d39'
    targetCtx.fillText(label, node.x + 17, node.y + .5)
    if (node.kind === 'directory' && node.leafCount > 0) {
      const badge = props.filtered ? `${node.leafCount.toLocaleString()} 命中` : `${node.leafCount.toLocaleString()} 文件`
      const badgeX = node.x + 24 + textWidth
      targetCtx.font = `600 ${Math.max(9, 10 / Math.max(renderScale, .72))}px "Segoe UI", sans-serif`
      const badgeWidth = targetCtx.measureText(badge).width + 10
      if (updateHitWidth) node.hitWidth += badgeWidth + 7
      targetCtx.fillStyle = '#e8f2ef'
      roundRect(targetCtx, badgeX, node.y - 9, badgeWidth, 18, 9)
      targetCtx.fill()
      targetCtx.fillStyle = '#547a70'
      targetCtx.fillText(badge, badgeX + 5, node.y + .5)
      if (node.hiddenMatches > 0) {
        const moreX = badgeX + badgeWidth + 5
        targetCtx.fillStyle = '#82918b'
        targetCtx.fillText('•••', moreX, node.y - 1)
        if (updateHitWidth) node.hitWidth += 19
      }
    }
  }
}

function draw() {
  if (!ctx) return
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
  ctx.clearRect(0, 0, width, height)
  ctx.save()
  ctx.translate(offsetX, offsetY)
  ctx.scale(scale, scale)
  const cullBounds = {
    left: -offsetX / scale - 220,
    right: (width - offsetX) / scale + 220,
    top: -offsetY / scale - 60,
    bottom: (height - offsetY) / scale + 60,
  }
  renderTree(ctx, { renderScale: scale, cullBounds, hoverNodeID: hoverID, updateHitWidth: true })
  ctx.restore()
}

function exportPNG(): { dataURL: string; suggestedName: string } {
  if (!placed.length) throw new Error('当前没有可导出的目录树')
  const measureCanvas = document.createElement('canvas')
  const measureCtx = measureCanvas.getContext('2d')
  if (!measureCtx) throw new Error('无法初始化图片导出画布')

  const leafShortenMax = 64
  let minX = Infinity
  let maxX = -Infinity
  let minY = Infinity
  let maxY = -Infinity

  for (const node of placed) {
    const label = labelForNode(node, 1, leafShortenMax)
    measureCtx.font = `${node.matched ? 600 : 500} 13px "Segoe UI", "Microsoft YaHei", sans-serif`
    const textWidth = measureCtx.measureText(label).width
    let right = node.x + 17 + textWidth + 10
    if (node.kind === 'directory' && node.leafCount > 0) {
      const badge = props.filtered ? `${node.leafCount.toLocaleString()} 命中` : `${node.leafCount.toLocaleString()} 文件`
      measureCtx.font = '600 10px "Segoe UI", sans-serif'
      const badgeWidth = measureCtx.measureText(badge).width + 10
      right = node.x + 24 + textWidth + badgeWidth + 4
      if (node.hiddenMatches > 0) right += 24
    }
    minX = Math.min(minX, node.x - 10)
    maxX = Math.max(maxX, right)
    minY = Math.min(minY, node.y - 18)
    maxY = Math.max(maxY, node.y + 18)
  }

  const padX = 44
  const padY = 38
  const contentW = Math.ceil(maxX - minX + padX * 2)
  const contentH = Math.ceil(maxY - minY + padY * 2)
  const MAX_SIDE = 12000
  const MAX_PIXELS = 48_000_000
  if (contentW > MAX_SIDE || contentH > MAX_SIDE || contentW * contentH > MAX_PIXELS) {
    throw new Error('当前展开的目录树过大，超出图片安全尺寸；请先收起部分分支、限制展开层数，或改用「复制文本目录树」')
  }

  const maxScaleBySide = Math.min(MAX_SIDE / contentW, MAX_SIDE / contentH)
  const maxScaleByArea = Math.sqrt(MAX_PIXELS / (contentW * contentH))
  const exportScale = Math.min(2, maxScaleBySide, maxScaleByArea)

  const offscreen = document.createElement('canvas')
  offscreen.width = Math.max(1, Math.round(contentW * exportScale))
  offscreen.height = Math.max(1, Math.round(contentH * exportScale))
  const offCtx = offscreen.getContext('2d')
  if (!offCtx) throw new Error('无法创建导出画布上下文')

  offCtx.fillStyle = '#f4f7f6'
  offCtx.fillRect(0, 0, offscreen.width, offscreen.height)

  const tile = document.createElement('canvas')
  tile.width = Math.max(1, Math.round(20 * exportScale))
  tile.height = Math.max(1, Math.round(20 * exportScale))
  const tileCtx = tile.getContext('2d')
  if (tileCtx) {
    tileCtx.fillStyle = '#d7e1dd'
    tileCtx.beginPath()
    tileCtx.arc(tile.width / 2, tile.height / 2, Math.max(0.7, 0.7 * exportScale), 0, Math.PI * 2)
    tileCtx.fill()
    const pattern = offCtx.createPattern(tile, 'repeat')
    if (pattern) {
      offCtx.fillStyle = pattern
      offCtx.fillRect(0, 0, offscreen.width, offscreen.height)
    }
  }

  offCtx.save()
  offCtx.setTransform(exportScale, 0, 0, exportScale, (padX - minX) * exportScale, (padY - minY) * exportScale)
  renderTree(offCtx, { renderScale: 1, hoverNodeID: -1, updateHitWidth: false, leafShortenMax })
  offCtx.restore()

  const dataURL = offscreen.toDataURL('image/png')
  offscreen.width = 0
  offscreen.height = 0
  tile.width = 0
  tile.height = 0
  if (!dataURL.startsWith('data:image/png;base64,')) {
    throw new Error('图片生成失败，请先收起部分分支后重试')
  }

  const root = placed.find(node => node.parentId < 0)
  return { dataURL, suggestedName: root?.name || 'branchopus-tree' }
}

function buildTextTree(): string {
  const children = buildSortedChildren()
  const root = props.nodes.find(node => node.parentId < 0)
  if (!root) return ''
  const formatName = (node: TreeNode) => node.kind === 'directory' ? `${node.name}/` : node.name
  const lines: string[] = [formatName(root)]
  const walk = (parent: TreeNode, prefix: string) => {
    const kids = expanded.has(parent.id) ? (children.get(parent.id) || []) : []
    const hasTruncated = expanded.has(parent.id) && parent.hiddenMatches > 0
    kids.forEach((child, index) => {
      const isLast = !hasTruncated && index === kids.length - 1
      lines.push(prefix + (isLast ? '└── ' : '├── ') + formatName(child))
      walk(child, prefix + (isLast ? '    ' : '│   '))
    })
    if (hasTruncated) {
      lines.push(prefix + '└── ...')
    }
  }
  walk(root, '')
  return lines.join('\n')
}

function roundRect(context: CanvasRenderingContext2D, x: number, y: number, w: number, h: number, r: number) {
  context.beginPath(); context.roundRect(x, y, w, h, r)
}

function shorten(value: string, max: number) { return value.length > max ? value.slice(0, max - 1) + '…' : value }

function worldPoint(event: MouseEvent) {
  const rect = canvas.value!.getBoundingClientRect()
  return { x: (event.clientX - rect.left - offsetX) / scale, y: (event.clientY - rect.top - offsetY) / scale }
}

function hitTest(event: MouseEvent) {
  const p = worldPoint(event)
  const verticalRadius = Math.max(12, 12 / scale)
  for (const node of placed) {
    if (Math.abs(node.y - p.y) > verticalRadius) continue
    if (p.x >= node.x - 12 && p.x <= node.x + node.hitWidth) return node
  }
  return undefined
}

function onPointerDown(event: PointerEvent) {
  if (event.button !== 0) return
  hideTooltip()
  dragging = true; moved = false; lastX = event.clientX; lastY = event.clientY
  canvas.value?.setPointerCapture(event.pointerId)
}

function onPointerMove(event: PointerEvent) {
  if (dragging) {
    const dx = event.clientX - lastX, dy = event.clientY - lastY
    if (Math.abs(dx) + Math.abs(dy) > 2) moved = true
    offsetX += dx; offsetY += dy; lastX = event.clientX; lastY = event.clientY; drawSoon()
  } else {
    const hit = hitTest(event)
    const next = hit?.id ?? -1
    if (next !== hoverID) { hoverID = next; if (canvas.value) canvas.value.style.cursor = hit ? 'pointer' : 'grab'; drawSoon() }
    updateTooltip(hit, event)
  }
}

function onPointerUp() { dragging = false; if (canvas.value) canvas.value.style.cursor = 'grab' }

function onPointerLeave() {
  hoverID = -1
  hideTooltip()
  if (canvas.value) canvas.value.style.cursor = 'grab'
  drawSoon()
}

function onClick(event: MouseEvent) {
  if (moved) return
  const node = hitTest(event)
  if (!node || node.kind !== 'directory') return
  anchorNodeID = node.id
  if (expanded.has(node.id) && node.hiddenMatches > 0) { emit('expand', node); return }
  if (expanded.has(node.id)) expanded.delete(node.id)
  else { expanded.add(node.id); emit('expand', node) }
  layout()
}

function onContextMenu(event: MouseEvent) {
  event.preventDefault()
  hideTooltip()
  const node = hitTest(event)
  if (node) {
    anchorNodeID = node.id
    emit('context', node, event.clientX, event.clientY)
  } else {
    emit('canvasContext', event.clientX, event.clientY)
  }
}

function onWheel(event: WheelEvent) {
  event.preventDefault()
  hideTooltip()
  const rect = canvas.value!.getBoundingClientRect()
  const px = event.clientX - rect.left, py = event.clientY - rect.top
  const wx = (px - offsetX) / scale, wy = (py - offsetY) / scale
  const next = Math.min(2.5, Math.max(.12, scale * Math.exp(-event.deltaY * .0012)))
  offsetX = px - wx * next; offsetY = py - wy * next; scale = next; drawSoon()
}

watch(
  () => [props.nodes, props.revision, props.depthRevision, props.autoExpand] as const,
  ([, revision, depthRevision, autoExpand], [, prevRevision, prevDepthRevision, prevAutoExpand]) => {
    if (revision !== prevRevision) {
      queryExpandPending = true
      fitPending = true
      anchorNodeID = null
    } else if (depthRevision !== prevDepthRevision || autoExpand !== prevAutoExpand) {
      depthPresetPending = true
      fitPending = true
      anchorNodeID = null
    } else {
      const ids = new Set(props.nodes.map(node => node.id))
      expanded = new Set([...expanded].filter(id => ids.has(id)))
    }
    layout()
  },
)
onMounted(() => {
  resizeObserver = new ResizeObserver(resize)
  if (canvas.value) resizeObserver.observe(canvas.value)
  layout()
  resize()
})
onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  window.clearTimeout(tooltipTimer)
  if (frame) cancelAnimationFrame(frame)
})

defineExpose({ resetView, exportPNG, buildTextTree })
</script>

<template>
  <canvas ref="canvas" class="tree-canvas" @pointerdown="onPointerDown" @pointermove="onPointerMove"
    @pointerup="onPointerUp" @pointercancel="onPointerUp" @pointerleave="onPointerLeave" @click="onClick"
    @wheel="onWheel" @contextmenu="onContextMenu" />
  <Teleport to="body">
    <div v-if="tooltip" ref="tooltipElement" class="node-tooltip" :style="{ left: tooltip.x + 'px', top: tooltip.y + 'px' }">
      <div class="node-tooltip-head">
        <strong>{{ tooltip.node.name }}</strong>
        <span>{{ nodeMeta(tooltip.node) }}</span>
      </div>
      <p>{{ tooltip.node.path }}</p>
    </div>
  </Teleport>
</template>
