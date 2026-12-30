package app

import "strings"

// effectExample is the first of the effects the prompt shows, and the one the
// dialog offers to start from: a landscape in layers.
const effectExample = `package main

var Time float
var Size vec2
var Dark float
var Amount float

func hash(p vec2) float {
	q := fract(p * vec2(0.1031, 0.1130))
	q += dot(q, q.yx+33.33)
	return fract((q.x + q.y) * q.x)
}

// noise is smooth, from 0 to 1, with bumps about 1 apart.
func noise(p vec2) float {
	cell := floor(p)
	f := fract(p)
	f = f * f * (3 - 2*f)
	top := mix(hash(cell), hash(cell+vec2(1, 0)), f.x)
	low := mix(hash(cell+vec2(0, 1)), hash(cell+vec2(1, 1)), f.x)
	return mix(top, low, f.y)
}

// fbm adds finer and fainter noise: ridges, clouds, smoke, water.
func fbm(p vec2) float {
	sum := 0.0
	part := 0.5
	for i := 0; i < 4; i++ {
		sum += part * noise(p)
		p = p*2.03 + vec2(17.1, 9.2)
		part *= 0.5
	}
	return sum
}

// over lays a color of some opacity on what is there (premultiplied).
func over(under vec4, color vec3, alpha float) vec4 {
	a := clamp(alpha, 0, 1)
	return vec4(color*a, a) + under*(1-a)
}

// Misty mountains under a pale moon, with a few birds.
func Effect(pos vec2) vec4 {
	uv := pos / Size.y // y from 0 to 1, x as wide as the window is
	wide := Size.x / Size.y
	haze := mix(vec3(0.62, 0.72, 0.80), vec3(0.34, 0.44, 0.58), Dark)
	ink := mix(vec3(0.14, 0.23, 0.30), vec3(0.04, 0.07, 0.12), Dark)
	light := mix(vec3(0.98, 0.72, 0.45), vec3(0.98, 0.93, 0.80), Dark)

	// The moon, and the glow it gives the air around it.
	d := length(uv - vec2(wide*0.74, 0.24))
	scene := over(vec4(0), light, 0.30*exp(-d*d*22)+0.10*exp(-d*3.5))
	scene = over(scene, light, 0.85*smoothstep(0.062, 0.058, d))

	// Five ranges, the farthest first: nearer ones are lower, darker, larger and
	// drift faster.
	for i := 0; i < 5; i++ {
		near := float(i) / 4
		x := uv.x*mix(2.6, 1.3, near) + Time*mix(0.002, 0.012, near) + float(i)*13.7
		ridge := fbm(vec2(x, float(i)*5.1))
		ridge += 0.12 * sin(x*1.1+float(i))
		down := uv.y - (mix(0.62, 1.02, near) - 0.42*ridge - 0.03)
		// Solid at the ridge, lost in mist toward the foot.
		body := smoothstep(0, mix(0.006, 0.003, near), down)
		mist := noise(vec2(uv.x*2.2-Time*0.03, uv.y*7+float(i)*3))
		solid := mix(exp(-max(down, 0)*mix(9, 3, near)), 1, 0.25*near)
		scene = over(scene, mix(haze, ink, near*near*0.6+near*0.4), body*solid*mix(0.45, 0.95, near)*(1.1-0.5*mist))
		scene = over(scene, haze, 0.22*body*smoothstep(0.35, 0.8, mist)*(1-near*0.6))
	}

	// Birds: two wings that beat slowly, on one gentle path.
	for i := 0; i < 6; i++ {
		n := float(i)
		if n >= 5*Amount {
			break
		}
		at := vec2(mod(Time*0.012+n*0.035+hash(vec2(n, 1))*0.05, wide+0.4)-0.2, 0.26+0.03*hash(vec2(n, 2))+0.012*n+0.01*sin(Time*0.3+n))
		p := (uv - at) / (0.010 + 0.004*hash(vec2(n, 3)))
		wing := 0.35 + 0.3*sin(Time*2.2+n*1.7)
		line := abs(p.y + wing*abs(p.x) - 0.25*p.x*p.x)
		scene = over(scene, mix(ink, haze*1.2, Dark), 0.7*smoothstep(0.16, 0.05, line)*smoothstep(1.05, 0.85, abs(p.x)))
	}
	return vec4(scene.rgb/max(scene.a, 0.001), scene.a*0.8)
}
`

