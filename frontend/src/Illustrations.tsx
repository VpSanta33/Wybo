import { useId } from "react";

export function IslandPostmark() {
  return (
    <svg className="postcard-postmark" viewBox="0 0 154 84" fill="none" aria-hidden="true">
      <g stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round">
        <circle cx="42" cy="42" r="34" />
        <circle cx="42" cy="42" r="28" strokeDasharray="2 4" />
        {/* Tiny pine & snowflake winter stamp */}
        <path d="M42 21v42M24 31.5l36 21M60 31.5l-36 21" strokeWidth="1.5" opacity="0.85" />
        <path d="M38 25l4 4 4-4M38 59l4-4 4 4M26 36l5-1-1-5M58 48l-5 1 1 5M58 36l-5-1 1-5M26 48l5 1-1 5" strokeWidth="1.4" />
        <circle cx="42" cy="42" r="4.5" fill="currentColor" fillOpacity="0.18" />
        {/* Wavy winter wind cancellation lines */}
        <path d="M74 28c12-7 20-7 32-2s23 7 42-2M76 41c12-7 20-7 32-2s23 7 42-2M74 54c12-7 20-7 32-2s23 7 42-2" />
      </g>
    </svg>
  );
}

export function ChristmasPostcardArt() {
  const uid = useId().replace(/:/g, "");
  const lanternGlow = `lantern-${uid}`;
  const auroraGrad = `aurora-${uid}`;
  const snowCap = `snowcap-${uid}`;
  const iceDrop = `icedrop-${uid}`;
  const bulbGlow = `bulbglow-${uid}`;

  return (
    <svg
      className="postcard-art postcard-art-svg"
      viewBox="0 0 680 340"
      width="680"
      height="340"
      fill="none"
      aria-hidden="true"
    >
      <defs>
        <radialGradient id={lanternGlow} cx="50%" cy="50%" r="50%">
          <stop offset="0%" stopColor="#ffe28a" stopOpacity="0.34" />
          <stop offset="55%" stopColor="#ffc864" stopOpacity="0.1" />
          <stop offset="100%" stopColor="#173f52" stopOpacity="0" />
        </radialGradient>
        <linearGradient id={auroraGrad} x1="0" y1="0" x2="1" y2="0.4">
          <stop offset="0%" stopColor="#70e1f5" stopOpacity="0" />
          <stop offset="45%" stopColor="#7de3d2" stopOpacity="0.2" />
          <stop offset="80%" stopColor="#9cd8ff" stopOpacity="0.15" />
          <stop offset="100%" stopColor="#70e1f5" stopOpacity="0" />
        </linearGradient>
        <linearGradient id={snowCap} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#ffffff" />
          <stop offset="72%" stopColor="#edf7ff" />
          <stop offset="100%" stopColor="#bfe2f8" />
        </linearGradient>
        <linearGradient id={iceDrop} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#ffffff" stopOpacity="0.96" />
          <stop offset="50%" stopColor="#bce5fc" stopOpacity="0.88" />
          <stop offset="100%" stopColor="#6ebce8" stopOpacity="0.6" />
        </linearGradient>
        <radialGradient id={bulbGlow} cx="50%" cy="50%" r="50%">
          <stop offset="0%" stopColor="#ffe89c" stopOpacity="0.9" />
          <stop offset="45%" stopColor="#ffd166" stopOpacity="0.35" />
          <stop offset="100%" stopColor="#ffd166" stopOpacity="0" />
        </radialGradient>
      </defs>

      {/* Soft winter aurora ribbon & warm stall glow */}
      <path
        d="M80 78 C190 12 310 112 450 48 C540 8 610 52 680 30 L680 112 C590 132 518 76 424 114 C298 164 185 88 80 134 Z"
        fill={`url(#${auroraGrad})`}
      />
      <ellipse cx="428" cy="186" rx="195" ry="128" fill={`url(#${lanternGlow})`} />

      {/* Sparkling stars & snow dots */}
      <g fill="#ffe89c">
        <path d="M236 32l2.6 6.4L245 41l-6.4 2.6L236 50l-2.6-6.4L227 41l6.4-2.6z" opacity="0.9" />
        <path d="M352 24l2 4.8 4.8 2-4.8 2-2 4.8-2-4.8-4.8-2 4.8-2z" opacity="0.85" />
        <path d="M582 26l2.5 5.8 5.8 2.5-5.8 2.5-2.5 5.8-2.5-5.8-5.8-2.5 5.8-2.5z" opacity="0.9" />
        <path d="M640 108l1.8 4.2 4.2 1.8-4.2 1.8-1.8 4.2-1.8-4.2-4.2-1.8 4.2-1.8z" opacity="0.78" />
      </g>
      <g fill="#ffffff" opacity="0.72">
        <circle cx="152" cy="54" r="2.2" />
        <circle cx="196" cy="126" r="1.8" />
        <circle cx="288" cy="56" r="2.5" />
        <circle cx="388" cy="36" r="1.9" />
        <circle cx="536" cy="40" r="2.1" />
        <circle cx="634" cy="46" r="1.8" />
        <circle cx="654" cy="158" r="2.3" />
        <circle cx="172" cy="188" r="2" />
      </g>

      {/* Cozy pale-frost clouds */}
      <g stroke="#143240" strokeWidth="2.8" strokeLinejoin="round">
        <path
          d="M178 96h52c8 0 14-5.5 14-12.5s-6-12.5-13.5-12.5c-.7 0-1.4.1-2 .2C225.8 60.5 216.2 54 205 54c-11.5 0-21 7.8-23.2 18.4-1.2-.2-2.5-.4-3.8-.4-8.2 0-14 5.4-14 12s5.8 12 14 12z"
          fill="#d9effc"
        />
        <path
          d="M588 88h42c6.5 0 11.5-4.4 11.5-10s-5-10-11-10c-.8 0-1.6.1-2.3.3-2.5-7.8-9.8-13.3-18.4-13.3-8.8 0-16.2 5.9-18.4 14-.9-.2-2-.3-3.4-.3-6.4 0-11 4.4-11 9.6s4.6 9.7 11 9.7z"
          fill="#d9effc"
        />
      </g>

      {/* Left snowy Christmas pine tree */}
      <g stroke="#143240" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round">
        <path d="M250 156l-36 46h72z" fill="#1b6b53" />
        <path d="M250 184l-44 50h88z" fill="#175d48" />
        <path d="M250 212l-50 56h100z" fill="#144f3e" />
        {/* Snow frosting on boughs */}
        <path d="M250 156l-18 23c6 4 12-2 18 2 6-4 12 2 18-2z" fill={`url(#${snowCap})`} strokeWidth="2.2" />
        <path d="M225 212c8 4 16-2 25 2 9-4 17 2 25-2l-10-12h-30z" fill={`url(#${snowCap})`} strokeWidth="2" />
        {/* Tiny ornaments & star */}
        <circle cx="236" cy="226" r="4.2" fill="#e03c44" strokeWidth="1.8" />
        <circle cx="261" cy="242" r="4.2" fill="#ffd166" strokeWidth="1.8" />
        <circle cx="224" cy="252" r="3.8" fill="#70d6ff" strokeWidth="1.8" />
        <path d="M250 142l3 7.2 7.5.8-5.6 5 1.6 7.4-6.5-3.8-6.5 3.8 1.6-7.4-5.6-5 7.5-.8z" fill="#ffd166" strokeWidth="2" />
      </g>

      {/* Right snowy Christmas pine tree */}
      <g stroke="#143240" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round">
        <path d="M598 142l-38 48h76z" fill="#1e755a" />
        <path d="M598 174l-46 54h92z" fill="#18624c" />
        <path d="M598 206l-52 60h104z" fill="#14503e" />
        <path d="M598 142l-19 24c6 4 13-2 19 2 6-4 13 2 19-2z" fill={`url(#${snowCap})`} strokeWidth="2.2" />
        <path d="M571 204c9 4 18-2 27 2 9-4 18 2 27-2l-10-12h-34z" fill={`url(#${snowCap})`} strokeWidth="2" />
        <circle cx="585" cy="196" r="4.2" fill="#ffd166" strokeWidth="1.8" />
        <circle cx="614" cy="222" r="4.4" fill="#e03c44" strokeWidth="1.8" />
        <circle cx="590" cy="246" r="4.1" fill="#70d6ff" strokeWidth="1.8" />
        <circle cx="624" cy="252" r="3.9" fill="#ffd166" strokeWidth="1.8" />
        <path d="M598 128l3.2 7.5 7.8.8-5.9 5.2 1.7 7.7-6.8-4-6.8 4 1.7-7.7-5.9-5.2 7.8-.8z" fill="#ffd166" strokeWidth="2" />
      </g>

      {/* Wooden Market Stall Back & Interior */}
      <g stroke="#143240" strokeWidth="3.2" strokeLinecap="round" strokeLinejoin="round">
        {/* Stall dark warm interior */}
        <rect x="316" y="122" width="222" height="122" fill="#10313f" />
        {/* Warm interior ambient glow */}
        <ellipse cx="427" cy="186" rx="92" ry="62" fill={`url(#${lanternGlow})`} stroke="none" />
        {/* Subtle hanging gold stars inside stall */}
        <line x1="346" y1="126" x2="346" y2="146" stroke="#f6d478" strokeWidth="1.6" />
        <circle cx="346" cy="148" r="3.4" fill="#ffd166" stroke="#143240" strokeWidth="1.6" />
        <line x1="510" y1="126" x2="510" y2="152" stroke="#f6d478" strokeWidth="1.6" />
        <circle cx="510" cy="154" r="3.4" fill="#ffd166" stroke="#143240" strokeWidth="1.6" />

        {/* Left & right cedar support posts */}
        <rect x="304" y="120" width="22" height="148" rx="4" fill="#cf8c4e" />
        <rect x="528" y="120" width="22" height="148" rx="4" fill="#cf8c4e" />
        <path d="M318 124v136M542 124v136" stroke="#a36531" strokeWidth="2" />
      </g>

      {/* Adorable Popo Otter Mascot (matching logo.svg style) */}
      <g stroke="#143240" strokeWidth="3.1" strokeLinecap="round" strokeLinejoin="round">
        {/* Waving right arm/paw */}
        <path
          d="M398 228c-16-8-30-21-38-36-7-12-1-24 11-24 9 0 15 6 19 14l16 24"
          fill="#ae7953"
        />
        {/* Cute paw pad & toe beans */}
        <ellipse cx="371" cy="184" rx="8" ry="6.5" transform="rotate(-18 371 184)" fill="#f7d6a5" stroke="none" />
        <g fill="#5b3a25" stroke="none">
          <ellipse cx="371" cy="186" rx="4.2" ry="3.2" transform="rotate(-18 371 186)" />
          <circle cx="364.5" cy="179.5" r="1.9" />
          <circle cx="369.5" cy="177.2" r="1.9" />
          <circle cx="375" cy="178.5" r="1.9" />
        </g>
        {/* Cheerful waving motion lines */}
        <path d="M342 178l-11-5M348 164l-9-9M362 156l-3-11" stroke="#ffe7a6" strokeWidth="2.8" />

        {/* Torso */}
        <path d="M380 236c4-26 24-40 52-40s48 14 52 40z" fill="#ae7953" />
        <path d="M402 236c4-16 14-24 30-24s26 8 30 24z" fill="#f7d6a5" stroke="none" />

        {/* Ears */}
        <circle cx="389" cy="164" r="11" fill="#ae7953" />
        <circle cx="389" cy="164" r="5" fill="#f2c48d" stroke="none" />
        <circle cx="477" cy="161" r="11" fill="#ae7953" />
        <circle cx="477" cy="161" r="5" fill="#f2c48d" stroke="none" />

        {/* Head */}
        <ellipse cx="433" cy="174" rx="45" ry="36" fill="#ae7953" />
        {/* Cream lower face/muzzle */}
        <path
          d="M392 180c9 4 17 2 25-3 9-5 23-5 32 0 8 5 16 7 25 3-3 18-19 29-41 29s-38-11-41-29z"
          fill="#f7d6a5"
          stroke="none"
        />

        {/* Rosy winter cheeks */}
        <ellipse cx="404" cy="184" rx="7" ry="4.2" fill="#f07e78" opacity="0.52" stroke="none" />
        <ellipse cx="462" cy="182" rx="7" ry="4.2" fill="#f07e78" opacity="0.52" stroke="none" />

        {/* Happy smiling eyes */}
        <path d="M408 171c3-5.5 9-5.5 12 0" fill="none" stroke="#143240" strokeWidth="3.2" />
        <path d="M446 169.5c3-5.5 9-5.5 12 0" fill="none" stroke="#143240" strokeWidth="3.2" />

        {/* Nose */}
        <path d="M424 178c2-5 16-5 18 0 1 3.2-5 8-9 8s-10-4.8-9-8z" fill="#1b343e" stroke="none" />
        <ellipse cx="430" cy="176.2" rx="2.6" ry="1.3" fill="#ffffff" opacity="0.45" stroke="none" />

        {/* Joyful open smile */}
        <path d="M423 189c3 11 17 11 20 0-5-2-15-2-20 0z" fill="#6d2d30" strokeWidth="2.4" />
        <path d="M427.5 194.5c3.5-3.2 7.5-3.2 11 0-2.8 3.2-8.2 3.2-11 0z" fill="#f48b84" stroke="none" />

        {/* Whiskers */}
        <path d="M385 182l12 2M384 190l12-1M481 180l-12 2M482 188l-12-1" strokeWidth="2.4" />

        {/* Festive green & gold winter scarf */}
        <path
          d="M393 202c18 11 60 11 79-1l4 15c-21 12-65 12-87 0z"
          fill="#187055"
        />
        <path d="M412 208l-2 13M433 210v14M454 208l2 13" stroke="#ffd166" strokeWidth="3" />
        {/* Scarf tails */}
        <path d="M405 215l-10 22 17 2 8-22z" fill="#187055" />
        <path d="M400 227l14 2" stroke="#ffd166" strokeWidth="2.8" />
        <path d="M420 217l6 20 14-3-6-19z" fill="#1e8465" />
        <path d="M424 228l12-2" stroke="#e03c44" strokeWidth="2.8" />

        {/* Resting left paw on counter */}
        <ellipse cx="477" cy="227" rx="14" ry="9" fill="#ae7953" />
        <path d="M472 224v6M478 223v7" strokeWidth="2.2" />

        {/* Santa Hat */}
        <path
          d="M394 148c8-24 31-36 58-28 19 6 31 15 38 28-14-3-22 1-24 8-14-9-46-11-72-8z"
          fill="#d63840"
        />
        <path d="M412 136c10-10 25-14 40-10" stroke="#ff969b" strokeWidth="2.6" opacity="0.65" />
        {/* Fluffy white fur brim */}
        <path
          d="M386 151c0-6 5-10 12-10 24-4 50-4 74 0 7 0 12 4 12 10s-5 10-12 9c-24-4-50-4-74 0-7 1-12-3-12-9z"
          fill="#ffffff"
        />
        {/* Santa hat pom-pom */}
        <circle cx="491" cy="148" r="10.5" fill="#ffffff" />
      </g>

      {/* Counter shelf, cocoa mug & wrapped Christmas gift */}
      <g stroke="#143240" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round">
        {/* Hot cocoa mug on left */}
        <rect x="331" y="207" width="18" height="19" rx="3.5" fill="#fff7eb" strokeWidth="2.4" />
        <path d="M349 211h4c3 0 3 9 0 9h-4" fill="none" strokeWidth="2.3" />
        <path d="M336 202c0-4 3-4 3-8M343 203c0-4 3-4 3-7" stroke="#dff3ff" strokeWidth="2" opacity="0.85" />

        {/* Wrapped Christmas gift on right */}
        <rect x="498" y="199" width="26" height="27" rx="3" fill="#ffd97d" strokeWidth="2.5" />
        <path d="M511 199v27M498 212h26" stroke="#d63840" strokeWidth="4.2" />
        <path d="M511 199c-5-8-12-5-8 0M511 199c5-8 12-5 8 0" fill="#d63840" strokeWidth="2" />

        {/* Lower stall panel */}
        <rect x="302" y="242" width="250" height="44" fill="#c78447" />
        <path d="M304 256h246M304 270h246" stroke="#9b602d" strokeWidth="2" />

        {/* Counter top plank */}
        <rect x="288" y="224" width="278" height="19" rx="7" fill="#e5a663" />
        {/* Snow patches resting on counter edges */}
        <path d="M291 224c8-6 22-5 28 1-9 3-20 3-28-1z" fill={`url(#${snowCap})`} strokeWidth="2" />
        <path d="M532 224c8-6 22-6 30 0-8 4-20 4-30 0z" fill={`url(#${snowCap})`} strokeWidth="2" />
      </g>

      {/* Festive Pine Garland & Warm Fairy Lights across counter */}
      <g strokeLinecap="round" strokeLinejoin="round">
        <path
          d="M296 244 Q338 267 380 244 Q427 268 474 244 Q516 267 558 244"
          stroke="#143240"
          strokeWidth="12"
          fill="none"
        />
        <path
          d="M296 244 Q338 267 380 244 Q427 268 474 244 Q516 267 558 244"
          stroke="#1d7458"
          strokeWidth="7.5"
          fill="none"
        />
        <path
          d="M298 243 Q338 264 380 243 Q427 265 474 243 Q516 264 556 243"
          stroke="#2fa07b"
          strokeWidth="2.4"
          strokeDasharray="5 7"
          fill="none"
        />
        {/* Glowing fairy light halos */}
        {[
          [322, 254],
          [356, 254],
          [406, 254],
          [448, 254],
          [498, 254],
          [534, 254],
        ].map(([cx, cy], idx) => (
          <g key={idx}>
            <circle cx={cx} cy={cy} r="11" fill={`url(#${bulbGlow})`} />
            <circle cx={cx} cy={cy} r="3.6" fill="#fff0a8" stroke="#143240" strokeWidth="1.3" />
          </g>
        ))}
        {/* Red holly berry clusters */}
        {[
          [380, 245],
          [474, 245],
          [427, 256],
        ].map(([bx, by], idx) => (
          <g key={idx} fill="#e03a42" stroke="#143240" strokeWidth="1.4">
            <circle cx={bx - 3.2} cy={by + 1.5} r="3.2" />
            <circle cx={bx + 3.2} cy={by + 1.5} r="3.2" />
            <circle cx={bx} cy={by - 2.4} r="3.4" />
          </g>
        ))}
      </g>

      {/* Candy-Cane Striped Awning */}
      <g stroke="#143240" strokeWidth="3.1" strokeLinecap="round" strokeLinejoin="round">
        {/* Roof beam backing */}
        <path d="M308 72h238l30 46H278z" fill="#fff7eb" />
        {/* Alternating cranberry red awning stripes */}
        <path d="M308 72h30l-22 46h-38z" fill="#d13a42" />
        <path d="M368 72h30l-7 46h-37z" fill="#d13a42" />
        <path d="M428 72h30l7 46h-37z" fill="#d13a42" />
        <path d="M488 72h30l21 46h-37z" fill="#d13a42" />

        {/* Scalloped front awning flaps */}
        {[
          { x: 278, w: 37.5, red: true },
          { x: 315.5, w: 37.5, red: false },
          { x: 353, w: 37.5, red: true },
          { x: 390.5, w: 37.5, red: false },
          { x: 428, w: 37.5, red: true },
          { x: 465.5, w: 37.5, red: false },
          { x: 503, w: 37.5, red: true },
          { x: 540.5, w: 35.5, red: false },
        ].map((s, i) => (
          <path
            key={i}
            d={`M${s.x} 118v4c0 9 7.8 14 18.7 14s18.8-5 18.8-14v-4z`}
            fill={s.red ? "#c6323a" : "#fff5e6"}
          />
        ))}

        {/* Translucent dangling icicles along scalloped awning */}
        <g stroke="#5eaad6" strokeWidth="1.5" fill={`url(#${iceDrop})`}>
          <path d="M291 134l4.5 22 4.5-22z" />
          <path d="M332 135l3.5 15 3.5-15z" />
          <path d="M370 135l4 19 4-19z" />
          <path d="M463 135l3.5 14 3.5-14z" />
          <path d="M518 135l4.5 21 4.5-21z" />
          <path d="M555 133l4 18 4-18z" />
        </g>

        {/* Puffy white snowdrift piled along the top ridge */}
        <path
          d="M296 76c2-11 16-18 32-14 14-8 34-8 48-1 14-7 34-7 48 0 15-8 35-8 50 0 15-7 34-7 48 1 16-4 31 3 34 15-10 8-22 10-34 5-16 9-36 8-51 0-16 8-35 9-52 0-16 8-36 8-51-1-15 8-34 9-49 1-11 4-19 2-23-6z"
          fill={`url(#${snowCap})`}
        />
      </g>

      {/* Cute little white seagull wearing a red winter scarf */}
      <g stroke="#143240" strokeWidth="2.8" strokeLinecap="round" strokeLinejoin="round">
        {/* Legs */}
        <path d="M492 59v10M502 59v10M487 69h9M498 69h9" stroke="#f0a83a" strokeWidth="2.8" />
        {/* Body */}
        <path
          d="M477 45c0-15 11-23 22-23 11 0 17 8 18 18 9 3 16 8 20 14-12 6-26 9-40 8-12-1-20-7-20-17z"
          fill="#ffffff"
        />
        {/* Wing */}
        <path d="M497 44c11-3 22 0 30 9-9 4-19 4-28 0-3-2-4-6-2-9z" fill="#89a9ba" />
        {/* Happy eye & open beak */}
        <path d="M487 34c2-3 5-3 7 0" fill="none" strokeWidth="2.3" />
        <path d="M477 35l-11-4 11 10z" fill="#f7bd4f" strokeWidth="2.2" />
        <path d="M477 40l-9 4 10 2z" fill="#e69d33" strokeWidth="2.2" />
        {/* Tiny red knitted scarf */}
        <path d="M479 44c7 4 18 4 24-1l1 6c-7 4-18 4-26 0z" fill="#dc3a42" strokeWidth="2" />
        <path d="M501 46l8 7-4 4-8-7z" fill="#dc3a42" strokeWidth="1.9" />
      </g>

      {/* Snowy coastal rocks */}
      <g stroke="#143240" strokeWidth="3.1" strokeLinejoin="round">
        <path d="M188 308c10-28 38-40 74-36 18-10 46-12 68-4 28-10 66-10 96 0 30-10 68-9 96 2 30-5 60 8 72 38z" fill="#6f6a6b" />
        {/* Thick snow blankets over rocks */}
        <path
          d="M214 286c16-14 38-18 62-12 20-10 44-10 64-2 26-10 60-9 86 1 26-9 60-8 84 2 22-4 44 2 56 16-18 5-34 2-48-4-22 7-48 6-70-2-24 8-52 8-76 0-24 8-50 8-72-1-20 7-42 8-62 1-10 4-18 4-24 1z"
          fill={`url(#${snowCap})`}
          strokeWidth="2.4"
        />
      </g>

      {/* Floating crystalline ice floes & curling icy winter waves */}
      <g stroke="#143240" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round">
        {/* Back curling wave left */}
        <path
          d="M116 322c18-32 42-50 76-48 24 1 40 16 40 34-12-8-26-8-34 2-8 9-2 22 14 22H116z"
          fill="#2d95ab"
        />
        <path
          d="M148 286c14-12 31-15 48-11 16 4 27 13 32 25-12-9-26-10-37-1-8 6-18 4-23-4-7 2-14 0-20-9z"
          fill="#eef8ff"
          strokeWidth="2.2"
        />

        {/* Back curling wave right */}
        <path
          d="M666 320c-16-28-40-44-72-42-22 2-36 14-36 30 11-7 24-7 31 2 7 8 1 20-13 20h90z"
          fill="#2d95ab"
        />
        <path
          d="M638 289c-14-11-29-14-46-10-14 3-24 11-29 22 11-7 24-8 34-1 7 5 16 4 21-3 7 2 14 0 20-8z"
          fill="#eef8ff"
          strokeWidth="2.2"
        />

        {/* Floating polygon ice shard left & right */}
        <polygon points="248,308 288,301 308,313 266,320" fill="#dff3ff" strokeWidth="2.2" />
        <polygon points="486,310 532,302 552,314 504,321" fill="#dff3ff" strokeWidth="2.2" />

        {/* Foreground winter sea strip */}
        <path
          d="M42 340c24-18 52-20 78-8 28-14 60-14 88 0 30-15 62-15 92 0 32-15 64-15 96 0 30-14 62-14 92 0 30-15 62-15 92 0 28-14 56-13 84-2l16 10z"
          fill="#1f7b91"
        />
        <path
          d="M120 330c24-9 48-9 72 0M284 328c26-9 52-9 78 0M448 329c26-9 52-9 78 0"
          stroke="#c8ecfc"
          strokeWidth="3"
        />
      </g>
    </svg>
  );
}

