# TinPyUI Component, Attribute & Token Reference

## 1. Built-in Components (`TagMap` in `src/compiler/generator.go`)

| Component | HTML Tag | Purpose |
| :--- | :--- | :--- |
| `Main`, `Header`, `Footer`, `Navbar`, `Section` | `main`, `header`, `footer`, `nav`, `section` | Semantic page landmarks |
| `Container`, `Row`, `Grid`, `Card`, `Surface`, `Spacer` | `div` | Layout containers (flex, grid, glass cards) |
| `HeroContainer`, `Router`, `Route`, `Tooltip` | `div` | Hero wrapper, SPA routing, tooltips |
| `VirtualStack`, `VirtualList` | `div` | Virtualized scrolling containers (`data-virtual-list="true"`) |
| `Heading` | `h2` | Section/page headings |
| `Text` | `p` | Paragraph / reactive text (`{stateKey}`) |
| `GradientText`, `Span`, `Badge`, `Icon` | `span` | Inline text, badges, Material Symbols icons |
| `NavLink`, `Link` | `a` | Navigation links |
| `Button`, `Form`, `Input`, `Label`, `Select`, `Textarea` | `button`, `form`, `input`, `label`, `select`, `textarea` | Interactive controls & forms |
| `Modal` | `dialog` | Accessible modal dialog (`Dialog` also supported in Python/DSL) |
| `Progress`, `Divider`, `Image`, `Video`, `Audio`, `Marquee` | `progress`, `hr`, `img`, `video`, `audio`, `marquee` | Media & UI indicators |
| `AnimatedBackground`, `ShaderLayer`, `ParticleField` | `div` | Declarative GPU shader & particle containers |
| `WebGLCanvas`, `CustomShader` | `canvas` | Dedicated WebGL 2.0 / custom GLSL canvas |
| `Stylesheet`, `Font` | `link` | Head `<link rel="stylesheet">` or font `<link rel="preload">` |
| `Preload` | `div` | Head `<link rel="preload">` emitter (stripped from `<body>`) |
| `Style` | `style` | Inline `<style>` emitter (moved to `<head>`) |

---

## 2. Component-Specific Props & Behavior

- **`Stylesheet(href="assets/app.css")`**
  Emits `<link rel="stylesheet" href="assets/app.css">` inside `<head>` and is omitted from `<body>`.
- **`AnimatedBackground(effect="pillars_of_creation", primaryColor="neon-cyan", secondaryColor="stellar-gold")`**
  Sets `data-shader-effect`, `data-bg-fixed="true"`, `data-shader-primary`, `data-shader-secondary`, and full-viewport positioning.
- **`ShaderLayer(effect="cyber-wave", speed="1.0", primaryColor="...", secondaryColor="...")`**
  Mounts a relative container with `data-shader-effect` and `data-shader-speed`.
- **`WebGLCanvas(id="shader-canvas", preset="pillars_of_creation", fragmentCode="...", uniforms="...")`**
  Validates custom GLSL via `ValidateGLSL` at compile time and sets `data-webgl-canvas="true"`.
- **`ParticleField(count="60", color="neon-purple", speed="1", interactive="true")`**
  Mounts an interactive 2D particle canvas with `data-particle-field="true"`.
- **`Button(text="...", variant="outline|neon-cyan", glow="neon-cyan", on_click="handler", onClick="jsExpr")`**
  Applies button base styles; `variant="outline"` uses transparent background with `#00f2fe` border.
- **`Navbar(padding=20, blur=true, fixed=true)`**
  Sticky top navigation bar (`z-index: 100`).
- **`Image(src="...", alt="...", width="...", height="...", loading="lazy")`**
  Sets image attributes and `object-fit: cover`.

---

## 3. Supported Layout, Styling & Motion Props

- **Flex & Grid**: `align` (`center`, `flex-start`/`start`, `flex-end`/`end`, `stretch`), `justify` (`center`, `space-between`, `space-around`, `flex-start`/`start`, `flex-end`/`end`), `wrap`, `cols`, `gap`, `flex`
- **Sizing & Spacing**: `width`, `height`, `maxWidth`, `minHeight`, `padding`, `paddingY`, `paddingBottom`, `marginTop`, `marginBottom`, `overflow`, `position`, `top`, `right`, `zIndex`
- **Visuals**: `color`, `background`, `border`, `radius`, `opacity`, `blur`, `hoverGlow`, `class_` (maps to HTML `class`), `id`
- **Typography**: `text`, `size` (`hero`, `h1`, `h2`, `h3`, `large`, `normal`, `small`), `weight`, `placeholder`, `value`
- **Reactivity & Events**: `bind`, `dataBind`, `on_click`, `action`, `bindLoading`, `loaderType`, `loaderSpeed`
- **Animations & Scroll**: `animation` (`fade-in-up`, `pulse`), `hoverEffect`, `clickEffect`, `interactionSpeed`, `scrollReveal`, `revealOffset`, `parallaxSpeed`, `entranceChoreography`, `textCycle`, `cycleEffect`, `attentionEffect`, `attentionInterval`, `attentionTrigger`, `transitionIn`, `transitionOut`, `transitionDuration`, `global_transition`
- **Routing & Assets**: `path`, `scene`, `default_route`, `route`, `assetPriority`, `destroyStrategy`

---

## 4. Built-in `ColorPalette` Tokens

- `neon-cyan`: `#00f2fe`
- `neon-purple`: `#9b51e0`
- `neon-pink`: `#ff007f`
- `dark-core`: `#0a0b10`
- `dark-glass`: `rgba(18, 19, 28, 0.75)`
- `white`: `#ffffff`
- `muted`: `#747d8c`
