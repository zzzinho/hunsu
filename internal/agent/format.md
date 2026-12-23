# hunsu file format

## Steps

1. `guide`, once per session.
2. `selection`, when the user says "this".
3. `read` only the files it names.
4. `inspect` for real sizes and colors. Do not derive them from CSS.
5. `apply` one request as one change. Then fix the problems it lists. "Not checked" means nobody saw the result: tell the user.

## tokens.css

Custom properties on `:root`. Components use them with `var(--name)`. Other rules here do not match inside components.

## components/<name>.html

`<name>` is the tag: lowercase letters, digits and `-`, with a `-`.

```html
<script type="application/json" data-meta>
{"states": ["idle", "mine"], "props": {"size": "px"}}
</script>
<template>
<span class="chip" data-node="chip"><b data-node="count" data-bind="count">0</b><slot name="extra"></slot></span>
</template>
<style>
:host { display: inline-block; }
.chip { width: var(--size); }
:host([state="mine"]) .chip { background: var(--color-primary); }
</style>
```

- One `<template>`, one `<style>`. It is a shadow root: the style matches only this component. From outside only inherited values (font, color) come in.
- `states`: every value of `state`. Style each with `:host([state="..."])`.
- `props`: attribute to CSS unit. `size="40"` sets `--size: 40px` on the host, over `:host` rules.
- `data-bind="count"`: the host's `count` attribute replaces the text, if set.
- `data-node`: a name, unique in the component. Keep existing names. Name what the user may point at.
- `<slot name="extra">` shows children with `slot="extra"`. A component cannot change their state or inside. Set their own `state` in the frame.

## frames/<name>.html

```html
<hunsu-frame name="Label" width="393" height="852">
  <post-card data-i="post" state="fresh" caption="Hi">
    <reaction-chip data-i="react-0" slot="reactions" state="mine"></reaction-chip>
  </post-card>
</hunsu-frame>
```

- One `<hunsu-frame>`; only it is drawn. `width` and `height` are its viewport.
- `data-i`: the instance's name, unique under its parent.
- `<post-card />` does not close the tag.

## Addresses

`home:post/react-0#chip` is frame, instances, node. `home:` is the frame. Nodes in a component are flat. A component in a template adds one more `#`: `home:post#badge#label`. Names use letters, digits, `_`, `-`.

## Not allowed

Scripts, event handlers, `<iframe>`, `<link>`, resource URLs. Use inline SVG or `data:` images.

## Base CSS

The renderer adds this to frames. `border-box` applies inside components too. It sets no line-height, so text height depends on the font.

```css
{{base.css}}
```
