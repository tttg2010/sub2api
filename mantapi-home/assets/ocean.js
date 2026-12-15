// Animate the photograph in its own coordinates. Static HTML remains the fallback.
(() => {
  const hero = document.querySelector('.hero');
  const stage = hero.querySelector('.ocean');
  const photo = stage.querySelector('img');
  const canvas = stage.querySelector('canvas');
  const toggle = document.querySelector('#motion');
  const motion = matchMedia('(prefers-reduced-motion: reduce)');
  const point = {x: 0, y: 0};
  let paused = motion.matches, visible = true, started = false, draw = null;
  let timer = 0, last = 0, time = 0, dx = 0, dy = 0;

  // The GPU only deforms a small grid. The water, wings and tail have different
  // phases; move the surrounding pixels with them so no cutout seams are visible.
  function makeWaves() {
    const gl = canvas.getContext('webgl', {
      alpha: false, antialias: false, depth: false, stencil: false, powerPreference: 'low-power'
    });
    if (!gl) return null;
    const shader = (type, source) => {
      const result = gl.createShader(type);
      gl.shaderSource(result, source);
      gl.compileShader(result);
      if (!gl.getShaderParameter(result, gl.COMPILE_STATUS)) throw new Error('Unsupported shader');
      return result;
    };
    const program = gl.createProgram();
    gl.attachShader(program, shader(gl.VERTEX_SHADER, `
      attribute vec2 source;
      uniform highp float t;
      uniform vec2 pointer;
      varying vec2 uv;
      varying float glint;
      void main(){
        uv = source;
        vec2 p = source;
        vec2 offset = p - vec2(.733, .495);
        // Longitudinal and lateral coordinates aligned with the swimming ray.
        float spine = dot(offset, vec2(.82, .57));
        float span = dot(offset, vec2(.69, -.72));
        float field = 1.-smoothstep(.78, 1.45, length(vec2(spine*5.45, span*3.4)));
        float water = 1.-field;
        float lift = smoothstep(.028, .32, abs(span));
        float beat = sin(1.27*t - 5.8*spine - 4.1*abs(span));
        float sway = sin(.49*t);
        vec2 swim = vec2(-.019*sway, -.013*sway + .009*cos(.66*t));
        vec2 flap = lift * vec2(.021*beat*sign(span), .019*beat + .008*cos(t));
        vec2 body = field * (swim + flap + .046*sway*vec2(-offset.y, offset.x));
        float tail = smoothstep(.11,.32,spine) * (1.-smoothstep(.018,.105,abs(span-.038)));
        body += tail * sin(1.95*t - 15.*spine)*vec2(.007,-.008);
        float wave = sin(34.*p.x - 49.*p.y + t) * cos(16.*p.x + 20.*p.y - .77*t);
        vec2 current = vec2(.0045*wave+.006*sin(.54*t+16.*p.y), .003*cos(36.*p.x-47.*p.y-.84*t)+.003*wave);
        float edge = smoothstep(0.,.054,min(min(p.x,p.y),min(1.-p.x,1.-p.y)));
        p += edge*(body + water*current + pointer * (.005 + .008*field));
        glint = .87 + .16*sin(t*1.3 + 21.*span - 14.*spine) + .09*wave;
        gl_Position = vec4(p.x*2.-1., 1.-p.y*2., 0., 1.);
      }`));
    gl.attachShader(program, shader(gl.FRAGMENT_SHADER, `
      precision mediump float;
      varying vec2 uv;
      varying float glint;
      uniform sampler2D surface;
      uniform highp float t;
      void main(){
        vec3 c = texture2D(surface, uv).rgb;
        float sparkle = sin(uv.x*156. - uv.y*213. + t*2.2);
        float glimmer = smoothstep(.18,.78,c.g) * (glint-.86 + .15*sparkle);
        gl_FragColor = vec4(c*(.995 + .11*(glint-.85)) + glimmer*vec3(.52,.49,.42), 1.);
      }`));
    gl.linkProgram(program);
    if (!gl.getProgramParameter(program, gl.LINK_STATUS)) throw new Error('Unsupported shader program');
    gl.useProgram(program);
    const cols = 128, rows = 112, vertices = [], indices = [];
    for (let j = 0; j <= rows; j++) {
      for (let i = 0; i <= cols; i++) {
        vertices.push(i/cols, j/rows);
        if (i === cols || j === rows) continue;
        const n = j*(cols+1)+i, lower = n+cols+1;
        indices.push(n,lower,n+1, n+1,lower,lower+1);
      }
    }
    function buffer(target, data) {
      gl.bindBuffer(target, gl.createBuffer());
      gl.bufferData(target, data, gl.STATIC_DRAW);
    }
    buffer(gl.ARRAY_BUFFER, new Float32Array(vertices));
    buffer(gl.ELEMENT_ARRAY_BUFFER, new Uint16Array(indices));
    const a = gl.getAttribLocation(program,'source');
    gl.enableVertexAttribArray(a);
    gl.vertexAttribPointer(a,2,gl.FLOAT,false,0,0);
    gl.bindTexture(gl.TEXTURE_2D,gl.createTexture());
    gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_WRAP_S,gl.CLAMP_TO_EDGE);
    gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_WRAP_T,gl.CLAMP_TO_EDGE);
    gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_MIN_FILTER,gl.LINEAR);
    gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_MAG_FILTER,gl.LINEAR);
    gl.texImage2D(gl.TEXTURE_2D,0,gl.RGBA,gl.RGBA,gl.UNSIGNED_BYTE,photo);
    if (gl.getError() !== gl.NO_ERROR) return null;
    const clock = gl.getUniformLocation(program, 't');
    const parallax = gl.getUniformLocation(program, 'pointer');
    const paint = () => {
      gl.uniform1f(clock, time);
      gl.uniform2f(parallax,dx,dy);
      gl.drawElements(gl.TRIANGLES,indices.length,gl.UNSIGNED_SHORT,0);
    };
    function fit() {
      const scale = Math.min(1.5,window.devicePixelRatio || 1,1860 / stage.clientWidth);
      canvas.width = Math.max(1, Math.round(stage.clientWidth*scale));
      canvas.height = Math.max(1, Math.round(stage.clientHeight*scale));
      gl.viewport(0,0,canvas.width,canvas.height);
      paint();
    }
    fit();
    const observer = new ResizeObserver(fit);
    observer.observe(stage);
    canvas.addEventListener('webglcontextlost', () => {
      observer.disconnect();
      draw = null;
      stage.classList.remove('rendering');
      update();
    }, {once:true});
    return paint;
  }

  function tick(now) {
    if (now - last >= 32 || !last) {
      time += last ? Math.min((now-last)/1000,.08) : 0;
      last = now;
      dx += (point.x-dx)*.06;
      dy += (point.y-dy)*.06;
      draw();
    }
    timer = requestAnimationFrame(tick);
  }
  function update() {
    cancelAnimationFrame(timer);
    last = 0;
    const running = visible && !document.hidden && !paused;
    if (!started && running && photo.complete && photo.naturalWidth) {
      started = true;
      try { draw = makeWaves(); } catch { draw = null; }
      stage.classList.toggle('rendering',Boolean(draw));
    }
    stage.classList.toggle('still', !running);
    hero.classList.toggle('is-paused',paused);
    toggle.setAttribute('aria-label',toggle.dataset[paused ? 'play' : 'pause']);
    toggle.title = toggle.getAttribute('aria-label');
    if (running && draw) timer = requestAnimationFrame(tick);
  }
  hero.addEventListener('pointermove',e => {
    if (paused || !visible || e.pointerType !== 'mouse') return;
    point.x = 2*e.clientX/window.innerWidth-1;
    point.y = 2*e.clientY/window.innerHeight-1;
  }, {passive:true});
  hero.addEventListener('pointerleave',() => { point.x = point.y = 0; });
  toggle.addEventListener('click',() => { paused = !paused; update(); });
  toggle.hidden = false;
  motion.addEventListener('change',() => { paused = motion.matches; update(); });
  document.addEventListener('visibilitychange',update);
  document.addEventListener('languagechange:home',update);
  photo.addEventListener('load',update,{once:true});
  if ('IntersectionObserver' in window) {
    new IntersectionObserver(([entry]) => { visible = entry.isIntersecting; update(); }).observe(hero);
  }
  update();
})();
