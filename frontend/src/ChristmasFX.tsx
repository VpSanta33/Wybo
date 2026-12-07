import { useCallback, useEffect, useId, useRef, useState } from "react";
import { Snowflake } from "lucide-react";

const SNOW_STORAGE_KEY = "wybo-xmas-snow";

interface Flake {
  x: number;
  y: number;
  r: number;
  vy: number;
  vx: number;
  driftPhase: number;
  driftAmp: number;
  driftSpeed: number;
  opacity: number;
  rotation: number;
  spin: number;
  layer: 0 | 1 | 2;
}

function prefersReducedMotion(): boolean {
  if (typeof window === "undefined" || !window.matchMedia) return false;
  return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

export function useSnowToggle() {
  const [snowEnabled, setSnowEnabled] = useState<boolean>(() => {
    try {
      const saved = localStorage.getItem(SNOW_STORAGE_KEY);
      if (saved === "0") return false;
      if (saved === "1") return true;
    } catch {
      // Ignore storage access errors.
    }
    return !prefersReducedMotion();
  });

  const toggleSnow = useCallback(() => {
    setSnowEnabled((prev) => {
      const next = !prev;
      try {
        localStorage.setItem(SNOW_STORAGE_KEY, next ? "1" : "0");
      } catch {
        // Ignore storage access errors.
      }
      return next;
    });
  }, []);

  return { snowEnabled, toggleSnow };
}

export function SnowToggleButton({
  enabled,
  onToggle,
}: {
  enabled: boolean;
  onToggle: () => void;
}) {
  return (
    <button
      type="button"
      className={`xmas-snow-toggle${enabled ? " is-active" : ""}`}
      onClick={onToggle}
      aria-pressed={enabled}
      aria-label={enabled ? "关闭下雪特效" : "开启下雪特效"}
      title={enabled ? "点击关闭飘雪" : "点击开启飘雪"}
    >
      <Snowflake size={16} aria-hidden="true" />
      <span>{enabled ? "飘雪中" : "已静雪"}</span>
    </button>
  );
}

function makeFlake(width: number, height: number, scatterY: boolean): Flake {
  const roll = Math.random();
  const layer: 0 | 1 | 2 = roll < 0.45 ? 0 : roll < 0.84 ? 1 : 2;
  const r =
    layer === 0
      ? 1.3 + Math.random() * 1.3
      : layer === 1
        ? 2.2 + Math.random() * 1.7
        : 3.8 + Math.random() * 2.4;
  const vy =
    layer === 0
      ? 16 + Math.random() * 14
      : layer === 1
        ? 28 + Math.random() * 22
        : 40 + Math.random() * 24;
  return {
    x: Math.random() * width,
    y: scatterY ? Math.random() * height : -r * 2 - Math.random() * 40,
    r,
    vy,
    vx: (Math.random() - 0.5) * 10,
    driftPhase: Math.random() * Math.PI * 2,
    driftAmp: layer === 0 ? 8 : layer === 1 ? 16 : 24,
    driftSpeed: 0.45 + Math.random() * 0.65,
    opacity:
      layer === 0
        ? 0.52 + Math.random() * 0.24
        : layer === 1
          ? 0.7 + Math.random() * 0.2
          : 0.64 + Math.random() * 0.16,
    rotation: Math.random() * Math.PI * 2,
    spin: (Math.random() - 0.5) * 0.7,
    layer,
  };
}

function drawCrystal(ctx: CanvasRenderingContext2D, r: number) {
  ctx.beginPath();
  for (let i = 0; i < 6; i++) {
    const angle = (Math.PI / 3) * i;
    const cos = Math.cos(angle);
    const sin = Math.sin(angle);
    ctx.moveTo(0, 0);
    ctx.lineTo(cos * r, sin * r);

    const branchDist = r * 0.6;
    const branchLen = r * 0.34;
    const bx = cos * branchDist;
    const by = sin * branchDist;
    ctx.moveTo(bx, by);
    ctx.lineTo(
      bx + Math.cos(angle + 0.62) * branchLen,
      by + Math.sin(angle + 0.62) * branchLen,
    );
    ctx.moveTo(bx, by);
    ctx.lineTo(
      bx + Math.cos(angle - 0.62) * branchLen,
      by + Math.sin(angle - 0.62) * branchLen,
    );
  }
  ctx.stroke();
}

export function ChristmasSnow({ enabled }: { enabled: boolean }) {
  const canvasRef = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;

    if (!enabled) {
      ctx.clearRect(0, 0, canvas.width, canvas.height);
      return;
    }

    let width = window.innerWidth;
    let height = window.innerHeight;
    let dpr = Math.min(window.devicePixelRatio || 1, 2);
    let flakes: Flake[] = [];
    let rafId = 0;
    let lastTime = performance.now();
    let pointerWind = 0;
    let targetWind = 0;

    const targetCount = () =>
      Math.max(36, Math.min(84, Math.round((width * height) / 18500)));

    const resize = () => {
      width = window.innerWidth;
      height = window.innerHeight;
      dpr = Math.min(window.devicePixelRatio || 1, 2);
      canvas.width = Math.max(1, Math.floor(width * dpr));
      canvas.height = Math.max(1, Math.floor(height * dpr));
      canvas.style.width = `${width}px`;
      canvas.style.height = `${height}px`;
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);

      const desired = targetCount();
      if (flakes.length === 0) {
        flakes = Array.from({ length: desired }, () =>
          makeFlake(width, height, true),
        );
      } else if (flakes.length < desired) {
        while (flakes.length < desired) {
          flakes.push(makeFlake(width, height, true));
        }
      } else if (flakes.length > desired) {
        flakes.length = desired;
      }
    };

    const onPointerMove = (event: PointerEvent) => {
      if (event.pointerType === "touch") return;
      targetWind = ((event.clientX / Math.max(1, width)) - 0.5) * 26;
    };

    const step = (now: number) => {
      if (document.hidden) {
        rafId = 0;
        return;
      }
      const dt = Math.min(0.05, Math.max(0.001, (now - lastTime) / 1000));
      lastTime = now;
      pointerWind += (targetWind - pointerWind) * Math.min(1, dt * 2.5);

      ctx.clearRect(0, 0, width, height);

      for (let i = 0; i < flakes.length; i++) {
        const f = flakes[i];
        f.driftPhase += f.driftSpeed * dt;
        const breeze =
          Math.sin(f.driftPhase) * f.driftAmp +
          pointerWind * (0.35 + f.layer * 0.35);
        f.x += (f.vx + breeze) * dt;
        f.y += f.vy * dt;
        f.rotation += f.spin * dt;

        if (f.y > height + f.r * 3) {
          flakes[i] = makeFlake(width, height, false);
          continue;
        }
        if (f.x < -f.r * 4) f.x = width + f.r * 3;
        else if (f.x > width + f.r * 4) f.x = -f.r * 3;

        ctx.save();
        ctx.translate(f.x, f.y);
        ctx.globalAlpha = f.opacity;

        if (f.layer === 2) {
          ctx.rotate(f.rotation);
          ctx.lineCap = "round";
          // Subtle cool glacial outline ensures crisp visibility over white frosted cards.
          ctx.strokeStyle = "rgba(44, 108, 152, 0.24)";
          ctx.lineWidth = 2.1;
          drawCrystal(ctx, f.r);
          ctx.strokeStyle = "rgba(255, 255, 255, 0.94)";
          ctx.lineWidth = 1.15;
          drawCrystal(ctx, f.r);
        } else {
          ctx.beginPath();
          ctx.arc(0, 0, f.r, 0, Math.PI * 2);
          ctx.fillStyle = f.layer === 1 ? "#ffffff" : "rgba(255, 255, 255, 0.94)";
          ctx.shadowColor = "rgba(35, 92, 134, 0.34)";
          ctx.shadowBlur = f.layer === 1 ? 4 : 2;
          ctx.fill();
        }
        ctx.restore();
      }

      rafId = window.requestAnimationFrame(step);
    };

    const onVisibility = () => {
      if (!document.hidden && !rafId) {
        lastTime = performance.now();
        rafId = window.requestAnimationFrame(step);
      }
    };

    resize();
    window.addEventListener("resize", resize);
    window.addEventListener("pointermove", onPointerMove, { passive: true });
    document.addEventListener("visibilitychange", onVisibility);
    rafId = window.requestAnimationFrame(step);

    return () => {
      if (rafId) window.cancelAnimationFrame(rafId);
      window.removeEventListener("resize", resize);
      window.removeEventListener("pointermove", onPointerMove);
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [enabled]);

  return (
    <canvas
      ref={canvasRef}
      className={`xmas-snow-canvas${enabled ? "" : " is-paused"}`}
      aria-hidden="true"
    />
  );
}