// effectObjects is the other one: many things of a shape, with light in them.
const effectObjects = `package main

var Time float
var Size vec2
var Dark float
var Amount float

func hash(p vec2) float {
	q := fract(p * vec2(0.1031, 0.1130))
	q += dot(q, q.yx+33.33)
	return fract((q.x + q.y) * q.x)
}

func over(under vec4, color vec3, alpha float) vec4 {
	a := clamp(alpha, 0, 1)
	return vec4(color*a, a) + under*(1-a)
}

// Paper lanterns that rise into the night, the far ones small, dim and slow.
func Effect(pos vec2) vec4 {
	scene := vec4(0)
	for i := 0; i < 4; i++ {
		near := float(i) / 3
		// Every layer is a grid of cells with at most one lantern in each. A
		// column of cells rises at its own speed.
		cell := mix(120, 380, near*near)
		p := pos/cell + vec2(float(i)*7.7, 0)
		column := floor(p.x)
		p.y += Time*mix(0.05, 0.075, near)*(0.8+0.4*hash(vec2(column, float(i)))) + 9*hash(vec2(column, float(i)+20))
		id := vec2(column, floor(p.y)) + float(i)*31
		if hash(id+0.5) > 0.42*Amount {
			continue
		}
		sway := 0.05 * sin(Time*0.5+hash(id)*6.28)
		at := vec2(0.38+0.24*hash(id+3.1)+sway, 0.4+0.2*hash(id+5.7))
		// q is 1 at the edge of the lantern, which leans as it sways.
		q := (fract(p) - at) / 0.15
		q.x += q.y * sway * 2
		// Fades to nothing before the edge of the cell, so that no cut shows.
		edge := min(min(fract(p.x), 1-fract(p.x)), min(fract(p.y), 1-fract(p.y)))
		breath := 0.9 + 0.1*sin(Time*0.9+hash(id+1.3)*6.28)
		bright := mix(0.35, 1, near) * breath
		glow := exp(-dot(q, q)*0.55) * smoothstep(0, 0.2, edge)
		scene = over(scene, vec3(1, 0.50, 0.16), 0.42*glow*bright)
		// The paper: round on top, narrower at the open foot.
		half := 0.74 - 0.20*smoothstep(-0.3, 1, q.y)
		half *= sqrt(max(1-pow(clamp(-q.y, 0, 1), 3), 0))
		soft := mix(0.16, 0.04, near)
		body := smoothstep(soft, -soft, abs(q.x)-half) * smoothstep(1+soft, 1-soft, q.y) * smoothstep(-1-soft, -1+soft, q.y)
		// Lit from the flame at the foot, darker at the sides and along the ribs.
		flame := exp(-length((q-vec2(0, 0.85))*vec2(1.1, 0.75)) * 1.2)
		paper := mix(vec3(0.80, 0.24, 0.08), vec3(1, 0.86, 0.50), clamp(flame*1.5, 0, 1))
		paper *= 1 - 0.35*pow(clamp(abs(q.x)/max(half, 0.01), 0, 1), 3)
		paper *= 1 - 0.12*smoothstep(0.75, 1, abs(sin(q.x/max(half, 0.01)*4.7)))
		scene = over(scene, paper, body*mix(0.5, 0.95, near)*breath)
		scene = over(scene, vec3(0.30, 0.10, 0.05), 0.6*near*body*smoothstep(0.86, 0.94, q.y))
	}
	return vec4(scene.rgb/max(scene.a, 0.001), scene.a*0.85)
}
`