// The unbranded product illustration uses frosty winter gift-box inks.
export function IslandVisual({ variant = 0 }: { variant?: number }) {
  const wrap = ["#d8434a", "#1f7a60", "#7cc5eb", "#f3c765"][variant % 4];
  const ribbon = variant % 4 === 0 ? "#ffe28a" : "#d8434a";
  return (
    <svg className="island-visual" viewBox="0 0 132 124" fill="none" aria-hidden="true">
      <g stroke="#1b3848" strokeWidth="3.1" strokeLinecap="round" strokeLinejoin="round">
        <rect x="4" y="4" width="124" height="116" rx="23" fill="#eaf5fd" />
        {/* Soft snowdrift top edge */}
        <path d="M12 20c14 5 28-4 44 1 16 5 30-4 46 1 8 2 14 0 18-3V18c0-7-6-12-13-12H25c-7 0-13 5-13 12z" fill="#ffffff" stroke="none" />
        <path d="M20 92q10-7 21 0t21 0 21 0 21 0" stroke="#53a4c9" />
        <path d="m32 45 35-13 32 12 1 38-32 13-37-15z" fill={wrap} />
        <path d="m32 45 35 13 32-14M67 58l1 37" />
        <path d="m44 40 34 13 10-4-34-13z" fill={ribbon} />
        <path d="m77 54 11-5v15l-5-2-5 5z" fill={ribbon} />
        <path d="M63 35C45 26 53 17 60 22c5 3 7 10 7 12 3-8 8-15 14-13 9 5-4 13-14 15" fill={ribbon} />
        <path d="m27 25 3-5 2 5 5 2-5 2-2 5-3-5-4-2z" fill="#ffd166" strokeWidth="2" />
        <circle cx="103" cy="28" r="2.8" fill="#ffffff" stroke="#5ea9cf" strokeWidth="1.6" />
        <path d="M96 103q5-3 11-2M23 101l7 2" stroke="#53a4c9" strokeWidth="2" />
      </g>
    </svg>
  );
}
