<template>
  <svg viewBox="0 0 300 174" aria-hidden="true" class="modem">
    <defs>
      <linearGradient id="edge" x2="1" y2=".2">
        <stop stop-color="#aab7c6" />
        <stop offset=".16" stop-color="#eff2f5" />
        <stop offset=".72" stop-color="#c9d2db" />
        <stop offset=".88" stop-color="#f9fcff" />
        <stop offset="1" stop-color="#acb9c8" />
      </linearGradient>
      <linearGradient id="face" x2=".8" y2="1">
        <stop stop-color="white" />
        <stop offset="1" stop-color="#e5ecf2" />
      </linearGradient>
      <filter id="blur"><feGaussianBlur stdDeviation="7" /></filter>
    </defs>
    <g transform="translate(148 84) rotate(-17) skewX(16) scale(1 .79)">
      <rect
        x="-115"
        y="-53"
        width="218"
        height="131"
        rx="23"
        fill="#435877"
        opacity=".24"
        filter="url(#blur)"
      />
      <rect
        x="-110"
        y="-58"
        width="220"
        height="133"
        rx="20"
        fill="url(#edge)"
      />
      <rect
        x="-110"
        y="-72"
        width="220"
        height="131"
        rx="20"
        stroke="#fff"
        fill="url(#face)"
      />
      <text x="-83" y="-30" font-size="17" font-weight="900" fill="#708197">
        ZTE
      </text>
      <text
        x="44"
        y="31"
        font-size="27"
        font-style="italic"
        font-weight="900"
        fill="#95a5b7"
      >
        5G
      </text>
      <rect x="-84" y="18" width="62" height="10" rx="5" fill="#24334c" />
      <circle
        v-for="x in [-73, -53, -33]"
        :key="x"
        :cx="x"
        cy="23"
        r="2.6"
        fill="#58e5be"
      />
      <rect x="-14" y="64" width="29" height="6" rx="3" fill="#46556b" />
    </g>
  </svg>
</template>