const GARLAND_COLORS = [
  { fill: "#e6454e", glow: "rgba(230, 69, 78, 0.55)", delay: "0s" },
  { fill: "#ffd166", glow: "rgba(255, 209, 102, 0.6)", delay: "0.7s" },
  { fill: "#2ec486", glow: "rgba(46, 196, 134, 0.5)", delay: "1.35s" },
  { fill: "#70d6ff", glow: "rgba(112, 214, 255, 0.58)", delay: "2.0s" },
];

export function ChristmasGarland() {
  return (
    <div className="xmas-garland" aria-hidden="true">
      {Array.from({ length: 14 }, (_, idx) => {
        const b1 = GARLAND_COLORS[(idx * 3) % GARLAND_COLORS.length];
        const b2 = GARLAND_COLORS[(idx * 3 + 1) % GARLAND_COLORS.length];
        const b3 = GARLAND_COLORS[(idx * 3 + 2) % GARLAND_COLORS.length];
        return (
          <svg
            key={idx}
            className="xmas-garland-seg"
            viewBox="0 0 180 22"
            width="180"
            height="22"
            fill="none"
          >
            <path
              d="M0 2 Q45 14 90 4 Q135 14 180 2"
              stroke="#1f4d3d"
              strokeWidth="1.9"
              strokeLinecap="round"
            />
            <g className="xmas-bulb" style={{ animationDelay: b1.delay }}>
              <rect x="27" y="7" width="4" height="3.2" rx="1" fill="#1b3848" />
              <ellipse cx="29" cy="13.5" rx="3.5" ry="4.5" fill={b1.fill} />
              <circle cx="27.8" cy="12" r="1.1" fill="#ffffff" fillOpacity="0.8" />
            </g>
            <g className="xmas-bulb" style={{ animationDelay: b2.delay }}>
              <rect x="88" y="3.5" width="4" height="3.2" rx="1" fill="#1b3848" />
              <ellipse cx="90" cy="10" rx="3.5" ry="4.5" fill={b2.fill} />
              <circle cx="88.8" cy="8.5" r="1.1" fill="#ffffff" fillOpacity="0.8" />
            </g>
            <g className="xmas-bulb" style={{ animationDelay: b3.delay }}>
              <rect x="148" y="7" width="4" height="3.2" rx="1" fill="#1b3848" />
              <ellipse cx="150" cy="13.5" rx="3.5" ry="4.5" fill={b3.fill} />
              <circle cx="148.8" cy="12" r="1.1" fill="#ffffff" fillOpacity="0.8" />
            </g>
          </svg>
        );
      })}
    </div>
  );
}