// effectPrompt is what an assistant is asked for an effect. It is in English, for
// the terms of the language to stand as they are. It ends where the user says what
// to show.
func effectPrompt() string {
	return `Write an animated background effect for a desktop app. The effect I want is described at the very end.

It is a fragment shader in Kage, the shading language of Ebitengine, which has Go's syntax. Answer with one code block that holds the whole file and nothing else.

Entry point:
- package main
- func Effect(pos vec2) vec4 returns the color of one point. pos is in logical pixels from the top left corner of the window, and y grows downward.
- Return vec4(red, green, blue, alpha), each from 0 to 1. The color is NOT multiplied by alpha. Where there is nothing to see, alpha is 0: the window's own color shows through.
- Do not write a function named Fragment.
- func Still(pos vec2) vec4 is optional and works the same way, for all that never moves: the ground, hills, houses, trees. The app draws it only once, keeps the picture and lays what Effect draws over it. It cannot use Time. With it, Effect draws only what moves and returns alpha 0 everywhere else. Neither of the two calls the other.

Inputs, declared at the top as shown. There are no others:
- var Time float    // seconds, always growing
- var Size vec2     // the window's size in logical pixels
- var Dark float    // 1 in a dark theme, 0 in a light one
- var Amount float  // how much of the effect to show, 1 is usual, from 0.25 to 3
- var Accent vec3   // the theme's accent color

Rules of the language:
- Types are bool, int, float, vec2, vec3, vec4, mat2, mat3, mat4 and arrays such as [4]vec3. There is no struct, slice, map, string, switch, pointer, closure or recursion, and no import.
- Convert with float(i) and int(x). An int and a float do not mix in an expression.
- Every loop is for i := 0; i < 8; i++ with fixed whole numbers as its bounds, none above a million. Do not assign to i in the loop. break and continue are fine.
- Every variable must be used. There is no ternary operator: use if, mix or step.
- Package level variables are only the inputs above. Constants are fine.
- Built in: sin cos tan asin acos atan atan2 pow exp log exp2 log2 sqrt inversesqrt abs sign floor ceil fract mod min max clamp mix step smoothstep length distance dot cross normalize reflect. atan takes one argument, atan2(y, x) two.
- There are no textures and no noise function: write a hash and build noise from it.

It should look like the work of an illustrator, not like a shader demo. Before you write, decide on:
- One scene with a clear subject. Give it a place, a light and a time of day, and leave most of the picture empty, so that the subject counts. Text is read on top of it.
- Depth: three to six layers from far to near. Far things are small, pale, soft and slow, close to the color of the air; near things are large, dark or saturated, crisp and faster. This difference does more than any detail.
- Few colors: two or three related hues and one warm or cool accent for the light. No pure red, green or blue, no rainbow. Choose colors for Dark = 1 and for Dark = 0 and blend them with mix(light, dark, Dark). On a light window things are darker than the ground, on a dark one the light glows.
- Things with a real shape: a lantern has a round top, an open foot and ribs, a fish a body, a tail, fins and an eye. Do not settle for circles where the wish names a thing.

How to get there:
- Lay layers over each other from back to front with over(), premultiplied, and divide by the alpha once at the end, as the examples do. Do not just add colors up.
- Ridges, clouds, smoke, water and mist come from fbm noise. Move the point you ask it for with other noise to make it flow. Mist between the layers: let the lower part of each one fade.
- Many things: divide the plane into cells with floor and fract, and place one thing in each with hash: its own offset, size, speed and phase, and some cells left empty. Keep it and its glow inside its cell, or fade them before the edge, so that no cut shows.
- A few large things that move about: a loop over at most 8 of them, each on its own smooth path.
- A shape: move the point into the shape's own coordinates, turn it with its direction, and describe the half width along its length. Edges are smoothstep, a pixel or two wide when near and wider when far.
- Light: a bright core, a small glow and a wide faint one with exp(-d*d*k). Shade a body toward its sides, and put the brightest color where the light is.
- Motion: everything slow, with a sway of its own from sin(Time*speed + hash*6.28) and different speeds. A body bends as it swims, wings beat, flames breathe.

Limits:
- It fills windows of any size, from 600 to 4000 pixels wide. Measure landscapes in heights of the window (pos / Size.y), and small repeated things in pixels.
- It runs for every pixel, 30 times a second, and the more it works out the softer the app draws it. All rounds of all loops together, nested ones multiplied and those inside noise counted, stay below about 100 in Effect. What Still does may be 50 times as much.
- A scene with many things, such as a map, a village or a forest, is only sharp with Still. In Effect, let a loop find which of the moving things is at the pixel, and draw that one after the loop, not every one inside it.
- The graphics card's compiler has 45 seconds for each of the two: keep lists below 256 elements, and do not write long code out many times.
- It never jumps as Time grows, and has no seams or cut edges.
- No flashing, ever: nothing goes bright and dark again within a second. Avoid step and sign of a function of Time.
- Amount changes how many things there are.
- Multiply the final alpha by about 0.8.

Check your code before you answer: every variable is used, ints and floats are not mixed, only the listed functions are called, no name is one of a built in function, and the picture has depth, a light and a subject.

Two examples of the quality to reach. Learn from how they are made; do not copy the scene unless it is the one I want.

` + "```go\n" + effectExample + "```\n\n```go\n" + effectObjects + "```\n\nThe effect I want: "
}

// effectFixPrompt asks an assistant to mend its code.
func effectFixPrompt(reason, source string) string {
	return "The app cannot use this effect. It says:\n\n" + reason + "\n\nFix it, keep to the rules from before, and answer with the whole file in one code block.\n\n```go\n" +
		strings.TrimSpace(source) + "\n```\n"
}

// effectLighterPrompt asks an assistant for one that is less work.
func effectLighterPrompt(reason, source string) string {
	return "This effect works, but the app draws it at a low resolution because it is too much work for each pixel. It says:\n\n" + reason +
		"\n\nKeep how it looks and make it lighter. Move all that never moves into func Still(pos vec2) vec4, which the app draws once and keeps, and which cannot use Time; Effect then draws only what moves, with alpha 0 elsewhere, over it. " +
		"In Effect, find in a loop which thing is at the pixel and draw that one after the loop. Use fewer rounds of noise. Keep to the rules from before, and answer with the whole file in one code block.\n\n```go\n" +
		strings.TrimSpace(source) + "\n```\n"
}

// effectCalmPrompt asks an assistant to take the flashing out of its code.
func effectCalmPrompt(source string) string {
	return effectFixPrompt("It flashes quickly, or is too much work to check for that, which can trigger seizures. "+
		"No part of the picture may change its brightness by a tenth, up and down again, more than about once in a second. "+
		"Make changes of light slow and gradual, never with step or sign of a function of Time, and use fewer loops.", source)
}
