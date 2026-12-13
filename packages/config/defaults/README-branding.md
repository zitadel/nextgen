# Branding

This directory owns the structure of your login widget: `branding.json`
(asset URLs and appearance) plus `login.liquid`, the LiquidJS template the
`<zitadel-login>` component renders for every step. The page around the
widget (a split screen, a hero pane, marketing copy) belongs in your
application, not in this template.

## Workflow

1. Edit `login.liquid` (and `branding.json` for logos, colours and fonts).
2. `zitadel deploy --dry-run` — validates the template (LiquidJS parse, banned
   patterns, the required `{% mandatory_gates %}` tag) and shows the diff
   against what is live, without publishing anything.
3. `zitadel deploy` — builds `.zitadel/` into an immutable release and makes it
   live. A login that starts after the deploy uses the new release. A login
   already open keeps the release it started with.

A deploy of changed content publishes a new immutable release; there is no
in-place update. Unchanged content is deduplicated and reuses the existing
release rather than publishing another. Roll back a deployment with
`zitadel deployment rollback`.

## Rules of the template

- Compose `<zl-*>` atoms and plain structural HTML. No `<script>`, no
  `<style>`, no inline event handlers — theming happens through design
  tokens, not template CSS.
- User-facing copy goes through translation keys: `{{ "key" | t }}`.
- Write a consent summary or a field with `{% atom tag: "zl-field", from: f.props %}`
  instead of every attribute by hand; add an attribute after `from:` to
  override it (`nil` removes it).
  The engine prepares `props` for each field, action, identifier, consent,
  challenge, message and error, so the template reads those. Identity providers use
  `from: sso_props`. Name an override like the HTML attribute, with dashes
  (`data-testid`). A filter does not work there: `{% assign %}` the value
  first.
- Keep the trailing `{% mandatory_gates %}` tag: it appends any required
  field and the primary action your template left out, so the step stays
  submittable.

## Make it yours

- Brand asset URLs go in `branding.json` and must use `https://`. While you
  develop, image URLs may also use `http://` on `localhost`, a `127.x.x.x`
  address or `[::1]`. The login shows them only when its own page is served
  over `http://` on one of those hosts. `typography.font_url` always needs `https://`. Each template
  decides which fields it renders: `centered` uses `logo_url`; `minimal` uses
  none until you add it to `login.liquid`. Set the typeface with
  `typography.font_family`. `typography.font_url` is loaded when the component
  runs as `variant="page"`: the component then adds that stylesheet to your
  page. `zitadel setup` generates page-variant sign-in pages only when it
  creates a Next.js or Nuxt app itself, in an empty directory. Everywhere else
  the component runs as `variant="widget"`, which doesn't load it, so your page
  loads the font.

  ```json
  {
    "$schema": "../meta/branding.json",
    "layout": "centered",
    "liquid_template": { "$file": "./login.liquid" },
    "logo_url": "https://example.com/logo.svg"
  }
  ```

  For a light and a dark look, give each side under `theme` its own logo.
  Each side also takes a `palette` of colours.

  ```json
  {
    "$schema": "../meta/branding.json",
    "layout": "centered",
    "liquid_template": { "$file": "./login.liquid" },
    "theme": {
      "mode": "auto",
      "light": { "logo_url": "https://example.com/logo-on-light.svg" },
      "dark": { "logo_url": "https://example.com/logo-on-dark.svg" }
    }
  }
  ```

  Set a logo on both sides or on neither. A side without its own `logo_url`
  shows no logo, and the top-level `logo_url` applies only when neither side
  sets one. `theme.mode` (`light`, `dark` or `auto`) picks the side, but the
  component's `theme` attribute wins over it. A branding that sets only one
  side always shows that side. Neither `theme.mode` nor the `theme` attribute
  can change it.

  Guide: https://preview.zitadel.com/docs/guides/customize-design

  A well-formed URL that serves nothing is the one branding mistake nothing
  else catches — it passes validation, publishes a revision, and then renders
  as an invisible image. So `zitadel deploy --dry-run` probes the top-level
  `logo_url` and `hero_url` (not the logos under `theme`) and warns
  (never fails) when it is unreachable, bodyless, or not an image, and the
  login UI hides an asset that fails to load, restoring the shipped design's
  no-asset content rather than leaving a gap. If the host is only
  reachable from where the login page renders — or you are offline — set
  `ZITADEL_SKIP_ASSET_PROBE=1` to skip the check. The probe contacts public
  HTTPS destinations only and re-checks redirects; loopback/private/internal
  targets are left to the browser-side fallback instead of being requested by
  the machine running `deploy`.

  `layout` is **not** a design picker. The shipped template does not read it,
  so changing it alone changes nothing on screen. Both shipped designs
  (`centered`, `minimal`) carry `centered`. Switch designs with
  `zitadel branding eject --design <name>`, don't edit `layout`.

- The "Secured with Zitadel" attribution is always shown, and `branding.json`
  has no setting for it. It sits at the foot of the login; to place it
  elsewhere, put
  `<div data-zl-attribution-anchor></div>` where you want it in `login.liquid`.
- Back-navigation: the engine injects a `kind: "back"` action on steps
  that can return to their predecessor, and the browser's back gesture
  submits it automatically — the shipped designs deliberately render **no
  visible back button**. The one place they offer it is beside the account a
  step signs in to (`identifier.value`, on the password step): a "Use another
  account" link that goes back to where the email was typed. Your template
  may render a back control anywhere you want it;
  select the action by kind (never by name) and submit it like any other
  action:

  ```liquid
  {% assign back = actions | where: "kind", "back" | first %}
  {% if back %}
    <a href="#" class="zl-card-nav__link" data-action="{{ back.name }}">{{ back.text_key | t }}</a>
  {% endif %}
  ```

  If you list actions generically, exclude `a.kind == 'back'` from button
  loops so the injected action doesn't render as a stray secondary button.

Start over anytime with `zitadel branding eject --design <name>` (designs:
`centered`, `minimal`; add `--force` to overwrite).