export function CardFrostOverlay({
  variant = "showcase",
}: {
  variant?: "hero" | "showcase" | "checkout";
}) {
  const uid = useId().replace(/:/g, "");
  const snowGradId = `snow-${uid}`;
  const iceGradId = `ice-${uid}`;
  const isHero = variant === "hero";
  const isCheckout = variant === "checkout";

  return (
    <div className={`xmas-frost-layer is-${variant}`} aria-hidden="true">
      {/* Top snowdrift & translucent crystalline icicles */}
      <svg
        className="xmas-icicles"
        viewBox={isHero ? "0 0 1200 42" : "0 0 720 38"}
        preserveAspectRatio="xMidYMin slice"
        fill="none"
      >
        <defs>
          <linearGradient id={snowGradId} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#ffffff" stopOpacity="0.98" />
            <stop offset="65%" stopColor="#ebf6ff" stopOpacity="0.94" />
            <stop offset="100%" stopColor="#cce8fb" stopOpacity="0.82" />
          </linearGradient>
          <linearGradient id={iceGradId} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#ffffff" stopOpacity="0.92" />
            <stop offset="45%" stopColor="#c4e6fb" stopOpacity="0.78" />
            <stop offset="100%" stopColor="#7fc2eb" stopOpacity="0.32" />
          </linearGradient>
        </defs>

        {isHero ? (
          <>
            {/* Icicles hanging behind/under snow ridge */}
            <path
              d="M28 8 L33 28 L39 9 Z
                 M64 10 L68 22 L73 10 Z
                 M142 9 L148 34 L154 9 Z
                 M212 8 L216 20 L220 8 Z
                 M312 10 L318 31 L325 10 Z
                 M408 8 L412 24 L417 8 Z
                 M498 9 L504 29 L510 9 Z
                 M602 10 L608 36 L615 10 Z
                 M684 8 L688 22 L693 8 Z
                 M786 10 L791 27 L797 10 Z
                 M872 9 L879 34 L886 9 Z
                 M968 8 L972 21 L977 8 Z
                 M1054 9 L1060 32 L1066 9 Z
                 M1134 10 L1139 26 L1145 10 Z"
              fill={`url(#${iceGradId})`}
              stroke="rgba(165, 217, 248, 0.78)"
              strokeWidth="0.9"
              strokeLinejoin="round"
            />
            {/* Specular ice highlights */}
            <path
              d="M32 11 V23 M147 11 V28 M317 12 V25 M607 12 V30 M878 11 V28 M1059 11 V26"
              stroke="#ffffff"
              strokeWidth="1.2"
              strokeLinecap="round"
              strokeOpacity="0.9"
            />
            {/* Puffy snow lip */}
            <path
              d="M0 0 H1200 V9 C1176 14 1152 6 1126 11 C1098 16 1072 7 1044 10 C1012 14 988 5 954 10 C922 15 894 6 862 11 C830 16 802 7 768 10 C734 13 704 6 672 11 C640 16 608 7 574 10 C540 13 508 6 476 11 C444 16 410 7 376 10 C342 14 312 5 278 11 C246 16 214 7 182 10 C148 14 118 6 84 11 C54 15 26 7 0 11 Z"
              fill={`url(#${snowGradId})`}
              stroke="rgba(143, 198, 232, 0.65)"
              strokeWidth="1"
            />
          </>
        ) : (
          <>
            <path
              d={
                isCheckout
                  ? "M22 2 L27 25 L33 2 Z M58 2 L62 16 L66 2 Z M124 2 L130 29 L136 2 Z M188 2 L192 17 L196 2 Z M264 2 L270 23 L276 2 Z M346 2 L352 31 L358 2 Z M428 2 L432 18 L437 2 Z M502 2 L508 26 L514 2 Z M586 2 L591 20 L596 2 Z M654 2 L660 28 L666 2 Z"
                  : "M18 7 L24 30 L30 7 Z M68 8 L72 20 L77 8 Z M138 7 L144 33 L151 7 Z M222 8 L226 21 L231 8 Z M308 7 L314 28 L320 7 Z M392 8 L398 32 L405 8 Z M476 7 L480 19 L485 7 Z M554 8 L560 29 L566 8 Z M632 7 L636 22 L641 7 Z M682 8 L688 27 L694 8 Z"
              }
              fill={`url(#${iceGradId})`}
              stroke="rgba(104, 173, 214, 0.72)"
              strokeWidth="0.95"
              strokeLinejoin="round"
            />
            <path
              d={
                isCheckout
                  ? "M26 5 V19 M129 5 V23 M351 5 V25 M507 5 V20 M659 5 V22"
                  : "M23 10 V24 M143 10 V27 M313 10 V22 M397 10 V26 M559 10 V23 M687 10 V21"
              }
              stroke="#ffffff"
              strokeWidth="1.25"
              strokeLinecap="round"
              strokeOpacity="0.92"
            />
            {!isCheckout && (
              <path
                d="M0 0 H720 V8 C694 14 666 6 636 10 C606 14 578 5 546 10 C514 15 484 6 452 10 C420 14 390 6 356 10 C324 15 292 6 260 10 C228 14 196 5 164 10 C132 15 100 6 68 10 C42 14 20 6 0 10 Z"
                fill={`url(#${snowGradId})`}
                stroke="rgba(125, 184, 220, 0.65)"
                strokeWidth="1"
              />
            )}
          </>
        )}
      </svg>

      {/* Bottom-left crystalline frost fern tracery */}
      <svg
        className="xmas-frost-corner is-bl"
        viewBox="0 0 88 88"
        width="88"
        height="88"
        fill="none"
      >
        <path
          d="M0 88 L46 42 M16 72 L16 54 M16 72 L34 72 M30 58 L28 45 M30 58 L43 60 M0 88 L22 30 M11 59 L4 50 M11 59 L21 54 M0 88 L58 66 M29 77 L34 67 M29 77 L38 84 M0 62 L18 46 M26 88 L42 70"
          stroke="currentColor"
          strokeWidth="1.4"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
        <path
          d="M46 42 L50 38 M46 42 L44 36 M46 42 L52 44"
          stroke="currentColor"
          strokeWidth="1.15"
          strokeLinecap="round"
        />
        <polygon points="14,36 16.5,39.5 14,43 11.5,39.5" fill="currentColor" opacity="0.65" />
        <polygon points="52,78 55,80.5 52,83 49,80.5" fill="currentColor" opacity="0.55" />
      </svg>

      {/* Bottom-right crystalline frost fern tracery */}
      <svg
        className="xmas-frost-corner is-br"
        viewBox="0 0 88 88"
        width="88"
        height="88"
        fill="none"
      >
        <path
          d="M88 88 L42 42 M72 72 L72 54 M72 72 L54 72 M58 58 L60 45 M58 58 L45 60 M88 88 L66 30 M77 59 L84 50 M77 59 L67 54 M88 88 L30 66 M59 77 L54 67 M59 77 L50 84 M88 62 L70 46 M62 88 L46 70"
          stroke="currentColor"
          strokeWidth="1.4"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
        <polygon points="74,36 76.5,39.5 74,43 71.5,39.5" fill="currentColor" opacity="0.65" />
        <polygon points="36,78 39,80.5 36,83 33,80.5" fill="currentColor" opacity="0.55" />
      </svg>

      {/* Subtle diagonal glass ice-glint */}
      <span className="xmas-frost-sheen" />
    </div>
  );
}

