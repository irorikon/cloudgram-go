<template>
  <!-- 纯矢量品牌标识：圆角方块 + 三片式纸飞机，边缘平滑无白底外露，明暗主题各自取色 -->
  <svg
    class="app-logo"
    xmlns="http://www.w3.org/2000/svg"
    viewBox="0 0 512 512"
    role="img"
    aria-label="CloudGram"
    shape-rendering="geometricPrecision"
  >
    <defs>
      <linearGradient id="cg-logo-bg" x1="0" y1="0" x2="1" y2="1" gradientUnits="objectBoundingBox">
        <stop offset="0" style="stop-color: var(--logo-bg-start)" />
        <stop offset="1" style="stop-color: var(--logo-bg-end)" />
      </linearGradient>
    </defs>

    <!-- 圆角底：亮色模式为原始品牌蓝 #37aee2 纯色，暗色模式换成低亮度深蓝渐变，避免在深色页面上过亮突兀 -->
    <rect x="0" y="0" width="512" height="512" rx="76.8" fill="url(#cg-logo-bg)" />
    <!-- 内侧细描边：暗色模式把图标边缘从深色背景里分离出来，亮色模式为全透明 -->
    <rect
      x="6"
      y="6"
      width="500"
      height="500"
      rx="72"
      fill="none"
      style="stroke: var(--logo-ring)"
      stroke-width="12"
    />

    <!-- 纸飞机上翼折边 -->
    <path style="fill: var(--logo-plane-soft)" d="M199 404c-11 0-10-4-13-14l-32-105 245-144" />
    <!-- 纸飞机底部暗面 -->
    <path style="fill: var(--logo-plane-shade)" d="M199 404c7 0 11-4 16-8l45-43-56-34" />
    <!-- 纸飞机主体 -->
    <path
      style="fill: var(--logo-plane)"
      d="M204 319l135 99c14 9 26 4 30-14l55-258c5-22-9-32-24-25L79 245c-21 8-21 21-4 26l83 26 190-121c9-5 17-3 11 3"
    />
  </svg>
</template>

