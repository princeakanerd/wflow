import { useEffect, useRef, useState, useSyncExternalStore } from 'react';

interface VoiceGlowState {
  active: boolean;
  level: number;
}

let state: VoiceGlowState = { active: false, level: 0 };
const listeners = new Set<() => void>();

function emit() {
  for (const fn of listeners) fn();
}

/** Activates or updates the full-screen Oryzo / Apple Intelligence swirling border glow. */
export function setVoiceGlow(active: boolean, level = 0): void {
  const clamped = Math.max(0, Math.min(1, level));
  if (state.active === active && Math.abs(state.level - clamped) < 0.02) return;
  state = { active, level: active ? clamped : 0 };
  emit();
}

function subscribe(fn: () => void) {
  listeners.add(fn);
  return () => {
    listeners.delete(fn);
  };
}

function getSnapshot() {
  return state;
}

const VERT_SRC = `
attribute vec2 a_pos;
void main() {
  gl_Position = vec4(a_pos, 0.0, 1.0);
}
`;

// Full-bleed outer viewport + deeply rounded inner cutout SDF (computed in CSS pixels
// so thickness and curvature stay identical across 1x, 2x Retina, and 3x screens)
// with organic swirling liquid-rainbow plasma glow matching oryzo.ai.
const FRAG_SRC = `
precision highp float;

uniform vec2 u_resolution; // CSS pixels
uniform float u_dpr;
uniform float u_time;
uniform float u_alpha;
uniform float u_level;

float sdRoundedBox(vec2 p, vec2 b, float r) {
  vec2 q = abs(p) - b + vec2(r);
  return length(max(q, 0.0)) + min(max(q.x, q.y), 0.0) - r;
}

// Smooth cyclic 7-stop spectrum matching oryzo.ai's glowing bezel palette:
// magenta -> coral -> tangerine -> yellow-lime -> cyan -> periwinkle -> orchid
vec3 spectrum(float t) {
  float x = fract(t) * 7.0;
  int idx = int(floor(x));
  float f = smoothstep(0.0, 1.0, fract(x));

  vec3 c0 = vec3(1.00, 0.14, 0.74); // vibrant magenta
  vec3 c1 = vec3(1.00, 0.30, 0.28); // coral red
  vec3 c2 = vec3(1.00, 0.56, 0.02); // tangerine orange
  vec3 c3 = vec3(0.84, 0.98, 0.14); // golden yellow-lime
  vec3 c4 = vec3(0.16, 0.82, 1.00); // electric sky cyan
  vec3 c5 = vec3(0.46, 0.38, 1.00); // periwinkle violet
  vec3 c6 = vec3(0.82, 0.28, 1.00); // orchid purple

  if (idx == 0) return mix(c0, c1, f);
  if (idx == 1) return mix(c1, c2, f);
  if (idx == 2) return mix(c2, c3, f);
  if (idx == 3) return mix(c3, c4, f);
  if (idx == 4) return mix(c4, c5, f);
  if (idx == 5) return mix(c5, c6, f);
  return mix(c6, c0, f);
}

void main() {
  vec2 res = u_resolution;
  vec2 fragCss = gl_FragCoord.xy / max(u_dpr, 1.0);
  vec2 p = fragCss - 0.5 * res;
  p.y = -p.y;

  float minDim = min(res.x, res.y);
  // Subtle full-bleed rim + deep sweeping rounded inner corners (oryzo.ai bezel).
  float edgeInset = clamp(minDim * 0.008, 4.5, 8.0);
  float cornerRadius = clamp(minDim * 0.056, 26.0, 48.0);
  vec2 innerHalf = 0.5 * res - vec2(edgeInset);

  // d < 0 inside the screen; d == 0 along the rounded inner curve;
  // d > 0 in the outer rim and curved corner spandrels flush to the viewport edges.
  float d = sdRoundedBox(p, innerHalf, cornerRadius);

  // Aspect-normalized perimeter angle so colors glide evenly along all 4 sides.
  float theta = atan(p.y / max(res.y * 0.5, 1.0), p.x / max(res.x * 0.5, 1.0));
  float perim = theta / 6.2831853 + 0.5;

  // Organic multi-wave swirl so colors breathe and flow smoothly rather than spinning rigidly.
  float t = u_time;
  float swirl = perim
    - t * 0.14
    + 0.065 * sin(theta * 2.0 + t * 1.15)
    + 0.038 * cos(theta * 3.0 - t * 0.85)
    + 0.018 * sin(theta * 5.0 + t * 1.7);

  vec3 col = spectrum(swirl);
  // Travelling luminous crest along the perimeter.
  float crest = 0.92 + 0.14 * sin(theta * 2.0 - t * 2.1 + 0.5 * cos(theta * 3.0 + t));
  col *= crest;

  // Voice amplitude gently swells the optical glow inward as the nurse speaks.
  float boost = 1.0 + u_level * 0.45;
  float edgeWave = 1.0 + 0.14 * sin(theta * 3.0 - t * 1.6) + 0.08 * cos(theta * 2.0 + t * 1.2);
  float distIn = max(0.0, -d);

  // 1. Luminous full-bleed outer bezel & curved corner spandrels.
  float bezel = smoothstep(-2.5, 2.5, d);
  // 2. Silky tight neon ribbon hugging the rounded inner boundary.
  float coreGlow = exp(-distIn / (8.5 * boost * edgeWave));
  // 3. Soft diffused mid aura (signature oryzo.ai feathered inner glow).
  float midGlow = exp(-distIn / (22.0 * boost * edgeWave)) * 0.58;
  // 4. Gentle wide atmospheric falloff.
  float farGlow = exp(-distIn / (46.0 * boost)) * 0.18;

  float intensity = clamp(max(bezel, coreGlow * 0.92 + midGlow * 0.52 + farGlow), 0.0, 1.0);

  // Bright optical core right along the outermost rim for authentic light emission.
  float hotRim = smoothstep(-4.0, 7.0, d) * 0.34;
  vec3 finalCol = mix(col, vec3(1.0, 0.99, 1.0), hotRim);

  float a = intensity * u_alpha;
  gl_FragColor = vec4(finalCol * a, a);
}
`;