export function SantaHatBadge() {
  return (
    <svg
      className="xmas-santa-hat"
      viewBox="0 0 42 34"
      width="32"
      height="26"
      fill="none"
      aria-hidden="true"
    >
      <path
        d="M5 24 C8 6 22 1 34 11 C27 11 23 16 25 23 Z"
        fill="#dc353d"
        stroke="#173444"
        strokeWidth="2.3"
        strokeLinejoin="round"
      />
      <path
        d="M11 17 C14 10 21 7 27 9"
        stroke="#ffadb2"
        strokeWidth="1.9"
        strokeLinecap="round"
        strokeOpacity="0.78"
      />
      <rect
        x="3"
        y="21"
        width="25"
        height="8.5"
        rx="4.25"
        fill="#ffffff"
        stroke="#173444"
        strokeWidth="2.2"
      />
      <circle
        cx="35"
        cy="13"
        r="4.5"
        fill="#ffffff"
        stroke="#173444"
        strokeWidth="2.2"
      />
    </svg>
  );
}

export function HollyBadgeIcon() {
  return (
    <svg
      className="xmas-holly-icon"
      viewBox="0 0 24 18"
      width="18"
      height="14"
      fill="none"
      aria-hidden="true"
    >
      <path
        d="M12 10 C8 4.5 2.5 4.5 1 9 C4 11 5 14 4 16.5 C8.5 15.5 10.5 13 12 10 Z"
        fill="#34c28d"
        stroke="#0f2c24"
        strokeWidth="1.3"
        strokeLinejoin="round"
      />
      <path
        d="M12 10 C16 4.5 21.5 4.5 23 9 C20 11 19 14 20 16.5 C15.5 15.5 13.5 13 12 10 Z"
        fill="#249e72"
        stroke="#0f2c24"
        strokeWidth="1.3"
        strokeLinejoin="round"
      />
      <circle cx="12" cy="9.2" r="2.8" fill="#ff4d56" stroke="#0f2c24" strokeWidth="1.1" />
      <circle cx="9.4" cy="12" r="2.3" fill="#ff666e" stroke="#0f2c24" strokeWidth="1.1" />
      <circle cx="14.6" cy="12" r="2.3" fill="#e63943" stroke="#0f2c24" strokeWidth="1.1" />
    </svg>
  );
}