function compile(gl: WebGLRenderingContext, type: number, src: string): WebGLShader | null {
  const s = gl.createShader(type);
  if (!s) return null;
  gl.shaderSource(s, src);
  gl.compileShader(s);
  if (!gl.getShaderParameter(s, gl.COMPILE_STATUS)) {
    gl.deleteShader(s);
    return null;
  }
  return s;
}

/**
 * Full-viewport Oryzo.ai / Apple Intelligence swirling rounded-bezel screen glow.
 * Uses a GPU WebGL SDF shader (zero CPU/GPU cost when idle) and falls back
 * gracefully to a CSS glow frame if WebGL is unavailable.
 */
export function SiriEdgeGlow() {
  const { active, level } = useSyncExternalStore(subscribe, getSnapshot, getSnapshot);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const targetRef = useRef({ active: false, level: 0 });
  const [fallback, setFallback] = useState(false);
  const rafRef = useRef<number | null>(null);
  const glRef = useRef<{
    gl: WebGLRenderingContext;
    uRes: WebGLUniformLocation | null;
    uDpr: WebGLUniformLocation | null;
    uTime: WebGLUniformLocation | null;
    uAlpha: WebGLUniformLocation | null;
    uLevel: WebGLUniformLocation | null;
    alpha: number;
    smoothLevel: number;
    time: number;
    lastTs: number;
  } | null>(null);

  useEffect(() => {
    targetRef.current = { active, level };
  }, [active, level]);

  // Initialize WebGL context once.
  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const gl = canvas.getContext('webgl', {
      alpha: true,
      antialias: true,
      premultipliedAlpha: true,
      powerPreference: 'high-performance',
    });
    if (!gl) {
      queueMicrotask(() => setFallback(true));
      return;
    }

    const vs = compile(gl, gl.VERTEX_SHADER, VERT_SRC);
    const fs = compile(gl, gl.FRAGMENT_SHADER, FRAG_SRC);
    if (!vs || !fs) {
      queueMicrotask(() => setFallback(true));
      return;
    }

    const prog = gl.createProgram();
    if (!prog) {
      queueMicrotask(() => setFallback(true));
      return;
    }
    gl.attachShader(prog, vs);
    gl.attachShader(prog, fs);
    gl.linkProgram(prog);
    if (!gl.getProgramParameter(prog, gl.LINK_STATUS)) {
      queueMicrotask(() => setFallback(true));
      return;
    }

    gl.useProgram(prog);
    const buf = gl.createBuffer();
    gl.bindBuffer(gl.ARRAY_BUFFER, buf);
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 1, -1, -1, 1, 1, 1]), gl.STATIC_DRAW);
    const aPos = gl.getAttribLocation(prog, 'a_pos');
    gl.enableVertexAttribArray(aPos);
    gl.vertexAttribPointer(aPos, 2, gl.FLOAT, false, 0, 0);

    glRef.current = {
      gl,
      uRes: gl.getUniformLocation(prog, 'u_resolution'),
      uDpr: gl.getUniformLocation(prog, 'u_dpr'),
      uTime: gl.getUniformLocation(prog, 'u_time'),
      uAlpha: gl.getUniformLocation(prog, 'u_alpha'),
      uLevel: gl.getUniformLocation(prog, 'u_level'),
      alpha: 0,
      smoothLevel: 0,
      time: 0,
      lastTs: 0,
    };

    const resize = () => {
      const dpr = Math.min(window.devicePixelRatio || 1, 2);
      const w = Math.max(1, Math.floor(window.innerWidth * dpr));
      const h = Math.max(1, Math.floor(window.innerHeight * dpr));
      if (canvas.width !== w || canvas.height !== h) {
        canvas.width = w;
        canvas.height = h;
      }
      gl.viewport(0, 0, w, h);
    };
    resize();
    window.addEventListener('resize', resize);

    return () => {
      window.removeEventListener('resize', resize);
      if (rafRef.current !== null) cancelAnimationFrame(rafRef.current);
      gl.deleteProgram(prog);
      gl.deleteShader(vs);
      gl.deleteShader(fs);
      gl.deleteBuffer(buf);
      glRef.current = null;
    };
  }, []);

  // Run animation loop only while active or fading out.
  useEffect(() => {
    const ctx = glRef.current;
    const canvas = canvasRef.current;
    if (!ctx || !canvas) return;
    if (!active && ctx.alpha <= 0.002) return;

    const reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    ctx.lastTs = performance.now();

    const frame = (now: number) => {
      const dt = Math.min(0.05, Math.max(0.001, (now - ctx.lastTs) / 1000));
      ctx.lastTs = now;

      const targetAlpha = targetRef.current.active ? 1 : 0;
      const fadeSpeed = targetAlpha > ctx.alpha ? 6.5 : 4.5;
      ctx.alpha += (targetAlpha - ctx.alpha) * Math.min(1, dt * fadeSpeed);
      ctx.smoothLevel += (targetRef.current.level - ctx.smoothLevel) * Math.min(1, dt * 10);
      if (!reduceMotion) {
        ctx.time += dt;
      }

      const dpr = Math.min(window.devicePixelRatio || 1, 2);
      const cssW = Math.max(1, window.innerWidth);
      const cssH = Math.max(1, window.innerHeight);
      const w = Math.max(1, Math.floor(cssW * dpr));
      const h = Math.max(1, Math.floor(cssH * dpr));
      if (canvas.width !== w || canvas.height !== h) {
        canvas.width = w;
        canvas.height = h;
      }

      const { gl } = ctx;
      gl.viewport(0, 0, w, h);
      gl.clearColor(0, 0, 0, 0);
      gl.clear(gl.COLOR_BUFFER_BIT);

      if (ctx.alpha > 0.002) {
        gl.uniform2f(ctx.uRes, cssW, cssH);
        gl.uniform1f(ctx.uDpr, dpr);
        gl.uniform1f(ctx.uTime, ctx.time);
        gl.uniform1f(ctx.uAlpha, ctx.alpha);
        gl.uniform1f(ctx.uLevel, ctx.smoothLevel);
        gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
      }

      if (targetRef.current.active || ctx.alpha > 0.004) {
        rafRef.current = requestAnimationFrame(frame);
      } else {
        ctx.alpha = 0;
        gl.clear(gl.COLOR_BUFFER_BIT);
        rafRef.current = null;
      }
    };

    if (rafRef.current === null) {
      rafRef.current = requestAnimationFrame(frame);
    }

    return () => {
      if (rafRef.current !== null && !targetRef.current.active && ctx.alpha <= 0.004) {
        cancelAnimationFrame(rafRef.current);
        rafRef.current = null;
      }
    };
  }, [active]);

  return (
    <div
      aria-hidden="true"
      data-siri-glow={active ? 'active' : 'idle'}
      className="no-print pointer-events-none fixed inset-0 z-[100] overflow-hidden"
    >
      <canvas ref={canvasRef} className="block h-full w-full" />
      {fallback && (
        <div
          className="siri-edge-fallback absolute inset-0 transition-opacity duration-300"
          style={{ opacity: active ? 1 : 0 }}
        />
      )}
    </div>
  );
}
